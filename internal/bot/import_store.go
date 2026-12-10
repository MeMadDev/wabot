package bot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/importer"
)

// PostgresStore implements importer.Store — the product-import pipeline
// (website-v4 S1, migration 0016). Kept in its own file so postgres.go stays
// focused (TEAM R2); mirrors reputation_store.go: importer stays a leaf package,
// persistence plugs in here.
//
// Mode separation (0062): a job is stamped with the workspace's ACTIVE mode when
// it starts (activeModeSQL) and its products are written into THAT mode
// (jobModeSQL), even if the owner switches mode before confirming. The importer
// package stays mode-agnostic.

// activeModeSQL is the workspace's active mode for the workspace id in $1.
const activeModeSQL = `(select w.vertical from workspaces w where w.id = $1)`

// jobModeSQL is the mode stamped on import job %s of the workspace in $1.
const jobModeSQL = `(select j.vertical from import_jobs j where j.workspace_id = $1 and j.id::text = %s)`

var _ importer.Store = (*PostgresStore)(nil)

const importJobCols = `id::text, source, coalesce(source_url,''), status, total, imported, failed,
       warnings, checkpoint, preview, error, created_at, updated_at`

// CreateImportJob inserts a new job row (status from j, normally "pending").
func (s *PostgresStore) CreateImportJob(workspaceID string, j importer.Job) (importer.Job, error) {
	var created, updated time.Time
	err := s.pool.QueryRow(context.Background(),
		`insert into import_jobs (workspace_id, source, source_url, status, vertical)
		 values ($1, $2, nullif($3,''), $4, `+activeModeSQL+`)
		 returning id::text, created_at, updated_at`,
		workspaceID, string(j.Source), j.SourceURL, j.Status).Scan(&j.ID, &created, &updated)
	if err != nil {
		return importer.Job{}, err
	}
	j.WorkspaceID = workspaceID
	j.CreatedAt = created.Format(time.RFC3339)
	j.UpdatedAt = updated.Format(time.RFC3339)
	if j.Warnings == nil {
		j.Warnings = []importer.Warning{}
	}
	return j, nil
}

// GetImportJob loads a job scoped to the workspace (fail closed: an id from
// another workspace reads as not-found).
func (s *PostgresStore) GetImportJob(workspaceID, id string) (importer.Job, error) {
	row := s.pool.QueryRow(context.Background(),
		`select `+importJobCols+` from import_jobs where workspace_id=$1 and id::text=$2`,
		workspaceID, id)
	j, err := scanImportJob(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return importer.Job{}, importer.ErrJobNotFound
	}
	if err != nil {
		return importer.Job{}, err
	}
	j.WorkspaceID = workspaceID
	return j, nil
}

// scanPreview wraps scan candidates for the preview jsonb column. The column
// carries EITHER shape, disambiguated by the top-level JSON token: a plain
// ARRAY = the URL/CSV preview ([]ImportedProduct, the original format — old
// rows keep reading), an OBJECT {"candidates":[...]} = the scan pipeline's
// candidates. No migration needed (0016's preview is untyped jsonb).
type scanPreview struct {
	Candidates []importer.ScanCandidate `json:"candidates"`
}

// UpdateImportJob persists the job's mutable fields. A nil Preview/Candidates
// clears the stored preview (it's only needed between preview_ready and the
// commit). updated_at advances via the table trigger.
func (s *PostgresStore) UpdateImportJob(j importer.Job) error {
	warnings, err := json.Marshal(warningsOrEmpty(j.Warnings))
	if err != nil {
		return err
	}
	var preview any
	switch {
	case j.Candidates != nil:
		b, err := json.Marshal(scanPreview{Candidates: j.Candidates})
		if err != nil {
			return err
		}
		preview = b
	case j.Preview != nil:
		b, err := json.Marshal(j.Preview)
		if err != nil {
			return err
		}
		preview = b
	}
	tag, err := s.pool.Exec(context.Background(),
		`update import_jobs
		    set status=$3, total=$4, imported=$5, failed=$6, warnings=$7, checkpoint=$8, preview=$9, error=$10
		  where workspace_id=$1 and id::text=$2`,
		j.WorkspaceID, j.ID, j.Status, j.Total, j.Imported, j.Failed, warnings, j.Checkpoint, preview, j.Error)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return importer.ErrJobNotFound
	}
	return nil
}

// ActiveImportJob returns the workspace's live job (pending|fetching|importing)
// if one exists and is not stale — the max-1-concurrent-job guard that survives
// restarts without permanently locking a workspace after a crash.
func (s *PostgresStore) ActiveImportJob(workspaceID string) (importer.Job, bool, error) {
	row := s.pool.QueryRow(context.Background(),
		`select `+importJobCols+`
		   from import_jobs
		  where workspace_id=$1
		    and status in ('pending','fetching','importing')
		    and updated_at > now() - make_interval(secs => $2)
		  order by created_at desc limit 1`,
		workspaceID, importer.StaleAfter.Seconds())
	j, err := scanImportJob(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return importer.Job{}, false, nil
	}
	if err != nil {
		return importer.Job{}, false, err
	}
	j.WorkspaceID = workspaceID
	return j, true, nil
}

func scanImportJob(row pgx.Row) (importer.Job, error) {
	var j importer.Job
	var source string
	var warnings, preview []byte
	var created, updated time.Time
	if err := row.Scan(&j.ID, &source, &j.SourceURL, &j.Status, &j.Total, &j.Imported, &j.Failed,
		&warnings, &j.Checkpoint, &preview, &j.Error, &created, &updated); err != nil {
		return importer.Job{}, err
	}
	j.Source = importer.Platform(source)
	if len(warnings) > 0 {
		_ = json.Unmarshal(warnings, &j.Warnings)
	}
	if j.Warnings == nil {
		j.Warnings = []importer.Warning{}
	}
	if p := bytes.TrimSpace(preview); len(p) > 0 {
		if p[0] == '{' { // scan candidates wrapper (see scanPreview)
			var wrap scanPreview
			_ = json.Unmarshal(p, &wrap)
			j.Candidates = wrap.Candidates
		} else {
			_ = json.Unmarshal(p, &j.Preview)
		}
	}
	j.CreatedAt = created.Format(time.RFC3339)
	j.UpdatedAt = updated.Format(time.RFC3339)
	return j, nil
}

func warningsOrEmpty(w []importer.Warning) []importer.Warning {
	if w == nil {
		return []importer.Warning{}
	}
	return w
}

// UpsertImportedProduct writes one imported product into the job's mode's
// catalogue, keyed (workspace_id, source_platform, source_id) so a re-import
// UPDATES instead of duplicating (research §7 risk 5). Paise become display
// text here — the ONE paise→display point (migration 0016 money convention).
//
// The ON CONFLICT clause MUST name the partial index's WHERE condition —
// omitting `where source_id is not null` fails inference (db-architect note in
// migration 0016). source_platform + source_id are written together or neither
// (products_source_pair_check). Never deletes; position appends at the end and
// is preserved on update (owner reordering survives re-imports); `active` is
// owner curation and is also preserved on update. The source key is unique per
// workspace, not per mode: a row already imported into the other mode is never
// rewritten (importer.ErrInOtherMode).
func (s *PostgresStore) UpsertImportedProduct(workspaceID, jobID string, source importer.Platform, p importer.ImportedProduct) error {
	if p.SourceID == "" {
		mode := fmt.Sprintf(jobModeSQL, "$12")
		// No stable source key → plain insert (re-import may duplicate; the
		// service warns). Both source columns stay NULL (the pair check).
		_, err := s.pool.Exec(context.Background(),
			`insert into products (workspace_id, name, description, price, mrp, image_url, images,
			                       category, position, active, kind, stock, variants, vertical)
			 values ($1,$2,$3,$4,$5,$6,$7,$8,
			         (select coalesce(max(position)+1,0) from products where workspace_id=$1 and vertical=`+mode+`),
			         true,$9,$10,$11,`+mode+`)`,
			workspaceID, p.Name, p.Description, importer.FormatINR(p.PricePaise), importMRP(p),
			firstOrEmpty(p.ImageURLs), marshalImages(p.ImageURLs), p.Category,
			NormalizeKind(p.Kind), p.Stock, marshalVariants(importVariants(p.Variants)), jobID)
		return err
	}
	mode := fmt.Sprintf(jobModeSQL, "$15")
	var id int64
	err := s.pool.QueryRow(context.Background(),
		`insert into products (workspace_id, name, description, price, mrp, image_url, images,
		                       category, position, active, kind, stock, variants,
		                       source_platform, source_id, source_url, vertical)
		 values ($1,$2,$3,$4,$5,$6,$7,$8,
		         (select coalesce(max(position)+1,0) from products where workspace_id=$1 and vertical=`+mode+`),
		         true,$9,$10,$11,$12,$13,nullif($14,''),`+mode+`)
		 on conflict (workspace_id, source_platform, source_id) where source_id is not null
		 do update set name=excluded.name, description=excluded.description, price=excluded.price,
		               mrp=excluded.mrp, image_url=excluded.image_url, images=excluded.images,
		               category=excluded.category, kind=excluded.kind, stock=excluded.stock,
		               variants=excluded.variants, source_url=excluded.source_url
		 where products.vertical = excluded.vertical
		 returning id`,
		workspaceID, p.Name, p.Description, importer.FormatINR(p.PricePaise), importMRP(p),
		firstOrEmpty(p.ImageURLs), marshalImages(p.ImageURLs), p.Category,
		NormalizeKind(p.Kind), p.Stock, marshalVariants(importVariants(p.Variants)),
		string(source), p.SourceID, p.SourceURL, jobID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return importer.ErrInOtherMode
	}
	return err
}

// importMRP formats the strike-through price only when it beats the sale price
// (the storefront convention: MRP > Price shows "X% off").
func importMRP(p importer.ImportedProduct) string {
	if p.MRPPaise > p.PricePaise {
		return importer.FormatINR(p.MRPPaise)
	}
	return ""
}

// importVariants converts the importer's paise-based option group into the
// catalogue's display-string shape.
func importVariants(g importer.VariantGroup) VariantGroup {
	if len(g.Options) == 0 {
		return VariantGroup{}
	}
	out := VariantGroup{Name: g.Name, Options: make([]Variant, 0, len(g.Options))}
	for _, o := range g.Options {
		out.Options = append(out.Options, Variant{
			Label: o.Label,
			Price: importer.FormatINR(o.PricePaise), // 0 → "" = base price applies
			Stock: o.Stock,
		})
	}
	return out
}

func firstOrEmpty(urls []string) string {
	if len(urls) == 0 {
		return ""
	}
	return urls[0]
}

// CatalogueNames returns the active mode's product names — the scan preview folds
// them case-insensitively to flag duplicate candidates before the owner commits.
func (s *PostgresStore) CatalogueNames(workspaceID string) ([]string, error) {
	rows, err := s.pool.Query(context.Background(),
		`select name from products where workspace_id=$1 and vertical=`+activeModeSQL, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		names = append(names, n)
	}
	return names, rows.Err()
}
