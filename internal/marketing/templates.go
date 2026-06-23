package marketing

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// WhatsApp template component limits (Cloud API). Bodies/headers/footers over
// these are rejected by Meta, so we validate before submit.
const (
	MaxTemplateBody    = 1024
	MaxTemplateHeader  = 60
	MaxTemplateFooter  = 60
	MaxTemplateNameLen = 200
	MaxTemplateButtons = 3
)

// Template approval status — mirrors Meta's lifecycle. A template can only be sent
// once Approved.
const (
	TemplateDraft    = "draft"    // created here, not yet submitted to Meta
	TemplatePending  = "pending"  // submitted, awaiting Meta review
	TemplateApproved = "approved" // usable in campaigns
	TemplateRejected = "rejected" // Meta declined (see MetaRejectReason)
)

// Template categories — Meta prices/permits these differently (see MARKETING_PLAN §1).
const (
	CategoryMarketing      = "marketing"
	CategoryUtility        = "utility"
	CategoryAuthentication = "authentication"
)

// TemplateButton is an optional call-to-action on a template.
type TemplateButton struct {
	Type string `json:"type"`          // quick_reply | url
	Text string `json:"text"`          // button label
	URL  string `json:"url,omitempty"` // url buttons only
}

// Template is a WhatsApp message template (HSM). Body carries {{1}},{{2}} variable
// placeholders filled per-recipient at send time; VariableSamples are the example
// values Meta requires when submitting for approval.
type Template struct {
	ID               string           `json:"id"`
	WorkspaceID      string           `json:"workspace_id"`
	Name             string           `json:"name"`     // Meta name ([a-z0-9_])
	Category         string           `json:"category"` // marketing|utility|authentication
	Language         string           `json:"language"` // e.g. "en", "en_US"
	Header           string           `json:"header,omitempty"`
	Body             string           `json:"body"`
	Footer           string           `json:"footer,omitempty"`
	Buttons          []TemplateButton `json:"buttons,omitempty"`
	VariableSamples  []string         `json:"variable_samples,omitempty"`
	MetaTemplateName string           `json:"meta_template_name,omitempty"`
	MetaStatus       string           `json:"meta_status"`
	MetaRejectReason string           `json:"meta_reject_reason,omitempty"`
	CreatedAt        string           `json:"created_at"`
	UpdatedAt        string           `json:"updated_at"`
}

var (
	templateVarRe  = regexp.MustCompile(`\{\{\s*(\d+)\s*\}\}`)
	templateNameRe = regexp.MustCompile(`[^a-z0-9_]+`)
)

// NormalizeTemplateName converts a display name to Meta's required format:
// lowercase, letters/digits/underscores only, no leading/trailing/repeated "_".
//
//	"Diwali Offer 2026!" -> "diwali_offer_2026"
func NormalizeTemplateName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = templateNameRe.ReplaceAllString(s, "_")
	for strings.Contains(s, "__") {
		s = strings.ReplaceAll(s, "__", "_")
	}
	s = strings.Trim(s, "_")
	if len(s) > MaxTemplateNameLen {
		s = s[:MaxTemplateNameLen]
	}
	return s
}

// templateVarIndices returns the distinct {{n}} indices in body, sorted ascending.
func templateVarIndices(body string) []int {
	matches := templateVarRe.FindAllStringSubmatch(body, -1)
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

// validCategory reports whether c is a Meta template category.
func validCategory(c string) bool {
	switch c {
	case CategoryMarketing, CategoryUtility, CategoryAuthentication:
		return true
	}
	return false
}

// CleanTemplate normalizes a template for storage (name, language/category
// defaults, trimmed/bounded text). It does NOT validate — call ValidateTemplate
// for that (so the API can return a precise error).
func CleanTemplate(t Template) Template {
	t.Name = NormalizeTemplateName(t.Name)
	if t.Language == "" {
		t.Language = "en"
	}
	if !validCategory(t.Category) {
		t.Category = CategoryMarketing
	}
	t.Header = capString(strings.TrimSpace(t.Header), MaxTemplateHeader)
	t.Body = strings.TrimSpace(t.Body)
	t.Footer = capString(strings.TrimSpace(t.Footer), MaxTemplateFooter)
	if len(t.Buttons) > MaxTemplateButtons {
		t.Buttons = t.Buttons[:MaxTemplateButtons]
	}
	return t
}

// ValidateTemplate checks a (cleaned) template is submittable: name + body present
// and within limits, category valid, variables numbered {{1}}..{{n}} with no gaps,
// and one sample value per variable (Meta requires samples to approve).
func ValidateTemplate(t Template) error {
	if NormalizeTemplateName(t.Name) == "" {
		return errors.New("a template name is required")
	}
	if !validCategory(t.Category) {
		return errors.New("category must be marketing, utility, or authentication")
	}
	body := strings.TrimSpace(t.Body)
	if body == "" {
		return errors.New("the message body is required")
	}
	if len(body) > MaxTemplateBody {
		return fmt.Errorf("the body exceeds %d characters", MaxTemplateBody)
	}
	idx := templateVarIndices(body)
	for i, n := range idx {
		if n != i+1 {
			return errors.New("variables must be numbered {{1}}, {{2}}, … in order with no gaps")
		}
	}
	if len(t.VariableSamples) != len(idx) {
		return fmt.Errorf("provide a sample value for each of the %d variable(s)", len(idx))
	}
	return nil
}
