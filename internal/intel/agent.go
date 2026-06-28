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
	b.WriteString("\nReturn STRICT JSON only, no prose, no markdown:\n")
	b.WriteString(`{"findings":[{"observation":"…","capability_id":"<one of the ids above>","title":"short action title","rationale":"why, grounded in the data","target":"the audience/segment/customer it applies to","impact":0-100,"confidence":0-100}]}`)
	b.WriteString("\nReturn an empty findings array if nothing is worth acting on. Be specific and grounded in the numbers — never invent data.")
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
	out := Snapshot{GrowthGoals: s.GrowthGoals}
	if scopes["customers"] {
		out.CustomersTotal = s.CustomersTotal
		out.WinBackCount = s.WinBackCount
		out.DormantCount = s.DormantCount
		out.NeedsReplyCount = s.NeedsReplyCount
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
