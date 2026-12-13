package bot

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/langdetect"
	"github.com/memaddev/wabot/internal/llm"
)

// TestLiveLanguageEval sends one price question per language through the reply
// path against the real model, LIVE_EVAL_RUNS times (default 3): a reply must
// come back in the question's language (read with langdetect, so a Marathi
// reply needs a Marathi marker and no Hindi-only word, and a card-only reply
// with no words of the model's own misses) and quote the catalogue price. It
// reports a PASS RATE per language and fails only when one run misses more
// than maxLanguageMisses of the 13 (model variance). Skipped without
// GEMINI_API_KEY; LIVE_EVAL_GAP_MS as in TestLiveHotelEval.
//
//	GEMINI_API_KEY=... go test -run TestLiveLanguageEval ./internal/bot/ -v
func TestLiveLanguageEval(t *testing.T) {
	key := os.Getenv("GEMINI_API_KEY")
	if key == "" {
		t.Skip("set GEMINI_API_KEY to run the live language eval")
	}
	const maxLanguageMisses = 2
	runs := envInt("LIVE_EVAL_RUNS", 3)
	gap := time.Duration(envInt("LIVE_EVAL_GAP_MS", 1500)) * time.Millisecond

	b := &Bot{ID: "live-happy-paws", Name: "Happy Paws Pet Shop", WorkspaceID: "ws-live-pet", SystemPrompt: petEvalPrompt, Vertical: VerticalPetShop}
	p := &Processor{
		llm:      llm.NewGemini(key, os.Getenv("GEMINI_MODEL")),
		log:      quietLogger(),
		products: &fakeCatalogue{byWorkspace: map[string][]Product{b.WorkspaceID: petEvalProducts}},
	}
	p.SetKnowledgeStore(&fakeKnowledge{})

	pass := map[langdetect.Lang]int{}
	for run := 1; run <= runs; run++ {
		var misses []string
		for _, c := range languageEvalCases {
			if got := langdetect.Detect(c.msg); got != c.lang {
				t.Fatalf("fixture %q detects as %v, want %v", c.msg, got, c.lang)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			msgs, _, _ := replyForTest(p, ctx, b, c.msg, false, nil)
			cancel()
			text := evalText(msgs)
			var problems []string
			if got := langdetect.Detect(text); got != c.lang {
				problems = append(problems, "reply language "+got.String())
			}
			if !strings.Contains(strings.ReplaceAll(text, ",", ""), "3150") {
				problems = append(problems, "catalogue price ₹3,150 missing")
			}
			if len(problems) == 0 {
				pass[c.lang]++
			} else {
				misses = append(misses, c.lang.String())
				t.Logf("MISS run %d %s: %s", run, c.lang, strings.Join(problems, "; "))
			}
			t.Logf("run %d %-9s %s", run, c.lang, evalDump(msgs))
			time.Sleep(gap)
		}
		if len(misses) > maxLanguageMisses {
			t.Errorf("run %d: %d of %d languages missed (%s), more than %d", run, len(misses), len(languageEvalCases), strings.Join(misses, ", "), maxLanguageMisses)
		}
	}
	total := 0
	for _, c := range languageEvalCases {
		total += pass[c.lang]
		t.Logf("PASS RATE %-9s %d/%d", c.lang, pass[c.lang], runs)
	}
	t.Logf("PASS RATE total     %d/%d", total, runs*len(languageEvalCases))
}

// One price question per language, all about the same catalogue item
// (Royal Canin Maxi Adult 4kg, ₹3,150 in petEvalProducts).
var languageEvalCases = []struct {
	lang langdetect.Lang
	msg  string
}{
	{langdetect.English, "What is the price of Royal Canin Maxi Adult 4kg?"},
	{langdetect.Hinglish, "Royal Canin Maxi Adult 4kg ka price kya hai?"},
	{langdetect.Hindi, "Royal Canin Maxi Adult 4kg की कीमत क्या है?"},
	{langdetect.Marathi, "Royal Canin Maxi Adult 4kg ची किंमत किती आहे?"},
	{langdetect.Bengali, "Royal Canin Maxi Adult 4kg এর দাম কত?"},
	{langdetect.Gujarati, "Royal Canin Maxi Adult 4kg નો ભાવ શું છે?"},
	{langdetect.Punjabi, "Royal Canin Maxi Adult 4kg ਦੀ ਕੀਮਤ ਕੀ ਹੈ?"},
	{langdetect.Tamil, "Royal Canin Maxi Adult 4kg விலை என்ன?"},
	{langdetect.Telugu, "Royal Canin Maxi Adult 4kg ధర ఎంత?"},
	{langdetect.Kannada, "Royal Canin Maxi Adult 4kg ಬೆಲೆ ಎಷ್ಟು?"},
	{langdetect.Malayalam, "Royal Canin Maxi Adult 4kg വില എത്ര?"},
	{langdetect.Odia, "Royal Canin Maxi Adult 4kg ର ଦାମ କେତେ?"},
	{langdetect.Urdu, "Royal Canin Maxi Adult 4kg کی قیمت کیا ہے؟"},
}
