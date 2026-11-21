package intel

import "testing"

// teach_bot_answer is grounded only when the bot really failed to answer someone.
func TestTeachBotAnswerGrounding(t *testing.T) {
	if !ValidCapability("teach_bot_answer") {
		t.Fatal("teach_bot_answer must be a registered capability")
	}
	findings := []Finding{{CapabilityID: "teach_bot_answer", Title: "Teach your bot"}}
	if kept, dropped := groundFindings(findings, Snapshot{}); len(kept) != 0 || dropped != 1 {
		t.Errorf("no open questions: kept=%d dropped=%d, want 0/1", len(kept), dropped)
	}
	snap := Snapshot{UnansweredOpenCount: 3, TopUnanswered: []UnansweredBrief{{Question: "Is smoking allowed in rooms?", Asked: 4}}}
	if kept, _ := groundFindings(findings, snap); len(kept) != 1 {
		t.Error("open questions: the finding must be kept")
	}
	// Ungated (it sends nothing) and routed to the inbox lane (a CRM deep link).
	if kept := gateExecutable(findings, map[string]bool{}); len(kept) != 1 {
		t.Error("teach_bot_answer must not need a live pillar")
	}
	if Lane("teach_bot_answer") != LaneInbox {
		t.Errorf("lane = %q, want inbox", Lane("teach_bot_answer"))
	}
	if defaultUrgency("teach_bot_answer") != UrgencyToday {
		t.Error("urgency should be today")
	}
}

// The customer-scoped agent sees the unanswered pulse; a marketing-only agent doesn't.
func TestScopeSnapshotCarriesUnanswered(t *testing.T) {
	s := Snapshot{UnansweredOpenCount: 2, TopUnanswered: []UnansweredBrief{{Question: "Parking?", Asked: 2}}}
	if got := scopeSnapshot("customers", s); got.UnansweredOpenCount != 2 || len(got.TopUnanswered) != 1 {
		t.Errorf("customers scope = %+v", got)
	}
	if got := scopeSnapshot("marketing", s); got.UnansweredOpenCount != 0 || got.TopUnanswered != nil {
		t.Errorf("marketing scope leaked the pulse: %+v", got)
	}
}
