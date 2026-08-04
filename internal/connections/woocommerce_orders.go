package connections

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// wooOrdersPath is the ONLY orders path this connector requests (the products path is
// in woocommerce.go). Every request is origin + this fixed path, so a merchant URL can
// never steer the server at an arbitrary endpoint.
const wooOrdersPath = "/wp-json/wc/v3/orders"

// FetchOrders pulls one page of orders modified at/after the cursor's lower bound,
// oldest-modified first (so the sync cursor advances monotonically). cursor encodes
// the modified-since bound + page; NextCursor is the next page, or "" on the last
// (short/empty) page. All requests go through the SSRF-guarded safehttp client.
func (w *wooCommerce) FetchOrders(ctx context.Context, c Credentials, cursor string) (OrderPage, error) {
	since, page := decodeOrderCursor(cursor)
	raw, err := w.fetchOrdersPage(ctx, c, since, page, importPerPage)
	if err != nil {
		return OrderPage{}, err
	}
	wos, err := decodeOrders(raw)
	if err != nil {
		return OrderPage{}, err
	}
	orders := make([]ExternalOrder, 0, len(wos))
	for _, wo := range wos {
		if isSkippableWooStatus(wo.Status) { // abandoned-checkout / draft / trash — not real orders
			continue
		}
		orders = append(orders, wo.toExternalOrder())
	}
	next := ""
	if len(wos) == importPerPage { // a full raw page => there may be more (skips don't shrink the cursor)
		next = encodeOrderCursor(since, page+1)
	}
	return OrderPage{Orders: orders, NextCursor: next}, nil
}

// fetchOrdersPage issues GET {origin}/wp-json/wc/v3/orders with Basic auth and the
// modified-since filter, returning the capped body. Errors (without the body) on any
// non-2xx so callers surface a friendly message.
func (w *wooCommerce) fetchOrdersPage(ctx context.Context, c Credentials, since time.Time, page, perPage int) ([]byte, error) {
	origin, err := NormalizeSiteURL(c.SiteURL)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(c.ConsumerKey) == "" || strings.TrimSpace(c.ConsumerSecret) == "" {
		return nil, errors.New("connections: missing store API credentials")
	}
	q := url.Values{}
	q.Set("orderby", "modified")
	q.Set("order", "asc")
	q.Set("per_page", strconv.Itoa(perPage))
	q.Set("page", strconv.Itoa(page))
	if !since.IsZero() {
		// dates_are_gmt makes modified_after compare against the GMT timestamp, so the
		// cursor (a UTC instant) round-trips without a store-timezone skew.
		q.Set("modified_after", since.UTC().Format("2006-01-02T15:04:05"))
		q.Set("dates_are_gmt", "true")
	}
	endpoint := origin + wooOrdersPath + "?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, ErrInvalidURL
	}
	req.SetBasicAuth(c.ConsumerKey, c.ConsumerSecret)
	req.Header.Set("Accept", "application/json")
	resp, err := w.httpc.Do(req)
	if err != nil {
		return nil, errors.New("connections: could not reach the store")
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxRespBytes))
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, errors.New("connections: the store rejected those API credentials")
	}
	if resp.StatusCode/100 != 2 {
		return nil, errors.New("connections: the store did not accept the request")
	}
	return body, nil
}

// decodeOrders parses a WooCommerce orders-endpoint body as the JSON array the sync
// loop expects. A non-array body (an HTML page, a JSON error object) is rejected.
func decodeOrders(raw []byte) ([]wooOrder, error) {
	var wos []wooOrder
	if err := json.Unmarshal(raw, &wos); err != nil {
		return nil, errors.New("connections: that URL did not return a WooCommerce store response")
	}
	return wos, nil
}

// wooOrder is the subset of a WooCommerce order JSON we map. Money strings are Woo
// decimals in the store currency ("1799.00"); date_modified_gmt is naive-GMT ISO.
type wooOrder struct {
	ID              int64  `json:"id"`
	Status          string `json:"status"`
	Currency        string `json:"currency"`
	Total           string `json:"total"`
	DateModifiedGMT string `json:"date_modified_gmt"`
	Billing         struct {
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
		Email     string `json:"email"`
		Phone     string `json:"phone"`
		Address1  string `json:"address_1"`
		Address2  string `json:"address_2"`
		City      string `json:"city"`
		State     string `json:"state"`
		Postcode  string `json:"postcode"`
	} `json:"billing"`
	LineItems []struct {
		Name     string  `json:"name"`
		Quantity int     `json:"quantity"`
		Price    float64 `json:"price"` // unit price, store currency
	} `json:"line_items"`
}

// toExternalOrder maps a Woo order to the neutral ExternalOrder: Woo id → the sync
// upsert key; the Woo status → the SmartSeller fulfilment + payment vocabularies (raw
// Woo status kept in ExternalStatus); the decimal total + unit prices → paise; billing
// → buyer PII for spine enrichment.
func (wo wooOrder) toExternalOrder() ExternalOrder {
	items := make([]ExternalOrderItem, 0, len(wo.LineItems))
	for _, li := range wo.LineItems {
		items = append(items, ExternalOrderItem{
			Name:       clip(stripHTML(li.Name), maxTextLen),
			Qty:        li.Quantity,
			UnitAmount: int64(li.Price*100 + 0.5),
		})
	}
	name := strings.TrimSpace(strings.TrimSpace(wo.Billing.FirstName) + " " + strings.TrimSpace(wo.Billing.LastName))
	return ExternalOrder{
		ExternalID:     strconv.FormatInt(wo.ID, 10),
		Status:         mapWooStatus(wo.Status),
		ExternalStatus: strings.TrimSpace(wo.Status),
		PaymentStatus:  mapWooPaymentStatus(wo.Status),
		BuyerName:      name,
		BuyerPhone:     strings.TrimSpace(wo.Billing.Phone),
		BuyerEmail:     strings.TrimSpace(wo.Billing.Email),
		BuyerAddress:   composeAddress(wo),
		Currency:       strings.TrimSpace(wo.Currency),
		Amount:         decimalToMinor(wo.Total),
		Items:          items,
		ModifiedAt:     parseWooTime(wo.DateModifiedGMT),
	}
}

// isSkippableWooStatus reports whether a WooCommerce order is a not-yet-an-order
// draft that shouldn't clutter the merchant's inbox: abandoned Store-API checkouts
// (checkout-draft), CPT drafts (draft/auto-draft), and trashed orders. Real
// unpaid-but-placed orders (pending, on-hold) are kept.
func isSkippableWooStatus(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "checkout-draft", "draft", "auto-draft", "trash":
		return true
	default:
		return false
	}
}

// mapWooStatus maps a WooCommerce order status onto SmartSeller's fulfilment
// vocabulary (bot.OrderStatuses). Unknown statuses fall back to pending — an order
// we can't classify never lands as "delivered"/"cancelled" by accident.
func mapWooStatus(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "processing":
		return "confirmed"
	case "completed":
		return "delivered"
	case "cancelled", "refunded", "failed":
		return "cancelled"
	case "on-hold", "pending":
		return "pending"
	default:
		return "pending"
	}
}

// mapWooPaymentStatus maps a WooCommerce order status onto SmartSeller's payment
// vocabulary (unpaid|paid|failed|refunded).
func mapWooPaymentStatus(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "processing", "completed":
		return "paid"
	case "refunded":
		return "refunded"
	case "failed":
		return "failed"
	default: // pending, on-hold, cancelled
		return "unpaid"
	}
}

// composeAddress joins the Woo billing address parts into one plain line.
func composeAddress(wo wooOrder) string {
	parts := []string{}
	for _, p := range []string{wo.Billing.Address1, wo.Billing.Address2, wo.Billing.City, wo.Billing.State, wo.Billing.Postcode} {
		if p = strings.TrimSpace(p); p != "" {
			parts = append(parts, p)
		}
	}
	return clip(strings.Join(parts, ", "), maxTextLen)
}

// parseWooTime parses Woo's naive-GMT ISO timestamp ("2006-01-02T15:04:05") as UTC.
// A blank/unparseable value yields the zero time (the caller then leaves the cursor
// unadvanced for that order).
func parseWooTime(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	if t, err := time.Parse("2006-01-02T15:04:05", s); err == nil {
		return t.UTC()
	}
	return time.Time{}
}

// decimalToMinor turns a Woo decimal money string ("1799.00", "1,799") into minor
// units (paise). Blank/garbled => 0.
func decimalToMinor(s string) int64 {
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", "")
	if s == "" {
		return 0
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return int64(f*100 + 0.5)
}
