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
