package bot

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/memaddev/wabot/internal/products"
	"github.com/memaddev/wabot/internal/trial"
)

// The operator's "needs you" list (ADMIN_UX_AUDIT B2): built in code from a
// fixed set of queries, 0 LLM tokens.

// AttentionItem.Kind values.
const (
	AttentionTrialRequest  = "trial_request"   // an owner asked for a free trial
	AttentionLimitReached  = "limit_reached"   // live, this month's messages used up: replies stopped
	AttentionNumberNotLive = "number_not_live" // a number is bound and enabled, WhatsApp isn't live
	AttentionSendsFailing  = "sends_failing"   // WhatsApp sends failed in the last 24 h
	AttentionTrialEnding   = "trial_ending"    // a free trial ends within attentionTrialEndingWithin
	AttentionUsageHigh     = "usage_high"      // ≥ attentionUsageHighPercent of the limit used
	AttentionRenewalDue    = "renewal_due"     // a product is past_due (in the grace window)
	AttentionBotDisabled   = "bot_disabled"    // a bound bot is paused: its number gets no replies
	AttentionTrialEnded    = "trial_ended"     // a free trial ended within attentionTrialEndedWithin
	AttentionNeverSignedIn = "never_signed_in" // signed up attentionIdleAfter ago, never signed in
	AttentionNotSetUp      = "not_set_up"      // signed in, attentionIdleAfter old, has no bot
)

// AttentionItem.Severity values, most urgent first.
const (
	SeverityNow  = "now"
	SeveritySoon = "soon"
	SeverityFYI  = "fyi"
)

const (
	attentionTrialEndingWithin = 3 * 24 * time.Hour
	attentionTrialEndedWithin  = 7 * 24 * time.Hour
	attentionIdleAfter         = 2 * 24 * time.Hour
	attentionFailedSendsWindow = 24 * time.Hour
	attentionUsageHighPercent  = 90
	attentionMaxTrialRequests  = 200
)

// AttentionItem is one row of the list. Fields after Since are set only for the
// kinds that use them (see each comment).
type AttentionItem struct {
	Kind        string     `json:"kind"`
	Severity    string     `json:"severity"`
	WorkspaceID string     `json:"workspace_id,omitempty"` // "" for never_signed_in / not_set_up without a workspace
	OwnerID     string     `json:"owner_id"`
	OwnerEmail  string     `json:"owner_email"`
	Business    string     `json:"business"` // workspace name ("" = unnamed)
	Vertical    string     `json:"vertical"` // workspace mode
	Since       *time.Time `json:"since,omitempty"`

	RequestID string     `json:"request_id,omitempty"`      // trial_request
	SKU       string     `json:"sku,omitempty"`             // trial_request, trial_ending, trial_ended, renewal_due
	ShopName  string     `json:"shop_name,omitempty"`       // trial_request
	City      string     `json:"city,omitempty"`            // trial_request
	Note      string     `json:"note,omitempty"`            // trial_request
	EndsAt    *time.Time `json:"ends_at,omitempty"`         // trial_ending, trial_ended, renewal_due
	DaysLeft  *int       `json:"days_left,omitempty"`       // trial_ending (0 = ends today)
	Used      int        `json:"used,omitempty"`            // limit_reached, usage_high
	Limit     int        `json:"limit,omitempty"`           // limit_reached, usage_high
	BotID     string     `json:"bot_id,omitempty"`          // number_not_live, bot_disabled
	BotName   string     `json:"bot_name,omitempty"`        // number_not_live, bot_disabled
	Number    string     `json:"whatsapp_number,omitempty"` // number_not_live, bot_disabled
	// PausedByAdmin (bot_disabled): an admin paused the bot; false = the owner
	// turned it off.
	PausedByAdmin bool   `json:"paused_by_admin,omitempty"`
	Failed        int    `json:"failed,omitempty"`     // sends_failing
	TopReason     string `json:"top_reason,omitempty"` // sends_failing: the most common Meta error
	// SignupVertical is the vertical the owner signed up for (never_signed_in, not_set_up).
	SignupVertical string `json:"signup_vertical,omitempty"`
}

// attentionAccount is an auth user older than attentionIdleAfter.
type attentionAccount struct {
	ID, Email, SignupVertical, WorkspaceID string
	CreatedAt                              time.Time
	LastSignInAt                           *time.Time
}

// sendFailures is one workspace's failed outbound WhatsApp messages in the window.
type sendFailures struct {
	Count     int
	TopReason string
	Last      time.Time
}

// attentionInput is everything buildAttention reads; loaded by AdminAttention.
type attentionInput struct {
	Workspaces []AdminWorkspaceDetail
	Requests   []trial.AdminRequest
	Accounts   []attentionAccount
	Failures   map[string]sendFailures // workspace id →
}

// AdminAttention loads the inputs (the B1 workspace list, open trial requests,
// idle accounts, recent send failures) and builds the list.
func (s *PostgresStore) AdminAttention(ctx context.Context) ([]AttentionItem, error) {
	now := time.Now()
	var in attentionInput
	var err error
	if in.Workspaces, err = listAdminWorkspaces(ctx, s.pool, now); err != nil {
		return nil, err
	}
	if in.Requests, _, err = s.ListTrialRequests(ctx, trial.StatusOpen, attentionMaxTrialRequests); err != nil {
		return nil, fmt.Errorf("attention trial requests: %w", err)
	}
	if in.Accounts, err = s.idleAccounts(ctx, now.Add(-attentionIdleAfter)); err != nil {
		return nil, err
	}
	if in.Failures, err = s.recentSendFailures(ctx, now.Add(-attentionFailedSendsWindow)); err != nil {
		return nil, err
	}
	return buildAttention(in, now), nil
}

// idleAccounts lists auth users created before cutoff, with their workspace.
func (s *PostgresStore) idleAccounts(ctx context.Context, cutoff time.Time) ([]attentionAccount, error) {
	rows, err := s.pool.Query(ctx,
		`select u.id::text, coalesce(u.email, ''), coalesce(u.raw_user_meta_data->>'vertical', ''),
		        coalesce(w.id::text, ''), u.created_at, u.last_sign_in_at
		   from auth.users u
		   left join workspaces w on w.owner_id = u.id
		  where u.created_at < $1`, cutoff)
	if err != nil {
		return nil, fmt.Errorf("attention accounts: %w", err)
	}
	defer rows.Close()
	var out []attentionAccount
	for rows.Next() {
		var a attentionAccount
		if err := rows.Scan(&a.ID, &a.Email, &a.SignupVertical, &a.WorkspaceID, &a.CreatedAt, &a.LastSignInAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// recentSendFailures counts outbound messages that Meta's status webhook marked
// failed (messages.status, UpdateStatus) since `since`, per workspace through
// the sending bot. Sends refused by the Graph API before a message id existed
// never get a row, so they are not counted here (the outbound log has them, but
// carries no workspace).
func (s *PostgresStore) recentSendFailures(ctx context.Context, since time.Time) (map[string]sendFailures, error) {
	rows, err := s.pool.Query(ctx,
		`select b.workspace_id::text, count(*)::int,
		        mode() within group (order by coalesce(m.error_reason, '')),
		        max(m.created_at)
		   from messages m join bots b on b.id = m.bot_id
		  where m.direction = 'out' and m.status = 'failed' and m.created_at >= $1
		    and b.workspace_id is not null
		  group by b.workspace_id`, since)
	if err != nil {
		return nil, fmt.Errorf("attention send failures: %w", err)
	}
	defer rows.Close()
	out := map[string]sendFailures{}
	for rows.Next() {
		var ws string
		var f sendFailures
		if err := rows.Scan(&ws, &f.Count, &f.TopReason, &f.Last); err != nil {
			return nil, err
		}
		out[ws] = f
	}
	return out, rows.Err()
}

// buildAttention turns the loaded facts into the list, most urgent first, then
// newest first. Pure: no I/O.
func buildAttention(in attentionInput, now time.Time) []AttentionItem {
	out := []AttentionItem{}
	byWS := map[string]AdminWorkspaceDetail{}
	for _, d := range in.Workspaces {
		byWS[d.ID] = d
		out = append(out, workspaceAttention(d, in.Failures[d.ID], now)...)
	}
	for _, r := range in.Requests {
		created := r.CreatedAt
		item := baseItem(byWS[r.WorkspaceID], AttentionTrialRequest, SeverityNow, &created)
		item.WorkspaceID, item.OwnerID, item.OwnerEmail = r.WorkspaceID, r.OwnerID, r.OwnerEmail
		item.RequestID, item.SKU, item.ShopName, item.City, item.Note = r.ID, r.SKU, r.ShopName, r.City, r.Note
		out = append(out, item)
	}
	for _, a := range in.Accounts {
		if item, ok := accountAttention(a, byWS); ok {
			out = append(out, item)
		}
	}
	rank := map[string]int{SeverityNow: 0, SeveritySoon: 1, SeverityFYI: 2}
	slices.SortStableFunc(out, func(a, b AttentionItem) int {
		if c := cmp.Compare(rank[a.Severity], rank[b.Severity]); c != 0 {
			return c
		}
		return cmp.Compare(unixOrZero(b.Since), unixOrZero(a.Since))
	})
	return out
}

func unixOrZero(t *time.Time) int64 {
	if t == nil {
		return 0
	}
	return t.Unix()
}

func baseItem(d AdminWorkspaceDetail, kind, severity string, since *time.Time) AttentionItem {
	return AttentionItem{Kind: kind, Severity: severity, WorkspaceID: d.ID, OwnerID: d.OwnerID,
		OwnerEmail: d.OwnerEmail, Business: d.Name, Vertical: d.Vertical, Since: since}
}

// workspaceAttention is every item one workspace's own facts raise.
func workspaceAttention(d AdminWorkspaceDetail, f sendFailures, now time.Time) []AttentionItem {
	var out []AttentionItem
	u := d.Usage
	switch {
	case u.Blocked:
		it := baseItem(d, AttentionLimitReached, SeverityNow, nil)
		it.Used, it.Limit = u.Used, u.Limit
		out = append(out, it)
	case d.WhatsAppLive && u.Limit > 0 && u.Used*100 >= u.Limit*attentionUsageHighPercent:
		it := baseItem(d, AttentionUsageHigh, SeveritySoon, nil)
		it.Used, it.Limit = u.Used, u.Limit
		out = append(out, it)
	}
	if f.Count > 0 {
		last := f.Last
		it := baseItem(d, AttentionSendsFailing, SeverityNow, &last)
		it.Failed, it.TopReason = f.Count, f.TopReason
		out = append(out, it)
	}
	for _, n := range d.BoundNumbers {
		var it AttentionItem
		switch {
		case n.Disabled || n.AdminPaused:
			it = baseItem(d, AttentionBotDisabled, SeverityFYI, nil)
			it.PausedByAdmin = n.AdminPaused
		case !d.WhatsAppLive && EnforceWhatsAppPlan:
			it = baseItem(d, AttentionNumberNotLive, SeverityNow, nil)
		default:
			continue
		}
		it.BotID, it.BotName, it.Number = n.BotID, n.BotName, n.WhatsAppNumber
		out = append(out, it)
	}
	for _, e := range d.Entitlements {
		if it, ok := entitlementAttention(d, e, now); ok {
			out = append(out, it)
		}
	}
	return out
}

// entitlementAttention: a trial ending soon or just ended, or a renewal due.
func entitlementAttention(d AdminWorkspaceDetail, e AdminEntitlement, now time.Time) (AttentionItem, bool) {
	state := products.State(e.State)
	var it AttentionItem
	switch {
	case e.Period == products.PeriodTrial && e.EndsAt != nil && state == products.StateActive &&
		!e.EndsAt.Before(now) && e.EndsAt.Sub(now) <= attentionTrialEndingWithin:
		it = baseItem(d, AttentionTrialEnding, SeveritySoon, nil)
		days := istDaysBetween(now, *e.EndsAt)
		it.DaysLeft = &days
	case e.Period == products.PeriodTrial && e.EndsAt != nil && state == products.StateCanceled &&
		e.EndsAt.Before(now) && now.Sub(*e.EndsAt) <= attentionTrialEndedWithin:
		it = baseItem(d, AttentionTrialEnded, SeverityFYI, e.EndsAt)
	case state == products.StatePastDue:
		it = baseItem(d, AttentionRenewalDue, SeveritySoon, e.EndsAt)
	default:
		return AttentionItem{}, false
	}
	it.SKU, it.EndsAt = e.SKU, e.EndsAt
	return it, true
}

// accountAttention: an account that never signed in, or signed in and never
// made a bot (no workspace, or a workspace without one).
func accountAttention(a attentionAccount, byWS map[string]AdminWorkspaceDetail) (AttentionItem, bool) {
	d := byWS[a.WorkspaceID]
	created := a.CreatedAt
	var it AttentionItem
	switch {
	case a.LastSignInAt == nil:
		it = baseItem(d, AttentionNeverSignedIn, SeverityFYI, &created)
	case d.BotCount == 0:
		it = baseItem(d, AttentionNotSetUp, SeverityFYI, &created)
	default:
		return AttentionItem{}, false
	}
	it.WorkspaceID, it.OwnerID, it.OwnerEmail, it.SignupVertical = a.WorkspaceID, a.ID, a.Email, a.SignupVertical
	return it, true
}

// attentionIST is the shop clock for "days left" (India has no DST). It matches the web's
// trialDaysLeft, which counts IST calendar days, so Today and the list never disagree.
var attentionIST = time.FixedZone("IST", 5*3600+30*60)

// istDaysBetween counts IST calendar days from now to end (0 = ends today).
func istDaysBetween(now, end time.Time) int {
	y1, m1, d1 := now.In(attentionIST).Date()
	y2, m2, d2 := end.In(attentionIST).Date()
	a := time.Date(y1, m1, d1, 0, 0, 0, 0, time.UTC)
	b := time.Date(y2, m2, d2, 0, 0, 0, 0, time.UTC)
	return int(b.Sub(a).Hours() / 24)
}
