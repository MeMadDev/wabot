package bot

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/memaddev/wabot/internal/outbound"
)

// Silenced reports whether the bot ignores inbound messages: the owner turned
// it off (Disabled) or an admin paused it (AdminPaused).
func (c BotConfig) Silenced() bool { return c.Disabled || c.AdminPaused }

// BotConfig is the JSON-friendly, editable representation of a bot used by the
// management API. ID is the folder slug under the bots directory.
type BotConfig struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	PhoneNumberID string `json:"phone_number_id"`
	Model         string `json:"model"`
	Disabled      bool   `json:"disabled"`
	// AdminPaused: a platform admin paused this bot (migration 0067). Independent
	// of Disabled (the owner's own on/off): only the admin pause endpoint sets or
	// clears it, and while set the bot's number can't change and the bot can't be
	// deleted. Read-only over the owner API. See Silenced.
	AdminPaused  bool       `json:"admin_paused,omitempty"`
	SystemPrompt string     `json:"system_prompt"`
	Templates    []Template `json:"templates"`
	// Products carries what AI generation extracted from a site — an OUTPUT the
	// API maps into an import-preview job, never a write path: no save endpoint
	// reads it and Save never persists it (the Products page + import review own
	// all catalogue writes; products live in their own table).
	Products []Product `json:"products,omitempty"`

	// AccessToken is WRITE-ONLY: accepted on Save (the per-bot WhatsApp token,
	// encrypted at rest) and never populated on read, so the secret is never
	// returned by the API. WhatsAppConnected is the read-only flag the UI uses
	// to show "connected" without exposing the token.
	AccessToken       string `json:"access_token,omitempty"`
	WhatsAppConnected bool   `json:"whatsapp_connected"`

	// PublicEnabled exposes the bot's chat over the public link/widget (default
	// false — nothing is public until the owner turns it on).
	PublicEnabled bool `json:"public_enabled"`

	// WhatsAppNumber is the business's dialable WhatsApp number (e.g. "919812345678",
	// digits only, country code first). Unlike PhoneNumberID (Meta's internal id),
	// this builds customer-facing wa.me deep links. Optional.
	WhatsAppNumber string `json:"whatsapp_number"`

	// SelfServe marks a bot whose sales complete on their own (a signup/payment
	// link, e.g. Meera selling SmartSeller plans): the owner-control reply rules
	// ("the team will confirm", "never say available") are skipped. Read-only
	// over the API — set in the DB (migration 0047) or bot.yaml.
	SelfServe bool `json:"self_serve,omitempty"`

	// Vertical is the bot's mode for life ("" = Products mode, "pet_shop" = Pets;
	// same values as workspaces.vertical, migration 0062). Stamped by the server
	// from the active mode when the bot is created and never changed after; the
	// reply path (catalogue, vertical rules) follows it, never the workspace's
	// current mode. Read-only over the API; omitted for Products mode.
	Vertical string `json:"vertical,omitempty"`

	// WorkspaceID is the workspace this bot belongs to. Populated on reads so
	// the admin panel can group bots by workspace/owner. Omitted for user-facing
	// endpoints (the workspace is already known from the JWT context).
	WorkspaceID string `json:"workspace_id,omitempty"`

	// Draft (#7 draft/publish config). These are populated ONLY by GetBotWithDraft
	// — never by scanBot / the registry / the live processor path — so the running
	// bot never sees a draft. HasDraft is true when an unpublished draft exists;
	// DraftSystemPrompt/DraftTemplates carry the pending (un-published) behaviour.
	// Save/SaveInWorkspace never persist these (the draft is written only through
	// SaveBotDraft), so an operational save can't leak a draft into the live pair.
	HasDraft          bool       `json:"has_draft,omitempty"`
	DraftSystemPrompt string     `json:"draft_system_prompt,omitempty"`
	DraftTemplates    []Template `json:"draft_templates,omitempty"`
}

// SendFrom is the number and workspace a staff send from this bot leaves from
// and is metered against, as loaded for the request.
func (c BotConfig) SendFrom() SendFrom {
	return SendFrom{WorkspaceID: c.WorkspaceID, BotID: c.ID, PhoneNumberID: c.PhoneNumberID, AdminPaused: c.AdminPaused}
}

// ErrBotIDTaken: a save named a bot id that exists in another workspace or another
// mode. Nothing was written.
var ErrBotIDTaken = errors.New("this bot id is already used by another bot")

// ErrProductInOtherMode: an external (connector) product with this source key is
// already in the workspace's other mode; it is never rewritten from this mode.
var ErrProductInOtherMode = errors.New("already imported in your other mode")

// Store is the persistence contract the management API depends on. FileStore
// implements it today; PostgresStore (Supabase) also implements the same
// interface, so handlers and wiring don't change.
//
// Workspace-scoped methods (ListByWorkspace, GetInWorkspace, SaveInWorkspace,
// DeleteInWorkspace) are used by regular user routes — every operation is
// filtered to the caller's workspace. Unscoped variants (List, Get, Save,
// Delete) are used by the platform admin panel which sees all data.
//
// FileStore delegates the workspace-scoped variants to the unscoped ones since
// file mode is for local dev where workspace isolation is not enforced.
type Store interface {
	// Workspace-scoped (regular user routes).
	ListByWorkspace(workspaceID, vertical string) ([]BotConfig, error)
	GetInWorkspace(id, workspaceID string) (BotConfig, error)
	SaveInWorkspace(cfg BotConfig, workspaceID string) (BotConfig, error)
	DeleteInWorkspace(id, workspaceID string) error

	// Unscoped (platform admin — sees all data).
	List() ([]BotConfig, error)
	Get(id string) (BotConfig, error)
	Save(cfg BotConfig) (BotConfig, error)
	Delete(id string) error

	// Draft/publish (#7). All workspace-scoped. These touch ONLY the draft columns
	// (SaveBotDraft/DiscardBotDraft) or promote draft→live in one statement
	// (PublishBotDraft); the live processor/registry path never reads a draft.
	// GetBotWithDraft is the ONLY reader of the draft columns — it returns the live
	// config PLUS the draft fields + HasDraft. See draft_store.go.
	SaveBotDraft(id, wsID, systemPrompt string, templates []Template) error
	PublishBotDraft(id, wsID, prompt string, templates []Template) error
	DiscardBotDraft(id, wsID string) error
	GetBotWithDraft(id, wsID string) (BotConfig, error)
}

// FileStore persists bots as folders (bot.yaml + prompt.txt + templates.yaml)
// under a base directory.
type FileStore struct {
	dir string
}

// compile-time check that FileStore satisfies Store.
var _ Store = (*FileStore)(nil)

// NewFileStore returns a store rooted at dir (e.g. "bots").
func NewFileStore(dir string) *FileStore { return &FileStore{dir: dir} }

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

// Slugify turns a name into a safe folder id.
func Slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = slugRe.ReplaceAllString(s, "-")
	return strings.Trim(s, "-")
}

var validID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// List returns all bot configs, sorted by id.
func (s *FileStore) List() ([]BotConfig, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []BotConfig
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		cfg, err := s.Get(e.Name())
		if err != nil {
			return nil, fmt.Errorf("read bot %q: %w", e.Name(), err)
		}
		out = append(out, cfg)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// Get loads a single bot config by id.
func (s *FileStore) Get(id string) (BotConfig, error) {
	if !validID.MatchString(id) {
		return BotConfig{}, fmt.Errorf("invalid bot id %q", id)
	}
	dir := filepath.Join(s.dir, id)

	metaRaw, err := os.ReadFile(filepath.Join(dir, "bot.yaml"))
	if err != nil {
		return BotConfig{}, err
	}
	var meta botMeta
	if err := yaml.Unmarshal(metaRaw, &meta); err != nil {
		return BotConfig{}, fmt.Errorf("parse bot.yaml: %w", err)
	}

	promptRaw, _ := os.ReadFile(filepath.Join(dir, "prompt.txt"))

	cfg := BotConfig{
		ID:            id,
		Name:          meta.Name,
		PhoneNumberID: meta.PhoneNumberID,
		Model:         meta.Model,
		Disabled:      meta.Disabled,
		AdminPaused:   meta.AdminPaused,
		SelfServe:     meta.SelfServe,
		SystemPrompt:  string(promptRaw),
	}

	if tplRaw, err := os.ReadFile(filepath.Join(dir, "templates.yaml")); err == nil {
		var tf templatesFile
		if err := yaml.Unmarshal(tplRaw, &tf); err != nil {
			return BotConfig{}, fmt.Errorf("parse templates.yaml: %w", err)
		}
		cfg.Templates = tf.Templates
	}
	return cfg, nil
}

// validateConfig checks a config is well-formed and resolves its ID. It does
// NOT check phone_number_id uniqueness (that's store-specific). Shared by every
// Store implementation so validation rules can't drift.
func validateConfig(cfg *BotConfig) error {
	if strings.TrimSpace(cfg.Name) == "" {
		return fmt.Errorf("name is required")
	}
	// phone_number_id is optional: a bot can be created and tried in the in-app
	// chat before a WhatsApp number is connected. Uniqueness for connected
	// numbers is enforced per-store (FileStore loop / Postgres partial index).
	if cfg.ID == "" {
		cfg.ID = Slugify(cfg.Name)
	}
	if !validID.MatchString(cfg.ID) {
		return fmt.Errorf("invalid bot id %q (use lowercase letters, digits, hyphens)", cfg.ID)
	}
	return ValidateTemplates(cfg.Templates)
}

// ValidateTemplates checks a template set against the WhatsApp limits — text
// responses must be non-empty; non-text templates must produce a valid outbound
// message. It is the single source of truth shared by Save (validateConfig), the
// registry boot check, and the draft Publish path (#7), so a malformed draft is
// rejected before it can go live.
func ValidateTemplates(templates []Template) error {
	return validateTemplates(templates, outbound.Message.Validate)
}

// CheckReservedIDs refuses any template button or list-row id in a
// platform-reserved namespace (outbound.ErrReservedID) — the one rule a draft
// autosave enforces (an in-progress draft may still be incomplete otherwise).
func CheckReservedIDs(templates []Template) error {
	for _, t := range templates {
		ids := make([]string, 0, len(t.Buttons))
		for _, b := range t.Buttons {
			ids = append(ids, b.ID)
		}
		for _, sec := range t.Sections {
			for _, r := range sec.Rows {
				ids = append(ids, r.ID)
			}
		}
		for _, id := range ids {
			if outbound.IsReservedID(id) {
				return fmt.Errorf("template %q: id %q: %w", t.Name, id, outbound.ErrReservedID)
			}
		}
	}
	return nil
}

// validateTemplates checks every template, judging built messages with check.
func validateTemplates(templates []Template, check func(outbound.Message) error) error {
	for _, t := range templates {
		if t.Type == "" || t.Type == string(outbound.TypeText) {
			if strings.TrimSpace(t.Response) == "" {
				return fmt.Errorf("template %q: text response is empty", t.Name)
			}
			continue
		}
		m, err := t.ToMessage()
		if err != nil {
			return fmt.Errorf("template %q: %w", t.Name, err)
		}
		if err := check(m); err != nil {
			return fmt.Errorf("template %q: %w", t.Name, err)
		}
	}
	return nil
}

// Save validates and writes a bot config, creating the folder if needed. If
// cfg.ID is empty it is derived from the name. It returns the stored config
// (with its resolved ID).
func (s *FileStore) Save(cfg BotConfig) (BotConfig, error) {
	if err := validateConfig(&cfg); err != nil {
		return BotConfig{}, err
	}

	// Reject a connected phone_number_id already used by a different bot. An
	// empty number (no WhatsApp yet) is allowed on any number of bots.
	if strings.TrimSpace(cfg.PhoneNumberID) != "" {
		existing, err := s.List()
		if err != nil {
			return BotConfig{}, err
		}
		for _, e := range existing {
			if e.PhoneNumberID == cfg.PhoneNumberID && e.ID != cfg.ID {
				return BotConfig{}, fmt.Errorf("phone_number_id %q already used by bot %q", cfg.PhoneNumberID, e.ID)
			}
		}
	}

	dir := filepath.Join(s.dir, cfg.ID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return BotConfig{}, err
	}

	meta := botMeta{Name: cfg.Name, PhoneNumberID: cfg.PhoneNumberID, Model: cfg.Model, Disabled: cfg.Disabled, AdminPaused: cfg.AdminPaused, SelfServe: cfg.SelfServe}
	metaRaw, err := yaml.Marshal(meta)
	if err != nil {
		return BotConfig{}, err
	}
	if err := os.WriteFile(filepath.Join(dir, "bot.yaml"), metaRaw, 0o644); err != nil {
		return BotConfig{}, err
	}
	if err := os.WriteFile(filepath.Join(dir, "prompt.txt"), []byte(cfg.SystemPrompt), 0o644); err != nil {
		return BotConfig{}, err
	}
	tplRaw, err := yaml.Marshal(templatesFile{Templates: cfg.Templates})
	if err != nil {
		return BotConfig{}, err
	}
	if err := os.WriteFile(filepath.Join(dir, "templates.yaml"), tplRaw, 0o644); err != nil {
		return BotConfig{}, err
	}

	// File mode has no per-bot token storage (it uses the global token), but never
	// echo a submitted secret back over the API — keep the write-only contract.
	cfg.AccessToken = ""
	return cfg, nil
}

// Delete removes a bot folder.
func (s *FileStore) Delete(id string) error {
	if !validID.MatchString(id) {
		return fmt.Errorf("invalid bot id %q", id)
	}
	return os.RemoveAll(filepath.Join(s.dir, id))
}

// Workspace-scoped methods — FileStore is for local dev only; no real
// workspace isolation is applied (just delegates to the unscoped variants).
// Every file bot is a Products-mode bot (vertical "").

func (s *FileStore) ListByWorkspace(_, vertical string) ([]BotConfig, error) {
	if vertical != VerticalNone {
		return nil, nil
	}
	return s.List()
}
func (s *FileStore) GetInWorkspace(id, _ string) (BotConfig, error) { return s.Get(id) }
func (s *FileStore) SaveInWorkspace(cfg BotConfig, _ string) (BotConfig, error) {
	return s.Save(cfg)
}
func (s *FileStore) DeleteInWorkspace(id, _ string) error { return s.Delete(id) }
