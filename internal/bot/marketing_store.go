package bot

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/marketing"
)

// PostgresStore implements marketing.Store (contacts + templates) and
// marketing.Connection (WhatsApp creds for a workspace's connected number). Kept
// in its own file so postgres.go stays focused (TEAM R2).
var (
	_ marketing.Store       = (*PostgresStore)(nil)
	_ marketing.Connection  = (*PostgresStore)(nil)
	_ marketing.OptOutStore = (*PostgresStore)(nil)
)

// MarketingCreds returns the WhatsApp sending credentials for the connected
// number of one MODE of a workspace (the bound bot with bots.vertical = vertical):
// phone_number_id, decrypted access token (or "" → caller falls back to the global
// token), and WABA id. ok=false when that mode has no connected number; it never
// falls back to another mode's number (a pet receipt must not arrive from the
// hotel number). Most recently updated bound bot of the mode wins.
func (s *PostgresStore) MarketingCreds(wsID, vertical string) (phoneNumberID, token, wabaID string, ok bool) {
	var enc *string
	err := s.pool.QueryRow(context.Background(),
		`select coalesce(phone_number_id,''), access_token, coalesce(waba_id,'')
		   from bots
		  where workspace_id=$1 and vertical=$2 and phone_number_id is not null and phone_number_id <> ''
		  order by updated_at desc limit 1`, wsID, vertical).Scan(&phoneNumberID, &enc, &wabaID)
	if err != nil {
		return "", "", "", false
	}
	if enc != nil && *enc != "" {
		token, _ = decryptSecret(*enc)
	}
	return phoneNumberID, token, wabaID, phoneNumberID != ""
}

// SetMarketingWABA attaches the WABA id to one mode's connected bot(s), never
// the other mode's (each mode's number may sit in its own WABA).
func (s *PostgresStore) SetMarketingWABA(wsID, vertical, wabaID string) error {
	_, err := s.pool.Exec(context.Background(),
		`update bots set waba_id=$3
		   where workspace_id=$1 and vertical=$2 and phone_number_id is not null and phone_number_id <> ''`,
		wsID, vertical, wabaID)
	return err
}

const marketingContactCols = `id::text, workspace_id::text, phone, name, opt_in_status, opt_in_source,
	tags, attributes, last_contacted_at, created_at, updated_at`

// scanMarketingContact reads one contact row in marketingContactCols order.
func scanMarketingContact(row interface{ Scan(...any) error }) (marketing.Contact, error) {
	var c marketing.Contact
	var tags, attrs []byte
	var last *time.Time
	var created, updated time.Time
	if err := row.Scan(&c.ID, &c.WorkspaceID, &c.Phone, &c.Name, &c.OptInStatus, &c.OptInSource,
		&tags, &attrs, &last, &created, &updated); err != nil {
		return marketing.Contact{}, err
	}
	if len(tags) > 0 {
		_ = json.Unmarshal(tags, &c.Tags)
	}
	if len(attrs) > 0 {
		_ = json.Unmarshal(attrs, &c.Attributes)
	}
	if last != nil {
		c.LastContactedAt = last.Format(time.RFC3339)
	}
	c.CreatedAt = created.Format(time.RFC3339)
	c.UpdatedAt = updated.Format(time.RFC3339)
	return c, nil
}

// ListMarketingContacts returns the workspace's contacts, newest first.
func (s *PostgresStore) ListMarketingContacts(wsID string) ([]marketing.Contact, error) {
	rows, err := s.pool.Query(context.Background(),
		`select `+marketingContactCols+` from marketing_contacts where workspace_id=$1 order by created_at desc`, wsID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []marketing.Contact
	for rows.Next() {
		c, err := scanMarketingContact(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// customerStopped is true for a row whose opt-out the customer made themselves
// (a WhatsApp STOP): staff can neither overwrite its status nor delete it.
const customerStopped = `(marketing_contacts.opt_in_status = 'opted_out' and marketing_contacts.opt_in_source = '` +
	marketing.SourceWhatsApp + `')`

// UpsertMarketingContact inserts or updates one contact (manual edit / single add).
// On a matching (workspace, phone) it honours the passed opt-in status — this is
// the explicit-control path, distinct from import which never re-opts-in an
// opted-out contact — EXCEPT over a customer's own STOP, whose status and source
// are kept (the rest of the edit applies). Phone must already be normalized.
func (s *PostgresStore) UpsertMarketingContact(wsID string, c marketing.Contact) (marketing.Contact, error) {
	row := s.pool.QueryRow(context.Background(),
		`insert into marketing_contacts (workspace_id, phone, name, opt_in_status, opt_in_source, tags, attributes)
		 values ($1,$2,$3,$4,$5,$6,$7)
		 on conflict (workspace_id, phone) do update set
		   name=excluded.name,
		   opt_in_status = case when `+customerStopped+` then marketing_contacts.opt_in_status else excluded.opt_in_status end,
		   opt_in_source = case when `+customerStopped+` then marketing_contacts.opt_in_source else excluded.opt_in_source end,
		   tags=excluded.tags, attributes=excluded.attributes
		 returning `+marketingContactCols,
		wsID, c.Phone, c.Name, string(c.OptInStatus), c.OptInSource,
		marshalJSONArray(c.Tags), marshalJSONObject(c.Attributes))
	saved, err := scanMarketingContact(row)
	if err == nil {
		// Unified spine: link this contact to the one customer profile (best-effort).
		s.linkContactProfile(wsID, saved.ID, saved.Phone, saved.Name)
	}
	return saved, err
}

// DeleteMarketingContact removes one contact (workspace-scoped — a foreign id is a
// no-op, never another workspace's row). A customer's own STOP is never erased:
// marketing.ErrOptOutLocked.
func (s *PostgresStore) DeleteMarketingContact(wsID, id string) error {
	var stopped bool
	err := s.pool.QueryRow(context.Background(),
		`with d as (delete from marketing_contacts where id=$1 and workspace_id=$2 and not `+customerStopped+` returning 1)
		 select exists (select 1 from marketing_contacts where id=$1 and workspace_id=$2 and `+customerStopped+`)`,
		id, wsID).Scan(&stopped)
	if isMissing(err) {
		return nil // not a uuid: no such contact
	}
	if err == nil && stopped {
		return marketing.ErrOptOutLocked
	}
	return err
}

// MarketingOptInStatus returns the contact's current opt-in status and whether a
// row exists for (wsID, phone). The inbound STOP handler uses it to stay
// idempotent — an already opted_out contact is not re-confirmed. A missing row is
// ("", false, nil), never an error. Phone must be normalized by the caller.
func (s *PostgresStore) MarketingOptInStatus(wsID, phone string) (string, bool, error) {
	var status string
	err := s.pool.QueryRow(context.Background(),
		`select opt_in_status from marketing_contacts where workspace_id=$1 and phone=$2`,
		wsID, phone).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return status, true, nil
}

// SetMarketingOptOut records a WhatsApp "STOP" as an opt-out. It upserts the
// contact to opted_out (opt_in_source='whatsapp'), creating the row when the
// number never opted in so a first-contact STOP still suppresses future
// marketing. On an existing row it never overwrites a non-empty name with the
// (possibly blank) WhatsApp profile name. Mirrors UpsertMarketingContact's
// (workspace_id, phone) conflict shape. Phone must be normalized by the caller.
func (s *PostgresStore) SetMarketingOptOut(wsID, phone, name string) error {
	_, err := s.pool.Exec(context.Background(),
		`insert into marketing_contacts (workspace_id, phone, name, opt_in_status, opt_in_source)
		 values ($1,$2,$3,'opted_out',$4)
		 on conflict (workspace_id, phone) do update set
		   opt_in_status='opted_out', opt_in_source=$4,
		   name=case when marketing_contacts.name='' then excluded.name else marketing_contacts.name end`,
		wsID, phone, name, marketing.SourceWhatsApp)
	return err
}

// ImportMarketingContacts batch-upserts a CSV import inside one transaction. New
// phones are added; existing ones are updated — but an already opted_out contact is
// NEVER flipped back by an import (compliance: a re-upload must not resurrect a
// withdrawn consent; MARKETING_PLAN §8). Returns add/update counts.
func (s *PostgresStore) ImportMarketingContacts(wsID string, contacts []marketing.Contact) (marketing.ImportResult, error) {
	ctx := context.Background()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return marketing.ImportResult{}, err
	}
	defer tx.Rollback(ctx)

	var res marketing.ImportResult
	for _, c := range contacts {
		var inserted bool
		err := tx.QueryRow(ctx,
			`insert into marketing_contacts (workspace_id, phone, name, opt_in_status, opt_in_source, tags, attributes)
			 values ($1,$2,$3,$4,$5,$6,$7)
			 on conflict (workspace_id, phone) do update set
			   name=excluded.name,
			   -- preserve an existing opt-out; otherwise take the imported status
			   opt_in_status = case when marketing_contacts.opt_in_status='opted_out'
			                        then 'opted_out' else excluded.opt_in_status end,
			   opt_in_source = case when marketing_contacts.opt_in_status='opted_out'
			                        then marketing_contacts.opt_in_source else excluded.opt_in_source end,
			   tags=excluded.tags, attributes=excluded.attributes
			 returning (xmax = 0)`, // xmax=0 ⇒ a fresh insert, not an update
			wsID, c.Phone, c.Name, string(c.OptInStatus), c.OptInSource,
			marshalJSONArray(c.Tags), marshalJSONObject(c.Attributes)).Scan(&inserted)
		if err != nil {
			return marketing.ImportResult{}, err
		}
		if inserted {
			res.Added++
		} else {
			res.Updated++
		}
	}
	// Unified spine: fold the whole batch into customer_profiles inside the SAME
	// transaction — the batch analogue of linkContactProfile. Without this, CSV-
	// imported contacts stayed invisible to the Customers panel until a backfill.
	if err := linkImportedProfilesTx(ctx, tx, wsID); err != nil {
		return marketing.ImportResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return marketing.ImportResult{}, err
	}
	return res, nil
}

// linkImportedProfilesTx links a workspace's marketing contacts to the unified
// customer spine, SET-BASED (three statements, not per-row — an import can be
// 50k rows): (1) create missing customer_profiles for unlinked contacts,
// (2) stamp customer_profile_id on those contacts, (3) merge into pre-existing
// profiles (add the 'marketing' channel, fill an empty name). Merge semantics
// mirror applyProfileMerge: a name only fills an empty profile name, never
// overwrites. Idempotent and self-healing — it also repairs older unlinked rows.
func linkImportedProfilesTx(ctx context.Context, tx pgx.Tx, wsID string) error {
	// 1. New people → new spine rows. Contact phones are already normalized by
	// marketing.CleanContact (same NormalizePhone as ResolveProfile), so the
	// (workspace, phone_normalized) unique index dedups; concurrent races fold
	// into "do nothing" and are stamped by step 2.
	if _, err := tx.Exec(ctx, `
		insert into customer_profiles (workspace_id, phone_normalized, name, channels, last_activity_at)
		select mc.workspace_id, mc.phone, mc.name, '{marketing}'::text[], now()
		  from marketing_contacts mc
		 where mc.workspace_id=$1 and mc.customer_profile_id is null
		on conflict do nothing`, wsID); err != nil {
		return err
	}
	// 2. Stamp the FK on every still-unlinked contact.
	if _, err := tx.Exec(ctx, `
		update marketing_contacts mc set customer_profile_id = cp.id
		  from customer_profiles cp
		 where mc.workspace_id=$1 and mc.customer_profile_id is null
		   and cp.workspace_id = mc.workspace_id and cp.phone_normalized = mc.phone`, wsID); err != nil {
		return err
	}
	// 3. Merge into profiles that already existed (e.g. a WhatsApp customer who is
	// now also in the audience): add the channel once, fill an empty name only.
	_, err := tx.Exec(ctx, `
		update customer_profiles cp set
		   channels = case when 'marketing' = any(cp.channels) then cp.channels
		                   else cp.channels || '{marketing}'::text[] end,
		   name = case when cp.name = '' then mc.name else cp.name end,
		   last_activity_at = now()
		  from marketing_contacts mc
		 where mc.workspace_id=$1 and cp.workspace_id=$1 and mc.customer_profile_id = cp.id
		   and ((cp.name = '' and mc.name <> '') or not ('marketing' = any(cp.channels)))`, wsID)
	return err
}

// marshalJSONArray serialises a string slice to JSONB ("[]" when empty/nil).
func marshalJSONArray(in []string) []byte {
	if in == nil {
		in = []string{}
	}
	b, err := json.Marshal(in)
	if err != nil {
		return []byte("[]")
	}
	return b
}

// marshalJSONObject serialises a string map to JSONB ("{}" when empty/nil).
func marshalJSONObject(in map[string]string) []byte {
	if in == nil {
		in = map[string]string{}
	}
	b, err := json.Marshal(in)
	if err != nil {
		return []byte("{}")
	}
	return b
}

// ── Marketing templates (M1) ────────────────────────────────────────────────

const marketingTemplateCols = `id::text, workspace_id::text, name, category, language,
	header_format, header, header_sample, header_media_url, body, footer,
	buttons, variable_samples, meta_template_name, meta_status, meta_reject_reason,
	meta_category, meta_body, source, origin_capability, created_at, updated_at`

func scanMarketingTemplate(row interface{ Scan(...any) error }) (marketing.Template, error) {
	var t marketing.Template
	var buttons, samples []byte
	var created, updated time.Time
	if err := row.Scan(&t.ID, &t.WorkspaceID, &t.Name, &t.Category, &t.Language,
		&t.HeaderFormat, &t.Header, &t.HeaderSample, &t.HeaderMediaURL, &t.Body, &t.Footer,
		&buttons, &samples, &t.MetaTemplateName, &t.MetaStatus, &t.MetaRejectReason,
		&t.MetaCategory, &t.MetaBody, &t.Source, &t.OriginCapability, &created, &updated); err != nil {
		return marketing.Template{}, err
	}
	if len(buttons) > 0 {
		_ = json.Unmarshal(buttons, &t.Buttons)
	}
	if len(samples) > 0 {
		_ = json.Unmarshal(samples, &t.VariableSamples)
	}
	t.CreatedAt = created.Format(time.RFC3339)
	t.UpdatedAt = updated.Format(time.RFC3339)
	return t, nil
}

// ListMarketingTemplates returns the workspace's templates, newest first.
func (s *PostgresStore) ListMarketingTemplates(wsID string) ([]marketing.Template, error) {
	rows, err := s.pool.Query(context.Background(),
		`select `+marketingTemplateCols+` from marketing_templates where workspace_id=$1 order by created_at desc`, wsID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []marketing.Template
	for rows.Next() {
		t, err := scanMarketingTemplate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// GetMarketingTemplate fetches one template (workspace-scoped).
func (s *PostgresStore) GetMarketingTemplate(wsID, id string) (marketing.Template, error) {
	row := s.pool.QueryRow(context.Background(),
		`select `+marketingTemplateCols+` from marketing_templates where id=$1 and workspace_id=$2`, id, wsID)
	t, err := scanMarketingTemplate(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return marketing.Template{}, errors.New("template not found")
	}
	return t, err
}

// ReuseBrainTemplate returns the newest Meta-APPROVED template the Brain previously
// drafted for capabilityID (origin_capability match, migration 0031), so a repeat
// campaign for the same capability reuses it verbatim and skips the drafting LLM
// (0 tokens second-time-on). ok=false with no error when none exists. The
// (workspace_id, meta_status) prefix rides marketing_templates_ws_status_idx.
func (s *PostgresStore) ReuseBrainTemplate(wsID, capabilityID string) (marketing.Template, bool, error) {
	row := s.pool.QueryRow(context.Background(),
		`select `+marketingTemplateCols+` from marketing_templates
		  where workspace_id=$1 and origin_capability=$2 and meta_status=$3
		  order by updated_at desc limit 1`, wsID, capabilityID, marketing.TemplateApproved)
	t, err := scanMarketingTemplate(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return marketing.Template{}, false, nil
	}
	if err != nil {
		return marketing.Template{}, false, err
	}
	return t, true, nil
}

// SaveMarketingTemplate inserts (empty id) or updates the editable fields of an
// existing template, returning the stored row. Meta status/name are managed
// separately by SetMarketingTemplateMeta (submit/sync), not here.
func (s *PostgresStore) SaveMarketingTemplate(wsID string, t marketing.Template) (marketing.Template, error) {
	if t.ID == "" {
		row := s.pool.QueryRow(context.Background(),
			`insert into marketing_templates
			   (workspace_id, name, category, language, header_format, header, header_sample, header_media_url,
			    body, footer, buttons, variable_samples, source, origin_capability)
			 values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
			 returning `+marketingTemplateCols,
			wsID, t.Name, t.Category, t.Language, t.HeaderFormat, t.Header, t.HeaderSample, t.HeaderMediaURL,
			t.Body, t.Footer, marshalButtons(t.Buttons), marshalJSONArray(t.VariableSamples), t.Source, t.OriginCapability)
		return scanMarketingTemplate(row)
	}
	row := s.pool.QueryRow(context.Background(),
		`update marketing_templates set name=$3, category=$4, language=$5, header_format=$6, header=$7,
		   header_sample=$8, header_media_url=$9, body=$10, footer=$11, buttons=$12, variable_samples=$13
		 where id=$1 and workspace_id=$2
		 returning `+marketingTemplateCols,
		t.ID, wsID, t.Name, t.Category, t.Language, t.HeaderFormat, t.Header, t.HeaderSample, t.HeaderMediaURL,
		t.Body, t.Footer, marshalButtons(t.Buttons), marshalJSONArray(t.VariableSamples))
	tpl, err := scanMarketingTemplate(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return marketing.Template{}, errors.New("template not found")
	}
	return tpl, err
}

// DeleteMarketingTemplate removes one template (workspace-scoped).
func (s *PostgresStore) DeleteMarketingTemplate(wsID, id string) error {
	_, err := s.pool.Exec(context.Background(),
		`delete from marketing_templates where id=$1 and workspace_id=$2`, id, wsID)
	return err
}

// SetMarketingTemplateMeta records Meta registration + review state after a submit
// or a status sync.
func (s *PostgresStore) SetMarketingTemplateMeta(wsID, id, metaName, status, reason string) error {
	_, err := s.pool.Exec(context.Background(),
		`update marketing_templates set meta_template_name=$3, meta_status=$4, meta_reject_reason=$5
		 where id=$1 and workspace_id=$2`, id, wsID, metaName, status, reason)
	return err
}

// SetMarketingTemplateFacts records Meta's category (lower-cased) and body text
// for a template; an empty argument keeps the stored value.
func (s *PostgresStore) SetMarketingTemplateFacts(wsID, id, category, body string) error {
	_, err := s.pool.Exec(context.Background(),
		`update marketing_templates set meta_category = coalesce(nullif($3,''), meta_category),
		        meta_body = coalesce(nullif($4,''), meta_body)
		 where id=$1 and workspace_id=$2`, id, wsID, strings.ToLower(category), body)
	return err
}

// marshalButtons serialises template buttons to JSONB ("[]" when empty/nil).
func marshalButtons(b []marketing.TemplateButton) []byte {
	if b == nil {
		b = []marketing.TemplateButton{}
	}
	out, err := json.Marshal(b)
	if err != nil {
		return []byte("[]")
	}
	return out
}
