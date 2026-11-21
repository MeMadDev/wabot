package httpapi

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/delivery"
	"github.com/memaddev/wabot/internal/marketing"
)

// "Approve & ship" (WhatsApp pillar B1): the owner books a courier for an order.
// Self-serve (on the Connector hub) + workspace-scoped. It resolves the workspace's
// courier credentials, creates the shipment, assigns an AWB, persists the AWB +
// tracking URL on the order, advances it to `shipped`, and fires the customer's
// shipped lifecycle message through the SAME window-routed, exactly-once, zero-LLM
// send path the manual status update and the courier webhook use. Every failure
// surfaces a human-readable message (never raw courier JSON — backlog H1).

// deliveryTrackingBase is the courier's public tracking page prefix.
const deliveryTrackingBase = "https://shiprocket.co/tracking/"

// pincodeRE matches an Indian 6-digit PIN inside a free-text address.
var pincodeRE = regexp.MustCompile(`\b\d{6}\b`)

// shipRL bounds "approve & ship" per workspace — now self-serve, each call books
// a real, paid courier shipment, so it needs abuse protection. 30/min still clears
// a genuine bulk-shipping burst.
var shipRL = newRateLimiter(30, time.Minute)

// shipGuard serialises "approve & ship" per order so two concurrent requests for
// the SAME order (a double-click / double-submit) can't both pass the not-yet-shipped
// check and book two real courier shipments. Keyed by order id; different orders ship
// in parallel. In-process is sufficient on the single-instance deployment.
var shipGuard = &importGuard{m: map[string]bool{}}

// shipOrder creates the courier shipment for an order and returns the AWB +
// tracking URL.
func (s *Server) shipOrder(w http.ResponseWriter, r *http.Request) {
	os, ok := s.orderStore()
	ds, ok2 := s.deliveryAccountStore()
	ss, ok3 := s.deliveryShipmentStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || !ok2 || !ok3 || wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("delivery is unavailable"))
		return
	}
	if !shipRL.allow(wsID) {
		writeErr(w, http.StatusTooManyRequests, errors.New("too many ship requests — try again in a minute"))
		return
	}
	orderID := chi.URLParam(r, "id")
	// Serialise concurrent ships of the same order so a double-submit can't book two
	// real shipments (the not-yet-shipped check below is not atomic with CreateShipment).
	if !shipGuard.acquire(wsID + ":" + orderID) {
		writeErr(w, http.StatusConflict, errors.New("this order is already being shipped — please wait a moment"))
		return
	}
	defer shipGuard.release(wsID + ":" + orderID)
	order, err := os.GetOrderInWorkspace(wsID, orderID)
	if err != nil {
		writeErr(w, http.StatusNotFound, errors.New("order not found"))
		return
	}
	// Idempotent: a re-ship of an already-shipped order returns the existing AWB
	// rather than creating a duplicate shipment.
	if order.AWB != "" {
		writeJSON(w, http.StatusOK, shipResponse(order))
		return
	}
	creds, ok4 := ds.GetDeliveryCredentials(wsID)
	if !ok4 || !creds.Enabled {
		writeErr(w, http.StatusBadRequest, errors.New("connect and enable a delivery account first"))
		return
	}

	prov := s.deliveryProvider()
	dcreds := delivery.Credentials{
		WorkspaceID: wsID,
		Email:       creds.Credentials["email"],
		Password:    creds.Credentials["password"],
	}

	// Create the courier shipment only when the order has none yet. A retry after
	// an AssignAWB failure reuses the persisted shipment_id, so we NEVER create a
	// second real shipment for the same order.
	shipmentID := order.ShipmentID
	if shipmentID == "" {
		shipment, err := prov.CreateShipment(r.Context(), dcreds, buildShipmentRequest(order, creds))
		if err != nil {
			s.log.Error("delivery: create shipment failed", "order", order.ID, "workspace", wsID, "error", err)
			writeErr(w, http.StatusBadGateway, errors.New("could not create the shipment with the courier — please check your delivery account and try again"))
			return
		}
		shipmentID = shipment.ShipmentID
		// Persist the shipment id immediately (before AWB assignment) so a failure
		// below leaves a resumable shipment, never a duplicate on retry.
		_ = ss.SetOrderShipment(order.ID, prov.Name(), shipmentID, "", "")
	}

	awb, err := prov.AssignAWB(r.Context(), dcreds, shipmentID)
	if err != nil {
		s.log.Error("delivery: assign AWB failed", "order", order.ID, "workspace", wsID, "error", err)
		writeErr(w, http.StatusBadGateway, errors.New("the shipment was created but no courier could be assigned yet — please try again shortly"))
		return
	}
	trackingURL := deliveryTrackingURL(awb.AWB)
	if err := ss.SetOrderShipment(order.ID, prov.Name(), shipmentID, awb.AWB, trackingURL); err != nil {
		writeErr(w, http.StatusInternalServerError, errors.New("could not save the shipment"))
		return
	}
	// Advance to shipped + fire the customer's shipped message (detached, exactly-
	// once, window-routed). UpdateOrderStatus re-reads the order, so `updated`
	// already carries the tracking URL persisted just above → the {tracking_link}
	// token resolves.
	updated, err := os.UpdateOrderStatus(wsID, order.ID, "shipped")
	if err != nil {
		// The shipment succeeded; only the status advance failed. Return success
		// with the AWB — the courier webhook will still drive the lifecycle.
		order.DeliveryProvider, order.ShipmentID, order.AWB, order.TrackingURL = prov.Name(), shipmentID, awb.AWB, trackingURL
		writeJSON(w, http.StatusOK, shipResponse(order))
		return
	}
	shipped := updated
	s.goBackground("order shipped message", func() {
		s.sendOrderLifecycleMessage(context.Background(), wsID, shipped, marketing.EventOrderShipped)
	})
	writeJSON(w, http.StatusOK, shipResponse(updated))
}

// buildShipmentRequest maps our order + the workspace's pickup settings into a
// courier-agnostic shipment. Money stays paise (converted to rupees at the
// adapter's wire boundary). The buyer's city/state are not collected as separate
// fields at checkout today, so the full address goes to billing_address and the
// PIN is parsed from it — see the hand-back for the structured-address follow-up.
func buildShipmentRequest(order bot.Order, creds bot.DeliveryCredentials) delivery.ShipmentRequest {
	items := make([]delivery.Item, 0, len(order.Items))
	for _, it := range order.Items {
		items = append(items, delivery.Item{
			Name:       it.Name,
			SKU:        strconv.FormatInt(it.ProductID, 10),
			Units:      it.Qty,
			PricePaise: it.AmountEach,
		})
	}
	paymentMethod := "Prepaid"
	if order.PaymentStatus != "paid" {
		paymentMethod = "COD"
	}
	return delivery.ShipmentRequest{
		OrderID:        order.ID,
		OrderDate:      time.Now().Format("2006-01-02 15:04"),
		PickupLocation: creds.Pickup["pickup_location"],
		Billing: delivery.Address{
			Name:    order.CustomerName,
			Address: order.CustomerAddr,
			Pincode: extractPincode(order.CustomerAddr),
			Country: "India",
			Phone:   order.CustomerPhone,
		},
		Items:         items,
		PaymentMethod: paymentMethod,
		SubtotalPaise: order.Subtotal,
		Package:       pickupPackage(creds.Pickup),
	}
}

// pickupPackage reads optional default parcel dimensions from the pickup config.
// Missing/invalid values stay zero and the adapter applies its small-parcel
// defaults.
func pickupPackage(pickup map[string]string) delivery.Package {
	return delivery.Package{
		Length:  parseFloat(pickup["length"]),
		Breadth: parseFloat(pickup["breadth"]),
		Height:  parseFloat(pickup["height"]),
		Weight:  parseFloat(pickup["weight"]),
	}
}

func parseFloat(s string) float64 {
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

// extractPincode returns the first 6-digit PIN in a free-text address ("" if none).
func extractPincode(addr string) string { return pincodeRE.FindString(addr) }

// deliveryTrackingURL builds the courier's public tracking page URL for an AWB.
func deliveryTrackingURL(awb string) string {
	if awb == "" {
		return ""
	}
	return deliveryTrackingBase + awb
}

// shipResponse is the owner-facing result of a ship action.
func shipResponse(o bot.Order) map[string]any {
	return map[string]any{
		"order_id":     o.ID,
		"awb":          o.AWB,
		"courier":      o.DeliveryProvider,
		"shipment_id":  o.ShipmentID,
		"tracking_url": o.TrackingURL,
		"status":       o.Status,
	}
}
