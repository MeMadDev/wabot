package intel

import (
	"encoding/json"
	"fmt"
	"strings"
)

// buildAgentSystemPrompt composes the editable skill with the fixed output contract +
// the capability catalog (so the agent can only recommend real, executable actions).
func buildAgentSystemPrompt(a Agent) string {
	var b strings.Builder
	b.WriteString(a.SkillPrompt)
	b.WriteString("\n\nYou can recommend ONLY these actions (use the exact capability_id):\n")
	b.WriteString(capabilityCatalog())
	if g := strings.TrimSpace(a.Goal); g != "" {
		b.WriteString("\nThis business's goal for you: ")
		b.WriteString(g)
		b.WriteString("\n")
	}
	// Anti-fabrication guardrail (from black-box testing: agents invented "no sales",
	// "haven't come back", "first purchase" that contradicted the data). The numbers
	// are facts; never contradict them; don't invent problems.
	b.WriteString("\n\nTHE NUMBERS YOU ARE GIVEN ARE FACTS — never contradict them and never make up problems:\n" +
		"- If revenue is more than 0, NEVER say 'no sales' or 'sales are low' or 'get your first sale'.\n" +
		"- A customer's 'orders' number is how many times they have bought — NEVER call a customer with 2+ orders 'one-time' or 'first purchase'; they are a repeat customer.\n" +
		"- If a customer's last activity was a few days ago, they are ACTIVE — never say they 'haven't come back' or 'lapsed'.\n" +
		"- Only say there are people waiting / abandoned orders / unhappy customers / lapsed customers if the numbers say so (the counts are given).\n" +
		"- If everything looks healthy (no one waiting, nothing abandoned, no complaints, nobody lapsed), it is FINE to return few or zero findings — suggest at most ONE gentle growth idea (like asking happy customers for a review). Do NOT invent urgency.")
	// Plain-language rule (founder): the output is read by a busy, non-technical shop
	// owner. Write like you're talking to a friend who runs a small shop — simple,
	// warm, everyday English. NO business jargon.
	b.WriteString("\n\nVERY IMPORTANT — how to write: the reader is a busy small-shop owner who is NOT technical. " +
		"Use simple, everyday English and short sentences. Do NOT use business/marketing jargon — never use words like " +
		"'lifetime value', 'CLV', 'at-risk', 'churn', 'conversion', 'high-intent', 'upsell', 'cross-sell', 'segment', " +
		"'re-engage', 'retention', 'attribution', 'funnel'. Say it plainly instead, e.g. 'customers who haven't come back " +
		"in a while', 'people who left without paying', 'offer them something extra', 'ask happy customers for a review'. " +
		"The title is a short, friendly thing to do (max ~7 words).")
	// Agent memory (BRAIN_V2_PLAN §6): the user message carries what this owner was
	// recently recommended and how it landed. Composed here with the other guardrails
	// (never per-prompt, R1) so it appears exactly once. A deterministic engine backstop
	// still drops a capability the owner dismissed repeatedly — the prompt handles the
	// softer "the data changed" judgment call the code can't.
	b.WriteString("\n\nYOU HAVE A MEMORY — 'What you've recently suggested to this owner' is listed in the data. Use it:\n" +
		"- If the owner DISMISSED an action recently, do NOT suggest the same thing again unless the numbers have clearly changed since then — nagging loses their trust.\n" +
		"- If a past action WORKED (it was sent and customers came back), say so warmly and suggest the natural next step instead of repeating the same action.")
	// Entitlement guardrail (S5): the data carries a "live_on" line = the channels this
	// business is live on. Advise only those; never pitch or up-sell other SmartSeller
	// products (that gentle cross-sell is engine-injected separately, never by an agent).
	b.WriteString("\n\nOnly suggest actions for the channels this business is live on (see \"live_on\" in the data). " +
		"Do NOT pitch or suggest signing up for other SmartSeller products — that is handled separately.")
	b.WriteString("\n\nReturn STRICT JSON only, no prose, no markdown:\n")
	b.WriteString(`{"findings":[{"observation":"…","capability_id":"<one of the ids above>","title":"short friendly action in plain words","rationale":"why, in simple everyday words, using the real numbers","target":"who it is for, in plain words","impact":0-100,"confidence":0-100}]}`)
	b.WriteString("\nReturn an empty findings array if nothing is worth acting on. Use the real numbers — never invent data.")
	return b.String()
}

// buildAgentUserMessage gives the agent the business context (scoped to its data_scope)
// + the business's overall goal + the recent-recommendation memory. The snapshot is
// already a compact summary (0-token aggregates), so this is small.
func buildAgentUserMessage(a Agent, snap Snapshot, history []RecHistory) string {
	scoped := scopeSnapshot(a.DataScope, snap)
	// D4: present money as integer RUPEES (*_rupees fields), never paise — the ₹ figure
	// the agent writes then equals the number it reads (no fragile ÷100 in the model).
	data, _ := json.Marshal(presentForLLM(scoped))
	goal := strings.TrimSpace(snap.GrowthGoals)
	if goal == "" {
		goal = "(not set)"
	}
	return fmt.Sprintf("Business goal: %s\n\nBusiness data (all money is already in rupees):\n%s%s%s",
		goal, string(data), untrustedCustomerTextNote(scoped), renderHistory(history))
}

// renderHistory formats the agent-memory block (BRAIN_V2_PLAN §6): the workspace's
// recent recommendations, one compact plain line each (NOT JSON — no repeated keys),
// so a full 10-line block stays ~250 tokens. The title is truncated and the tail is a
// short outcome/status, keeping each line ~25 tokens. Empty ⇒ no block at all.
func renderHistory(history []RecHistory) string {
	if len(history) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\nWhat you've recently suggested to this owner (most recent first):")
	for _, h := range history {
		tail := strings.TrimSpace(h.Outcome)
		if tail == "" {
			tail = statusWord(h.Status)
		}
		fmt.Fprintf(&b, "\n- \"%s\" (%s) — %s", truncateTitle(h.Title), h.CapabilityID, tail)
	}
	return b.String()
}

// statusWord is the plain trailing word for a recommendation with no sent-outcome yet.
func statusWord(status string) string {
	switch status {
	case "dismissed":
		return "dismissed"
	case "approved":
		return "approved"
	case "executed":
		return "done"
	default:
		return "suggested"
	}
}

// historyTitleMax bounds a memory line's title so one long title can't blow the ~25
// tokens/line budget (BRAIN_V2_PLAN §6).
const historyTitleMax = 48

func truncateTitle(s string) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) <= historyTitleMax {
		return s
	}
	return string(r[:historyTitleMax-1]) + "…"
}

// DataScopes are the data sources an agent can read. An agent's data_scope is a
// comma-separated list of these (e.g. "customers,orders") so ONE agent can analyze
// across MULTIPLE databases. "all" (or empty) = the full snapshot.
var DataScopes = []string{"all", "customers", "orders", "marketing", "website", "ads"}

// parseScopes splits a comma-separated data_scope into a set. Empty or containing
// "all" means everything.
func parseScopes(scope string) map[string]bool {
	set := map[string]bool{}
	for _, p := range strings.Split(scope, ",") {
		if p = strings.ToLower(strings.TrimSpace(p)); p != "" {
			set[p] = true
		}
	}
	if len(set) == 0 || set["all"] {
		return map[string]bool{"all": true}
	}
	return set
}

// scopeSnapshot returns the UNION of every requested scope's fields, so a multi-scope
// agent (e.g. "customers,orders") sees all the data it asked for. Unknown scopes
// (website/ads — no snapshot fields yet) contribute nothing. "all" returns everything.
// v2 mapping (BRAIN_V2_PLAN §3.1): identity + WoW trends + festivals + the reviews
// pulse go to EVERY agent; product intel + abandoned value → orders (+marketing);
// last_campaign → marketing.
func scopeSnapshot(scope string, s Snapshot) Snapshot {
	scopes := parseScopes(scope)
	out := s
	if !scopes["all"] {
		// EVERY agent sees the headline block (identity, revenue/orders/customers, the
		// week-over-week trend, upcoming festivals, and the reviews pulse) regardless of
		// scope — otherwise a scope-blind agent (e.g. marketing) wrongly assumes "no sales"
		// and fabricates "get your first order" even when revenue is healthy, or (black-box
		// D1) an orders/marketing agent recommends request_review while inventing "no new
		// reviews in the last month" because it cannot see reviews_count_30d.
		out = Snapshot{
			Identity:           s.Identity,
			GrowthGoals:        s.GrowthGoals,
			Revenue7dPaise:     s.Revenue7dPaise,
			RevenuePrev7dPaise: s.RevenuePrev7dPaise,
			Revenue30dPaise:    s.Revenue30dPaise,
			Orders7d:           s.Orders7d,
			OrdersPrev7d:       s.OrdersPrev7d,
			OrdersTotal:        s.OrdersTotal,
			OrdersPaid:         s.OrdersPaid,
			CustomersTotal:     s.CustomersTotal,
			ReviewsAvg30d:      s.ReviewsAvg30d,
			ReviewsCount30d:    s.ReviewsCount30d,
			UpcomingFestivals:  s.UpcomingFestivals,
		}
		if scopes["customers"] {
			out.WinBackCount = s.WinBackCount
			out.DormantCount = s.DormantCount
			out.NeedsReplyCount = s.NeedsReplyCount
			out.HotLeadsCount = s.HotLeadsCount
			out.ComplaintsCount = s.ComplaintsCount
			out.UnansweredOpenCount = s.UnansweredOpenCount
			out.TopUnanswered = s.TopUnanswered
			out.Enquiries7d = s.Enquiries7d
			out.NewCustomers7d = s.NewCustomers7d
			out.RepeatRatePct = s.RepeatRatePct
			// reviews pulse now lives in the shared headline block above (D1)
			out.TopCustomers = s.TopCustomers
			out.AtRiskCustomers = s.AtRiskCustomers
		}
		if scopes["orders"] {
			copyProductIntel(&out, s)
			out.TopCustomers = s.TopCustomers
		}
		if scopes["marketing"] {
			copyProductIntel(&out, s)
			out.OptedInAudience = s.OptedInAudience
			out.WinBackCount = s.WinBackCount
			out.DormantCount = s.DormantCount
			out.LastCampaign = s.LastCampaign
		}
	}
	// S5: hand every agent the terse, LLM-safe "live on" line so it only advises the
	// channels the business is live on. Derived from LiveSKUs; the raw LiveSKUs/
	// Entitlements are stripped by presentForLLM so only this line reaches the model.
	out.LiveOn = liveOnLine(s.LiveSKUs)
	return out
}

// copyProductIntel copies the product-intelligence + abandoned-value block — shared
// by the orders and marketing scopes (both act on what sells and what's stuck).
func copyProductIntel(out *Snapshot, s Snapshot) {
	out.TopProducts7d = s.TopProducts7d
	out.TopProducts30d = s.TopProducts30d
	out.DecliningProducts = s.DecliningProducts
	out.RestockAlerts = s.RestockAlerts
	out.NeverSold = s.NeverSold
	out.AbandonedCount = s.AbandonedCount
	out.AbandonedValuePaise = s.AbandonedValuePaise
	out.AbandonedProducts = s.AbandonedProducts
	out.AOV30dPaise = s.AOV30dPaise
}
