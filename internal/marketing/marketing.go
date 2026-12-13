// Package marketing is the Marketing pillar: it lets a seller send WhatsApp
// template (HSM) messages to a list of contacts — transactional nudges and
// promotional broadcasts — the one way to message someone outside the 24-hour
// session window (see MARKETING_PLAN.md).
//
// It is a leaf package (like internal/website, internal/payment, internal/
// reputation): it imports no `bot`, so the storage layer (bot.PostgresStore) can
// implement marketing.Store without an import cycle. This M0 slice covers the
// contact audience + opt-in; templates and campaigns land in later files.
package marketing

import (
	"errors"
	"sort"
	"strings"
)

// ErrOptOutLocked: the contact opted out of WhatsApp themselves (a typed STOP);
// staff can't delete that record (editing it keeps the opt-out).
var ErrOptOutLocked = errors.New("this contact opted out on WhatsApp themselves — their opt-out can't be removed")

// Caps keep stored text bounded.
const (
	MaxName       = 120
	MaxTag        = 40
	MaxTags       = 20
	MaxImportRows = 50000 // a single CSV import is capped to protect memory + DB
	MaxAttrKey    = 60
	MaxAttrValue  = 500
	MaxAttrPerRow = 30
)

// OptInStatus is a contact's marketing consent. Campaigns send ONLY to OptedIn —
// opt-in is mandatory for WhatsApp marketing (Meta quality rating). Imports start
// Unknown unless the seller attests consent; "reply STOP" flips a contact to
// OptedOut (handled later, in the inbound path).
type OptInStatus string

const (
	OptInUnknown OptInStatus = "unknown"
	OptedIn      OptInStatus = "opted_in"
	OptedOut     OptInStatus = "opted_out"
)

// Valid reports whether s is a recognised opt-in status.
func (s OptInStatus) Valid() bool {
	switch s {
	case OptInUnknown, OptedIn, OptedOut:
		return true
	}
	return false
}

// Opt-in sources (provenance of the consent / how the contact entered the list).
const (
	SourceImport     = "import"
	SourceStorefront = "storefront"
	SourceWhatsApp   = "whatsapp"
	SourceManual     = "manual"
)

// Contact is one phone number in a workspace's marketing audience. Distinct from
// a storefront `customer` (a login account): a contact is just a number + consent
// + arbitrary attributes (CSV columns) used to fill template variables. On a save
// of an existing phone, nil Tags keeps the stored tags and a non-nil slice (even
// empty) replaces them; a CSV import only ever adds tags. A blank Name keeps the
// stored name unless ClearName is set. Attributes merge: the keys in
// RemoveAttributes are deleted, a sent value wins, a stored key is kept, and new
// keys only fill the slots left under MaxAttrPerRow.
//
// Where more than MaxAttrPerRow attributes compete, the cut is deterministic: a
// CSV import reads only the first MaxAttrPerRow detail columns, in column order
// (ReadContactsCSV); everywhere else (a save, new keys onto stored ones) the
// first keys in byte-sorted order win (Go's
// sort.Strings, SQL `collate "C"`).
type Contact struct {
	ID              string            `json:"id"`
	WorkspaceID     string            `json:"workspace_id"`
	Phone           string            `json:"phone"` // normalized digits, E.164 without '+'
	Name            string            `json:"name"`
	OptInStatus     OptInStatus       `json:"opt_in_status"`
	OptInSource     string            `json:"opt_in_source"`
	Tags            []string          `json:"tags"`
	Attributes      map[string]string `json:"attributes"` // CSV columns → template variables
	LastContactedAt string            `json:"last_contacted_at,omitempty"`
	CreatedAt       string            `json:"created_at"`
	UpdatedAt       string            `json:"updated_at"`
	// RemoveAttributes are attribute keys a save deletes (a JSON null).
	RemoveAttributes []string `json:"-"`
	// ClearName empties the stored name (a save's JSON null name).
	ClearName bool `json:"-"`
}

// ImportResult summarises a CSV import: how many contacts were newly added vs.
// updated (matched an existing phone), how many rows were skipped, and warnings
// (file-level notices, then one line per skipped row).
type ImportResult struct {
	Added    int      `json:"added"`
	Updated  int      `json:"updated"`
	Skipped  int      `json:"skipped"`
	Warnings []string `json:"warnings,omitempty"`
	// FullContacts existing contacts lost FullDetails new details in total
	// because they already had MaxAttrPerRow (set by the store, see FullNotice).
	FullContacts int `json:"-"`
	FullDetails  int `json:"-"`
}

// ContactLookup finds the mode's contact for one normalized phone: an exact
// match, returned as a list of 0 or 1 in the ListMarketingContacts shape.
type ContactLookup interface {
	FindMarketingContact(wsID, vertical, phone string) ([]Contact, error)
}

// Store is the marketing persistence surface (Postgres). Methods are pillar-named
// so bot.PostgresStore can implement several stores without collisions. All are
// workspace-scoped — a workspace never sees another's contacts.
type Store interface {
	// Every method takes the mode (vertical: "" = Products, "pet_shop" = Pets).
	// A contact row is per workspace; which mode it shows in is its customer's
	// mode membership, and its opt_in_status reads opted_out when the customer
	// STOPped that mode.

	// ListMarketingContacts returns the mode's contacts, newest first.
	ListMarketingContacts(wsID, vertical string) ([]Contact, error)
	// UpsertMarketingContact inserts or (on a matching workspace+phone) merges
	// (see Contact) a single contact and tags its customer with the mode,
	// returning the stored row. Phone must already be normalized. It is the
	// owner's own edit: a sent or cleared name also becomes the name on the
	// customer's profile (an import only fills an empty profile name).
	UpsertMarketingContact(wsID, vertical string, c Contact) (Contact, error)
	// DeleteMarketingContact removes one contact of the mode by id;
	// ErrOptOutLocked for a customer's own WhatsApp STOP.
	DeleteMarketingContact(wsID, vertical, id string) error
	// ImportMarketingContacts upserts a batch (CSV import) into the mode; existing
	// phones are merged (see Contact), new ones added. Returns the add/update/skip counts.
	ImportMarketingContacts(wsID, vertical string, contacts []Contact) (ImportResult, error)

	// ── Templates (M1) ──────────────────────────────────────────────────────
	ListMarketingTemplates(wsID, vertical string) ([]Template, error)
	// GetMarketingTemplate: another mode's template is "template not found".
	GetMarketingTemplate(wsID, vertical, id string) (Template, error)
	// ReuseBrainTemplate returns the newest Meta-approved template the Brain drafted
	// for a capability (origin_capability, migration 0031) — the reuse key that lets a
	// repeat campaign skip the drafting LLM. ok=false (no error) when none exists.
	// The Brain is Products-mode only, so it reads Products templates only.
	ReuseBrainTemplate(wsID, capabilityID string) (Template, bool, error)
	// SaveMarketingTemplate inserts (empty id, stamped with the mode) or updates
	// one of the mode's templates, returning it.
	SaveMarketingTemplate(wsID, vertical string, t Template) (Template, error)
	DeleteMarketingTemplate(wsID, vertical, id string) error
	// SetMarketingTemplateMeta records the Meta registration + review state after a
	// submit or a status sync.
	SetMarketingTemplateMeta(wsID, id, metaName, status, reason string) error
	// SetMarketingTemplateFacts records Meta's category and body for a template
	// ("" leaves that fact unchanged).
	SetMarketingTemplateFacts(wsID, id, category, body string) error
}

// Connection resolves a workspace's WhatsApp sending credentials (from its
// connected bot) and lets the owner attach the WABA id needed to manage templates.
// Kept separate from Store because MarketingCreds returns a DECRYPTED token — a
// narrow, internal-only surface that must never be serialized to a client.
type Connection interface {
	// MarketingCreds returns the connected number of one mode of the workspace
	// (vertical: "" = Products, "pet_shop" = Pets): phone_number_id, decrypted
	// access token (may be "" → caller falls back to the global token), and WABA
	// id. ok=false when that mode has no WhatsApp number connected; never another
	// mode's number.
	MarketingCreds(wsID, vertical string) (phoneNumberID, token, wabaID string, ok bool)
	// SetMarketingWABA attaches the WhatsApp Business Account id to the workspace's
	// connected bot (needed before templates can be submitted to Meta).
	SetMarketingWABA(wsID, vertical, wabaID string) error
}

// NormalizePhone reduces a raw phone string to WhatsApp's wire format: digits
// only, full international, no '+'. Defaults bare 10-digit and 0-prefixed numbers
// to India (the target market). Returns "" when the input can't be a real number
// — callers MUST treat "" as invalid and skip the row (never send to it).
//
//	"98765 43210"      -> "919876543210"   (bare Indian mobile)
//	"098765 43210"     -> "919876543210"   (0 + 10-digit)
//	"+91 98765 43210"  -> "919876543210"   (already international)
//	"00971501234567"   -> "971501234567"   (intl access code stripped)
//	"123"              -> ""               (too short)
func NormalizePhone(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			b.WriteByte(byte(r))
		}
	}
	d := b.String()
	d = strings.TrimPrefix(d, "00") // international access code (00 -> +)
	switch {
	case len(d) == 10 && strings.IndexByte("6789", d[0]) >= 0:
		return "91" + d // bare Indian mobile
	case len(d) == 11 && d[0] == '0':
		return "91" + d[1:] // 0 + 10-digit local
	case len(d) == 13 && strings.HasPrefix(d, "910") && strings.IndexByte("6789", d[3]) >= 0:
		return "91" + d[3:] // +91 0 98765 43210: trunk 0 kept after the country code
	case len(d) == 12 && strings.HasPrefix(d, "91"):
		return d // already 91XXXXXXXXXX
	case len(d) >= 8 && len(d) <= 15:
		return d // some other international number — keep the digits
	default:
		return "" // too short / too long to be a real number
	}
}

// CleanContact normalizes a contact for storage: trims/caps name, normalizes the
// phone, defaults an invalid opt-in status to Unknown (which never lowers a stored
// status), and bounds tags/attributes.
// Returns ok=false when the phone is unusable (the contact must be skipped).
func CleanContact(c Contact) (Contact, bool) {
	c.Phone = NormalizePhone(c.Phone)
	if c.Phone == "" {
		return Contact{}, false
	}
	c.Name = capString(strings.TrimSpace(c.Name), MaxName)
	if !c.OptInStatus.Valid() {
		c.OptInStatus = OptInUnknown
	}
	c.Tags = boundTags(c.Tags)
	c.Attributes = boundAttrs(c.Attributes)
	c.RemoveAttributes = boundAttrKeys(c.RemoveAttributes)
	return c, true
}

// boundAttrs cleans attributes (see cleanAttr) and keeps at most MaxAttrPerRow,
// cut in sorted key order (see Contact).
func boundAttrs(in map[string]string) map[string]string {
	keys := make([]string, 0, len(in))
	for k := range in {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make(map[string]string, min(len(in), MaxAttrPerRow))
	for _, k := range keys {
		if len(out) >= MaxAttrPerRow {
			break
		}
		if ck, cv, ok := cleanAttr(k, in[k]); ok {
			out[ck] = cv
		}
	}
	return out
}

// cleanAttr trims and caps one attribute; ok is false when key or value is blank.
func cleanAttr(k, v string) (string, string, bool) {
	k = capString(strings.TrimSpace(k), MaxAttrKey)
	v = capString(strings.TrimSpace(v), MaxAttrValue)
	return k, v, k != "" && v != ""
}

// boundAttrKeys trims and caps attribute keys, dropping blanks.
func boundAttrKeys(in []string) []string {
	var out []string
	for _, k := range in {
		if k = capString(strings.TrimSpace(k), MaxAttrKey); k != "" {
			out = append(out, k)
		}
	}
	return out
}

func capString(s string, max int) string {
	if len(s) <= max {
		return s
	}
	// rune-safe trim so we never cut a multibyte character in half.
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}
