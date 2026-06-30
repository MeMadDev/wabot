package instagram

import "testing"

func TestParseInboundDMs_TextEchoAndNonText(t *testing.T) {
	// One real DM, one echo (our own send → skip), one non-text (attachment).
	body := []byte(`{"object":"instagram","entry":[
	  {"id":"ig-acct-1","time":1700000000000,"messaging":[
	    {"sender":{"id":"IGSID_USER"},"recipient":{"id":"ig-acct-1"},"timestamp":1700000000111,
	     "message":{"mid":"mid.001","text":"hi there"}},
	    {"sender":{"id":"ig-acct-1"},"recipient":{"id":"IGSID_USER"},"timestamp":1700000000222,
	     "message":{"mid":"mid.echo","text":"our reply","is_echo":true}},
	    {"sender":{"id":"IGSID_USER"},"recipient":{"id":"ig-acct-1"},"timestamp":1700000000333,
	     "message":{"mid":"mid.img","attachments":[{"type":"image","payload":{"url":"https://x/y.jpg"}}]}}
	  ]}
	]}`)

	dms, err := ParseInboundDMs(body)
	if err != nil {
		t.Fatalf("ParseInboundDMs: %v", err)
	}
	if len(dms) != 2 { // echo skipped, text + non-text kept
		t.Fatalf("want 2 DMs (echo skipped), got %d: %+v", len(dms), dms)
	}

	text := dms[0]
	if text.IGAccountID != "ig-acct-1" || text.SenderIGSID != "IGSID_USER" {
		t.Errorf("bad routing fields: %+v", text)
	}
	if text.MessageID != "mid.001" || text.Text != "hi there" {
		t.Errorf("bad text message: %+v", text)
	}
	if text.NonText {
		t.Errorf("text message flagged NonText")
	}
	if text.Timestamp != 1700000000111 {
		t.Errorf("bad timestamp: %d", text.Timestamp)
	}

	nonText := dms[1]
	if nonText.MessageID != "mid.img" {
		t.Errorf("want the attachment message, got %+v", nonText)
	}
	if !nonText.NonText || nonText.Text != "" {
		t.Errorf("attachment message should be NonText with empty Text: %+v", nonText)
	}
}

func TestParseInboundDMs_IgnoresComments(t *testing.T) {
	// A comments-only payload yields no DMs (and must not error).
	body := []byte(`{"object":"instagram","entry":[
	  {"id":"ig-acct-1","time":1,"changes":[
	    {"field":"comments","value":{"id":"c1","text":"nice","from":{"id":"u1","username":"alice"},"media":{"id":"m1"}}}
	  ]}
	]}`)
	dms, err := ParseInboundDMs(body)
	if err != nil {
		t.Fatalf("ParseInboundDMs: %v", err)
	}
	if len(dms) != 0 {
		t.Fatalf("want 0 DMs from a comments payload, got %d", len(dms))
	}
}

func TestParseInboundComments(t *testing.T) {
	body := []byte(`{"object":"instagram","entry":[
	  {"id":"ig-acct-1","time":1,"changes":[
	    {"field":"comments","value":{"id":"comment-99","text":"price?","from":{"id":"u-42","username":"bob"},"media":{"id":"media-7"}}},
	    {"field":"mentions","value":{"id":"ignore-me"}}
	  ]}
	]}`)

	cs, err := ParseInboundComments(body)
	if err != nil {
		t.Fatalf("ParseInboundComments: %v", err)
	}
	if len(cs) != 1 { // only the "comments" field is returned
		t.Fatalf("want 1 comment, got %d: %+v", len(cs), cs)
	}
	c := cs[0]
	if c.IGAccountID != "ig-acct-1" || c.CommentID != "comment-99" || c.FromIGSID != "u-42" ||
		c.FromUsername != "bob" || c.Text != "price?" || c.MediaID != "media-7" {
		t.Errorf("bad comment parse: %+v", c)
	}
}
