package store

import "testing"

func TestRecordInboundDedup(t *testing.T) {
	s := NewConversationStore(20)

	if !s.RecordInbound("bot1", "wa1", "hi", "wamid-1", "whatsapp", "") {
		t.Fatal("first delivery should be new")
	}
	if s.RecordInbound("bot1", "wa1", "hi", "wamid-1", "whatsapp", "") {
		t.Error("duplicate wamid must be skipped (returns false)")
	}
	if !s.RecordInbound("bot1", "wa1", "yo", "wamid-2", "whatsapp", "") {
		t.Error("a new wamid must be accepted")
	}

	// empty wamid is never deduped
	if !s.RecordInbound("bot1", "wa1", "a", "", "whatsapp", "") || !s.RecordInbound("bot1", "wa1", "b", "", "whatsapp", "") {
		t.Error("empty wamid should always be accepted")
	}
}

func TestHistoryIsolatedPerBotAndContact(t *testing.T) {
	s := NewConversationStore(20)
	s.RecordInbound("botA", "wa1", "hello A", "m1", "whatsapp", "")
	s.RecordOutbound("botA", "wa1", "reply A", "", "whatsapp")
	s.RecordInbound("botB", "wa1", "hello B", "m2", "whatsapp", "")

	if got := len(s.History("botA", "wa1")); got != 2 {
		t.Errorf("botA/wa1 history = %d, want 2", got)
	}
	if got := len(s.History("botB", "wa1")); got != 1 {
		t.Errorf("botB/wa1 history = %d, want 1 (must not bleed across bots)", got)
	}
	if got := len(s.History("botA", "wa2")); got != 0 {
		t.Errorf("unknown contact history = %d, want 0", got)
	}
}
