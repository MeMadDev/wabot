package assistant

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestDetectLanguage(t *testing.T) {
	cases := map[string]string{
		"How many messages do I have left this month?": LangEnglish,
		"What should I add to my bot?":                 LangEnglish,
		"Why isn't my bot replying?":                   LangEnglish,
		"Is parking available?":                        LangEnglish,
		"mera bot reply kyun nahi kar raha?":           LangHinglish,
		"Kitne messages bache hain?":                   LangHinglish,
		"kaun wait kar raha hai?":                      LangHinglish,
		// Indian names / English fragments that look like weak markers stay English.
		"orders from Abhi":                            LangEnglish,
		"Abhi's orders?":                              LangEnglish,
		"how many leads for Raha and Abhi":            LangEnglish,
		"Show KO stats":                               LangEnglish,
		"What is ki?":                                 LangEnglish,
		"help with kar wash bookings and the ka band": LangEnglish,
		"abhi kitne leads hain?":                      LangHinglish,
		"aaj ke orders dikhao":                        LangHinglish,
		"broadcast kaise bhejun?":                     LangHinglish,
		"kya?":                                        LangHinglish,
		"mujhe yearly plan chahiye":                   LangHinglish,
		"Raha ka order kab aayega":                    LangHinglish,
		"मुझे ब्रॉडकास्ट कैसे भेजना है?": LangHindi,
	}
	for q, want := range cases {
		if got := DetectLanguage(q); got != want {
			t.Errorf("DetectLanguage(%q) = %q, want %q", q, got, want)
		}
	}
}

// The QA bug: after Hinglish chips in history (and even after Clear), English
// questions got Hindi answers. The prompt must pin the reply language to the
// CURRENT question on every model turn — the first and the post-tool one.
func TestAskMirrorsCurrentQuestionLanguage(t *testing.T) {
	m := &scripted{outs: []string{`{"tool":"whatsapp_usage"}`, `{"reply":"You have 2,580 left."}`}}
	calls := 0
	history := []Turn{
		{Role: "user", Text: "Kitne messages bache hain?"},
		{Role: "assistant", Text: "Aapke 2,580 messages bache hain."},
	}
	_, err := (&Engine{LLM: m}).Ask(context.Background(),
		Request{Message: "How many messages do I have left?", History: history}, []Tool{usageTool(&calls)})
	if err != nil {
		t.Fatal(err)
	}
	if len(m.systems) != 2 {
		t.Fatalf("model turns = %d, want 2", len(m.systems))
	}
	for i := range m.systems {
		if !strings.Contains(m.systems[i], "CURRENT question") || !strings.Contains(m.systems[i], "this one is in\n"+LangEnglish) {
			t.Errorf("turn %d: system prompt must pin the reply to English", i)
		}
		if !strings.Contains(m.users[i], "Reply in "+LangEnglish) {
			t.Errorf("turn %d: user turn must repeat the language: %q", i, m.users[i])
		}
	}
	// And a Hindi question gets a Hindi instruction, whatever the history.
	m2 := &scripted{}
	_, _ = (&Engine{LLM: m2}).Ask(context.Background(), Request{Message: "मेरे कितने मैसेज बचे हैं?"}, nil)
	if !strings.Contains(m2.users[0], "Reply in "+LangHindi) {
		t.Errorf("hindi question: %q", m2.users[0])
	}
}

// Several lookups requested in ONE turn run together (one model round trip, not
// three) — the main latency fix.
func TestAskBatchesTools(t *testing.T) {
	calls := 0
	slow := func(name string) Tool {
		return Tool{Name: name, Description: name, Run: func(context.Context) (any, error) {
			time.Sleep(50 * time.Millisecond)
			return map[string]string{"ok": name}, nil
		}}
	}
	m := &scripted{outs: []string{`{"tools":["a","b","whatsapp_usage"]}`, `{"reply":"done"}`}}
	start := time.Now()
	r, err := (&Engine{LLM: m}).Ask(context.Background(), Request{Message: "What should I do today?"},
		[]Tool{slow("a"), slow("b"), usageTool(&calls)})
	if err != nil {
		t.Fatal(err)
	}
	if r.LLMCalls != 2 || len(r.Tools) != 3 || calls != 1 {
		t.Fatalf("llm calls=%d tools=%v usage calls=%d, want 2 calls and 3 tools", r.LLMCalls, r.Tools, calls)
	}
	if time.Since(start) > 140*time.Millisecond {
		t.Errorf("tools should run concurrently, took %v", time.Since(start))
	}
	for _, n := range []string{"TOOL RESULT for a", "TOOL RESULT for b", "TOOL RESULT for whatsapp_usage", "no more tools"} {
		if !strings.Contains(m.users[1], n) {
			t.Errorf("post-tool turn missing %q", n)
		}
	}
}

// A panicking tool must not crash the process — it reads as "not available".
func TestAskToolPanicIsContained(t *testing.T) {
	m := &scripted{outs: []string{`{"tool":"boom"}`, `{"reply":"ok"}`}}
	boom := Tool{Name: "boom", Run: func(context.Context) (any, error) { panic("x") }}
	if _, err := (&Engine{LLM: m}).Ask(context.Background(), Request{Message: "hi"}, []Tool{boom}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(m.users[1], "not available") {
		t.Errorf("panicking tool result = %q", m.users[1])
	}
}

func TestSystemPromptTeachGuidance(t *testing.T) {
	p := systemPrompt(Request{}, nil, LangEnglish)
	for _, want := range []string{"unanswered_questions", "missing details", `"tools"`} {
		if !strings.Contains(p, want) {
			t.Errorf("system prompt missing %q", want)
		}
	}
}
