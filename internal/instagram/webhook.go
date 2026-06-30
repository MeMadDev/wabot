// Package instagram wraps the Meta Instagram messaging Graph API: decoding
// inbound webhook payloads (Messenger-style DMs + comments), verifying webhook
// signatures, and sending DMs. It mirrors the patterns in internal/whatsapp but
// is deliberately decoupled — it does NOT import that package, because the
// Instagram payload shape and Send surface differ (R2/R3).
//
// The outer webhook envelope is the SAME as WhatsApp's
// ({ "object": ..., "entry": [...] }) and the signature scheme is identical
// (X-Hub-Signature-256, HMAC-SHA256 over the raw body with the app secret), but
// the inner payload is Messenger-style: DMs live under entry[].messaging[] and
// comment events under entry[].changes[] with field=="comments".
package instagram

import "encoding/json"

// inboundPayload models the subset of the Instagram webhook body we need. Meta
// delivers DMs under entry[].messaging[] (Messenger style) and comment events
// under entry[].changes[] (field=="comments"). We decode both shapes from one
// struct so a single Unmarshal handles either webhook field.
type inboundPayload struct {
	Object string `json:"object"` // "instagram"
	Entry  []struct {
		ID        string          `json:"id"`   // the IG account id that received the event
		Time      int64           `json:"time"` // ms epoch
		Messaging []messagingItem `json:"messaging"`
		Changes   []changeItem    `json:"changes"`
	} `json:"entry"`
}

// messagingItem is one DM event in entry[].messaging[].
type messagingItem struct {
	Sender struct {
		ID string `json:"id"` // sender IGSID (reply target)
	} `json:"sender"`
	Recipient struct {
		ID string `json:"id"` // our IG account id
	} `json:"recipient"`
	Timestamp int64 `json:"timestamp"` // ms epoch
	Message   struct {
		MID    string `json:"mid"`
		Text   string `json:"text"`
		IsEcho bool   `json:"is_echo"` // true when this is one of OUR sends echoed back
		// Attachments is present for non-text messages (image, share, story
		// reply, etc.). We surface its presence so the caller can send a
		// fallback rather than crash; we don't decode the inner shape here.
		Attachments []json.RawMessage `json:"attachments"`
	} `json:"message"`
}

// changeItem is one comment event in entry[].changes[].
type changeItem struct {
	Field string `json:"field"` // "comments" for comment events
	Value struct {
		ID   string `json:"id"`   // comment id
		Text string `json:"text"` // comment text
		From struct {
			ID       string `json:"id"`
			Username string `json:"username"`
		} `json:"from"`
		Media struct {
			ID string `json:"id"`
		} `json:"media"`
	} `json:"value"`
}

// InboundDM is a flattened, easy-to-process inbound Instagram direct message.
// NonText is true for messages that carried no text (attachments / shares /
// story replies): the caller may ignore them or send a fallback, but should
// never treat Text as meaningful when NonText is set.
type InboundDM struct {
	IGAccountID string // our IG account that received it (binds to a workspace/bot)
	SenderIGSID string // the sender's IG-scoped id (reply target)
	MessageID   string // the message id (mid)
	Text        string // text content ("" for non-text messages)
	Timestamp   int64  // ms epoch
	NonText     bool   // true when the message carried no text body
}

// InboundComment is a flattened inbound Instagram comment (the comments webhook
// field). H-7 (comment-to-DM) consumes this.
type InboundComment struct {
	IGAccountID  string // our IG account the comment was left on
	CommentID    string // the comment id (target for a private reply)
	FromIGSID    string // commenter's IG-scoped id
	FromUsername string // commenter's @handle
	Text         string // comment text
	MediaID      string // the media (post) the comment is on
}

// ParseInboundDMs decodes the webhook body and returns the direct messages it
// contains, one InboundDM per messaging item. Echo messages (our own sends,
// message.is_echo == true) are skipped. Non-text messages are returned with
// NonText == true and an empty Text so the caller can ignore them or reply with
// a fallback — they never cause a parse failure. Comment events are ignored
// here (use ParseInboundComments).
func ParseInboundDMs(body []byte) ([]InboundDM, error) {
	var p inboundPayload
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, err
	}
	var out []InboundDM
	for _, entry := range p.Entry {
		for _, m := range entry.Messaging {
			if m.Message.IsEcho {
				continue // our own send echoed back — not an inbound message
			}
			if m.Message.MID == "" {
				continue // not a message event (could be a delivery/read/postback)
			}
			nonText := m.Message.Text == ""
			out = append(out, InboundDM{
				IGAccountID: entry.ID,
				SenderIGSID: m.Sender.ID,
				MessageID:   m.Message.MID,
				Text:        m.Message.Text,
				Timestamp:   m.Timestamp,
				NonText:     nonText,
			})
		}
	}
	return out, nil
}

// ParseInboundComments decodes the webhook body and returns the comment events
// it contains (entry[].changes[] with field == "comments"). DM events are
// ignored here (use ParseInboundDMs).
func ParseInboundComments(body []byte) ([]InboundComment, error) {
	var p inboundPayload
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, err
	}
	var out []InboundComment
	for _, entry := range p.Entry {
		for _, ch := range entry.Changes {
			if ch.Field != "comments" {
				continue
			}
			v := ch.Value
			if v.ID == "" {
				continue
			}
			out = append(out, InboundComment{
				IGAccountID:  entry.ID,
				CommentID:    v.ID,
				FromIGSID:    v.From.ID,
				FromUsername: v.From.Username,
				Text:         v.Text,
				MediaID:      v.Media.ID,
			})
		}
	}
	return out, nil
}
