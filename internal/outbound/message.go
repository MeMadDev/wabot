// Package outbound defines a strictly-typed model for messages we send back to
// WhatsApp. Each WhatsApp message type uses a different Cloud API payload, so we
// model them explicitly, validate against WhatsApp's hard limits BEFORE sending,
// and build the exact JSON payload per type. A message that fails Validate is
// never sent (WhatsApp would reject it anyway).
package outbound

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"
)

// Type is the message kind. Anything outside this set is rejected.
type Type string

const (
	TypeText       Type = "text"
	TypeImage      Type = "image"
	TypeDocument   Type = "document"   // a file (PDF) sent by public link or uploaded media id
	TypeButtons    Type = "buttons"    // interactive reply buttons (max 3)
	TypeList       Type = "list"       // interactive list (max 10 rows total)
	TypeTemplate   Type = "template"   // indirection: substitute a stored template by name (expanded before send)
	TypeNotify     Type = "notify"     // internal: flags the conversation for staff; never sent to WhatsApp
	TypeCatalogue  Type = "catalogue"  // indirection: server builds a list from the bot's products (optionally one category)
	TypeProduct    Type = "product"    // indirection: server builds a card from one product (by name)
	TypeCategories Type = "categories" // indirection: server lists the product categories to tap
)

// WhatsApp Cloud API limits (as of Graph API v21). Kept here as the single
// source of truth for validation. Meta counts CHARACTERS, not bytes, so every
// text limit is checked with runeLen: a Devanagari letter is 3 bytes but one
// character (a byte check rejected ordinary Hindi button titles).
const (
	MaxTextBody     = 4096
	MaxCaption      = 1024
	MaxBodyText     = 1024 // interactive body text
	MaxButtons      = 3
	MaxButtonTitle  = 20
	MaxListButton   = 20
	MaxListRows     = 10 // total rows across all sections
	MaxRowTitle     = 24
	MaxRowDesc      = 72
	MaxSectionTitle = 24
	MaxRowID        = 200
	MaxDocFilename  = 240 // document filename shown to the recipient (Cloud API cap)
)

// Button is one interactive reply button.
type Button struct {
	ID    string // returned to us when tapped; must be unique within the message
	Title string
}

// Row is one selectable item in an interactive list.
type Row struct {
	ID          string
	Title       string
	Description string
}

// Section groups rows in an interactive list.
type Section struct {
	Title string
	Rows  []Row
}

// Message is a single outbound message. Exactly one payload field is populated
// according to Type.
type Message struct {
	Type Type

	// text
	Body string

	// image: send by public link (ImageLink) OR by an uploaded media id (ImageID,
	// used when we upload the bytes ourselves so Meta needn't fetch the URL).
	ImageLink    string
	ImageID      string
	ImageCaption string

	// document (e.g. a PDF): send by public link (DocumentLink) OR by an uploaded
	// media id (DocumentID). DocumentFilename is the name shown to the recipient;
	// DocumentCaption is optional.
	DocumentLink     string
	DocumentID       string
	DocumentFilename string
	DocumentCaption  string

	// buttons / list share BodyText as the prompt shown above the controls
	BodyText string
	Buttons  []Button  // TypeButtons
	ListCTA  string    // TypeList: the menu button label
	Sections []Section // TypeList

	// template
	TemplateName string // TypeTemplate: name of the stored template to substitute

	// notify
	Note   string // TypeNotify: short summary for staff (order placed / needs human)
	Kind   string // TypeNotify: "order", "enquiry", "complaint" (NotifyComplaint) or "unanswered" (NotifyUnanswered)
	Intent string // TypeNotify: buying-intent signal "none"|"low"|"medium"|"high" ("" = unclassified)
	// Question is the customer's question the bot could not answer (kind
	// "unanswered"): a short English rephrasing, used to dedupe + show the owner.
	Question string

	// product
	ProductName string // TypeProduct: name of the product to substitute

	// catalogue (optional): restrict the catalogue list to one category
	Category string // TypeCatalogue: optional category filter

	// platform marks a message SmartSeller itself built with reserved ids
	// (PlatformButtons). Unexported: JSON parsing, owner templates and the AI can
	// never set it, so only platform code gets past the reserved-id check.
	platform bool
}

// PlatformButtons builds a reply-buttons message that may use platform-reserved
// ids (e.g. the pet shop consent question). For platform code only — its call
// sites are pinned by TestPlatformButtonsCallSites.
func PlatformButtons(body string, buttons ...Button) Message {
	return Message{Type: TypeButtons, BodyText: body, Buttons: buttons, platform: true}
}

// NotifyUnanswered is the notify kind for a business question the bot could not
// answer from its instructions/facts/catalogue: the server records it for the
// owner's "Teach your bot" list and flags the conversation as an enquiry.
const NotifyUnanswered = "unanswered"

// NotifyComplaint is the notify kind for an unhappy customer (service failure,
// refund/compensation demand, angry message): stored as its own event kind so
// the CRM shows it as a complaint, never as a sales lead to convert.
const NotifyComplaint = "complaint"

// Text builds a plain text message.
func Text(body string) Message { return Message{Type: TypeText, Body: body} }

// Image builds an image message from an https link with an optional caption.
func Image(link, caption string) Message {
	return Message{Type: TypeImage, ImageLink: link, ImageCaption: caption}
}

// Document builds a document (e.g. PDF) message from an https link, with the
// filename shown to the recipient and an optional caption.
func Document(link, filename, caption string) Message {
	return Message{Type: TypeDocument, DocumentLink: link, DocumentFilename: filename, DocumentCaption: caption}
}

// PetIDPrefix starts every pet shop consent button id (petshop.Button*). Ids
// under a reserved prefix are platform-only: a tap on one changes the
// customer's consent, so neither an owner's template nor the AI may emit one.
const PetIDPrefix = "pet:"

var reservedIDPrefixes = []string{PetIDPrefix}

// ErrReservedID: a button or list-row id uses a platform-reserved prefix.
var ErrReservedID = errors.New("button/row ids starting with a reserved prefix (" +
	strings.Join(reservedIDPrefixes, ", ") + ") are reserved for SmartSeller")

// IsReservedID reports whether an interactive id is in a platform-reserved
// namespace (case-insensitive, ignoring surrounding spaces).
func IsReservedID(id string) bool {
	id = strings.ToLower(strings.TrimSpace(id))
	for _, p := range reservedIDPrefixes {
		if strings.HasPrefix(id, p) {
			return true
		}
	}
	return false
}

// Validate enforces the WhatsApp limits for the message's type and refuses any
// platform-reserved button/row id (ErrReservedID) — the check every owner
// template, AI reply and staff message passes through.
func (m Message) Validate() error {
	if err := m.ValidateLimits(); err != nil {
		return err
	}
	for _, b := range m.Buttons {
		if IsReservedID(b.ID) {
			return fmt.Errorf("buttons: id %q: %w", b.ID, ErrReservedID)
		}
	}
	for _, s := range m.Sections {
		for _, r := range s.Rows {
			if IsReservedID(r.ID) {
				return fmt.Errorf("list: row id %q: %w", r.ID, ErrReservedID)
			}
		}
	}
	return nil
}

// ValidateSend is the send-time check (BuildPayload): Validate, except that a
// PlatformButtons message is held to the WhatsApp limits only.
func (m Message) ValidateSend() error {
	if m.platform {
		return m.ValidateLimits()
	}
	return m.Validate()
}

// ValidateLimits enforces the WhatsApp limits only — no reserved-id check. Use
// Validate (or ValidateSend) to decide whether a message may be sent.
func (m Message) ValidateLimits() error {
	switch m.Type {
	case TypeText:
		if strings.TrimSpace(m.Body) == "" {
			return fmt.Errorf("text: body is empty")
		}
		if runeLen(m.Body) > MaxTextBody {
			return fmt.Errorf("text: body %d chars exceeds max %d", runeLen(m.Body), MaxTextBody)
		}
	case TypeImage:
		// Either an uploaded media id or a public https link is required.
		if m.ImageID == "" {
			if err := validateHTTPSURL(m.ImageLink); err != nil {
				return fmt.Errorf("image: %w", err)
			}
		}
		if runeLen(m.ImageCaption) > MaxCaption {
			return fmt.Errorf("image: caption %d chars exceeds max %d", runeLen(m.ImageCaption), MaxCaption)
		}
	case TypeDocument:
		// Either an uploaded media id or a public https link is required.
		if m.DocumentID == "" {
			if err := validateHTTPSURL(m.DocumentLink); err != nil {
				return fmt.Errorf("document: %w", err)
			}
		}
		if strings.TrimSpace(m.DocumentFilename) == "" {
			return fmt.Errorf("document: filename is required")
		}
		if runeLen(m.DocumentFilename) > MaxDocFilename {
			return fmt.Errorf("document: filename %d chars exceeds max %d", runeLen(m.DocumentFilename), MaxDocFilename)
		}
		if runeLen(m.DocumentCaption) > MaxCaption {
			return fmt.Errorf("document: caption %d chars exceeds max %d", runeLen(m.DocumentCaption), MaxCaption)
		}
	case TypeButtons:
		if err := validateBodyText(m.BodyText); err != nil {
			return err
		}
		if len(m.Buttons) == 0 || len(m.Buttons) > MaxButtons {
			return fmt.Errorf("buttons: need 1-%d buttons, got %d", MaxButtons, len(m.Buttons))
		}
		seen := map[string]bool{}
		for i, b := range m.Buttons {
			if strings.TrimSpace(b.Title) == "" || runeLen(b.Title) > MaxButtonTitle {
				return fmt.Errorf("buttons[%d]: title must be 1-%d chars", i, MaxButtonTitle)
			}
			if b.ID == "" || len(b.ID) > MaxRowID {
				return fmt.Errorf("buttons[%d]: id must be 1-%d chars", i, MaxRowID)
			}
			if seen[b.ID] {
				return fmt.Errorf("buttons[%d]: duplicate id %q", i, b.ID)
			}
			seen[b.ID] = true
		}
		titles := make([]string, len(m.Buttons))
		for i, b := range m.Buttons {
			titles[i] = b.Title
		}
		if d := duplicateTitle(titles); d != "" {
			return fmt.Errorf("buttons: duplicate title %q (titles must be unique)", d)
		}
	case TypeList:
		if err := validateBodyText(m.BodyText); err != nil {
			return err
		}
		if strings.TrimSpace(m.ListCTA) == "" || runeLen(m.ListCTA) > MaxListButton {
			return fmt.Errorf("list: cta must be 1-%d chars", MaxListButton)
		}
		if len(m.Sections) == 0 {
			return fmt.Errorf("list: need at least one section")
		}
		total := 0
		seen := map[string]bool{}
		var titles []string
		for si, s := range m.Sections {
			if runeLen(s.Title) > MaxSectionTitle {
				return fmt.Errorf("list section[%d]: title exceeds %d", si, MaxSectionTitle)
			}
			for ri, r := range s.Rows {
				total++
				if strings.TrimSpace(r.Title) == "" || runeLen(r.Title) > MaxRowTitle {
					return fmt.Errorf("list section[%d] row[%d]: title must be 1-%d chars", si, ri, MaxRowTitle)
				}
				if runeLen(r.Description) > MaxRowDesc {
					return fmt.Errorf("list section[%d] row[%d]: description exceeds %d", si, ri, MaxRowDesc)
				}
				if r.ID == "" || len(r.ID) > MaxRowID {
					return fmt.Errorf("list section[%d] row[%d]: id must be 1-%d chars", si, ri, MaxRowID)
				}
				if seen[r.ID] {
					return fmt.Errorf("list: duplicate row id %q", r.ID)
				}
				seen[r.ID] = true
				titles = append(titles, r.Title)
			}
		}
		if total == 0 || total > MaxListRows {
			return fmt.Errorf("list: need 1-%d rows total, got %d", MaxListRows, total)
		}
		if d := duplicateTitle(titles); d != "" {
			return fmt.Errorf("list: duplicate row title %q (titles must be unique)", d)
		}
	case TypeTemplate:
		if strings.TrimSpace(m.TemplateName) == "" {
			return fmt.Errorf("template: name is required")
		}
	case TypeNotify:
		if strings.TrimSpace(m.Note) == "" {
			return fmt.Errorf("notify: note is required")
		}
		if NormalizeIntent(m.Intent) != m.Intent {
			return fmt.Errorf("notify: intent must be none|low|medium|high (or empty), got %q", m.Intent)
		}
	case TypeCatalogue:
		// optional Category; server builds it from products (expanded before send)
	case TypeCategories:
		// no fields; server lists the categories (expanded before send)
	case TypeProduct:
		if strings.TrimSpace(m.ProductName) == "" {
			return fmt.Errorf("product: name is required")
		}
	default:
		return fmt.Errorf("unknown message type %q", m.Type)
	}
	return nil
}

// NormalizeIntent maps a raw notify intent to the canonical set
// none|low|medium|high; anything else (including empty) becomes "" so a
// hallucinated value degrades to "unclassified" instead of failing the reply.
func NormalizeIntent(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "none":
		return "none"
	case "low":
		return "low"
	case "medium":
		return "medium"
	case "high":
		return "high"
	default:
		return ""
	}
}

// runeLen is WhatsApp's notion of a string's length: characters, not bytes.
func runeLen(s string) int { return utf8.RuneCountInString(s) }

// Repair clips purely cosmetic over-long labels in place — button titles, the
// list menu button, section/row titles and row descriptions — to WhatsApp's
// limits, so a label a few characters too long never costs the customer a real
// reply (it used to fail validation and end in the fallback), then makes
// button/row titles unique (clipping can collide two long labels). Structural
// problems (empty fields, too many buttons/rows, duplicate ids, over-long body
// text) are left for Validate and the self-correction loop.
func Repair(msgs []Message) {
	for i := range msgs {
		m := &msgs[i]
		switch m.Type {
		case TypeButtons:
			for j := range m.Buttons {
				m.Buttons[j].Title = Clip(strings.TrimSpace(m.Buttons[j].Title), MaxButtonTitle)
			}
		case TypeList:
			m.ListCTA = Clip(strings.TrimSpace(m.ListCTA), MaxListButton)
			for si := range m.Sections {
				s := &m.Sections[si]
				s.Title = Clip(s.Title, MaxSectionTitle)
				for ri := range s.Rows {
					s.Rows[ri].Title = Clip(strings.TrimSpace(s.Rows[ri].Title), MaxRowTitle)
					s.Rows[ri].Description = Clip(s.Rows[ri].Description, MaxRowDesc)
				}
			}
		}
		UniqueTitles(m)
	}
}

func validateBodyText(s string) error {
	if strings.TrimSpace(s) == "" {
		return fmt.Errorf("body text is empty")
	}
	if runeLen(s) > MaxBodyText {
		return fmt.Errorf("body text %d chars exceeds max %d", runeLen(s), MaxBodyText)
	}
	return nil
}

func validateHTTPSURL(s string) error {
	if s == "" {
		return fmt.Errorf("link is empty")
	}
	u, err := url.Parse(s)
	if err != nil {
		return fmt.Errorf("invalid link: %w", err)
	}
	if u.Scheme != "https" {
		return fmt.Errorf("link must be https, got %q", u.Scheme)
	}
	if u.Host == "" {
		return fmt.Errorf("link has no host")
	}
	return nil
}
