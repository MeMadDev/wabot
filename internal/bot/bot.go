// Package bot loads per-bot configuration from disk (Phase 0) and exposes a
// registry that maps an inbound WhatsApp phone_number_id to its Bot.
package bot

import (
	"fmt"
	"log/slog"
	"strings"
	"sync"

	"github.com/memaddev/wabot/internal/outbound"
)

// TriggerType selects how a template's pattern is matched against inbound text.
type TriggerType string

const (
	TriggerExact   TriggerType = "exact"   // full message equals pattern (case-insensitive)
	TriggerKeyword TriggerType = "keyword" // message contains pattern as a word
	TriggerRegex   TriggerType = "regex"   // pattern is a Go regular expression
)

// ButtonSpec / RowSpec / SectionSpec mirror the interactive structures in
// templates.yaml.
type ButtonSpec struct {
	ID    string `yaml:"id" json:"id"`
	Title string `yaml:"title" json:"title"`
}

type RowSpec struct {
	ID          string `yaml:"id" json:"id"`
	Title       string `yaml:"title" json:"title"`
	Description string `yaml:"description" json:"description"`
}

type SectionSpec struct {
	Title string    `yaml:"title" json:"title"`
	Rows  []RowSpec `yaml:"rows" json:"rows"`
}

// Template is a canned reply with a trigger. Type selects which outbound
// message kind it produces (defaults to text).
type Template struct {
	Name     string      `yaml:"name" json:"name"`
	Trigger  TriggerType `yaml:"trigger" json:"trigger"`
	Pattern  string      `yaml:"pattern" json:"pattern"`
	Priority int         `yaml:"priority" json:"priority"` // higher wins when multiple match
	// Description tells the AI when to use this template (AI-judged selection),
	// so you don't need keyword/regex triggers for it.
	Description string `yaml:"description" json:"description,omitempty"`

	Type string `yaml:"type" json:"type"` // text|image|buttons|list (default text)

	// text
	Response string `yaml:"response" json:"response,omitempty"`
	// image
	Image   string `yaml:"image" json:"image,omitempty"`
	Caption string `yaml:"caption" json:"caption,omitempty"`
	// interactive (buttons/list)
	Body     string        `yaml:"body" json:"body,omitempty"`
	CTA      string        `yaml:"cta" json:"cta,omitempty"`
	Buttons  []ButtonSpec  `yaml:"buttons" json:"buttons,omitempty"`
	Sections []SectionSpec `yaml:"sections" json:"sections,omitempty"`
}

// ToMessage converts a template into a typed outbound message.
func (t Template) ToMessage() (outbound.Message, error) {
	switch t.Type {
	case "", string(outbound.TypeText):
		return outbound.Text(t.Response), nil
	case string(outbound.TypeImage):
		return outbound.Image(t.Image, t.Caption), nil
	case string(outbound.TypeButtons):
		btns := make([]outbound.Button, len(t.Buttons))
		for i, b := range t.Buttons {
			btns[i] = outbound.Button{ID: b.ID, Title: b.Title}
		}
		m := outbound.Message{Type: outbound.TypeButtons, BodyText: t.Body, Buttons: btns}
		outbound.UniqueTitles(&m)
		return m, nil
	case string(outbound.TypeList):
		secs := make([]outbound.Section, len(t.Sections))
		for i, s := range t.Sections {
			rows := make([]outbound.Row, len(s.Rows))
			for j, r := range s.Rows {
				rows[j] = outbound.Row{ID: r.ID, Title: r.Title, Description: r.Description}
			}
			secs[i] = outbound.Section{Title: s.Title, Rows: rows}
		}
		m := outbound.Message{Type: outbound.TypeList, BodyText: t.Body, ListCTA: t.CTA, Sections: secs}
		outbound.UniqueTitles(&m)
		return m, nil
	default:
		return outbound.Message{}, fmt.Errorf("template %q: unknown type %q", t.Name, t.Type)
	}
}

// findTemplate returns the template with the given name, or nil.
func (b *Bot) findTemplate(name string) *Template {
	for i := range b.Templates {
		if b.Templates[i].Name == name {
			return &b.Templates[i]
		}
	}
	return nil
}

// templateCatalog describes the bot's templates so the AI can pick one by name
// (AI-judged selection — no regex/priority needed). Returns "" if none have a
// description.
func (b *Bot) templateCatalog() string {
	var lines []string
	for _, t := range b.Templates {
		if strings.TrimSpace(t.Description) == "" {
			continue
		}
		lines = append(lines, fmt.Sprintf("- %q: %s", t.Name, t.Description))
	}
	if len(lines) == 0 {
		return ""
	}
	return "\n\nAVAILABLE TEMPLATES (send one with {\"type\":\"template\",\"name\":\"...\"} when its situation matches; the wording is fixed so prices stay exact):\n" + strings.Join(lines, "\n")
}

// expandTemplates replaces TypeTemplate placeholders with the named template's
// actual content (server-substituted, so wording/prices never drift). Unknown
// or invalid templates are dropped.
func (b *Bot) expandTemplates(msgs []outbound.Message, log *slog.Logger) []outbound.Message {
	out := make([]outbound.Message, 0, len(msgs))
	for _, m := range msgs {
		if m.Type != outbound.TypeTemplate {
			out = append(out, m)
			continue
		}
		t := b.findTemplate(m.TemplateName)
		if t == nil {
			log.Warn("ai referenced unknown template", "name", m.TemplateName, "bot", b.Name)
			continue
		}
		tm, err := t.ToMessage()
		if err != nil || tm.Validate() != nil {
			log.Warn("template expand invalid", "name", m.TemplateName, "bot", b.Name)
			continue
		}
		out = append(out, tm)
	}
	return out
}

// Bot is a single configured assistant bound to one WhatsApp number.
type Bot struct {
	ID            string // slug (used to key stored messages)
	Name          string
	PhoneNumberID string
	Model         string // optional per-bot model override (advisory; Phase 0 uses global)
	Disabled      bool   // the owner turned the bot off
	AdminPaused   bool   // a platform admin paused the bot (independent of Disabled)

	SystemPrompt  string     // loaded from prompt.txt
	Templates     []Template // loaded from templates.yaml
	PublicEnabled bool       // bot answers the public link/widget when true
	WorkspaceID   string     // owning workspace; the catalogue is read by this (Phase F.5)
	SelfServe     bool       // skips the owner-control reply rules (see BotConfig.SelfServe)
	Vertical      string     // the bot's mode: its catalogue and vertical reply rules (see BotConfig.Vertical)
}

// Silenced reports whether the bot ignores inbound messages: the owner turned
// it off or an admin paused it.
func (b *Bot) Silenced() bool { return b.Disabled || b.AdminPaused }

// botMeta mirrors bot.yaml. Disabled defaults to false (active) when omitted.
type botMeta struct {
	Name          string `yaml:"name"`
	PhoneNumberID string `yaml:"phone_number_id"`
	Model         string `yaml:"model"`
	Disabled      bool   `yaml:"disabled,omitempty"`
	AdminPaused   bool   `yaml:"admin_paused,omitempty"`
	SelfServe     bool   `yaml:"self_serve,omitempty"`
}

type templatesFile struct {
	Templates []Template `yaml:"templates"`
}

// ToBot converts a stored config into a runtime Bot. Exported for channels that
// resolve a bot outside the registry (e.g. the Instagram webhook, which routes by
// workspace rather than phone_number_id and may run before a registry reload).
func (c BotConfig) ToBot() *Bot { return c.toBot() }

// toBot converts a stored config into a runtime Bot.
func (c BotConfig) toBot() *Bot {
	return &Bot{
		ID:            c.ID,
		Name:          c.Name,
		PhoneNumberID: c.PhoneNumberID,
		Model:         c.Model,
		Disabled:      c.Disabled,
		AdminPaused:   c.AdminPaused,
		SystemPrompt:  c.SystemPrompt,
		Templates:     c.Templates,
		PublicEnabled: c.PublicEnabled,
		WorkspaceID:   c.WorkspaceID,
		SelfServe:     c.SelfServe,
		Vertical:      c.Vertical,
	}
}

// Registry indexes bots two ways: by phone_number_id (the WhatsApp webhook's
// routing key, only for bots that have connected a number) and by bot ID (used
// by the in-app test chat and other non-WhatsApp channels). It is safe for
// concurrent use: the webhook processor reads it while the management API
// reloads it after edits.
type Registry struct {
	store     Store
	mu        sync.RWMutex
	byPhoneID map[string]*Bot
	byBotID   map[string]*Bot
}

// Lookup returns the bot bound to a phone_number_id, or nil. Used by the
// WhatsApp webhook to route an inbound message to the right bot.
func (r *Registry) Lookup(phoneNumberID string) *Bot {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.byPhoneID[phoneNumberID]
}

// ByID returns the bot with the given id, or nil. Used by channels that address
// a bot directly (the authed in-app test chat; later the public link/widget),
// independent of whether a WhatsApp number is connected.
func (r *Registry) ByID(botID string) *Bot {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.byBotID[botID]
}

// Bots returns all loaded bots (every bot, whether or not it has a number).
func (r *Registry) Bots() []*Bot {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*Bot, 0, len(r.byBotID))
	for _, b := range r.byBotID {
		out = append(out, b)
	}
	return out
}

// Reload rebuilds the registry from the store and atomically swaps it in. The
// management API calls this after a create/update/delete so the running webhook
// picks up changes without a restart.
func (r *Registry) Reload() error {
	byPhone, byID, err := buildRegistry(r.store)
	if err != nil {
		return err
	}
	r.mu.Lock()
	r.byPhoneID = byPhone
	r.byBotID = byID
	r.mu.Unlock()
	return nil
}

// LoadRegistry builds a registry from a store. An empty store is allowed (the
// UI can create the first bot); only malformed config is an error.
func LoadRegistry(store Store) (*Registry, error) {
	byPhone, byID, err := buildRegistry(store)
	if err != nil {
		return nil, err
	}
	return &Registry{store: store, byPhoneID: byPhone, byBotID: byID}, nil
}

// buildRegistry returns the phone_number_id and bot-id indexes. A bot WITHOUT a
// phone_number_id is valid (it just isn't reachable over WhatsApp yet) — it is
// indexed by ID only and skipped from the phone map, so creating a number-less
// bot never breaks WhatsApp routing for the bots that do have one.
func buildRegistry(store Store) (byPhoneID, byBotID map[string]*Bot, err error) {
	configs, err := store.List()
	if err != nil {
		return nil, nil, err
	}
	byPhoneID = make(map[string]*Bot)
	byBotID = make(map[string]*Bot)
	for _, c := range configs {
		// Validate templates up front (single source: the same ValidateTemplates
		// that Save and Publish run) so config errors surface at boot, not
		// mid-conversation. A bad row is SKIPPED and logged at Error — NEVER fatal:
		// one misconfigured bot must not abort LoadRegistry and take the whole
		// multi-tenant fleet offline. The offending bot is simply absent (offline)
		// until fixed; every valid bot still loads. Boot judges the WhatsApp limits
		// only: a template that merely uses a platform-reserved button id is not
		// worth taking a live bot offline for — it loads with a warning, and
		// expandTemplates drops that template on every reply.
		if err := validateTemplates(c.Templates, outbound.Message.ValidateLimits); err != nil {
			slog.Error("skipping bot with invalid template config", "bot", c.ID, "error", err)
			continue
		}
		if err := ValidateTemplates(c.Templates); err != nil {
			slog.Warn("bot template uses a reserved button id; that template is never sent", "bot", c.ID, "error", err)
		}
		b := c.toBot()
		byBotID[c.ID] = b
		// Only bots with a connected number participate in WhatsApp routing, and
		// that number must be unique (one number = one bot).
		if c.PhoneNumberID == "" {
			continue
		}
		if existing := byPhoneID[c.PhoneNumberID]; existing != nil {
			return nil, nil, fmt.Errorf("bot %q: phone_number_id %q already used by bot %q", c.ID, c.PhoneNumberID, existing.Name)
		}
		byPhoneID[c.PhoneNumberID] = b
	}
	return byPhoneID, byBotID, nil
}
