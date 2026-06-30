package instagram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/memaddev/wabot/internal/outbound"
)

// graphBase / graphVersion are the Instagram-with-Instagram-Login messaging
// endpoint host and version. Kept as consts so the host/version is swappable in
// one place. H-3 should confirm these against the current Meta docs (the IG
// messaging API has historically been served from both graph.facebook.com and
// graph.instagram.com depending on the login flow). For Instagram Login the
// send endpoint is POST {graphBase}/{graphVersion}/{ig-account-id}/messages.
const (
	graphBase    = "https://graph.instagram.com"
	graphVersion = "v21.0"

	// defaultMessagingType is the standard messaging type. Sends inside the
	// 24-hour window use this; sends outside the window need a tag/messaging
	// type set by the caller (see SendMessageOpts). The 24-hour-window POLICY
	// is the caller's job — this client only forwards whatever it is given.
	defaultMessagingType = "RESPONSE"

	// quickReplyTitleMax is Instagram's quick-reply title cap (20 chars). Titles
	// longer than this are truncated before send.
	quickReplyTitleMax = 20

	// maxQuickReplies is Instagram's quick-reply cap (13). Beyond this we degrade
	// to a plain text list of options.
	maxQuickReplies = 13
)

// Client sends Instagram messages via the Graph API. It mirrors
// whatsapp.Client: a stdlib http.Client, a default bearer token, and typed
// sends — but it does not import that package.
type Client struct {
	token string
	http  *http.Client
}

// NewClient builds an Instagram messaging client with a default access token.
// Per-account tokens may still be passed per-call (see SendText/SendMessage);
// an empty per-call token falls back to this default.
func NewClient(token string) *Client {
	return &Client{token: token, http: &http.Client{Timeout: 15 * time.Second}}
}

// NewClientWithHTTP is like NewClient but lets the caller inject an http.Client
// (used by tests with httptest, and to share a tuned transport).
func NewClientWithHTTP(token string, hc *http.Client) *Client {
	if hc == nil {
		hc = &http.Client{Timeout: 15 * time.Second}
	}
	return &Client{token: token, http: hc}
}

// SendMessageOpts carries optional send parameters. The zero value is a
// standard in-window response. Tag, when set, requests a message tag (e.g.
// "HUMAN_AGENT") for an out-of-window send — choosing whether the window is
// open is the CALLER's responsibility, not this client's.
type SendMessageOpts struct {
	// MessagingType overrides the default ("RESPONSE"). Leave empty for standard.
	MessagingType string
	// Tag sets a message tag for an out-of-24h-window send. Empty = no tag.
	Tag string
}

// igRecipient is the Instagram send recipient (an IGSID).
type igRecipient struct {
	ID string `json:"id"`
}

// igText is the text payload of an IG message send.
type igText struct {
	Text string `json:"text"`
}

// igQuickReply is one quick-reply chip on a text message.
type igQuickReply struct {
	ContentType string `json:"content_type"` // "text"
	Title       string `json:"title"`
	Payload     string `json:"payload"` // returned to us when tapped
}

// igMessage is the message body of an IG send (text + optional quick replies).
type igMessage struct {
	Text         string         `json:"text"`
	QuickReplies []igQuickReply `json:"quick_replies,omitempty"`
}

// sendBody is the full request body for POST /{ig-account-id}/messages.
type sendBody struct {
	Recipient     igRecipient `json:"recipient"`
	Message       igMessage   `json:"message"`
	MessagingType string      `json:"messaging_type,omitempty"`
	Tag           string      `json:"tag,omitempty"`
}

// SendText sends a plain text DM and returns the resulting message id. token may
// be empty to use the client's default token.
func (c *Client) SendText(ctx context.Context, igAccountID, recipientIGSID, token, text string) (string, error) {
	return c.post(ctx, igAccountID, token, sendBody{
		Recipient:     igRecipient{ID: recipientIGSID},
		Message:       igMessage{Text: text},
		MessagingType: defaultMessagingType,
	})
}

// SendMessage maps a typed outbound.Message onto an Instagram send.
//
// Mapping (IG's interactive surface is far narrower than WhatsApp's, so we
// degrade safely rather than fail):
//
//   - text                 → text.
//   - buttons              → text body + up to 13 quick replies (IG's cap). The
//     button title is the chip title (truncated to 20),
//     the button id is the chip payload. If there are
//     more than 13 buttons we degrade to a numbered text
//     list instead.
//   - list                 → DEGRADE: IG has no list message. We render the body
//     text followed by a numbered "title — description"
//     line per row, as plain text.
//   - image                → text degrade for now (caption + link). Native IG
//     image attachments are an H-3+ concern; we never
//     crash on one.
//   - template / catalogue / product / categories / notify → these are server-
//     side indirections expanded BEFORE the transport in
//     WhatsApp; on IG they should likewise be expanded by
//     the processor before reaching this client. If one
//     arrives unexpanded we degrade its visible text
//     (BodyText/Body) to a text send rather than error.
//
// opts may be the zero value for a standard in-window send.
func (c *Client) SendMessage(ctx context.Context, igAccountID, recipientIGSID, token string, msg outbound.Message, opts SendMessageOpts) (string, error) {
	if err := msg.Validate(); err != nil {
		return "", fmt.Errorf("validate %s: %w", msg.Type, err)
	}
	im := mapToIGMessage(msg)
	body := sendBody{
		Recipient: igRecipient{ID: recipientIGSID},
		Message:   im,
	}
	body.MessagingType = opts.MessagingType
	if body.MessagingType == "" {
		body.MessagingType = defaultMessagingType
	}
	body.Tag = opts.Tag
	return c.post(ctx, igAccountID, token, body)
}

// mapToIGMessage converts an outbound.Message into the IG message body, applying
// the degrade rules documented on SendMessage. It is pure (no I/O) so it is
// unit-tested directly.
func mapToIGMessage(msg outbound.Message) igMessage {
	switch msg.Type {
	case outbound.TypeText:
		return igMessage{Text: msg.Body}

	case outbound.TypeButtons:
		// Quick replies if they fit IG's cap; otherwise a numbered text list.
		if len(msg.Buttons) <= maxQuickReplies {
			qrs := make([]igQuickReply, 0, len(msg.Buttons))
			for _, b := range msg.Buttons {
				qrs = append(qrs, igQuickReply{
					ContentType: "text",
					Title:       truncate(b.Title, quickReplyTitleMax),
					Payload:     b.ID,
				})
			}
			return igMessage{Text: msg.BodyText, QuickReplies: qrs}
		}
		var sb strings.Builder
		sb.WriteString(msg.BodyText)
		for i, b := range msg.Buttons {
			fmt.Fprintf(&sb, "\n%d. %s", i+1, b.Title)
		}
		return igMessage{Text: sb.String()}

	case outbound.TypeList:
		// No native list on IG — render a plain numbered text list.
		var sb strings.Builder
		sb.WriteString(msg.BodyText)
		n := 0
		for _, s := range msg.Sections {
			if s.Title != "" {
				fmt.Fprintf(&sb, "\n\n%s", s.Title)
			}
			for _, r := range s.Rows {
				n++
				if r.Description != "" {
					fmt.Fprintf(&sb, "\n%d. %s — %s", n, r.Title, r.Description)
				} else {
					fmt.Fprintf(&sb, "\n%d. %s", n, r.Title)
				}
			}
		}
		return igMessage{Text: sb.String()}

	case outbound.TypeImage:
		// Degrade to text: caption + link (native image attachment is H-3+).
		text := msg.ImageCaption
		if msg.ImageLink != "" {
			if text != "" {
				text += "\n"
			}
			text += msg.ImageLink
		}
		return igMessage{Text: text}

	default:
		// Indirections (template/catalogue/product/categories/notify) should be
		// expanded before reaching the transport. If one slips through, send its
		// visible text rather than erroring.
		if msg.BodyText != "" {
			return igMessage{Text: msg.BodyText}
		}
		return igMessage{Text: msg.Body}
	}
}

// SendPrivateReply sends a private reply to a comment (the comment author
// receives it as a DM). H-7 (comment-to-DM) exercises this. The request shape is
// implemented here; the endpoint is the same /{ig-account-id}/messages send with
// the recipient addressed by comment_id instead of an IGSID.
//
// NOTE: a private reply must be addressed from the IG account that owns the
// post, so callers pass igAccountID. token may be empty to use the default.
func (c *Client) SendPrivateReply(ctx context.Context, igAccountID, commentID, token, text string) (string, error) {
	type recipient struct {
		CommentID string `json:"comment_id"`
	}
	body := struct {
		Recipient recipient `json:"recipient"`
		Message   igText    `json:"message"`
	}{
		Recipient: recipient{CommentID: commentID},
		Message:   igText{Text: text},
	}
	return c.postRaw(ctx, igAccountID, token, body)
}

// post marshals a sendBody and POSTs it to the messages endpoint.
func (c *Client) post(ctx context.Context, igAccountID, token string, body sendBody) (string, error) {
	return c.postRaw(ctx, igAccountID, token, body)
}

// postRaw marshals any send body and POSTs it to the IG messages endpoint,
// returning Meta's message id and surfacing Graph error responses (mirrors the
// whatsapp client's error handling).
func (c *Client) postRaw(ctx context.Context, igAccountID, token string, body any) (string, error) {
	if token == "" {
		token = c.token
	}
	buf, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	url := fmt.Sprintf("%s/%s/%s/messages", graphBase, graphVersion, igAccountID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(buf))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("ig send failed (status %d): %s", resp.StatusCode, string(respBody))
	}

	// IG returns { "recipient_id": ..., "message_id": ... } on a DM send.
	var out struct {
		MessageID string `json:"message_id"`
	}
	_ = json.Unmarshal(respBody, &out)
	return out.MessageID, nil
}

// truncate shortens s to at most n bytes (IG titles are short ASCII labels).
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
