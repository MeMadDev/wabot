package bot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jackc/pgx/v5"
)

// #7 draft/publish config — a bot's behaviour prompt + templates become draftable.
// Editing auto-saves to a DRAFT; the live/running bot keeps using the PUBLISHED
// system_prompt/templates until Publish (draft→live) or Discard.
//
// LIVE-SAFETY INVARIANT: the draft columns (bots.draft_system_prompt,
// bots.draft_templates) are read ONLY by GetBotWithDraft below. scanBot, List,
// ListByWorkspace, GetInWorkspace, buildRegistry, toBot, and the processor read
// path stay byte-identical in which columns they read (published only), so the
// running bot can never see a draft. Mirrors website_store.go's draft/publish split.

// draftScope scopes a draft statement to ($1 id, $2 workspace). An EMPTY $2 means
// "unscoped" — the dev / no-auth path, mirroring requireBotInWorkspace's fallback.
// The workspace is compared AS TEXT so Postgres never infers $2 as uuid and tries
// to cast "" to uuid (which would 500). In production requireWorkspace always
// resolves a real workspace id, so every authed call is genuinely scoped.
const draftScope = `id=$1 and ($2 = '' or workspace_id::text = $2)`

// ── PostgresStore (production) ────────────────────────────────────────────────

// SaveBotDraft writes the working prompt+templates into the DRAFT columns only
// (the live pair is untouched). Workspace-scoped: a row in another workspace is
// never written (0 rows → ErrNotFound). No Registry.Reload — a draft is invisible
// to the live webhook until Publish.
func (s *PostgresStore) SaveBotDraft(id, wsID, systemPrompt string, templates []Template) error {
	if !validID.MatchString(id) {
		return fmt.Errorf("invalid bot id %q", id)
	}
	tpl, err := json.Marshal(templates)
	if err != nil {
		return err
	}
	tag, err := s.pool.Exec(context.Background(),
		`update bots set draft_system_prompt=$3, draft_templates=$4 where `+draftScope,
		id, wsID, systemPrompt, tpl)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound // not in this workspace → fail closed
	}
	return nil
}

// PublishBotDraft writes the caller's already-VALIDATED prompt+templates into the
// live pair and clears the draft, in one statement. It deliberately does NOT
// COALESCE from draft_templates: promoting the exact validated value (not "whatever
// the draft column holds now") closes a TOCTOU race where a concurrent PUT /draft
// could land an unvalidated template in the live column. The caller calls
// Registry.Reload AFTER this returns.
func (s *PostgresStore) PublishBotDraft(id, wsID, prompt string, templates []Template) error {
	if !validID.MatchString(id) {
		return fmt.Errorf("invalid bot id %q", id)
	}
	tpl, err := json.Marshal(templates)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(context.Background(),
		`update bots set
		   system_prompt       = $3,
		   templates           = $4,
		   draft_system_prompt = null,
		   draft_templates     = null
		 where `+draftScope, id, wsID, prompt, tpl)
	return err
}

// DiscardBotDraft clears the draft columns (idempotent — a no-draft discard is a
// no-op). The live pair is untouched.
func (s *PostgresStore) DiscardBotDraft(id, wsID string) error {
	if !validID.MatchString(id) {
		return fmt.Errorf("invalid bot id %q", id)
	}
	_, err := s.pool.Exec(context.Background(),
		`update bots set draft_system_prompt=null, draft_templates=null where `+draftScope,
		id, wsID)
	return err
}

// GetBotWithDraft returns the LIVE (published) BotConfig plus the draft
// prompt/templates + HasDraft. This is the ONLY reader of the draft columns — it
// deliberately does NOT reuse scanBot (which reads the published columns only), so
// the live registry/list SELECTs never gain a draft column.
func (s *PostgresStore) GetBotWithDraft(id, wsID string) (BotConfig, error) {
	if !validID.MatchString(id) {
		return BotConfig{}, fmt.Errorf("invalid bot id %q", id)
	}
	row := s.pool.QueryRow(context.Background(),
		`select id,name,coalesce(phone_number_id,''),model,disabled,system_prompt,templates,
		        (access_token is not null or phone_number_id is not null),public_enabled,
		        coalesce(whatsapp_number,''),coalesce(workspace_id::text,''),self_serve,
		        draft_system_prompt,draft_templates,(draft_system_prompt is not null),vertical,admin_paused
		 from bots where `+draftScope, id, wsID)

	var cfg BotConfig
	var tpl, draftTpl []byte
	var draftPrompt *string
	if err := row.Scan(&cfg.ID, &cfg.Name, &cfg.PhoneNumberID, &cfg.Model, &cfg.Disabled,
		&cfg.SystemPrompt, &tpl, &cfg.WhatsAppConnected, &cfg.PublicEnabled, &cfg.WhatsAppNumber,
		&cfg.WorkspaceID, &cfg.SelfServe, &draftPrompt, &draftTpl, &cfg.HasDraft, &cfg.Vertical, &cfg.AdminPaused); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return BotConfig{}, fmt.Errorf("bot %q not found", id)
		}
		return BotConfig{}, err
	}
	if len(tpl) > 0 {
		if err := json.Unmarshal(tpl, &cfg.Templates); err != nil {
			return BotConfig{}, fmt.Errorf("decode templates for %q: %w", cfg.ID, err)
		}
	}
	if draftPrompt != nil {
		cfg.DraftSystemPrompt = *draftPrompt
	}
	if len(draftTpl) > 0 && string(draftTpl) != "null" {
		if err := json.Unmarshal(draftTpl, &cfg.DraftTemplates); err != nil {
			return BotConfig{}, fmt.Errorf("decode draft templates for %q: %w", cfg.ID, err)
		}
	}
	return cfg, nil
}

// ── FileStore (local dev) ─────────────────────────────────────────────────────
//
// File mode has no workspace isolation, so the wsID is ignored (parity with the
// other FileStore workspace-scoped methods). The draft lives in draft.json beside
// the bot's prompt.txt/templates.yaml so dev editing works end-to-end.

// fileDraft is the on-disk shape of a bot's unpublished draft (file mode only).
type fileDraft struct {
	SystemPrompt string     `json:"system_prompt"`
	Templates    []Template `json:"templates"`
}

func (s *FileStore) draftPath(id string) string {
	return filepath.Join(s.dir, id, "draft.json")
}

func (s *FileStore) SaveBotDraft(id, _, systemPrompt string, templates []Template) error {
	if !validID.MatchString(id) {
		return fmt.Errorf("invalid bot id %q", id)
	}
	raw, err := json.Marshal(fileDraft{SystemPrompt: systemPrompt, Templates: templates})
	if err != nil {
		return err
	}
	return os.WriteFile(s.draftPath(id), raw, 0o644)
}

func (s *FileStore) PublishBotDraft(id, wsID, prompt string, templates []Template) error {
	cfg, err := s.Get(id)
	if err != nil {
		return err
	}
	// Promote the caller's validated values (not whatever draft.json holds now).
	cfg.SystemPrompt = prompt
	cfg.Templates = templates
	if _, err := s.Save(cfg); err != nil {
		return err
	}
	return s.DiscardBotDraft(id, wsID)
}

func (s *FileStore) DiscardBotDraft(id, _ string) error {
	if err := os.Remove(s.draftPath(id)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil // idempotent
}

func (s *FileStore) GetBotWithDraft(id, _ string) (BotConfig, error) {
	cfg, err := s.Get(id)
	if err != nil {
		return BotConfig{}, err
	}
	if d, ok, err := s.readDraft(id); err != nil {
		return BotConfig{}, err
	} else if ok {
		cfg.HasDraft = true
		cfg.DraftSystemPrompt = d.SystemPrompt
		cfg.DraftTemplates = d.Templates
	}
	return cfg, nil
}

// readDraft loads draft.json; ok=false when the bot has no draft.
func (s *FileStore) readDraft(id string) (fileDraft, bool, error) {
	raw, err := os.ReadFile(s.draftPath(id))
	if os.IsNotExist(err) {
		return fileDraft{}, false, nil
	}
	if err != nil {
		return fileDraft{}, false, err
	}
	var d fileDraft
	if err := json.Unmarshal(raw, &d); err != nil {
		return fileDraft{}, false, err
	}
	return d, true, nil
}
