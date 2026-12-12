package marketing

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/memaddev/wabot/internal/outbound"
)

// WhatsApp template component limits (Cloud API), enforced before submit so Meta
// doesn't reject. Sourced from Meta's template-components reference.
const (
	MaxTemplateName    = 512
	MaxHeaderText      = 60
	MaxBodyText        = 1024
	MaxFooterText      = 60
	MaxButtonText      = 25
	MaxButtonURL       = 2000
	MaxButtons         = 10
	MaxURLButtons      = 2
	MaxPhoneButtons    = 1
	MaxCopyCodeButtons = 1
	MaxQuickReplies    = 10
	MaxHeaderVars      = 1
)

// Template approval status — mirrors Meta's lifecycle. Sendable only when Approved.
const (
	TemplateDraft    = "draft"
	TemplatePending  = "pending"
	TemplateApproved = "approved"
	TemplateRejected = "rejected"
)

// Template categories.
const (
	CategoryMarketing      = "marketing"
	CategoryUtility        = "utility"
	CategoryAuthentication = "authentication"
)

// Header formats. Empty = no header.
const (
	HeaderNone     = ""
	HeaderText     = "text"
	HeaderImage    = "image"
	HeaderVideo    = "video"
	HeaderDocument = "document"
)

// Button types.
const (
	ButtonQuickReply = "quick_reply"
	ButtonURL        = "url"
	ButtonPhone      = "phone_number"
	ButtonCopyCode   = "copy_code"
)

// TemplateButton is one button. Fields used depend on Type:
//   - quick_reply: Text
//   - url:         Text + URL (URL may end with {{1}} for a dynamic link; URLExample then required)
//   - phone_number:Text + PhoneNumber
//   - copy_code:   Text + Code (the coupon/offer code)
type TemplateButton struct {
	Type        string `json:"type"`
	Text        string `json:"text"`
	URL         string `json:"url,omitempty"`
	URLExample  string `json:"url_example,omitempty"`
	PhoneNumber string `json:"phone_number,omitempty"`
	Code        string `json:"code,omitempty"`
}

// Template is a WhatsApp message template (HSM).
type Template struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspace_id"`
	Name        string `json:"name"`
	Category    string `json:"category"`
	Language    string `json:"language"`

	// Header (optional). HeaderFormat selects the kind; only the matching field is used.
	HeaderFormat   string `json:"header_format"`              // "" | text | image | video | document
	Header         string `json:"header,omitempty"`           // header TEXT (when format=text)
	HeaderSample   string `json:"header_sample,omitempty"`    // example for a header text {{1}}
	HeaderMediaURL string `json:"header_media_url,omitempty"` // sample/sent media (when format is media)

	Body            string           `json:"body"`
	Footer          string           `json:"footer,omitempty"`
	Buttons         []TemplateButton `json:"buttons,omitempty"`
	VariableSamples []string         `json:"variable_samples,omitempty"`

	MetaTemplateName string `json:"meta_template_name,omitempty"`
	MetaStatus       string `json:"meta_status"`
	MetaRejectReason string `json:"meta_reject_reason,omitempty"`
	// MetaCategory / MetaBody are what Meta currently holds (recorded on submit
	// and sync; "" = not known yet). Meta may recategorise a template, and an
	// owner can edit it in WhatsApp Manager — see IsPlatformPack.
	MetaCategory string `json:"meta_category,omitempty"`
	MetaBody     string `json:"meta_body,omitempty"`

	// Source records who authored the template: "" = owner-authored in the builder,
	// "brain" = drafted by the Growth Brain's campaign loop. OriginCapability is the
	// Brain capability it was drafted for — the reuse key (an approved Brain template
	// for a capability is reused verbatim, skipping the LLM). Both are set once at
	// insert and never rewritten by a later edit (migration 0031).
	Source           string `json:"source,omitempty"`
	OriginCapability string `json:"origin_capability,omitempty"`

	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// Platform template packs (e.g. the pet shop pack) are registered under names
// with PlatformNamePrefix. Owners can't create templates under the prefix, and a
// send by such a key only ever uses a platform-authored UTILITY row.
const (
	PlatformNamePrefix = "ss_"
	SourcePetPack      = "pet_pack"
)

// ErrReservedName: an owner template may not use the platform prefix.
var ErrReservedName = errors.New(`template names starting with "` + PlatformNamePrefix + `" are reserved for SmartSeller — choose another name`)

// IsPlatformName reports whether a template name/key is in the reserved namespace.
func IsPlatformName(name string) bool {
	return strings.HasPrefix(NormalizeTemplateName(name), PlatformNamePrefix)
}

// IsPlatformPack reports whether t is a platform-pack template safe to send by a
// reserved key: authored by the pack, categorised UTILITY by us AND by Meta, and
// — when Meta returned the body — still the body we submitted.
func (t Template) IsPlatformPack() bool {
	return t.Source == SourcePetPack && t.Category == CategoryUtility &&
		strings.EqualFold(t.MetaCategory, CategoryUtility) && (t.MetaBody == "" || t.MetaBody == t.Body)
}

// ErrReservedButton: an owner quick-reply button's text is in a reserved
// payload namespace (Meta echoes the text as the payload when none is set).
var ErrReservedButton = fmt.Errorf("quick-reply button text can't start with a SmartSeller-reserved prefix: %w", outbound.ErrReservedID)

// ValidateOwnerTemplate is ValidateTemplate plus the owner-only rules (the
// reserved platform namespaces: template names, and quick-reply text that would
// come back as a reserved payload).
func ValidateOwnerTemplate(t Template) error {
	if IsPlatformName(t.Name) {
		return ErrReservedName
	}
	for _, b := range t.Buttons {
		if b.Type == ButtonQuickReply && outbound.IsReservedID(b.Text) {
			return ErrReservedButton
		}
	}
	return ValidateTemplate(t)
}

// MetaName is the name the template is registered under at Meta (the local name
// until it has been submitted).
func (t Template) MetaName() string {
	if t.MetaTemplateName != "" {
		return t.MetaTemplateName
	}
	return t.Name
}

// ParameterFree reports whether the template can be sent with body parameters
// alone: no media header, no header {{1}}, no dynamic-URL or copy-code button.
func (t Template) ParameterFree() bool {
	switch t.HeaderFormat {
	case HeaderNone:
	case HeaderText:
		if TemplateVariableCount(t.Header) > 0 {
			return false
		}
	default:
		return false
	}
	for _, b := range t.Buttons {
		if b.Type == ButtonCopyCode || (b.Type == ButtonURL && TemplateVariableCount(b.URL) > 0) {
			return false
		}
	}
	return true
}

var (
	templateVarRe  = regexp.MustCompile(`\{\{\s*(\d+)\s*\}\}`)
	templateNameRe = regexp.MustCompile(`[^a-z0-9_]+`)
)

// NormalizeTemplateName converts a display name to Meta's format: lowercase,
// letters/digits/underscores only, no leading/trailing/repeated "_".
func NormalizeTemplateName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = templateNameRe.ReplaceAllString(s, "_")
	for strings.Contains(s, "__") {
		s = strings.ReplaceAll(s, "__", "_")
	}
	s = strings.Trim(s, "_")
	if len(s) > MaxTemplateName {
		s = s[:MaxTemplateName]
	}
	return s
}

// templateVarIndices returns the distinct {{n}} indices in text, sorted ascending.
func templateVarIndices(text string) []int {
	matches := templateVarRe.FindAllStringSubmatch(text, -1)
	seen := map[int]bool{}
	var idx []int
	for _, m := range matches {
		n, err := strconv.Atoi(m[1])
		if err != nil || seen[n] {
			continue
		}
		seen[n] = true
		idx = append(idx, n)
	}
	sort.Ints(idx)
	return idx
}

// TemplateVariableCount is the number of distinct variables in a body.
func TemplateVariableCount(body string) int { return len(templateVarIndices(body)) }

func validCategory(c string) bool {
	switch c {
	case CategoryMarketing, CategoryUtility, CategoryAuthentication:
		return true
	}
	return false
}

func validHeaderFormat(f string) bool {
	switch f {
	case HeaderNone, HeaderText, HeaderImage, HeaderVideo, HeaderDocument:
		return true
	}
	return false
}

// CleanTemplate normalizes a template for storage (name, defaults, trimmed/bounded
// text). It does NOT validate — call ValidateTemplate for that.
func CleanTemplate(t Template) Template {
	t.Name = NormalizeTemplateName(t.Name)
	if t.Language == "" {
		t.Language = "en"
	}
	if !validCategory(t.Category) {
		t.Category = CategoryMarketing
	}
	if !validHeaderFormat(t.HeaderFormat) {
		t.HeaderFormat = HeaderNone
	}
	t.Header = strings.TrimSpace(t.Header)
	t.HeaderSample = strings.TrimSpace(t.HeaderSample)
	t.HeaderMediaURL = strings.TrimSpace(t.HeaderMediaURL)
	t.Body = strings.TrimSpace(t.Body)
	t.Footer = strings.TrimSpace(t.Footer)
	// Clear header fields that don't apply to the chosen format.
	switch t.HeaderFormat {
	case HeaderNone:
		t.Header, t.HeaderSample, t.HeaderMediaURL = "", "", ""
	case HeaderText:
		t.HeaderMediaURL = ""
	default: // media
		t.Header, t.HeaderSample = "", ""
	}
	for i := range t.Buttons {
		t.Buttons[i].Text = capString(strings.TrimSpace(t.Buttons[i].Text), MaxButtonText)
		t.Buttons[i].URL = strings.TrimSpace(t.Buttons[i].URL)
		t.Buttons[i].PhoneNumber = strings.TrimSpace(t.Buttons[i].PhoneNumber)
		t.Buttons[i].Code = strings.TrimSpace(t.Buttons[i].Code)
	}
	return t
}

// ValidateTemplate enforces Meta's component rules so a submit isn't rejected.
func ValidateTemplate(t Template) error {
	if NormalizeTemplateName(t.Name) == "" {
		return errors.New("a template name is required")
	}
	if !validCategory(t.Category) {
		return errors.New("category must be marketing, utility, or authentication")
	}
	if err := validateHeader(t); err != nil {
		return err
	}
	if err := validateBody(t); err != nil {
		return err
	}
	if len(t.Footer) > MaxFooterText {
		return fmt.Errorf("the footer exceeds %d characters", MaxFooterText)
	}
	if templateVarRe.MatchString(t.Footer) {
		return errors.New("the footer can't contain variables")
	}
	return validateButtons(t.Buttons)
}

func validateHeader(t Template) error {
	switch t.HeaderFormat {
	case HeaderNone:
		return nil
	case HeaderText:
		if t.Header == "" {
			return errors.New("the header text is empty")
		}
		if len([]rune(t.Header)) > MaxHeaderText {
			return fmt.Errorf("the header exceeds %d characters", MaxHeaderText)
		}
		vars := templateVarIndices(t.Header)
		if len(vars) > MaxHeaderVars {
			return errors.New("the header can have at most one variable")
		}
		if len(vars) == 1 && (vars[0] != 1 || strings.TrimSpace(t.HeaderSample) == "") {
			return errors.New("a header variable must be {{1}} with a sample value")
		}
		return nil
	case HeaderImage, HeaderVideo, HeaderDocument:
		if t.HeaderMediaURL == "" {
			return errors.New("upload a sample file for the media header")
		}
		return nil
	default:
		return errors.New("invalid header type")
	}
}

func validateBody(t Template) error {
	body := strings.TrimSpace(t.Body)
	if body == "" {
		return errors.New("the message body is required")
	}
	if len([]rune(body)) > MaxBodyText {
		return fmt.Errorf("the body exceeds %d characters", MaxBodyText)
	}
	// Variables must be sequential {{1}}..{{n}}.
	idx := templateVarIndices(body)
	for i, n := range idx {
		if n != i+1 {
			return errors.New("variables must be numbered {{1}}, {{2}}, … in order with no gaps")
		}
	}
	// Body can't start or end with a variable, and two variables can't be adjacent
	// (Meta rejects these). Check positions of the matches in the trimmed body.
	if locs := templateVarRe.FindAllStringIndex(body, -1); len(locs) > 0 {
		if locs[0][0] == 0 {
			return errors.New("the body can't start with a variable — add text before {{1}}")
		}
		if locs[len(locs)-1][1] == len(body) {
			return errors.New("the body can't end with a variable — add text after the last variable")
		}
		for i := 1; i < len(locs); i++ {
			between := body[locs[i-1][1]:locs[i][0]]
			if strings.TrimSpace(between) == "" {
				return errors.New("two variables can't be next to each other — put text between them")
			}
		}
	}
	if len(t.VariableSamples) != len(idx) {
		return fmt.Errorf("provide a sample value for each of the %d body variable(s)", len(idx))
	}
	for _, s := range t.VariableSamples {
		if strings.TrimSpace(s) == "" {
			return errors.New("every variable needs a non-empty sample value")
		}
	}
	return nil
}

func validateButtons(buttons []TemplateButton) error {
	if len(buttons) == 0 {
		return nil
	}
	if len(buttons) > MaxButtons {
		return fmt.Errorf("a template can have at most %d buttons", MaxButtons)
	}
	var url, phone, copyCode, quick int
	for _, b := range buttons {
		if strings.TrimSpace(b.Text) == "" {
			return errors.New("every button needs a label")
		}
		if len([]rune(b.Text)) > MaxButtonText {
			return fmt.Errorf("button text exceeds %d characters", MaxButtonText)
		}
		switch b.Type {
		case ButtonQuickReply:
			quick++
		case ButtonURL:
			url++
			if b.URL == "" {
				return errors.New("a URL button needs a link")
			}
			if len(b.URL) > MaxButtonURL {
				return fmt.Errorf("a button URL exceeds %d characters", MaxButtonURL)
			}
			vars := templateVarIndices(b.URL)
			if len(vars) > 1 || (len(vars) == 1 && !strings.HasSuffix(strings.TrimSpace(b.URL), "}}")) {
				return errors.New("a URL button may have one variable, only at the end of the link")
			}
			if len(vars) == 1 {
				switch slot, _ := linkPosition(b.URL); slot {
				case linkUnanchored:
					return errors.New(errLinkUnanchored)
				case linkFragment:
					return errors.New(errLinkFragment)
				}
			}
			if len(vars) == 1 && strings.TrimSpace(b.URLExample) == "" {
				return errors.New("a dynamic URL button needs a sample URL")
			}
		case ButtonPhone:
			phone++
			if strings.TrimSpace(b.PhoneNumber) == "" {
				return errors.New("a call button needs a phone number")
			}
		case ButtonCopyCode:
			copyCode++
			if strings.TrimSpace(b.Code) == "" {
				return errors.New("a copy-code button needs a code")
			}
		default:
			return fmt.Errorf("unknown button type %q", b.Type)
		}
	}
	if url > MaxURLButtons {
		return fmt.Errorf("at most %d URL buttons", MaxURLButtons)
	}
	if phone > MaxPhoneButtons {
		return fmt.Errorf("at most %d call button", MaxPhoneButtons)
	}
	if copyCode > MaxCopyCodeButtons {
		return fmt.Errorf("at most %d copy-code button", MaxCopyCodeButtons)
	}
	if quick > MaxQuickReplies {
		return fmt.Errorf("at most %d quick-reply buttons", MaxQuickReplies)
	}
	return nil
}
