package notify

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"unicode"

	"github.com/memaddev/wabot/internal/notify/webpush"
)

// Message is one rendered notification: what the bell lists and what the
// service worker shows. JSON is the push payload the service worker reads.
type Message struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`           // in-app path the tap opens
	Tag   string `json:"tag,omitempty"` // device-side collapse key (one per chat)
}

const (
	previewRunes = 120
	nameRunes    = 40
	titleRunes   = 100
	maxIDBytes   = 64 // bot id / chat id longer than this gets no deep link
	billingURL   = "/billing"
	notifyURL    = "/settings"
)

// ChatURL is the inbox deep link for one chat (web/app/bots/[id]/chats). An
// oversized id (a public-widget session is visitor-supplied) gets the home
// path instead, so it can never bloat the payload or the row.
func ChatURL(botID, waID string) string {
	if len(botID) > maxIDBytes || len(waID) > maxIDBytes {
		return "/"
	}
	return "/bots/" + url.PathEscape(botID) + "/chats?wa=" + url.QueryEscape(waID)
}

// chatTag is the device-side collapse key: a short hash, so its size never
// depends on visitor input.
func chatTag(botID, waID string) string {
	sum := sha256.Sum256([]byte(botID + "\x00" + waID))
	return "c" + hex.EncodeToString(sum[:8])
}

// Payload is the JSON the service worker receives, guaranteed to fit one
// encrypted push (webpush.MaxPlaintext). Oversized messages are shortened in
// fixed steps: clip body and title, drop the body, drop the link and tag.
func (m Message) Payload() ([]byte, error) {
	steps := []func(*Message){
		func(*Message) {},
		func(x *Message) { x.Body, x.Title = clip(x.Body, previewRunes), clip(x.Title, titleRunes) },
		func(x *Message) { x.Body = "" },
		func(x *Message) { x.URL, x.Tag = "/", "" },
	}
	for _, step := range steps {
		step(&m)
		b, err := json.Marshal(m)
		if err != nil {
			return nil, err
		}
		if len(b) <= webpush.MaxPlaintext {
			return b, nil
		}
	}
	return nil, webpush.ErrTooLarge
}

// Neutral names for a customer with no name, written for mid-sentence; a title
// that starts with one goes through sentenceStart.
const (
	whoWebVisitor = "a website visitor"
	whoInstagram  = "an Instagram customer"
	whoCustomer   = "a customer"
)

// who names the customer for a title. Unknown names fall back to the number in
// full-preview mode and to a neutral phrase in name-only mode. withNumber false
// never shows the number ("every message" fires before the chat's profile
// exists, so its title would otherwise differ from the same chat's order).
func who(name, waID, preview string, withNumber bool) string {
	if n := clip(firstLine(name), nameRunes); n != "" {
		return n
	}
	switch SourceFromPeer(waID) {
	case SourceWeb:
		return whoWebVisitor
	case SourceInstagram:
		return whoInstagram
	}
	if withNumber && preview == PreviewFull && waID != "" && strings.IndexFunc(waID, func(r rune) bool { return !unicode.IsDigit(r) }) < 0 {
		return "+" + waID
	}
	return whoCustomer
}

// sentenceStart capitalises a neutral name opening a title; a customer's own
// name is shown as they wrote it.
func sentenceStart(name string) string {
	switch name {
	case whoWebVisitor, whoInstagram, whoCustomer:
		return strings.ToUpper(name[:1]) + name[1:]
	}
	return name
}

// Render builds the title and body for a customer event. preview decides
// whether the customer's first line appears on the lock screen; a website
// visitor (unauthenticated, anyone can type anything) is always name-only.
func Render(event string, e Event, customerName, preview string) Message {
	if SourceFromPeer(e.WaID) == SourceWeb {
		preview = PreviewNameOnly
	}
	name := who(customerName, e.WaID, preview, event != EventEveryMessage)
	m := Message{URL: ChatURL(e.BotID, e.WaID), Tag: chatTag(e.BotID, e.WaID)}
	switch event {
	case EventOrder:
		m.Title = "New order from " + name
	case EventHotLead:
		m.Title = "Hot lead: " + name
	case EventComplaint:
		m.Title = "Complaint from " + name
	case EventEveryMessage:
		m.Title = "New message from " + name
	default:
		m.Title = sentenceStart(name) + " is waiting for a reply"
	}
	if preview == PreviewFull {
		line := e.Text
		if strings.TrimSpace(line) == "" {
			line = e.Note
		}
		m.Body = clip(firstLine(line), previewRunes)
	}
	if m.Body == "" {
		m.Body = "Tap to open the chat"
	}
	return m
}

// RenderBotStopped is the "your bot stopped replying" alert.
func RenderBotStopped(reason string) Message {
	why := "your plan is not live"
	if reason == StopLimitReached {
		why = "messages used up"
	}
	return Message{
		Title: "Your WhatsApp bot stopped replying",
		Body:  "Customers are not getting replies: " + why + ". Tap to fix.",
		URL:   billingURL,
		Tag:   "bot_stopped",
	}
}

// RenderSummary is the one push sent when quiet hours end.
func RenderSummary(count int) Message {
	noun := "notifications"
	if count == 1 {
		noun = "notification"
	}
	return Message{
		Title: fmt.Sprintf("While you were away: %d %s", count, noun),
		Body:  "Tap to see who needs you",
		URL:   "/",
		Tag:   "summary",
	}
}

// RenderOverflow is the "N more customers are waiting" push past the cap.
func RenderOverflow(count int) Message {
	noun := "customers are"
	if count == 1 {
		noun = "customer is"
	}
	return Message{
		Title: fmt.Sprintf("%d more %s waiting", count, noun),
		Body:  "Tap to see who needs you",
		URL:   "/",
		Tag:   "overflow",
	}
}

// RenderTest is the owner's "Send a test notification".
func RenderTest() Message {
	return Message{
		Title: "Notifications are on",
		Body:  "SmartSeller will ping you here when a customer needs you.",
		URL:   notifyURL,
		Tag:   "test",
	}
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(stripControls(s))
}

// stripControls removes control (Cc) and format (Cf) runes (NUL, ESC, bidi
// overrides such as U+202E) from customer text shown on the lock screen. ZWNJ
// and ZWJ stay: Indic scripts and emoji sequences need them.
func stripControls(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\u200c' || r == '\u200d' {
			return r
		}
		if unicode.Is(unicode.Cc, r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
}

func clip(s string, n int) string {
	s = stripControls(s)
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n < 2 {
		return ""
	}
	return strings.TrimSpace(string(r[:n-1])) + "…"
}
