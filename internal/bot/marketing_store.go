package bot

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/marketing"
)

// PostgresStore implements marketing.Store (contacts + templates) and
// marketing.Connection (WhatsApp creds for a workspace's connected number). Kept
// in its own file so postgres.go stays focused (TEAM R2).
var (
	_ marketing.Store      = (*PostgresStore)(nil)
	_ marketing.Connection = (*PostgresStore)(nil)
)

// MarketingCreds returns the WhatsApp sending credentials for a workspace's
// connected number: phone_number_id, decrypted access token (or "" → caller falls
// back to the global token), and WABA id. Picks the most recently updated bot that
// has a phone_number_id. ok=false when nothing is connected.
func (s *PostgresStore) MarketingCreds(wsID string) (phoneNumberID, token, wabaID string, ok bool) {
	var enc *string
	err := s.pool.QueryRow(context.Background(),
		`select coalesce(phone_number_id,''), access_token, coalesce(waba_id,'')
		   from bots
		  where workspace_id=$1 and phone_number_id is not null and phone_number_id <> ''
		  order by updated_at desc limit 1`, wsID).Scan(&phoneNumberID, &enc, &wabaID)
	if err != nil {
		return "", "", "", false
	}
	if enc != nil && *enc != "" {
		token, _ = decryptSecret(*enc)
	}
	return phoneNumberID, token, wabaID, phoneNumberID != ""
}

// SetMarketingWABA attaches the WABA id to the workspace's connected bot(s).
func (s *PostgresStore) SetMarketingWABA(wsID, wabaID string) error {
	_, err := s.pool.Exec(context.Background(),
		`update bots set waba_id=$2
		   where workspace_id=$1 and phone_number_id is not null and phone_number_id <> ''`, wsID, wabaID)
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

// UpsertMarketingContact inserts or updates one contact (manual edit / single add).
// On a matching (workspace, phone) it honours the passed opt-in status — this is
// the explicit-control path, distinct from import which never re-opts-in an
// opted-out contact. Phone must already be normalized by the caller.
func (s *PostgresStore) UpsertMarketingContact(wsID string, c marketing.Contact) (marketing.Contact, error) {
	row := s.pool.QueryRow(context.Background(),
		`insert into marketing_contacts (workspace_id, phone, name, opt_in_status, opt_in_source, tags, attributes)
		 values ($1,$2,$3,$4,$5,$6,$7)
		 on conflict (workspace_id, phone) do update set
		   name=excluded.name, opt_in_status=excluded.opt_in_status,
		   opt_in_source=excluded.opt_in_source, tags=excluded.tags, attributes=excluded.attributes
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
// no-op, never another workspace's row).
func (s *PostgresStore) DeleteMarketingContact(wsID, id string) error {
	_, err := s.pool.Exec(context.Background(),
		`delete from marketing_contacts where id=$1 and workspace_id=$2`, id, wsID)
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
			   opt_in_source=excluded.opt_in_source, tags=excluded.tags, attributes=excluded.attributes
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
	if err := tx.Commit(ctx); err != nil {
		return marketing.ImportResult{}, err
	}
	return res, nil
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
	buttons, variable_samples, meta_template_name, meta_status, meta_reject_reason, created_at, updated_at`

func scanMarketingTemplate(row interface{ Scan(...any) error }) (marketing.Template, error) {
	var t marketing.Template
	var buttons, samples []byte
	var created, updated time.Time
	if err := row.Scan(&t.ID, &t.WorkspaceID, &t.Name, &t.Category, &t.Language,
		&t.HeaderFormat, &t.Header, &t.HeaderSample, &t.HeaderMediaURL, &t.Body, &t.Footer,
		&buttons, &samples, &t.MetaTemplateName, &t.MetaStatus, &t.MetaRejectReason, &created, &updated); err != nil {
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

// SaveMarketingTemplate inserts (empty id) or updates the editable fields of an
// existing template, returning the stored row. Meta status/name are managed
// separately by SetMarketingTemplateMeta (submit/sync), not here.
func (s *PostgresStore) SaveMarketingTemplate(wsID string, t marketing.Template) (marketing.Template, error) {
	if t.ID == "" {
		row := s.pool.QueryRow(context.Background(),
			`insert into marketing_templates
			   (workspace_id, name, category, language, header_format, header, header_sample, header_media_url,
			    body, footer, buttons, variable_samples)
			 values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
			 returning `+marketingTemplateCols,
			wsID, t.Name, t.Category, t.Language, t.HeaderFormat, t.Header, t.HeaderSample, t.HeaderMediaURL,
			t.Body, t.Footer, marshalButtons(t.Buttons), marshalJSONArray(t.VariableSamples))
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
