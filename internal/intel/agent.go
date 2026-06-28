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
	b.WriteString("\n\nReturn STRICT JSON only, no prose, no markdown:\n")
	b.WriteString(`{"findings":[{"observation":"…","capability_id":"<one of the ids above>","title":"short friendly action in plain words","rationale":"why, in simple everyday words, using the real numbers","target":"who it is for, in plain words","impact":0-100,"confidence":0-100}]}`)
	b.WriteString("\nReturn an empty findings array if nothing is worth acting on. Use the real numbers — never invent data.")
	return b.String()
}

// buildAgentUserMessage gives the agent the business context (scoped to its data_scope)
// + the business's overall goal. The snapshot is already a compact summary (0-token
// aggregates), so this is small.
func buildAgentUserMessage(a Agent, snap Snapshot) string {
	scoped := scopeSnapshot(a.DataScope, snap)
	data, _ := json.Marshal(scoped)
	goal := strings.TrimSpace(snap.GrowthGoals)
	if goal == "" {
		goal = "(not set)"
	}
	return fmt.Sprintf("Business goal: %s\n\nBusiness data:\n%s", goal, string(data))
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
func scopeSnapshot(scope string, s Snapshot) Snapshot {
	scopes := parseScopes(scope)
	if scopes["all"] {
		return s
	}
	// EVERY agent sees the headline numbers (revenue/orders/customers) regardless of
	// scope — otherwise a scope-blind agent (e.g. marketing) wrongly assumes "no sales"
	// and fabricates "get your first order" even when revenue is healthy (black-box bug).
	out := Snapshot{
		GrowthGoals:     s.GrowthGoals,
		Revenue7dPaise:  s.Revenue7dPaise,
		Revenue30dPaise: s.Revenue30dPaise,
		OrdersTotal:     s.OrdersTotal,
		OrdersPaid:      s.OrdersPaid,
		CustomersTotal:  s.CustomersTotal,
	}
	if scopes["customers"] {
		out.CustomersTotal = s.CustomersTotal
		out.WinBackCount = s.WinBackCount
		out.DormantCount = s.DormantCount
		out.NeedsReplyCount = s.NeedsReplyCount
		out.ComplaintsCount = s.ComplaintsCount
		out.TopCustomers = s.TopCustomers
		out.AtRiskCustomers = s.AtRiskCustomers
	}
	if scopes["orders"] {
		out.Revenue7dPaise = s.Revenue7dPaise
		out.Revenue30dPaise = s.Revenue30dPaise
		out.OrdersTotal = s.OrdersTotal
		out.OrdersPaid = s.OrdersPaid
		out.AbandonedCount = s.AbandonedCount
		out.TopCustomers = s.TopCustomers
	}
	if scopes["marketing"] {
		out.OptedInAudience = s.OptedInAudience
		out.WinBackCount = s.WinBackCount
		out.DormantCount = s.DormantCount
		out.CustomersTotal = s.CustomersTotal
	}
	return out
}
