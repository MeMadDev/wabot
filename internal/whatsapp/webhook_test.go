package whatsapp

import (
	"strings"
	"testing"
)

// mediaEnvelope wraps a single inbound message of the given type in a full
// webhook body so ParseInbound can decode it.
func mediaEnvelope(msgType string) []byte {
	return []byte(`{"object":"whatsapp_business_account","entry":[{"id":"1","changes":[{"field":"messages","value":{
	  "metadata":{"phone_number_id":"PNID"},
	  "contacts":[{"wa_id":"919876543210","profile":{"name":"Asha"}}],
	  "messages":[{"from":"919876543210","id":"wamid.` + msgType + `","type":"` + msgType + `"}]}}]}]}`)
}

// A recognised non-text inbound is no longer silently dropped: it carries a
// bracketed placeholder body + a human-readable MediaKind.
func TestParseInbound_MediaPlaceholderAndKind(t *testing.T) {
	cases := []struct{ msgType, wantKind, wantBody string }{
		{"audio", "voice note", "[voice note]"},
		{"voice", "voice note", "[voice note]"},
		{"image", "photo", "[photo]"},
		{"document", "document", "[document]"},
		{"video", "video", "[video]"},
		{"sticker", "sticker", "[sticker]"},
		{"location", "location", "[location]"},
		{"contacts", "contact card", "[contact card]"},
	}
	for _, c := range cases {
		msgs, err := ParseInbound(mediaEnvelope(c.msgType))
		if err != nil {
			t.Fatalf("%s: ParseInbound: %v", c.msgType, err)
		}
		if len(msgs) != 1 {
			t.Fatalf("%s: want 1 message, got %d", c.msgType, len(msgs))
		}
		m := msgs[0]
		if m.MediaKind != c.wantKind {
			t.Errorf("%s: MediaKind = %q, want %q", c.msgType, m.MediaKind, c.wantKind)
		}
		if m.Body != c.wantBody {
			t.Errorf("%s: Body = %q, want %q", c.msgType, m.Body, c.wantBody)
		}
		if m.Interactive {
			t.Errorf("%s: media message must not be Interactive", c.msgType)
		}
	}
}

// A truly unknown non-text type (no text body) is still skipped, with no MediaKind.
func TestParseInbound_UnknownTypeSkipped(t *testing.T) {
	msgs, err := ParseInbound(mediaEnvelope("reaction"))
	if err != nil {
		t.Fatalf("ParseInbound: %v", err)
	}
	if len(msgs) != 0 {
		t.Errorf("unknown type should be skipped, got %d messages", len(msgs))
	}
}

// A plain text message is unchanged: content preserved, no MediaKind.
func TestParseInbound_TextUnaffected(t *testing.T) {
	body := []byte(`{"object":"whatsapp_business_account","entry":[{"id":"1","changes":[{"field":"messages","value":{
	  "metadata":{"phone_number_id":"PNID"},
	  "messages":[{"from":"919","id":"wamid.t","type":"text","text":{"body":"hi there"}}]}}]}]}`)
	msgs, err := ParseInbound(body)
	if err != nil {
		t.Fatalf("ParseInbound: %v", err)
	}
	if len(msgs) != 1 || msgs[0].Body != "hi there" || msgs[0].MediaKind != "" {
		t.Errorf("text message = %+v, want body %q and empty MediaKind", msgs, "hi there")
	}
}

// An interactive tap surfaces both the chosen title (Body) and the row id
// (InteractiveID) — the id carries stateless routing keys (e.g. a catalogue
// "See more" cursor) that the title alone can't.
func TestParseInbound_InteractiveIDSurfaced(t *testing.T) {
	listBody := []byte(`{"object":"whatsapp_business_account","entry":[{"id":"1","changes":[{"field":"messages","value":{
	  "metadata":{"phone_number_id":"PNID"},
	  "messages":[{"from":"919","id":"wamid.l","type":"interactive","interactive":{"type":"list_reply",
	    "list_reply":{"id":"catmore_9_","title":"See more items"}}}]}}]}]}`)
	msgs, err := ParseInbound(listBody)
	if err != nil {
		t.Fatalf("ParseInbound: %v", err)
	}
	if len(msgs) != 1 {
		t.Fatalf("want 1 message, got %d", len(msgs))
	}
	m := msgs[0]
	if m.Body != "See more items" {
		t.Errorf("Body = %q, want the row title", m.Body)
	}
	if m.InteractiveID != "catmore_9_" {
		t.Errorf("InteractiveID = %q, want the list_reply id", m.InteractiveID)
	}
	if !m.Interactive {
		t.Error("list tap should be Interactive")
	}

	// A button tap surfaces its id too.
	btnBody := []byte(`{"object":"whatsapp_business_account","entry":[{"id":"1","changes":[{"field":"messages","value":{
	  "metadata":{"phone_number_id":"PNID"},
	  "messages":[{"from":"919","id":"wamid.b","type":"interactive","interactive":{"type":"button_reply",
	    "button_reply":{"id":"btn_yes","title":"Yes"}}}]}}]}]}`)
	bmsgs, _ := ParseInbound(btnBody)
	if len(bmsgs) != 1 || bmsgs[0].InteractiveID != "btn_yes" {
		t.Errorf("button InteractiveID = %+v, want btn_yes", bmsgs)
	}

	// A plain text message carries no InteractiveID.
	textBody := []byte(`{"object":"whatsapp_business_account","entry":[{"id":"1","changes":[{"field":"messages","value":{
	  "metadata":{"phone_number_id":"PNID"},
	  "messages":[{"from":"919","id":"wamid.t","type":"text","text":{"body":"hi"}}]}}]}]}`)
	tmsgs, _ := ParseInbound(textBody)
	if len(tmsgs) != 1 || tmsgs[0].InteractiveID != "" {
		t.Errorf("text InteractiveID should be empty, got %+v", tmsgs)
	}
}

// A template quick-reply tap (type "button") surfaces its payload as the
// InteractiveID and its label as the body, flagged TemplateReply; interactive
// taps and text stay TemplateReply=false.
func TestParseInbound_TemplateButtonTap(t *testing.T) {
	body := []byte(`{"object":"whatsapp_business_account","entry":[{"id":"1","changes":[{"field":"messages","value":{
	  "metadata":{"phone_number_id":"PNID"},
	  "messages":[
	    {"from":"919","id":"wamid.q","type":"button","button":{"payload":"pet:remind:stop","text":"Stop reminders"}},
	    {"from":"919","id":"wamid.i","type":"interactive","interactive":{"type":"button_reply","button_reply":{"id":"btn_yes","title":"Yes"}}},
	    {"from":"919","id":"wamid.t","type":"text","text":{"body":"stop"}},
	    {"from":"919","id":"wamid.e","type":"button","button":{"payload":"x"}}]}}]}]}`)
	msgs, err := ParseInbound(body)
	if err != nil {
		t.Fatalf("ParseInbound: %v", err)
	}
	if len(msgs) != 3 {
		t.Fatalf("want 3 messages (a label-less template tap is skipped), got %d", len(msgs))
	}
	q, i, txt := msgs[0], msgs[1], msgs[2]
	if !q.TemplateReply || !q.Interactive || q.InteractiveID != "pet:remind:stop" || q.Body != "Stop reminders" || q.MediaKind != "" {
		t.Errorf("template tap = %+v", q)
	}
	if i.TemplateReply || !i.Interactive || i.InteractiveID != "btn_yes" || i.Body != "Yes" {
		t.Errorf("interactive tap changed: %+v", i)
	}
	if txt.TemplateReply || txt.Interactive || txt.InteractiveID != "" || txt.Body != "stop" {
		t.Errorf("text changed: %+v", txt)
	}
}

func TestParseStatuses_FailedCarriesReason(t *testing.T) {
	body := []byte(`{"object":"whatsapp_business_account","entry":[{"id":"1","changes":[{"field":"messages","value":{"statuses":[
	  {"id":"wamid.failed","status":"failed","timestamp":"1","recipient_id":"91999","errors":[
	    {"code":131053,"title":"Media upload error","message":"unable to upload","error_data":{"details":"Could not retrieve media from URL"}}]},
	  {"id":"wamid.read","status":"read","timestamp":"2","recipient_id":"91999"}
	]}}]}]}`)

	st, err := ParseStatuses(body)
	if err != nil {
		t.Fatalf("ParseStatuses: %v", err)
	}
	if len(st) != 2 {
		t.Fatalf("want 2 statuses, got %d", len(st))
	}
	failed := st[0]
	if failed.Status != "failed" {
		t.Fatalf("want failed, got %q", failed.Status)
	}
	if !strings.Contains(failed.Reason, "131053") || !strings.Contains(failed.Reason, "Could not retrieve media") {
		t.Errorf("reason missing code/details: %q", failed.Reason)
	}
	// non-failed statuses carry no reason
	if st[1].Reason != "" {
		t.Errorf("read status should have no reason, got %q", st[1].Reason)
	}
}
