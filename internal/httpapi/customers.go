package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/customer"
)

// publicAuthRL bounds customer signup/login PER STORE (slug) — brute-force defence
// on the unauthenticated account endpoints (on top of the per-IP publicRL).
var publicAuthRL = newRateLimiter(15, time.Minute)

const minPasswordLen = 8

// customerStore returns the customer.Store if the backend supports it (Postgres).
func (s *Server) customerStore() (customer.Store, bool) {
	cs, ok := s.store.(customer.Store)
	return cs, ok
}

// storeWorkspace resolves a published storefront slug to its workspace id.
func (s *Server) storeWorkspace(slug string) (string, bool) {
	ws, ok := s.websiteStore()
	if !ok {
		return "", false
	}
	site, err := ws.GetPublishedBySlug(strings.ToLower(slug))
	if err != nil || !site.Exists {
		return "", false
	}
	return site.WorkspaceID, true
}

// customerFromRequest resolves the logged-in storefront customer for a request,
// SCOPED to workspaceID (the slug's workspace). Returns ok=false for no/invalid
// token or a token minted for a DIFFERENT store — this is the cross-store isolation
// check (a store-A session can never read store-B data).
func (s *Server) customerFromRequest(r *http.Request, workspaceID string) (customer.Customer, bool) {
	cs, ok := s.customerStore()
	if !ok || s.customerSessions == nil {
		return customer.Customer{}, false
	}
	tok := strings.TrimSpace(r.Header.Get("X-Customer-Token"))
	if tok == "" {
		return customer.Customer{}, false
	}
	wsID, custID, ok := s.customerSessions.Verify(tok, time.Now())
	if !ok || wsID != workspaceID {
		return customer.Customer{}, false
	}
	c, err := cs.CustomerByID(workspaceID, custID)
	if err != nil {
		return customer.Customer{}, false
	}
	return c, true
}

type signupReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Name     string `json:"name"`
	Phone    string `json:"phone"`
}

// customerSignup creates a buyer account for a store and returns a session token.
func (s *Server) customerSignup(w http.ResponseWriter, r *http.Request) {
	cs, ok := s.customerStore()
	if !ok || s.customerSessions == nil {
		writeErr(w, http.StatusNotImplemented, errorString("accounts unavailable"))
		return
	}
	slug := strings.ToLower(chi.URLParam(r, "slug"))
	if !publicRL.allow(clientIP(r)) || !publicAuthRL.allow(slug) {
		writeErr(w, http.StatusTooManyRequests, errors.New("too many attempts, please slow down"))
		return
	}
	wsID, ok := s.storeWorkspace(slug)
	if !ok {
		writeErr(w, http.StatusNotFound, errors.New("store not found"))
		return
	}
	var body signupReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	email := customer.NormalizeEmail(body.Email)
	if !customer.ValidEmail(email) {
		writeErr(w, http.StatusBadRequest, errors.New("enter a valid email"))
		return
	}
	if len(body.Password) < minPasswordLen {
		writeErr(w, http.StatusBadRequest, errors.New("password must be at least 8 characters"))
		return
	}
	hash, err := customer.HashPassword(body.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	c, err := cs.CreateCustomer(wsID, email, strings.TrimSpace(body.Name), strings.TrimSpace(body.Phone), hash)
	if err != nil {
		if errors.Is(err, customer.ErrEmailTaken) {
			writeErr(w, http.StatusConflict, errors.New("an account with this email already exists — please log in"))
			return
		}
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeCustomerSession(w, s, c)
}

type loginReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// customerLogin verifies credentials and returns a session token. Errors are
// generic (no user-enumeration: same message whether the email or password is wrong).
func (s *Server) customerLogin(w http.ResponseWriter, r *http.Request) {
	cs, ok := s.customerStore()
	if !ok || s.customerSessions == nil {
		writeErr(w, http.StatusNotImplemented, errorString("accounts unavailable"))
		return
	}
	slug := strings.ToLower(chi.URLParam(r, "slug"))
	if !publicRL.allow(clientIP(r)) || !publicAuthRL.allow(slug) {
		writeErr(w, http.StatusTooManyRequests, errors.New("too many attempts, please slow down"))
		return
	}
	wsID, ok := s.storeWorkspace(slug)
	if !ok {
		writeErr(w, http.StatusNotFound, errors.New("store not found"))
		return
	}
	var body loginReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	c, err := cs.CustomerByEmail(wsID, body.Email)
	if err != nil || !customer.VerifyPassword(body.Password, c.PasswordHash) {
		writeErr(w, http.StatusUnauthorized, errors.New("invalid email or password"))
		return
	}
	writeCustomerSession(w, s, c)
}

// writeCustomerSession issues a token and returns it with the (hash-free) customer.
func writeCustomerSession(w http.ResponseWriter, s *Server, c customer.Customer) {
	token := s.customerSessions.Issue(c.WorkspaceID, c.ID, time.Now())
	writeJSON(w, http.StatusOK, map[string]any{"token": token, "customer": c})
}

// customerMe returns the logged-in customer's profile, saved addresses and order
// history — all workspace+customer scoped.
func (s *Server) customerMe(w http.ResponseWriter, r *http.Request) {
	slug := strings.ToLower(chi.URLParam(r, "slug"))
	wsID, ok := s.storeWorkspace(slug)
	if !ok {
		writeErr(w, http.StatusNotFound, errors.New("store not found"))
		return
	}
	c, ok := s.customerFromRequest(r, wsID)
	if !ok {
		writeErr(w, http.StatusUnauthorized, errors.New("not logged in"))
		return
	}
	cs, _ := s.customerStore()
	addresses, _ := cs.ListAddresses(wsID, c.ID)
	var orders []bot.Order
	if os, ok := s.orderStore(); ok {
		orders, _ = os.ListOrdersByCustomer(wsID, c.ID)
	}
	writeJSON(w, http.StatusOK, map[string]any{"customer": c, "addresses": addresses, "orders": orders})
}

type profileReq struct {
	Name  string `json:"name"`
	Phone string `json:"phone"`
}

// customerUpdateProfile updates the logged-in customer's name/phone.
func (s *Server) customerUpdateProfile(w http.ResponseWriter, r *http.Request) {
	slug := strings.ToLower(chi.URLParam(r, "slug"))
	wsID, ok := s.storeWorkspace(slug)
	if !ok {
		writeErr(w, http.StatusNotFound, errors.New("store not found"))
		return
	}
	c, ok := s.customerFromRequest(r, wsID)
	if !ok {
		writeErr(w, http.StatusUnauthorized, errors.New("not logged in"))
		return
	}
	var body profileReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	cs, _ := s.customerStore()
	if err := cs.UpdateCustomerProfile(wsID, c.ID, strings.TrimSpace(body.Name), strings.TrimSpace(body.Phone)); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	c.Name, c.Phone = strings.TrimSpace(body.Name), strings.TrimSpace(body.Phone)
	writeJSON(w, http.StatusOK, c)
}

type addressReq struct {
	Label   string `json:"label"`
	Address string `json:"address"`
}

// customerAddAddress saves a new delivery address for the logged-in customer.
func (s *Server) customerAddAddress(w http.ResponseWriter, r *http.Request) {
	slug := strings.ToLower(chi.URLParam(r, "slug"))
	wsID, ok := s.storeWorkspace(slug)
	if !ok {
		writeErr(w, http.StatusNotFound, errors.New("store not found"))
		return
	}
	c, ok := s.customerFromRequest(r, wsID)
	if !ok {
		writeErr(w, http.StatusUnauthorized, errors.New("not logged in"))
		return
	}
	var body addressReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(body.Address) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("address is required"))
		return
	}
	cs, _ := s.customerStore()
	a, err := cs.AddAddress(wsID, c.ID, strings.TrimSpace(body.Label), strings.TrimSpace(body.Address))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, a)
}

// customerDeleteAddress removes one of the logged-in customer's saved addresses.
func (s *Server) customerDeleteAddress(w http.ResponseWriter, r *http.Request) {
	slug := strings.ToLower(chi.URLParam(r, "slug"))
	wsID, ok := s.storeWorkspace(slug)
	if !ok {
		writeErr(w, http.StatusNotFound, errors.New("store not found"))
		return
	}
	c, ok := s.customerFromRequest(r, wsID)
	if !ok {
		writeErr(w, http.StatusUnauthorized, errors.New("not logged in"))
		return
	}
	cs, _ := s.customerStore()
	if err := cs.DeleteAddress(wsID, c.ID, chi.URLParam(r, "addressID")); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
