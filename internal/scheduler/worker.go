package scheduler

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/memaddev/wabot/internal/consent"
)

// The worker drains scheduled_messages (PETSHOP_PLAN §4): every TickInterval it
// reaps rows stuck in 'sending', claims due rows, re-checks every send condition
// at SEND time, sends through a Sender, and records exactly one outcome per
// claimed row. It never calls the LLM.

const (
	TickInterval     = time.Minute
	DefaultBatchSize = 50
	// StaleAfter must stay well above SendTimeout + TickBudget: a row is only
	// reaped once no live tick can still be sending it.
	StaleAfter        = 15 * time.Minute
	TickBudget        = 3 * time.Minute
	SendTimeout       = 20 * time.Second
	RowCheckTimeout   = 10 * time.Second // all send-time reads for one row
	CheckRetryAfter   = 15 * time.Minute // a lookup failed before any send
	PerUserLimitRetry = 24 * time.Hour   // Meta 131049: retry once after >= 24 h
	QuotaRetryAfter   = 24 * time.Hour   // plan not live / monthly limit reached
	QuotaGiveUpAfter  = 7 * 24 * time.Hour
	DedupeWindow      = time.Hour     // same customer + dedupe_key already sent this recently → skip
	ReceiptMaxAge     = 6 * time.Hour // a receipt not out by then is dropped, never sent late
	markTimeout       = 10 * time.Second
)

// Reasons stored in last_error: short fixed codes only — never Meta's raw text,
// a phone number or other PII (the full error goes to the log).
const (
	ReasonNoConsent           = "no_consent"
	ReasonOptedOut            = "opted_out"
	ReasonNoPhone             = "no_phone"
	ReasonSubjectInactive     = "subject_inactive"
	ReasonVerticalOff         = "vertical_off" // the row's mode is not one this worker sends for
	ReasonNotEntitled         = "not_entitled" // the vertical's service is not live (not paid / not granted)
	ReasonDuplicate           = "duplicate_recent_send"
	ReasonSuperseded          = "superseded" // a newer open row of the same customer holds the dedupe key
	ReasonQuotaBlocked        = "quota_blocked"
	ReasonOutsideWindow       = "outside_send_window"
	ReasonCheckFailed         = "check_failed"
	ReasonPerUserLimit        = "meta_131049"
	ReasonPerUserLimitTwice   = "meta_131049_retry_exhausted"
	ReasonSendFailed          = "send_failed"
	ReasonDeliveryFailed      = "delivery_failed" // Meta accepted it, then a status webhook said failed
	ReasonNotConnected        = "whatsapp_not_connected"
	ReasonTemplateUnavailable = "template_unavailable"
	ReasonBadPayload          = "bad_payload"
	ReasonInternal            = "internal_error"
	ReasonTickBudget          = "tick_budget_exhausted"
	ReasonInterrupted         = "interrupted" // stuck in 'sending' (crash); outcome unknown, not retried
	ReasonReceiptStale        = "receipt_stale"
	ReasonBillVoided          = "bill_voided" // the sale the message is about was undone or cancelled
)

// Sender errors. ErrPerUserLimit (Meta 131049) is retried once; the others are
// raised BEFORE Meta is called, so they never count as an attempt.
var (
	ErrPerUserLimit        = errors.New("scheduler: meta per-user marketing limit (131049)")
	ErrNotConnected        = errors.New("scheduler: workspace has no connected WhatsApp number")
	ErrTemplateUnavailable = errors.New("scheduler: no approved template for template_key")
	ErrBadPayload          = errors.New("scheduler: payload does not fit the template")
	ErrTemplateLookup      = errors.New("scheduler: template lookup failed")
)

// preSendFailures map a Sender error raised before any Meta call to its reason.
var preSendFailures = []struct {
	err    error
	reason string
}{
	{ErrNotConnected, ReasonNotConnected},
	{ErrTemplateUnavailable, ReasonTemplateUnavailable},
	{ErrBadPayload, ReasonBadPayload},
}

// IsPerUserLimitReason reports whether a Meta failure reason (sync error text or a
// status-webhook reason like "(#131049) …") is the per-user marketing limit.
func IsPerUserLimitReason(reason string) bool {
	return strings.Contains(reason, "131049") ||
		strings.Contains(strings.ToLower(reason), "healthy ecosystem engagement")
}

// CategoryPolicy relaxes the strict default for one consent category.
type CategoryPolicy struct {
	// ImpliedConsent: no consent row = allowed (an explicit revoke still blocks).
	ImpliedConsent bool
	// AnyHour: sent the moment it is due, ignoring the send window / closed day.
	AnyHour bool
	// MaxAge > 0: a row older than this (since it was queued) is cancelled with
	// StaleReason instead of being sent late.
	MaxAge      time.Duration
	StaleReason string
}

// NoRetryCategories are the categories whose MaxAge is no longer than retry: a
// row of theirs that would have to wait that long is dropped instead (the status
// webhook's 131049 path, which has no worker clock to compare against). Never
// nil: it is bound to "= any($n)", where NULL would block every retry.
func NoRetryCategories(retry time.Duration) []string {
	out := []string{}
	for c, p := range DefaultPolicies() {
		if p.MaxAge > 0 && p.MaxAge <= retry {
			out = append(out, c)
		}
	}
	return out
}

// DefaultPolicies: a receipt's consent is the customer handing over the number at
// the counter (PETSHOP_PLAN §3), and it answers a purchase that just happened, so
// it ignores the send window — and is dropped rather than sent hours late. Every
// other category is strict: an explicit grant and the send window. A WhatsApp
// opt-out for the row's mode (a STOP typed to that mode's number, or a legacy
// all-mode opt-out; Env.OptedOut) blocks every category, receipts included; a
// category-only revoke (e.g. the "Stop reminders" button) blocks only its own.
func DefaultPolicies() map[string]CategoryPolicy {
	return map[string]CategoryPolicy{consent.CategoryReceipt: {ImpliedConsent: true, AnyHour: true,
		MaxAge: ReceiptMaxAge, StaleReason: ReasonReceiptStale}}
}

// Env answers the send-time checks. All reads are workspace-scoped.
type Env interface {
	// Consent returns the customer's current state for category; found=false when never asked.
	Consent(ctx context.Context, wsID, profileID, category string) (st consent.Status, found bool, err error)
	// CustomerPhone returns the profile's normalized phone ("" = none / no profile).
	CustomerPhone(ctx context.Context, wsID, profileID string) (string, error)
	// OptedOut reports whether the phone opted out of WhatsApp from this mode
	// (vertical = the row's mode, whose number sends it) or of every mode.
	OptedOut(ctx context.Context, wsID, vertical, phone string) (bool, error)
	// SubjectActive: false when the subject is gone, in memory or archived.
	SubjectActive(ctx context.Context, wsID, subjectID string) (bool, error)
	// Voided reports whether the record the message is about no longer stands
	// (e.g. a receipt's bill was undone or cancelled in Orders) — whatever path
	// caused it. false for messages that aren't about such a record.
	Voided(ctx context.Context, m Message) (bool, error)
	// Entitled reports whether the workspace's service for vertical is live
	// (active / in-grace entitlement).
	Entitled(ctx context.Context, wsID, vertical string) (bool, error)
	SendWindow(ctx context.Context, wsID string) (SendWindow, error)
	// SentRecently reports whether a row of this customer with this dedupe key was
	// sent at or after since.
	SentRecently(ctx context.Context, wsID, profileID, dedupeKey string, since time.Time) (bool, error)
}

// Quota is the WhatsApp plan + monthly allowance gate (bot.Processor implements it).
type Quota interface {
	CheckWhatsAppSend(wsID string, n int) error
	RecordWhatsAppSends(wsID string, n int)
}

// Outgoing is one template send.
type Outgoing struct {
	WorkspaceID string
	Vertical    string // the mode whose number sends it
	To          string // normalized phone
	TemplateKey string
	Payload     json.RawMessage
}

// Sender delivers one approved template and returns Meta's message id.
type Sender interface {
	Send(ctx context.Context, o Outgoing) (wamid string, err error)
}

// Worker is safe for one goroutine (safego.Every runs ticks sequentially).
type Worker struct {
	store     WorkerStore
	env       Env
	quota     Quota
	sender    Sender
	log       *slog.Logger
	verticals map[string]bool
	policies  map[string]CategoryPolicy
	now       func() time.Time
}

// NewWorker builds a worker that only sends rows whose own mode
// (scheduled_messages.vertical) is in verticals; any other row is cancelled. The
// workspace's active mode is not consulted: a Pets reminder still goes out, from
// the Pets number, while the owner works in Products.
func NewWorker(store WorkerStore, env Env, quota Quota, sender Sender, log *slog.Logger, verticals ...string) *Worker {
	if log == nil {
		log = slog.Default()
	}
	vs := make(map[string]bool, len(verticals))
	for _, v := range verticals {
		if v != "" {
			vs[v] = true
		}
	}
	return &Worker{store: store, env: env, quota: quota, sender: sender, log: log,
		verticals: vs, policies: DefaultPolicies(), now: time.Now}
}

type outcomeKind string

const (
	outSent      outcomeKind = "sent"
	outFailed    outcomeKind = "failed"
	outDeferred  outcomeKind = "deferred"
	outCancelled outcomeKind = "cancelled"
)

type outcome struct {
	kind      outcomeKind
	wamid     string
	reason    string
	until     time.Time
	attempted bool // a real call to Meta was made
}

func failed(reason string, attempted bool) outcome {
	return outcome{kind: outFailed, reason: reason, attempted: attempted}
}
func cancelled(reason string) outcome { return outcome{kind: outCancelled, reason: reason} }
func deferred(until time.Time, reason string, attempted bool) outcome {
	return outcome{kind: outDeferred, until: until, reason: reason, attempted: attempted}
}

// tickCache memoises per-workspace reads within one tick.
type tickCache struct {
	entitled map[string]bool // workspace|vertical
	windows  map[string]SendWindow
}

// Tick runs one drain pass. Each claimed row gets exactly one Mark call; a row
// whose Mark itself fails stays 'sending' and is reaped (failed, never re-sent).
func (w *Worker) Tick(ctx context.Context) {
	if n, err := w.store.ReapStaleScheduled(ctx, StaleAfter); err != nil {
		w.log.Error("scheduler reap failed", "error", err)
	} else if n > 0 {
		w.log.Warn("scheduler reaped stale sending rows", "count", n)
	}
	start := w.now()
	rows, err := w.store.ClaimDueScheduled(ctx, start, DefaultBatchSize)
	if err != nil {
		w.log.Error("scheduler claim failed", "error", err)
		return
	}
	deadline := start.Add(TickBudget)
	c := &tickCache{entitled: map[string]bool{}, windows: map[string]SendWindow{}}
	counts := map[outcomeKind]int{}
	for _, m := range rows {
		var o outcome
		if now := w.now(); now.After(deadline) || ctx.Err() != nil {
			o = deferred(now, ReasonTickBudget, false) // not attempted: next tick picks it up
		} else {
			o = w.process(ctx, m, c)
		}
		counts[o.kind]++
		w.apply(ctx, m, o)
	}
	if len(rows) > 0 {
		w.log.Info("scheduler tick", "claimed", len(rows), "sent", counts[outSent], "failed", counts[outFailed],
			"deferred", counts[outDeferred], "cancelled", counts[outCancelled])
	}
}

// process decides one row. A panic in the checks or the send becomes a failed
// outcome (never retried: the send may have gone out) so the row still gets its
// one Mark.
func (w *Worker) process(ctx context.Context, m Message, c *tickCache) (o outcome) {
	defer func() {
		if v := recover(); v != nil {
			w.log.Error("scheduler row panicked", "id", m.ID, "workspace", m.WorkspaceID, "panic", v)
			o = failed(ReasonInternal, false)
		}
	}()
	cctx, cancel := context.WithTimeout(ctx, RowCheckTimeout)
	defer cancel()
	phone, o, stop := w.blocked(cctx, m, c)
	if stop {
		return o
	}
	return w.send(ctx, cctx, m, phone)
}

func (w *Worker) checkFailed(m Message, check string, err error) outcome {
	w.log.Warn("scheduler check failed, retrying later", "id", m.ID, "workspace", m.WorkspaceID, "check", check, "error", err)
	return w.retryOrDrop(m, w.now().Add(CheckRetryAfter), ReasonCheckFailed, false)
}

// retryOrDrop defers m to until — unless until is past its category's MaxAge,
// in which case it is dropped now with the same reason (failed when Meta was
// already called, so the attempt is counted; cancelled otherwise) instead of
// sitting "delayed" until it goes stale.
func (w *Worker) retryOrDrop(m Message, until time.Time, reason string, attempted bool) outcome {
	if pol := w.policies[m.Category]; pol.MaxAge > 0 && until.After(m.CreatedAt.Add(pol.MaxAge)) {
		if attempted {
			return failed(reason, true)
		}
		return cancelled(reason)
	}
	return deferred(until, reason, attempted)
}

// blocked runs the send-time re-checks (cheapest, per-workspace first). stop=true
// means "don't send now" with o as the outcome; otherwise phone is the recipient.
// Nothing here calls Meta, so no outcome from it is an attempt.
func (w *Worker) blocked(ctx context.Context, m Message, c *tickCache) (phone string, o outcome, stop bool) {
	pol := w.policies[m.Category]
	if pol.MaxAge > 0 && w.now().Sub(m.CreatedAt) > pol.MaxAge {
		return "", cancelled(pol.StaleReason), true
	}
	if !w.verticals[m.Vertical] {
		return "", cancelled(ReasonVerticalOff), true
	}
	key := m.WorkspaceID + "|" + m.Vertical
	live, ok := c.entitled[key]
	if !ok {
		var err error
		if live, err = w.env.Entitled(ctx, m.WorkspaceID, m.Vertical); err != nil {
			return "", w.checkFailed(m, "entitlement", err), true
		}
		c.entitled[key] = live
	}
	if !live {
		return "", cancelled(ReasonNotEntitled), true
	}
	if voided, err := w.env.Voided(ctx, m); err != nil {
		return "", w.checkFailed(m, "voided", err), true
	} else if voided {
		return "", cancelled(ReasonBillVoided), true
	}

	st, found, err := w.env.Consent(ctx, m.WorkspaceID, m.CustomerProfileID, m.Category)
	if err != nil {
		return "", w.checkFailed(m, "consent", err), true
	}
	if !(found && st == consent.StatusGranted) && !(!found && pol.ImpliedConsent) {
		return "", cancelled(ReasonNoConsent), true
	}

	phone, err = w.env.CustomerPhone(ctx, m.WorkspaceID, m.CustomerProfileID)
	if err != nil {
		return "", w.checkFailed(m, "phone", err), true
	}
	if phone == "" {
		return "", cancelled(ReasonNoPhone), true
	}
	if o, stop := w.optedOut(ctx, m, phone); stop {
		return "", o, true
	}

	if m.SubjectID != "" {
		active, err := w.env.SubjectActive(ctx, m.WorkspaceID, m.SubjectID)
		if err != nil {
			return "", w.checkFailed(m, "subject", err), true
		}
		if !active {
			return "", cancelled(ReasonSubjectInactive), true
		}
	}

	now := w.now()
	if m.DedupeKey != "" {
		dup, err := w.env.SentRecently(ctx, m.WorkspaceID, m.CustomerProfileID, m.DedupeKey, now.Add(-DedupeWindow))
		if err != nil {
			return "", w.checkFailed(m, "dedupe", err), true
		}
		if dup {
			return "", cancelled(ReasonDuplicate), true
		}
	}

	// Window before quota: a row that can't go out now anyway shouldn't burn a
	// quota verdict (the quota is judged when the row could actually be sent).
	if !pol.AnyHour {
		win, ok := c.windows[m.WorkspaceID]
		if !ok {
			if win, err = w.env.SendWindow(ctx, m.WorkspaceID); err != nil {
				return "", w.checkFailed(m, "send_window", err), true
			}
			c.windows[m.WorkspaceID] = win
		}
		if next := win.NextAllowed(now); next.After(now) {
			return "", w.retryOrDrop(m, next, ReasonOutsideWindow, false), true
		}
	}

	if err := w.quota.CheckWhatsAppSend(m.WorkspaceID, 1); err != nil {
		w.log.Info("scheduler send blocked by whatsapp plan gate", "id", m.ID, "workspace", m.WorkspaceID, "reason", err.Error())
		if now.Sub(m.CreatedAt) > QuotaGiveUpAfter {
			return "", failed(ReasonQuotaBlocked, false), true
		}
		return "", w.retryOrDrop(m, now.Add(QuotaRetryAfter), ReasonQuotaBlocked, false), true
	}
	return phone, outcome{}, false
}

func (w *Worker) optedOut(ctx context.Context, m Message, phone string) (outcome, bool) {
	out, err := w.env.OptedOut(ctx, m.WorkspaceID, m.Vertical, phone)
	if err != nil {
		return w.checkFailed(m, "opt_out", err), true
	}
	if out {
		return cancelled(ReasonOptedOut), true
	}
	return outcome{}, false
}

// send re-checks the STOP state right before the call (narrowing the window a
// STOP typed during this tick could slip through), sends, and classifies the result.
func (w *Worker) send(ctx, checkCtx context.Context, m Message, phone string) outcome {
	if o, stop := w.optedOut(checkCtx, m, phone); stop {
		return o
	}
	sctx, cancel := context.WithTimeout(ctx, SendTimeout)
	defer cancel()
	wamid, err := w.sender.Send(sctx, Outgoing{WorkspaceID: m.WorkspaceID, Vertical: m.Vertical, To: phone, TemplateKey: m.TemplateKey, Payload: m.Payload})
	switch {
	case err == nil:
		w.quota.RecordWhatsAppSends(m.WorkspaceID, 1)
		return outcome{kind: outSent, wamid: wamid}
	case errors.Is(err, ErrPerUserLimit):
		// Meta rejected it outright, so it definitely was not delivered.
		if m.Attempts == 0 {
			return w.retryOrDrop(m, w.now().Add(PerUserLimitRetry), ReasonPerUserLimit, true)
		}
		return failed(ReasonPerUserLimitTwice, true)
	case errors.Is(err, ErrTemplateLookup):
		return w.checkFailed(m, "template", err)
	}
	for _, e := range preSendFailures {
		if errors.Is(err, e.err) {
			return failed(e.reason, false)
		}
	}
	// Includes timeouts: the outcome is unknown, so never retry (at most once).
	w.log.Warn("scheduler send failed", "id", m.ID, "workspace", m.WorkspaceID, "error", err)
	return failed(ReasonSendFailed, true)
}

// apply records the outcome. Its context outlives the tick's cancellation
// (shutdown) so the outcome of a send that already went out still lands.
func (w *Worker) apply(ctx context.Context, m Message, o outcome) {
	defer func() {
		if v := recover(); v != nil {
			w.log.Error("scheduler mark panicked; row will be reaped", "id", m.ID, "panic", v)
		}
	}()
	mctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), markTimeout)
	defer cancel()
	var err error
	switch o.kind {
	case outSent:
		err = w.store.MarkScheduledSent(mctx, m.WorkspaceID, m.ID, o.wamid)
	case outFailed:
		err = w.store.MarkScheduledFailed(mctx, m.WorkspaceID, m.ID, o.reason, o.attempted)
	case outDeferred:
		err = w.store.MarkScheduledDeferred(mctx, m.WorkspaceID, m.ID, o.until, o.reason, o.attempted)
	case outCancelled:
		err = w.store.MarkScheduledCancelled(mctx, m.WorkspaceID, m.ID, o.reason)
	}
	if err != nil {
		w.log.Error("scheduler mark failed; row will be reaped", "id", m.ID, "workspace", m.WorkspaceID, "error", err)
	}
}
