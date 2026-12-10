package bot

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/memaddev/wabot/internal/knowledge"
)

func knowledgeTestStore(t *testing.T) *PostgresStore {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL (local test Postgres) to run")
	}
	ctx := context.Background()
	s, err := NewPostgresStore(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	return s
}

// knowledgeWorkspace creates a workspace + one bot in it (cleaned up by cascade).
func knowledgeWorkspace(t *testing.T, s *PostgresStore, name string) (wsID, botID string) {
	t.Helper()
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	owner := fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
	ws, err := s.GetOrCreateWorkspace(owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = s.pool.Exec(context.Background(), `delete from workspaces where id=$1`, ws.ID) })
	cfg, err := s.SaveInWorkspace(BotConfig{ID: "itest-kb-" + name + "-" + ws.ID[:8], Name: name, SystemPrompt: "x"}, ws.ID)
	if err != nil {
		t.Fatal(err)
	}
	return ws.ID, cfg.ID
}

func TestKnowledgeStoreUnansweredDedupe(t *testing.T) {
	s := knowledgeTestStore(t)
	ws, b := knowledgeWorkspace(t, s, "hotel")

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(s.RecordUnanswered(ws, b, "9101", "whatsapp", "Is smoking allowed in rooms?"))
	must(s.RecordUnanswered(ws, b, "9101", "whatsapp", "is smoking allowed in the rooms")) // same customer again: no bump
	must(s.RecordUnanswered(ws, b, "9102", "whatsapp", "Smoking allowed in room??"))       // another customer: bump
	must(s.RecordUnanswered(ws, b, "9103", "web", "Do you have parking?"))
	must(s.RecordUnanswered(ws, b, "9104", "whatsapp", "Do you have parking?"))
	must(s.RecordUnanswered(ws, b, "9105", "whatsapp", "Do you have parking?"))
	must(s.RecordUnanswered(ws, b, "9105", "whatsapp", "   ")) // empty: ignored

	qs, err := s.ListUnanswered(ws, b, "", 0)
	must(err)
	if len(qs) != 2 {
		t.Fatalf("questions = %+v, want 2 deduped rows", qs)
	}
	if qs[0].Question != "Do you have parking?" || qs[0].Count != 3 || qs[1].Count != 2 {
		t.Errorf("most-asked first with counts 3,2; got %+v", qs)
	}
	if qs[1].Question != "Is smoking allowed in rooms?" {
		t.Errorf("first wording is kept, got %q", qs[1].Question)
	}

	// Another workspace can neither see nor answer these.
	ws2, b2 := knowledgeWorkspace(t, s, "other")
	if other, _ := s.ListUnanswered(ws2, b, "", 0); len(other) != 0 {
		t.Fatal("cross-workspace read leaked questions")
	}
	if _, err := s.AnswerQuestion(ws2, b2, qs[0].ID, knowledge.Fact{Question: "x", Answer: "y"}); !errors.Is(err, knowledge.ErrNotFound) {
		t.Fatalf("cross-workspace answer err = %v, want ErrNotFound", err)
	}
	if err := s.RecordUnanswered(ws2, b, "9", "whatsapp", "Is there a pool?"); err != nil {
		t.Fatal(err)
	}
	if mine, _ := s.ListUnanswered(ws, b, "", 0); len(mine) != 2 {
		t.Fatal("a foreign workspace id must not insert into this bot")
	}

	// Answer → fact created + question resolved, atomically.
	f, err := s.AnswerQuestion(ws, b, qs[0].ID, knowledge.Fact{Question: "Parking", Answer: "Free parking for guests"})
	must(err)
	if f.ID == 0 {
		t.Fatal("fact not created")
	}
	if _, err := s.AnswerQuestion(ws, b, qs[0].ID, knowledge.Fact{Question: "Parking", Answer: "again"}); !errors.Is(err, knowledge.ErrNotFound) {
		t.Errorf("answering a resolved question: %v, want ErrNotFound", err)
	}
	facts, _ := s.ListFacts(ws, b)
	if len(facts) != 1 || facts[0].Answer != "Free parking for guests" {
		t.Errorf("facts = %+v", facts)
	}
	open, _ := s.ListUnanswered(ws, b, knowledge.StatusOpen, 0)
	resolved, _ := s.ListUnanswered(ws, b, knowledge.StatusResolved, 0)
	if len(open) != 1 || len(resolved) != 1 {
		t.Errorf("open=%d resolved=%d, want 1/1", len(open), len(resolved))
	}
	// Asked again after it was resolved → a fresh open row (a real new signal).
	must(s.RecordUnanswered(ws, b, "9200", "whatsapp", "do you have parking"))
	if open, _ := s.ListUnanswered(ws, b, knowledge.StatusOpen, 0); len(open) != 2 {
		t.Errorf("re-asked resolved question should reopen as new; open=%d", len(open))
	}

	// Dismiss.
	must(s.SetQuestionStatus(ws, b, open[0].ID, knowledge.StatusDismissed))
	if err := s.SetQuestionStatus(ws2, b2, open[0].ID, knowledge.StatusDismissed); !errors.Is(err, knowledge.ErrNotFound) {
		t.Errorf("cross-workspace dismiss: %v", err)
	}

	// Brain snapshot pulse (0-token SQL).
	n, top := s.unansweredPulse(context.Background(), ws)
	if n != 1 || len(top) != 1 || top[0].Question != "do you have parking" {
		t.Errorf("pulse = %d %+v", n, top)
	}
	snap, err := s.BusinessSnapshot(ws)
	must(err)
	if snap.UnansweredOpenCount != 1 {
		t.Errorf("snapshot unanswered = %d, want 1", snap.UnansweredOpenCount)
	}
}

func TestKnowledgeStoreFactsCRUDAndIsolation(t *testing.T) {
	s := knowledgeTestStore(t)
	ws, b := knowledgeWorkspace(t, s, "salon")
	ws2, b2 := knowledgeWorkspace(t, s, "intruder")

	f, err := s.SaveFact(ws, b, knowledge.Fact{Question: "Opening hours", Answer: "10–8", TopicKey: "salon.timings"})
	if err != nil {
		t.Fatal(err)
	}
	f2, _ := s.SaveFact(ws, b, knowledge.Fact{Question: "Home service", Answer: "Yes, ₹200 extra"})
	if f2.Position != f.Position+1 {
		t.Errorf("positions %d,%d — new facts go last", f.Position, f2.Position)
	}
	f.Answer = "10 AM – 8 PM"
	if _, err := s.SaveFact(ws, b, f); err != nil {
		t.Fatal(err)
	}
	// Workspace B can't add to, edit, or delete A's bot.
	if _, err := s.SaveFact(ws2, b, knowledge.Fact{Question: "x", Answer: "y"}); !errors.Is(err, knowledge.ErrNotFound) {
		t.Errorf("foreign insert: %v", err)
	}
	if _, err := s.SaveFact(ws2, b2, f); !errors.Is(err, knowledge.ErrNotFound) {
		t.Errorf("foreign update: %v", err)
	}
	if err := s.DeleteFact(ws2, b2, f.ID); !errors.Is(err, knowledge.ErrNotFound) {
		t.Errorf("foreign delete: %v", err)
	}
	facts, _ := s.ListFacts(ws, b)
	if len(facts) != 2 || facts[0].Answer != "10 AM – 8 PM" || facts[0].TopicKey != "salon.timings" {
		t.Fatalf("facts = %+v", facts)
	}
	if other, _ := s.ListFacts(ws2, b); len(other) != 0 {
		t.Fatal("cross-workspace fact read")
	}
	if err := s.DeleteFact(ws, b, f2.ID); err != nil {
		t.Fatal(err)
	}

	// Cap.
	for i := 1; i < knowledge.MaxFacts; i++ {
		if _, err := s.SaveFact(ws, b, knowledge.Fact{Question: fmt.Sprintf("Q%d", i), Answer: "A"}); err != nil {
			t.Fatalf("fact %d: %v", i, err)
		}
	}
	if _, err := s.SaveFact(ws, b, knowledge.Fact{Question: "one too many", Answer: "A"}); !errors.Is(err, knowledge.ErrTooManyFacts) {
		t.Errorf("over cap: %v, want ErrTooManyFacts", err)
	}

	// Business type.
	if err := s.SetBotBusinessType(ws, b, "salon"); err != nil {
		t.Fatal(err)
	}
	if bt, _ := s.BotBusinessType(ws, b); bt != "salon" {
		t.Errorf("business type = %q", bt)
	}
	if err := s.SetBotBusinessType(ws2, b, "hotel"); !errors.Is(err, knowledge.ErrNotFound) {
		t.Errorf("foreign business type write: %v", err)
	}
}

func TestProductUnitRoundTrip(t *testing.T) {
	s := knowledgeTestStore(t)
	ws, _ := knowledgeWorkspace(t, s, "units")
	p, err := s.SaveProductInWorkspace(ws, "", Product{Name: "Deluxe Room", Price: "₹3,499", Unit: "per night", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	list, _ := s.ListProductsByWorkspace(ws, "")
	if len(list) != 1 || list[0].Unit != "per night" || list[0].PriceWithUnit() != "₹3,499 per night" {
		t.Fatalf("list = %+v", list)
	}
	p.Unit = "per person"
	if _, err := s.SaveProductInWorkspace(ws, "", p); err != nil {
		t.Fatal(err)
	}
	list, _ = s.ListProductsByWorkspace(ws, "")
	if list[0].Unit != "per person" {
		t.Errorf("unit update lost: %+v", list[0])
	}
}
