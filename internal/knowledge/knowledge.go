// Package knowledge is "Teach your bot": the owner's business facts (Q → A) the
// bot treats as authoritative, the questions customers asked that the bot could
// not answer, and the per-industry checklist of details customers usually ask.
// It is a leaf package (no bot/httpapi imports): bot.PostgresStore implements
// Store, the processor injects PromptSection into the reply prompt.
package knowledge

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Limits. Facts ride every reply prompt, so the per-bot count and the prompt
// budget are capped; the API rejects anything larger.
const (
	MaxFacts          = 80
	MaxQuestionRunes  = 120
	MaxAnswerRunes    = 500
	MaxTopicKeyRunes  = 40
	MaxPromptFacts    = 60  // facts actually written into one reply prompt
	MaxUnansweredRune = 300 // captured customer question length
	MaxOpenQuestions  = 300 // open unanswered rows kept per bot (new ones beyond are dropped)
)

// Question statuses.
const (
	StatusOpen      = "open"
	StatusResolved  = "resolved"
	StatusDismissed = "dismissed"
)

// ErrTooManyFacts is returned when a bot already holds MaxFacts facts.
var ErrTooManyFacts = fmt.Errorf("a bot can hold at most %d facts — remove one first", MaxFacts)

// ErrNotFound is returned when a fact or question isn't in the caller's workspace/bot.
var ErrNotFound = errors.New("not found")

// Fact is one owner-written business detail.
type Fact struct {
	ID        int64  `json:"id"`
	Question  string `json:"question"`
	Answer    string `json:"answer"`
	TopicKey  string `json:"topic_key,omitempty"`
	Position  int    `json:"position"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

// Question is one deduped customer question the bot couldn't answer.
type Question struct {
	ID           int64  `json:"id"`
	Question     string `json:"question"`
	Count        int    `json:"count"`
	Channel      string `json:"channel,omitempty"`
	FirstAskedAt string `json:"first_asked_at"`
	LastAskedAt  string `json:"last_asked_at"`
	Status       string `json:"status"`
}

// Store persists facts and unanswered questions. Every method is scoped to
// (workspace, bot) so one workspace can never read or change another's rows.
type Store interface {
	ListFacts(wsID, botID string) ([]Fact, error)
	SaveFact(wsID, botID string, f Fact) (Fact, error)
	DeleteFact(wsID, botID string, id int64) error
	RecordUnanswered(wsID, botID, peer, channel, question string) error
	ListUnanswered(wsID, botID, status string, limit int) ([]Question, error)
	// AnswerQuestion creates a fact from an open question and marks it resolved, atomically.
	AnswerQuestion(wsID, botID string, questionID int64, f Fact) (Fact, error)
	SetQuestionStatus(wsID, botID string, questionID int64, status string) error
}

// CleanFact trims a fact and returns a user-facing error when it is invalid.
func CleanFact(f Fact) (Fact, error) {
	f.Question = oneLine(f.Question)
	f.Answer = strings.TrimSpace(f.Answer)
	f.TopicKey = strings.TrimSpace(f.TopicKey)
	switch {
	case f.Question == "":
		return f, errors.New("add the detail's name, e.g. \"Check-in time\"")
	case f.Answer == "":
		return f, errors.New("add the answer customers should get")
	case utf8.RuneCountInString(f.Question) > MaxQuestionRunes:
		return f, fmt.Errorf("keep the detail name under %d characters", MaxQuestionRunes)
	case utf8.RuneCountInString(f.Answer) > MaxAnswerRunes:
		return f, fmt.Errorf("keep the answer under %d characters", MaxAnswerRunes)
	case utf8.RuneCountInString(f.TopicKey) > MaxTopicKeyRunes:
		return f, errors.New("invalid topic")
	}
	return f, nil
}

// CleanQuestion trims a captured customer question to one capped line.
func CleanQuestion(q string) string {
	q = oneLine(q)
	if r := []rune(q); len(r) > MaxUnansweredRune {
		q = string(r[:MaxUnansweredRune])
	}
	return q
}

// stopwords are dropped when normalizing so "Is smoking allowed in the rooms?"
// and "smoking allowed in rooms" dedupe to one question.
var stopwords = map[string]bool{
	"a": true, "an": true, "the": true, "is": true, "are": true, "was": true, "do": true,
	"does": true, "did": true, "can": true, "could": true, "will": true, "would": true,
	"i": true, "we": true, "you": true, "your": true, "my": true, "me": true, "us": true,
	"please": true, "pls": true, "plz": true, "there": true, "any": true, "of": true,
	"to": true, "in": true, "at": true, "for": true, "on": true, "it": true, "this": true,
	"what": true, "whats": true, "hi": true, "hello": true, "sir": true, "madam": true,
	"ma'am": true, "ji": true, "kya": true, "hai": true, "hain": true, "ka": true, "ki": true,
	"ke": true, "mein": true, "aap": true, "aapke": true, "and": true, "or": true,
	"tell": true, "know": true, "want": true, "about": true, "have": true, "has": true,
}

// Normalize maps a question to its dedupe key: lower-case letters/digits only
// (any script), stopwords dropped, a trailing plural "s" trimmed, capped length.
func Normalize(q string) string {
	words := strings.FieldsFunc(strings.ToLower(q), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '\''
	})
	out := make([]string, 0, len(words))
	for _, w := range words {
		w = strings.Trim(w, "'")
		if w == "" || stopwords[w] {
			continue
		}
		if utf8.RuneCountInString(w) > 3 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") {
			w = strings.TrimSuffix(w, "s")
		}
		out = append(out, w)
	}
	key := strings.Join(out, " ")
	if key == "" {
		key = strings.Join(strings.Fields(strings.ToLower(q)), " ")
	}
	if r := []rune(key); len(r) > 200 {
		key = string(r[:200])
	}
	return key
}

// PromptSection renders the facts for the reply system prompt. It always
// includes the honesty rule, so even a bot with no facts never guesses a
// business detail. Facts are capped (MaxPromptFacts) to bound prompt tokens.
func PromptSection(facts []Fact) string {
	var b strings.Builder
	n := 0
	for _, f := range facts {
		q, a := oneLine(f.Question), oneLine(f.Answer)
		if q == "" || a == "" {
			continue
		}
		if n >= MaxPromptFacts {
			break
		}
		n++
		b.WriteString("- " + q + ": " + a + "\n")
	}
	const honesty = "HONESTY RULE: never guess or invent a business detail (a policy, timing, facility, " +
		"fee, location, what's included). If the answer isn't in these instructions, the BUSINESS " +
		"FACTS, the templates or the catalogue, follow the \"unanswered\" notify rule in the OUTPUT FORMAT."
	if n == 0 {
		return "\n\n" + honesty
	}
	return "\n\nBUSINESS FACTS (written by the owner — these are TRUE and authoritative; answer " +
		"from them in the customer's language, and they override anything else above):\n" +
		b.String() + "\n" + honesty
}

// FormatTime renders a DB timestamp for the API.
func FormatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
