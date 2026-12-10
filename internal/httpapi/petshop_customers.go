package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/consent"
	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/scheduler"
	"github.com/memaddev/wabot/internal/subjects"
	"github.com/memaddev/wabot/internal/whatsapp"
)

// Pet parents, their reminders consent and the consent question (PET_API.md
// "Pet parents" / "Consent").

// petCustomerJSON is the counter's view of one pet parent.
type petCustomerJSON struct {
	ID               string             `json:"id"`
	Name             string             `json:"name"`
	Phone            string             `json:"phone"`
	Pets             []subjects.Subject `json:"pets"`
	Reminders        petConsentJSON     `json:"reminders"`
	WhatsAppOptedOut bool               `json:"whatsapp_opted_out"`
}

type petConsentJSON struct {
	Status     string     `json:"status"` // granted | revoked | not_asked
	Source     string     `json:"source,omitempty"`
	CapturedAt *time.Time `json:"captured_at,omitempty"`
}

func consentJSON(c consent.Consent, found bool) petConsentJSON {
	if !found {
		return petConsentJSON{Status: "not_asked"}
	}
	at := c.CapturedAt
	return petConsentJSON{Status: string(c.Status), Source: string(c.Source), CapturedAt: &at}
}

// petCustomerView assembles the counter view for a profile.
func petCustomerView(ctx context.Context, ps petStore, wsID string, p bot.Profile) (petCustomerJSON, error) {
	pets, err := ps.ListSubjectsByProfile(ctx, wsID, p.ID)
	if err != nil {
		return petCustomerJSON{}, err
	}
	c, found, err := ps.GetConsent(ctx, wsID, p.ID, consent.CategoryReminders)
	if err != nil {
		return petCustomerJSON{}, err
	}
	optedOut, err := ps.OptedOutOfMode(ctx, wsID, bot.VerticalPetShop, p.Phone)
	if err != nil {
		return petCustomerJSON{}, err
	}
	return petCustomerJSON{ID: p.ID, Name: p.Name, Phone: p.Phone, Pets: pets,
		Reminders: consentJSON(c, found), WhatsAppOptedOut: optedOut}, nil
}

// petProfile loads the {cid} profile of the caller's workspace, writing 404 when
// it is not theirs (or not a uuid) and 500 on any other failure.
func (s *Server) petProfile(w http.ResponseWriter, r *http.Request, ps petStore) (bot.Profile, bool) {
	p, err := ps.GetProfileByID(workspaceFromCtx(r.Context()), chi.URLParam(r, "cid"))
	switch {
	case bot.IsNotFound(err):
		petNotFound(w)
	case err != nil:
		s.petInternal(w, err)
	default:
		return p, true
	}
	return bot.Profile{}, false
}

// GET /api/pet/customers/lookup?phone= — the counter's phone lookup.
func (s *Server) petLookup(w http.ResponseWriter, r *http.Request) {
	ps, _ := s.petStore()
	wsID := workspaceFromCtx(r.Context())
	phone := marketing.NormalizePhone(r.URL.Query().Get("phone"))
	if phone == "" {
		petErr(w, http.StatusBadRequest, petCodeInvalid, "enter a valid mobile number")
		return
	}
	p, err := ps.GetProfileByPhone(wsID, phone)
	if bot.IsNotFound(err) {
		writeJSON(w, http.StatusOK, map[string]any{"found": false, "phone": phone})
		return
	}
	if err != nil {
		s.petInternal(w, err)
		return
	}
	view, err := petCustomerView(r.Context(), ps, wsID, p)
	if err != nil {
		s.petInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"found": true, "customer": view})
}

// GET /api/pet/customers/{cid}
func (s *Server) petGetCustomer(w http.ResponseWriter, r *http.Request) {
	ps, _ := s.petStore()
	p, ok := s.petProfile(w, r, ps)
	if !ok {
		return
	}
	view, err := petCustomerView(r.Context(), ps, p.WorkspaceID, p)
	if err != nil {
		s.petInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// GET /api/pet/customers — customers with at least one pet or counter bill.
func (s *Server) petListParents(w http.ResponseWriter, r *http.Request) {
	ps, _ := s.petStore()
	parents, err := ps.ListPetParents(r.Context(), workspaceFromCtx(r.Context()), 0) // 0 = the store default
	if err != nil {
		s.petInternal(w, err)
		return
	}
	type row struct {
		ID               string             `json:"id"`
		Name             string             `json:"name"`
		Phone            string             `json:"phone"`
		LastActivityAt   *time.Time         `json:"last_activity_at,omitempty"`
		Pets             []subjects.Subject `json:"pets"`
		Reminders        petConsentJSON     `json:"reminders"`
		WhatsAppOptedOut bool               `json:"whatsapp_opted_out"`
	}
	out := make([]row, 0, len(parents))
	for _, p := range parents {
		var c consent.Consent
		if p.Reminders != nil {
			c = *p.Reminders
		}
		out = append(out, row{ID: p.Profile.ID, Name: p.Profile.Name, Phone: p.Profile.Phone,
			LastActivityAt: p.Profile.LastActivityAt, Pets: p.Pets,
			Reminders: consentJSON(c, p.Reminders != nil), WhatsAppOptedOut: p.WhatsAppOptedOut})
	}
	writeJSON(w, http.StatusOK, map[string]any{"customers": out})
}

// GET /api/pet/customers/{cid}/scheduled — the customer's queued/sent messages.
func (s *Server) petCustomerScheduled(w http.ResponseWriter, r *http.Request) {
	ps, _ := s.petStore()
	p, ok := s.petProfile(w, r, ps)
	if !ok {
		return
	}
	msgs, err := ps.ListScheduledByCustomer(r.Context(), p.WorkspaceID, p.ID, 0) // 0 = the store default
	if err != nil {
		s.petInternal(w, err)
		return
	}
	if msgs == nil {
		msgs = []scheduler.Message{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"messages": msgs})
}

// PUT /api/pet/customers/{cid}/consent {"status":"granted"|"revoked"} — staff
// record reminders consent: a grant is the customer's verbal yes at the counter
// (counter_verbal), a revoke is the owner's (owner). A customer's own revoke can
// only be undone by the customer's tap: 409 consent_locked.
func (s *Server) petSetConsent(w http.ResponseWriter, r *http.Request) {
	ps, _ := s.petStore()
	p, ok := s.petProfile(w, r, ps)
	if !ok {
		return
	}
	var body struct {
		Status string `json:"status"`
	}
	if !decodePet(w, r, &body) {
		return
	}
	c := consent.Consent{WorkspaceID: p.WorkspaceID, CustomerProfileID: p.ID, Category: consent.CategoryReminders,
		CapturedBy: ownerFromCtx(r.Context())}
	switch consent.Status(body.Status) {
	case consent.StatusGranted:
		c.Status, c.Source = consent.StatusGranted, consent.SourceCounterVerbal
	case consent.StatusRevoked:
		c.Status, c.Source = consent.StatusRevoked, consent.SourceOwner
	default:
		petErr(w, http.StatusBadRequest, petCodeInvalid, "status must be granted or revoked")
		return
	}
	out, cancelled, err := ps.SetConsent(r.Context(), c)
	if errors.Is(err, consent.ErrLocked) {
		petErr(w, http.StatusConflict, petCodeConsentLocked, "the customer stopped reminders themselves — only they can turn them back on")
		return
	}
	if err != nil {
		s.petInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reminders": consentJSON(out, true), "cancelled": cancelled})
}

// petAskThrottle: the consent question goes to a customer at most once a day
// (per process — PET_API Decisions §13). The slot is reserved before the send
// (so two clicks can't both send); a failed send settles it (consentAskFailed).
var petAskThrottle = newRateLimiter(1, petAskEvery)

const (
	petAskEvery = 24 * time.Hour
	// petAskSendTimeout bounds the send, which is detached from the request so a
	// closed tab can't abandon it half-way.
	petAskSendTimeout = 20 * time.Second

	petAskRefused     = "WhatsApp didn't accept the message — ask at the counter instead"
	petAskUnreachable = "Couldn't reach WhatsApp — please try again in a moment."
)

// consentAskFailed settles the day's ask slot after a failed send and returns
// the counter-facing reason (raw Meta / transport text stays in the log):
//   - the plan gate or no number: the question never left — slot given back,
//     the gate's own message;
//   - Meta answered with a refusal (whatsapp.ErrNotSent): slot kept;
//   - Meta unreachable (transport error, timeout, 5xx): slot given back so the
//     "try again" the counter is told to do goes through — the same rule as the
//     template submit cooldown.
func consentAskFailed(throttle *rateLimiter, key string, err error) string {
	for _, gate := range []error{bot.ErrWhatsAppNotLive, bot.ErrMessageLimitReached, bot.ErrWhatsAppNotConnected} {
		if errors.Is(err, gate) {
			throttle.release(key)
			return gate.Error()
		}
	}
	if errors.Is(err, whatsapp.ErrNotSent) {
		return petAskRefused
	}
	// Deliberate: a timeout may have been delivered, so a retry can repeat the question within the 24 h window — accepted as mild.
	throttle.release(key)
	return petAskUnreachable
}

// POST /api/pet/customers/{cid}/consent/ask — send the "Want reminders?"
// question (Yes, remind me / No thanks) on WhatsApp. Only inside the customer's
// 24-hour window (they messaged recently); the tap is recorded by the inbound
// flow as the customer's own consent.
func (s *Server) petConsentAsk(w http.ResponseWriter, r *http.Request) {
	ps, _ := s.petStore()
	p, ok := s.petProfile(w, r, ps)
	if !ok || !s.requirePetLive(w, ps, p.WorkspaceID) {
		return
	}
	if s.processor == nil {
		petErr(w, http.StatusServiceUnavailable, petCodeUnavailable, "WhatsApp is not configured on the server")
		return
	}
	if out, err := ps.OptedOutOfMode(r.Context(), p.WorkspaceID, bot.VerticalPetShop, p.Phone); err != nil {
		s.petInternal(w, err)
		return
	} else if out {
		petErr(w, http.StatusConflict, petCodeOptedOut, "this customer opted out of WhatsApp messages")
		return
	}
	// The ask goes out from the Pets bot's number only; a Products-mode number
	// never sends it.
	b := s.connectedBot(p.WorkspaceID, bot.VerticalPetShop)
	if b == nil {
		s.log.Info("pet consent ask skipped: not_connected", "workspace", p.WorkspaceID, "vertical", bot.VerticalPetShop)
		petErr(w, http.StatusConflict, petCodeNotConnected, "connect your Pets WhatsApp number first")
		return
	}
	if !s.orderContactInWindow(p.WorkspaceID, bot.VerticalPetShop, p.Phone) {
		petErr(w, http.StatusConflict, petCodeOutsideWindow, "the customer hasn't messaged in the last 24 hours — ask at the counter instead")
		return
	}
	askKey := p.WorkspaceID + "|" + p.ID
	if !petAskThrottle.allow(askKey) {
		petErr(w, http.StatusTooManyRequests, petCodeRateLimited, "the reminders question was already sent to this customer today")
		return
	}
	sendCtx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), petAskSendTimeout)
	defer cancel()
	if err := s.processor.SendConsentAsk(sendCtx, b.ID, b.PhoneNumberID, p.Phone, s.storeNameFor(p.WorkspaceID)); err != nil {
		s.log.Warn("pet consent ask not sent", "workspace", p.WorkspaceID, "error", err)
		petErr(w, http.StatusConflict, petCodeSendBlocked, consentAskFailed(petAskThrottle, askKey, err))
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]bool{"sent": true})
}
