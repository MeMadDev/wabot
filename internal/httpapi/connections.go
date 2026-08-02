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
		writeErr(w, http.StatusInternalServerError, errors.New("could not load connections"))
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
		writeErr(w, http.StatusInternalServerError, errors.New("connections are unavailable"))
		return
	}
	creds := connections.Credentials{
		WorkspaceID: wsID, SiteURL: origin,
		ConsumerKey: body.ConsumerKey, ConsumerSecret: body.ConsumerSecret,
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := conn.Validate(ctx, creds); err != nil {
		writeErr(w, http.StatusBadGateway, errors.New("could not connect to your store — check the URL and API keys"))
		return
	}
	if err := cs.SaveConnection(wsID, connections.SaveInput{
		Platform: connections.PlatformWooCommerce, SiteURL: origin,
		ConsumerKey: body.ConsumerKey, ConsumerSecret: body.ConsumerSecret,
		Status: "connected", Validated: true,
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, errors.New("could not save the connection"))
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
		writeErr(w, http.StatusInternalServerError, errors.New("connections are unavailable"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()

	imported := 0
	cursor := ""
	for page := 0; page < maxImportPages; page++ {
		pageResult, err := conn.ImportProducts(ctx, creds, cursor)
		if err != nil {
			writeErr(w, http.StatusBadGateway, errors.New("could not import from your store — try again"))
			return
		}
		for _, it := range pageResult.Items {
			if _, err := ps.SaveProductInWorkspace(wsID, itemToProduct(it)); err != nil {
				writeErr(w, http.StatusInternalServerError, errors.New("could not save imported products"))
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

// disconnectWooCommerce deletes the connection row; imported products stay.
func (s *Server) disconnectWooCommerce(w http.ResponseWriter, r *http.Request) {
	cs, ok := s.connectionStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("connections are unavailable"))
		return
	}
	if err := cs.DeleteConnection(wsID, connections.PlatformWooCommerce); err != nil {
		writeErr(w, http.StatusInternalServerError, errors.New("could not disconnect"))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// writeConnectionStatus writes the owner-facing view for one platform.
func (s *Server) writeConnectionStatus(w http.ResponseWriter, cs connections.Store, wsID, platform string) {
	c, err := cs.GetConnection(wsID, platform)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, errors.New("could not load the connection"))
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
