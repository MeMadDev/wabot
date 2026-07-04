package devflow

import (
	"testing"
	"time"
)

func TestValidAgent(t *testing.T) {
	for _, a := range Agents {
		if !ValidAgent(a) {
			t.Errorf("ValidAgent(%q) = false, want true", a)
		}
		if err := CheckAgent(a); err != nil {
			t.Errorf("CheckAgent(%q) = %v, want nil", a, err)
		}
	}
	for _, bad := range []string{"", "designer", "PM-Tech-Lead", "backend", "qa"} {
		if ValidAgent(bad) {
			t.Errorf("ValidAgent(%q) = true, want false", bad)
		}
		if CheckAgent(bad) == nil {
			t.Errorf("CheckAgent(%q) = nil, want error", bad)
		}
	}
	if len(Agents) != 7 {
		t.Errorf("expected 7 agents, got %d", len(Agents))
	}
	// Order is meaningful (scope→build→review flow; designer specs right after PM).
	wantOrder := []string{
		AgentPMTechLead,
		AgentProductDesigner,
		AgentDBArchitect,
		AgentBackendEngineer,
		AgentFrontendEngineer,
		AgentSecurityAuditor,
		AgentQABlackbox,
	}
	for i, w := range wantOrder {
		if Agents[i] != w {
			t.Errorf("Agents[%d] = %q, want %q", i, Agents[i], w)
		}
	}
}

func TestValidStatus(t *testing.T) {
	for _, s := range Statuses {
		if !ValidStatus(s) {
			t.Errorf("ValidStatus(%q) = false, want true", s)
		}
		if err := CheckStatus(s); err != nil {
			t.Errorf("CheckStatus(%q) = %v, want nil", s, err)
		}
	}
	for _, bad := range []string{"", "OPEN", "todo", "closed", "in-progress"} {
		if ValidStatus(bad) {
			t.Errorf("ValidStatus(%q) = true, want false", bad)
		}
		if CheckStatus(bad) == nil {
			t.Errorf("CheckStatus(%q) = nil, want error", bad)
		}
	}
}

func TestValidStage(t *testing.T) {
	for _, s := range Stages {
		if !ValidStage(s) {
			t.Errorf("ValidStage(%q) = false, want true", s)
		}
		if err := CheckStage(s); err != nil {
			t.Errorf("CheckStage(%q) = %v, want nil", s, err)
		}
	}
	for _, bad := range []string{"", "Build", "design", "ship", "qa"} {
		if ValidStage(bad) {
			t.Errorf("ValidStage(%q) = true, want false", bad)
		}
		if CheckStage(bad) == nil {
			t.Errorf("CheckStage(%q) = nil, want error", bad)
		}
	}
}

func TestValidDevStatus(t *testing.T) {
	for _, s := range DevStatuses {
		if !ValidDevStatus(s) {
			t.Errorf("ValidDevStatus(%q) = false, want true", s)
		}
	}
	for _, bad := range []string{"", "active ", "archived"} {
		if ValidDevStatus(bad) {
			t.Errorf("ValidDevStatus(%q) = true, want false", bad)
		}
	}
}

func TestValidUUID(t *testing.T) {
	good := []string{
		"00000000-0000-0000-0000-000000000000",
		"9a1345fa-1234-4abc-89ef-0123456789ab",
		"9A1345FA-1234-4ABC-89EF-0123456789AB", // uppercase hex accepted
	}
	for _, s := range good {
		if !ValidUUID(s) {
			t.Errorf("ValidUUID(%q) = false, want true", s)
		}
	}
	bad := []string{
		"",
		"not-a-uuid",
		"9a1345fa",                              // too short
		"9a1345fa-1234-4abc-89ef-0123456789ab1", // too long
		"9a1345fa01234X4abcX89efX0123456789ab",  // wrong separators
		"9a1345fa-1234-4abc-89ef-0123456789ag",  // non-hex char 'g'
		"DROP TABLE developments; --",           // injection-shaped garbage
	}
	for _, s := range bad {
		if ValidUUID(s) {
			t.Errorf("ValidUUID(%q) = true, want false", s)
		}
	}
}

func TestSortTickets(t *testing.T) {
	base := time.Now()
	ts := []Ticket{
		{ID: "review-late", Stage: StageReview, SortOrder: 1, CreatedAt: base.Add(3 * time.Minute)},
		{ID: "build-2", Stage: StageBuild, SortOrder: 2, CreatedAt: base.Add(2 * time.Minute)},
		{ID: "scope-1", Stage: StageScope, SortOrder: 0, CreatedAt: base},
		{ID: "build-1", Stage: StageBuild, SortOrder: 1, CreatedAt: base.Add(1 * time.Minute)},
	}
	sortTickets(ts)
	want := []string{"scope-1", "build-1", "build-2", "review-late"}
	for i, w := range want {
		if ts[i].ID != w {
			t.Errorf("sortTickets order[%d] = %q, want %q (full: %v)", i, ts[i].ID, w, ids(ts))
		}
	}
}

func ids(ts []Ticket) []string {
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = t.ID
	}
	return out
}
