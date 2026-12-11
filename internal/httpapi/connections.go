package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/connections"
)

// connectRL rate-limits connect/validate per workspace so the endpoint (which
// makes the server fetch a merchant-supplied URL) can't be abused as a port
// scanner or hammered with credential guesses.
var connectRL = newRateLimiter(10, time.Minute)

// maxImportPages bounds a single import so a hostile/huge store can't pull the
// server into an unbounded loop (importPerPage=50 → up to 10k products).
const maxImportPages = 200

// importGuard enforces one in-flight import per workspace (a merchant can't kick
// off many concurrent imports that each fan out network calls).
type importGuard struct {
	mu sync.Mutex
	m  map[string]bool
}

func (g *importGuard) acquire(wsID string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.m[wsID] {
		return false
	}
	g.m[wsID] = true
	return true
}

func (g *importGuard) release(wsID string) {
	g.mu.Lock()
	delete(g.m, wsID)
	g.mu.Unlock()
}

var wooImportGuard = &importGuard{m: map[string]bool{}}

// wooSyncGuard is the order-sync counterpart of wooImportGuard: one in-flight order
// poll per workspace (a separate guard so an order sync and a catalogue import don't
// block each other, but neither can be run concurrently with itself).
var wooSyncGuard = &importGuard{m: map[string]bool{}}

// connectionStore returns the platform-connection store, or false in file mode.
func (s *Server) connectionStore() (connections.Store, bool) {
	cs, ok := s.store.(connections.Store)
	return cs, ok
}

// connectionView is the owner-facing status of one connection (never secrets).
type connectionView struct {
	connections.Connection
	ImportedCount int `json:"imported_count"`
}

// getConnections returns the status of the workspace's platform connection(s).
func (s *Server) getConnections(w http.ResponseWriter, r *http.Request) {
	cs, ok := s.connectionStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeJSON(w, http.StatusOK, map[string]any{"connections": []connectionView{}})
		return
	}
	conns, err := cs.ListConnections(wsID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, errorString("could not load connections"))
		return
	}
	views := make([]connectionView, 0, len(conns))
	for _, c := range conns {
		v := connectionView{Connection: c}
		v.ImportedCount, _ = cs.ImportedCount(wsID, c.Platform)
		views = append(views, v)
	}
	writeJSON(w, http.StatusOK, map[string]any{"connections": views})
}

type wooConnectReq struct {
	SiteURL        string `json:"site_url"`
	ConsumerKey    string `json:"consumer_key"`
	ConsumerSecret string `json:"consumer_secret"`
}

// connectWooCommerce validates the merchant's WooCommerce credentials with a real
// (single-product) API call, then persists them encrypted on success.
func (s *Server) connectWooCommerce(w http.ResponseWriter, r *http.Request) {
	cs, ok := s.connectionStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("connections are unavailable"))
		return
	}
	if !connectRL.allow(wsID) {
		writeErr(w, http.StatusTooManyRequests, errors.New("too many attempts, try again shortly"))
		return
	}
	var body wooConnectReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid request"))
		return
	}
	origin, err := connections.NormalizeSiteURL(body.SiteURL)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if body.ConsumerKey == "" || body.ConsumerSecret == "" {
		writeErr(w, http.StatusBadRequest, errors.New("enter your store API key and secret"))
		return
	}
	conn, err := connections.New(connections.PlatformWooCommerce)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, errorString("connections are unavailable"))
		return
	}
	creds := connections.Credentials{
		WorkspaceID: wsID, SiteURL: origin,
		ConsumerKey: body.ConsumerKey, ConsumerSecret: body.ConsumerSecret,
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := conn.Validate(ctx, creds); err != nil {
		writeErr(w, http.StatusBadGateway, errorString("could not connect to your store — check the URL and API keys"))
		return
	}
	if err := cs.SaveConnection(wsID, connections.SaveInput{
		Platform: connections.PlatformWooCommerce, SiteURL: origin,
		ConsumerKey: body.ConsumerKey, ConsumerSecret: body.ConsumerSecret,
		Status: "connected", Validated: true,
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, errorString("could not save the connection"))
		return
	}
	s.writeConnectionStatus(w, cs, wsID, connections.PlatformWooCommerce)
}

// importWooCommerce pulls the connected store's catalogue one page at a time and
// upserts each product into the shared catalogue tagged with its Woo id.
func (s *Server) importWooCommerce(w http.ResponseWriter, r *http.Request) {
	cs, ok := s.connectionStore()
	ps, okp := s.store.(bot.ProductStore)
	wsID := workspaceFromCtx(r.Context())
	if !ok || !okp || wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("connections are unavailable"))
		return
	}
	creds, connected := cs.GetCredentials(wsID, connections.PlatformWooCommerce)
	if !connected {
		writeErr(w, http.StatusBadRequest, errors.New("connect your store first"))
		return
	}
	if !wooImportGuard.acquire(wsID) {
		writeErr(w, http.StatusConflict, errors.New("an import is already running"))
		return
	}
	defer wooImportGuard.release(wsID)

	conn, err := connections.New(connections.PlatformWooCommerce)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, errorString("connections are unavailable"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()

	imported := 0
	cursor := ""
	for page := 0; page < maxImportPages; page++ {
		pageResult, err := conn.ImportProducts(ctx, creds, cursor)
		if err != nil {
			writeErr(w, http.StatusBadGateway, errorString("could not import from your store — try again"))
			return
		}
		for _, it := range pageResult.Items {
			_, err := ps.SaveProductInWorkspace(wsID, bot.VerticalNone, itemToProduct(it))
			if errors.Is(err, bot.ErrProductInOtherMode) {
				continue // that source row belongs to the Pets catalogue; leave it
			}
			if err != nil {
				writeErr(w, http.StatusInternalServerError, errorString("could not save imported products"))
				return
			}
			imported++
		}
		if pageResult.NextCursor == "" {
			break
		}
		cursor = pageResult.NextCursor
	}
	_ = cs.MarkImported(wsID, connections.PlatformWooCommerce, time.Now())
	if s.registry != nil {
		_ = s.registry.Reload()
	}
	writeJSON(w, http.StatusOK, map[string]any{"imported": imported})
}

// syncWooCommerceOrders polls the connected store for orders modified since the last
// sync and upserts each into the orders table (+ enriches the customer spine). Never
// sends a lifecycle message and never mis-fires activation — CreateExternalOrder owns
// those guarantees. Advances last_order_sync_at to the newest order-modified time seen.
func (s *Server) syncWooCommerceOrders(w http.ResponseWriter, r *http.Request) {
	cs, ok := s.connectionStore()
	eos, oko := s.store.(bot.ExternalOrderStore)
	wsID := workspaceFromCtx(r.Context())
	if !ok || !oko || wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("connections are unavailable"))
		return
	}
	creds, connected := cs.GetCredentials(wsID, connections.PlatformWooCommerce)
	if !connected {
		writeErr(w, http.StatusBadRequest, errors.New("connect your store first"))
		return
	}
	if !wooSyncGuard.acquire(wsID) {
		writeErr(w, http.StatusConflict, errors.New("an order sync is already running"))
		return
	}
	defer wooSyncGuard.release(wsID)

	conn, err := connections.New(connections.PlatformWooCommerce)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, errorString("connections are unavailable"))
		return
	}
	since, _ := cs.LastOrderSyncAt(wsID, connections.PlatformWooCommerce)
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()

	synced := 0
	moreRemain := false
	var maxModified time.Time
	cursor := connections.OrderSyncCursor(since)
	for page := 0; page < maxImportPages; page++ {
		pageResult, err := conn.FetchOrders(ctx, creds, cursor)
		if err != nil {
			writeErr(w, http.StatusBadGateway, errorString("could not sync orders from your store — try again"))
			return
		}
		for _, eo := range pageResult.Orders {
			if _, err := eos.CreateExternalOrder(externalToOrder(wsID, eo), eo.BuyerEmail); err != nil {
				writeErr(w, http.StatusInternalServerError, errorString("could not save synced orders"))
				return
			}
			synced++
			if eo.ModifiedAt.After(maxModified) {
				maxModified = eo.ModifiedAt
			}
		}
		if pageResult.NextCursor == "" {
			break
		}
		cursor = pageResult.NextCursor
		if page == maxImportPages-1 { // exhausted the page cap with a full page still pending
			moreRemain = true
		}
	}
	// Advance the cursor only when we actually saw a newer order — an empty sync leaves
	// it untouched so no order is ever skipped. Rewind one second so an order modified in
	// the same second as the high-water-mark is re-fetched next run (the upsert dedups it),
	// closing a same-second skip window regardless of WooCommerce's modified_after boundary.
	if maxModified.After(since) {
		_ = cs.MarkOrderSynced(wsID, connections.PlatformWooCommerce, maxModified.Add(-time.Second))
	}
	writeJSON(w, http.StatusOK, map[string]any{"synced": synced, "more": moreRemain})
}

// externalToOrder maps a neutral synced order onto a bot.Order for CreateExternalOrder.
// Source is "website" (the storefront channel — no new channel invented); the buyer
// email travels separately to CreateExternalOrder for spine enrichment (orders carry
// no email column).
func externalToOrder(wsID string, eo connections.ExternalOrder) bot.Order {
	items := make([]bot.OrderItem, 0, len(eo.Items))
	for _, li := range eo.Items {
		items = append(items, bot.OrderItem{
			Name:       li.Name,
			Qty:        li.Qty,
			AmountEach: li.UnitAmount,
			Kind:       "product",
		})
	}
	return bot.Order{
		WorkspaceID:    wsID,
		Source:         "website",
		Kind:           "order",
		CustomerName:   eo.BuyerName,
		CustomerPhone:  eo.BuyerPhone,
		CustomerAddr:   eo.BuyerAddress,
		Items:          items,
		Amount:         eo.Amount,
		Currency:       eo.Currency,
		Status:         eo.Status,
		PaymentStatus:  eo.PaymentStatus,
		ExternalSource: connections.PlatformWooCommerce,
		ExternalID:     eo.ExternalID,
		ExternalStatus: eo.ExternalStatus,
	}
}

// disconnectWooCommerce deletes the connection row; imported products stay.
func (s *Server) disconnectWooCommerce(w http.ResponseWriter, r *http.Request) {
	cs, ok := s.connectionStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("connections are unavailable"))
		return
	}
	if err := cs.DeleteConnection(wsID, connections.PlatformWooCommerce); err != nil {
		writeErr(w, http.StatusInternalServerError, errorString("could not disconnect"))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// writeConnectionStatus writes the owner-facing view for one platform.
func (s *Server) writeConnectionStatus(w http.ResponseWriter, cs connections.Store, wsID, platform string) {
	c, err := cs.GetConnection(wsID, platform)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, errorString("could not load the connection"))
		return
	}
	v := connectionView{Connection: c}
	v.ImportedCount, _ = cs.ImportedCount(wsID, platform)
	writeJSON(w, http.StatusOK, v)
}

// itemToProduct maps a neutral imported item to a catalogue Product tagged with
// its source platform + external id (the re-import upsert key).
func itemToProduct(it connections.Item) bot.Product {
	return bot.Product{
		Name:           it.Name,
		Description:    it.Description,
		Price:          it.Price,
		ImageURL:       it.ImageURL,
		Stock:          it.Stock,
		Active:         true,
		Kind:           "product",
		ExternalSource: connections.PlatformWooCommerce,
		ExternalID:     it.ExternalID,
	}
}
