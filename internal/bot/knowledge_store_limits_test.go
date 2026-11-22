package bot

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/memaddev/wabot/internal/knowledge"
)

// ask_count counts DISTINCT askers: A, B, A, B, A asking the same question is 2,
// not 5 (the old "differs from the last asker" rule counted alternation).
func TestKnowledgeStoreDistinctAskers(t *testing.T) {
	s := knowledgeTestStore(t)
	ws, b := knowledgeWorkspace(t, s, "askers")
	for _, peer := range []string{"web:a", "web:b", "web:a", "web:b", "web:a"} {
		if err := s.RecordUnanswered(ws, b, peer, "web", "Do you deliver to Noida?"); err != nil {
			t.Fatal(err)
		}
	}
	qs, err := s.ListUnanswered(ws, b, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(qs) != 1 || qs[0].Count != 2 {
		t.Fatalf("questions = %+v, want one with count 2", qs)
	}
	got, err := s.GetUnanswered(ws, b, qs[0].ID)
	if err != nil || got.Question != "Do you deliver to Noida?" || got.SuggestedName != "Do you deliver to Noida?" {
		t.Fatalf("GetUnanswered = %+v, %v", got, err)
	}
	ws2, b2 := knowledgeWorkspace(t, s, "askers-other")
	if _, err := s.GetUnanswered(ws2, b2, qs[0].ID); !errors.Is(err, knowledge.ErrNotFound) {
		t.Errorf("cross-workspace GetUnanswered: %v, want ErrNotFound", err)
	}
}

// One visitor can open at most MaxNewQuestionsPerPeerPerDay new questions; a
// repeat of an existing question still counts, and other visitors are unaffected.
func TestKnowledgeStorePerPeerRateLimit(t *testing.T) {
	s := knowledgeTestStore(t)
	ws, b := knowledgeWorkspace(t, s, "ratelimit")
	for i := 0; i < knowledge.MaxNewQuestionsPerPeerPerDay+3; i++ {
		if err := s.RecordUnanswered(ws, b, "web:spammer", "web", fmt.Sprintf("question number %d about rooms", i)); err != nil {
			t.Fatal(err)
		}
	}
	if n, _ := s.OpenUnansweredCount(ws, b); n != knowledge.MaxNewQuestionsPerPeerPerDay {
		t.Fatalf("open = %d, want %d (rate-limited)", n, knowledge.MaxNewQuestionsPerPeerPerDay)
	}
	if err := s.RecordUnanswered(ws, b, "web:other", "web", "question number 0 about rooms"); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordUnanswered(ws, b, "web:other", "web", "Is breakfast included?"); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.OpenUnansweredCount(ws, b); n != knowledge.MaxNewQuestionsPerPeerPerDay+1 {
		t.Fatalf("open = %d, want %d", n, knowledge.MaxNewQuestionsPerPeerPerDay+1)
	}
}

// Concurrent fact inserts serialize on the bot row: the cap is never overshot.
func TestKnowledgeStoreFactCapUnderConcurrency(t *testing.T) {
	s := knowledgeTestStore(t)
	ws, b := knowledgeWorkspace(t, s, "factcap")
	for i := 0; i < knowledge.MaxFacts-2; i++ {
		if _, err := s.SaveFact(ws, b, knowledge.Fact{Question: fmt.Sprintf("Detail %d", i), Answer: "x"}); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	errs := make([]error, 10)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = s.SaveFact(ws, b, knowledge.Fact{Question: fmt.Sprintf("Race %d", i), Answer: "y"})
		}(i)
	}
	wg.Wait()
	ok, capped := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, knowledge.ErrTooManyFacts):
			capped++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	var n int
	if err := s.pool.QueryRow(context.Background(), `select count(*) from bot_knowledge where bot_id=$1`, b).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != knowledge.MaxFacts || ok != 2 || capped != 8 {
		t.Fatalf("facts = %d (ok %d, capped %d), want %d (2/8)", n, ok, capped, knowledge.MaxFacts)
	}
	if _, err := s.SaveFact("00000000-0000-0000-0000-000000000000", b, knowledge.Fact{Question: "q", Answer: "a"}); !errors.Is(err, knowledge.ErrNotFound) {
		t.Errorf("foreign workspace insert: %v, want ErrNotFound", err)
	}
}
