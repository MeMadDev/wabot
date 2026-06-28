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

// scopeSnapshot trims the snapshot to what an agent's data_scope needs (keeps prompts
// tight). "all" returns everything; unknown scopes also return everything (safe).
func scopeSnapshot(scope string, s Snapshot) Snapshot {
	switch scope {
	case "customers":
		return Snapshot{GrowthGoals: s.GrowthGoals, CustomersTotal: s.CustomersTotal,
			WinBackCount: s.WinBackCount, DormantCount: s.DormantCount, NeedsReplyCount: s.NeedsReplyCount,
			TopCustomers: s.TopCustomers, AtRiskCustomers: s.AtRiskCustomers}
	case "orders":
		return Snapshot{GrowthGoals: s.GrowthGoals, Revenue7dPaise: s.Revenue7dPaise, Revenue30dPaise: s.Revenue30dPaise,
			OrdersTotal: s.OrdersTotal, OrdersPaid: s.OrdersPaid, AbandonedCount: s.AbandonedCount,
			TopCustomers: s.TopCustomers}
	case "marketing":
		return Snapshot{GrowthGoals: s.GrowthGoals, OptedInAudience: s.OptedInAudience,
			WinBackCount: s.WinBackCount, DormantCount: s.DormantCount, CustomersTotal: s.CustomersTotal}
	default:
		return s
	}
}
