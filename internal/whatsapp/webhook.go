package whatsapp

import (
	"encoding/json"
	"strconv"
)

// InboundPayload models the subset of the Cloud API webhook body we need.
// Meta nests messages under entry[].changes[].value.messages[].
type InboundPayload struct {
	Object string `json:"object"`
	Entry  []struct {
		ID      string `json:"id"`
		Changes []struct {
			Field string `json:"field"`
			Value struct {
				Metadata struct {
					DisplayPhoneNumber string `json:"display_phone_number"`
					PhoneNumberID      string `json:"phone_number_id"`
				} `json:"metadata"`
				Contacts []struct {
					WaID    string `json:"wa_id"`
					Profile struct {
						Name string `json:"name"`
					} `json:"profile"`
				} `json:"contacts"`
				Messages []InboundMessage `json:"messages"`
				Statuses []InboundStatus  `json:"statuses"`
			} `json:"value"`
		} `json:"changes"`
	} `json:"entry"`
}

// InboundStatus is a delivery/read status update for a message we sent. On a
// failed status Meta includes errors[] explaining why (e.g. media download
// failed, re-engagement window, invalid recipient).
type InboundStatus struct {
	ID          string `json:"id"`     // wamid of the message we sent
	Status      string `json:"status"` // sent | delivered | read | failed
	Timestamp   string `json:"timestamp"`
	RecipientID string `json:"recipient_id"`
	Errors      []struct {
		Code      int    `json:"code"`
		Title     string `json:"title"`
		Message   string `json:"message"`
		ErrorData struct {
			Details string `json:"details"`
		} `json:"error_data"`
	} `json:"errors"`
}

// ParsedStatus is a flattened status update. Reason is set for failed statuses.
type ParsedStatus struct {
	MessageID string
	Status    string
	Reason    string // human-readable failure reason (failed status only)
}

// reason builds a concise human-readable failure reason from Meta's errors[].
func (s InboundStatus) reason() string {
	if len(s.Errors) == 0 {
		return ""
	}
	e := s.Errors[0]
	msg := e.Title
	if e.ErrorData.Details != "" {
		msg = e.ErrorData.Details
	} else if e.Message != "" {
		msg = e.Message
	}
	if e.Code != 0 {
		return "(#" + strconv.Itoa(e.Code) + ") " + msg
	}
	return msg
}

// InboundMessage is a single received message.
type InboundMessage struct {
	From      string `json:"from"` // sender wa_id
	ID        string `json:"id"`
	Timestamp string `json:"timestamp"`
	Type      string `json:"type"`
	Text      struct {
		Body string `json:"body"`
	} `json:"text"`
	// Interactive is present when the user taps a reply button or picks a list
	// row (type == "interactive"). We treat the chosen title as the user's text.
	Interactive struct {
		Type        string `json:"type"` // "button_reply" | "list_reply"
		ButtonReply struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"button_reply"`
		ListReply struct {
			ID          string `json:"id"`
			Title       string `json:"title"`
			Description string `json:"description"`
		} `json:"list_reply"`
	} `json:"interactive"`
	// Context names the message this one replies to (Meta sets it on every
	// button/list tap): ID is the wamid of our message that carried the button.
	Context struct {
		ID string `json:"id"`
	} `json:"context"`
	// Button is present when the user taps a quick-reply button on a TEMPLATE
	// message (type == "button"): Payload is the payload set at send time (the
	// button text when none was set), Text the button's label.
	Button struct {
		Payload string `json:"payload"`
		Text    string `json:"text"`
	} `json:"button"`
}

// body returns the text to process for this message, flattening interactive
// button/list selections to their chosen title. Returns "" for types we ignore.
func (m InboundMessage) body() string {
	switch m.Type {
	case "text":
		return m.Text.Body
	case "interactive":
		switch m.Interactive.Type {
		case "button_reply":
			return m.Interactive.ButtonReply.Title
		case "list_reply":
			return m.Interactive.ListReply.Title
		}
	case "button":
		return m.Button.Text
	}
	return ""
}

// interactiveID returns the id of the tapped button/list row (interactive
// messages only). Unlike body()'s title, the id carries stateless routing keys
// (e.g. a catalogue "See more" cursor) we set on the outbound row. "" for text /
// media / unknown interactive types.
func (m InboundMessage) interactiveID() string {
	if m.Type == "button" {
		return m.Button.Payload
	}
	if m.Type != "interactive" {
		return ""
	}
	switch m.Interactive.Type {
	case "button_reply":
		return m.Interactive.ButtonReply.ID
	case "list_reply":
		return m.Interactive.ListReply.ID
	}
	return ""
}

// ParsedMessage is a flattened, easy-to-process inbound message. For non-text
// media (voice note, photo, …) Body carries a placeholder and MediaKind names the
// kind so the message isn't silently dropped.
type ParsedMessage struct {
	PhoneNumberID string // our number that received it (binds to a Bot)
	From          string // sender wa_id (reply target)
	Name          string // sender profile name, if present
	Body          string // text content (button/list title, or a media placeholder)
	MessageID     string
	// Interactive is true when the user tapped a reply button or list row (vs
	// typed text). Such taps are mid-conversation actions and are routed to the
	// LLM rather than re-matching keyword templates (which would loop).
	Interactive bool
	// InteractiveID is the id of the tapped button/list row ("" for text/media).
	// It carries stateless routing keys (e.g. a catalogue "See more" cursor) that
	// the title alone can't, letting the processor page the catalogue with no
	// server-side session.
	InteractiveID string
	// MediaKind is the human-readable kind of a non-text inbound ("voice note",
	// "photo", …); "" for a text/interactive message. It drives the deterministic
	// media ack downstream.
	MediaKind string
	// TemplateReply is true for a quick-reply tap on a template message (Meta type
	// "button"); InteractiveID then carries the button's payload.
	TemplateReply bool
	// ReplyToID is the wamid of the message this one replies to (context.id), ""
	// when absent — set on every button/list tap.
	ReplyToID string
}

// ParseStatuses decodes the webhook body and returns delivery/read status
// updates for messages we previously sent.
func ParseStatuses(body []byte) ([]ParsedStatus, error) {
	var p InboundPayload
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, err
	}
	var out []ParsedStatus
	for _, entry := range p.Entry {
		for _, ch := range entry.Changes {
			for _, s := range ch.Value.Statuses {
				if s.ID == "" || s.Status == "" {
					continue
				}
				out = append(out, ParsedStatus{MessageID: s.ID, Status: s.Status, Reason: s.reason()})
			}
		}
	}
	return out, nil
}

// mediaNoun maps a non-text inbound message type to a human-readable noun used
// for both the inbox placeholder ("[voice note]") and the deterministic ack. It
// is the single source of truth for the noun, so MediaKind carries it directly.
// ok=false for types we don't recognise (still skipped).
func mediaNoun(msgType string) (string, bool) {
	switch msgType {
	case "audio", "voice":
		return "voice note", true
	case "image":
		return "photo", true
	case "document":
		return "document", true
	case "video":
		return "video", true
	case "sticker":
		return "sticker", true
	case "location":
		return "location", true
	case "contacts":
		return "contact card", true
	}
	return "", false
}

// ParseInbound decodes the webhook body and returns the flattened inbound
// messages. Text and interactive replies carry their content; a recognised
// non-text media type (voice note, photo, …) carries a placeholder body + its
// MediaKind so it can be acknowledged instead of silently dropped. Truly unknown
// types are skipped.
func ParseInbound(body []byte) ([]ParsedMessage, error) {
	var p InboundPayload
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, err
	}

	var out []ParsedMessage
	for _, entry := range p.Entry {
		for _, ch := range entry.Changes {
			v := ch.Value
			name := ""
			if len(v.Contacts) > 0 {
				name = v.Contacts[0].Profile.Name
			}
			for _, m := range v.Messages {
				body := m.body()
				kind := ""
				if body == "" {
					noun, ok := mediaNoun(m.Type)
					if !ok {
						continue // unknown type (status, unsupported, etc.)
					}
					body = "[" + noun + "]"
					kind = noun
				}
				out = append(out, ParsedMessage{
					PhoneNumberID: v.Metadata.PhoneNumberID,
					From:          m.From,
					Name:          name,
					Body:          body,
					MessageID:     m.ID,
					Interactive:   m.Type == "interactive" || m.Type == "button",
					InteractiveID: m.interactiveID(),
					MediaKind:     kind,
					TemplateReply: m.Type == "button",
					ReplyToID:     m.Context.ID,
				})
			}
		}
	}
	return out, nil
}
