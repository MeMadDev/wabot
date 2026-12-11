package intel

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// The chief-of-staff synthesis (BRAIN_V2_PLAN §3.3). After the deterministic
// rankFindings pre-filter (one rec per capability), ONE smart-tier call reviews the
// full picture — every grounded finding + the FULL business snapshot — and does the
// judgment work an LLM is good at: dedup across capabilities, resolve conflicts (an
// open complaint de-tiers a promo to the same people — the HARD per-person exclusion
// lands in S3), assign urgency tiers, and write the owner's 2–3 sentence plain summary.
//
// It runs inside a strict DETERMINISTIC CAGE (Generator→Validator discipline): the
// model can only re-tier / drop the recs we hand it, never invent actions; the two
// customer-service capabilities are pinned to do_now and can never be dropped; a drop
// needs a non-empty reason and at most half the recs may be dropped; and any parse/LLM
// failure falls back to checkpoint (a)'s deterministic default tiers + the fast-model
// one-liner (fallbackSummary — the relocated v1 synthesize body).

// synthesisAction is the model's per-capability decision. Refs to a capability_id that
// isn't among the candidate recs are ignored by the cage.
type synthesisAction struct {
	CapabilityID string `json:"capability_id"`
	Urgency      string `json:"urgency"`
	Drop         bool   `json:"drop"`
	Reason       string `json:"reason"`
}

// synthesisOutput is the strict JSON the chief-of-staff call must return.
type synthesisOutput struct {
	Summary string            `json:"summary"`
	Actions []synthesisAction `json:"actions"`
}

// isTierFloor reports the capabilities pinned to do_now that may NEVER be dropped,
// whatever the model says: chasing hot leads, replying to waiting customers and
// addressing complaints always come first (BRAIN_V2_PLAN §3.3 tier floor).
func isTierFloor(capabilityID string) bool {
	return capabilityID == "follow_up_hot_lead" ||
		capabilityID == "reply_enquiry" ||
		capabilityID == "address_complaint"
}

// validUrgency reports whether u is one of the three real tiers.
func validUrgency(u string) bool {
	return u == UrgencyDoNow || u == UrgencyToday || u == UrgencyThisWeek
}

// synthesize is the chief-of-staff pass: it sets the summary + urgency on the ranked
// recommendations and may drop semantic duplicates / conflicts (within the cage).
// Returns the owner-facing summary + the FINAL recs. grounded is every finding that
// passed the critic (pre-dedup); recs is the ranked one-per-capability set whose
// urgencies already carry checkpoint (a)'s deterministic defaults.
func (e *Engine) synthesize(ctx context.Context, snap Snapshot, grounded []Finding, recs []Recommendation) (string, []Recommendation) {
	if len(recs) == 0 {
		return e.fallbackSummary(ctx, snap, recs), recs
	}
	out, ok := e.chiefOfStaff(ctx, snap, grounded, recs)
	if !ok {
		// Full deterministic fallback: keep the default tiers + the fast one-liner.
		return e.fallbackSummary(ctx, snap, recs), recs
	}
	final := applySynthesis(recs, out)
	summary := strings.TrimSpace(out.Summary)
	if summary == "" {
		summary = e.fallbackSummary(ctx, snap, final)
	}
	return summary, final
}

// chiefOfStaff makes the single smart-tier call and parses it. ok=false on any LLM or
// parse error, so the caller uses the deterministic fallback. The model sees the
// snapshot HEADLINE numbers, every specialist note (grounded findings), and the
// candidate actions.
func (e *Engine) chiefOfStaff(ctx context.Context, snap Snapshot, grounded []Finding, recs []Recommendation) (synthesisOutput, bool) {
	type actionView struct {
		CapabilityID string `json:"capability_id"`
		Title        string `json:"title"`
		Rationale    string `json:"rationale"`
		Target       string `json:"target,omitempty"`
		Urgency      string `json:"urgency"`
	}
	type noteView struct {
		CapabilityID string `json:"capability_id"`
		Observation  string `json:"observation"`
	}
	actions := make([]actionView, 0, len(recs))
	for _, r := range recs {
		actions = append(actions, actionView{r.CapabilityID, r.Title, r.Rationale, r.Target, r.Urgency})
	}
	notes := make([]noteView, 0, len(grounded))
	for _, f := range grounded {
		notes = append(notes, noteView{f.CapabilityID, f.Observation})
	}
	// D2 token trim: the summary only needs the HEADLINE numbers — the candidate
	// actions + specialist notes already carry the product/customer specifics each rec
	// is about. Dropping the big lists (all omitempty) shrinks this call's snapshot
	// payload with no quality loss (measured ~600 tokens off the synthesis call).
	// LastCampaign is KEPT (unlike the lists): it's a single compact object (~60 tokens)
	// carrying the reply/lead/order outcome the owner summary can cite ("your last
	// campaign got 34 leads and 6 orders"). It stays marketing-scope for the specialist
	// agents (agent.go unchanged) — this only widens the chief-of-staff view.
	lean := snap
	lean.TopProducts7d, lean.TopProducts30d, lean.DecliningProducts = nil, nil, nil
	lean.RestockAlerts, lean.NeverSold, lean.AbandonedProducts = nil, nil, nil
	lean.TopCustomers, lean.AtRiskCustomers = nil, nil
	lean.UpcomingFestivals = nil
	payload, _ := json.Marshal(map[string]any{
		"business":          presentForLLM(lean), // D4: money as integer rupees, never paise
		"candidate_actions": actions,
		"specialist_notes":  notes,
	})
	user := "All money is already in rupees.\n\n" + string(payload) + untrustedCustomerTextNote(lean)

	raw, _, err := e.models.pick("smart").GenerateJSON(ctx, chiefOfStaffSystem, nil, user)
	if err != nil {
		return synthesisOutput{}, false
	}
	var out synthesisOutput
	if err := json.Unmarshal([]byte(stripJSONFence(raw)), &out); err != nil {
		return synthesisOutput{}, false
	}
	return out, true
}

// applySynthesis is the deterministic cage: it applies the model's tier/drop decisions
// to the ranked recs under hard rules — capability_id refs normalised, unknown ones
// ignored; the tier floor pinned to do_now and never dropped; drops honored only with
// a non-empty reason and capped at half the recs; recs the model didn't name keep
// their default tier.
func applySynthesis(recs []Recommendation, out synthesisOutput) []Recommendation {
	valid := make(map[string]bool, len(recs))
	for _, r := range recs {
		valid[r.CapabilityID] = true
	}
	byCap := make(map[string]synthesisAction, len(out.Actions))
	for _, a := range out.Actions {
		id := normalizeCapabilityID(a.CapabilityID)
		if !valid[id] {
			continue // unknown capability_id ref → ignored
		}
		byCap[id] = a
	}
	maxDrops := len(recs) / 2 // at most half may be dropped
	dropped := 0
	result := make([]Recommendation, 0, len(recs))
	for _, r := range recs {
		if isTierFloor(r.CapabilityID) {
			r.Urgency = UrgencyDoNow // pinned; never dropped, whatever the model says
			result = append(result, r)
			continue
		}
		a, has := byCap[r.CapabilityID]
		if has && a.Drop && strings.TrimSpace(a.Reason) != "" && dropped < maxDrops {
			dropped++
			continue
		}
		if has && validUrgency(a.Urgency) {
			r.Urgency = a.Urgency // override checkpoint (a)'s default
		}
		result = append(result, r)
	}
	return result
}

// fallbackSummary is the deterministic fallback path — checkpoint (a)'s v1 synthesize()
// body, relocated here (BRAIN_V2_PLAN §3.3): a fast-model plain-language paragraph over
// the numbers + actions, degrading to a fixed one-liner if the model is unavailable.
// Used on any chief-of-staff failure and whenever the smart pass returns an empty summary.
func (e *Engine) fallbackSummary(ctx context.Context, snap Snapshot, recs []Recommendation) string {
	// D4: money as integer rupees, never paise (recs carry no money fields).
	data, _ := json.Marshal(map[string]any{"numbers": presentForLLM(snap), "actions": recs})
	system := "You write a short morning update for an Indian small-shop owner who is NOT technical. " +
		"Talk like a helpful friend, in very simple everyday English. NO business jargon at all (never say words like " +
		"'lifetime value', 'conversion', 'at-risk', 'churn', 'upsell', 'retention', 'segment'). Use rupees for money. " +
		"Warm and encouraging. 2-3 short sentences: what happened, then the 1-2 most useful things to do today. No markdown."
	out, _, err := e.models.pick("fast").Generate(ctx, system, nil, string(data)+untrustedCustomerTextNote(snap))
	if out = strings.TrimSpace(out); err == nil && out != "" {
		return out
	}
	return fmt.Sprintf("You have %d things to act on today across %d customers.", len(recs), snap.CustomersTotal)
}

// chiefOfStaffSystem is the fixed instruction for the synthesis call. Anti-fabrication
// guardrails are unnecessary here — the model only re-tiers / dedups a FIXED list of
// grounded, real actions and cannot invent data or capabilities (the cage enforces
// that). It DOES write the owner-facing summary, so the plain-language rules for that
// text live here.
const chiefOfStaffSystem = `You are the chief of staff for a busy Indian small-shop owner. Your specialists each suggested an action, listed in candidate_actions and each tied to a capability_id. You also see the full business numbers (business) and every specialist note (specialist_notes). Do four jobs:

1) DEDUP: if two candidate_actions really do the same thing for the same people, keep the stronger one and drop the weaker (drop:true with a one-line reason).
2) RESOLVE CONFLICTS: customer service comes first. If people are waiting for a reply or a customer is unhappy, do NOT push a sales or marketing message to those same people yet — lower that promo's urgency or drop it (with a reason).
3) SET URGENCY on every action you keep: "do_now" = today, cannot wait (waiting replies, complaints); "today" = money slipping away (unpaid orders, a best-seller sold out); "this_week" = growth ideas that can wait.
4) SUMMARY: write 2-3 short sentences for the owner in plain, everyday English, using rupees, no jargon — what happened this week and the 1-2 most useful things to do.

Hard rules:
- Only use capability_id values that appear in candidate_actions. Do not invent actions.
- follow_up_hot_lead, reply_enquiry and address_complaint are ALWAYS "do_now" and must NEVER be dropped.
- Only drop an action if you give a non-empty reason. Keep most actions — drop at most a few.

Return STRICT JSON only, no prose, no markdown:
{"summary":"…","actions":[{"capability_id":"…","urgency":"do_now|today|this_week","drop":false,"reason":""}]}`
