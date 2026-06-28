package bot

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/reputation"
)

// PostgresStore implements reputation.Store — the Reviews pillar (Google
// reputation via QR). Kept in its own file so postgres.go stays focused (TEAM R2).
var _ reputation.Store = (*PostgresStore)(nil)

// GetReputationConfig returns the workspace's config, or sane defaults when none
// exists yet (so the settings UI shows a sensible starting state).
func (s *PostgresStore) GetReputationConfig(wsID string) (reputation.Config, error) {
	var c reputation.Config
	var updated time.Time
	err := s.pool.QueryRow(context.Background(),
		`select connector, place_id, review_url, business_name, category,
		        intercept_threshold, enabled, show_on_website, guidance, language, scans, updated_at
		   from reputation_config where workspace_id=$1`, wsID).
		Scan(&c.Connector, &c.PlaceID, &c.ReviewURL, &c.BusinessName, &c.Category,
			&c.InterceptThreshold, &c.Enabled, &c.ShowOnWebsite, &c.Guidance, &c.Language, &c.Scans, &updated)
	if errors.Is(err, pgx.ErrNoRows) {
		return reputation.Config{Connector: "manual", InterceptThreshold: reputation.DefaultThreshold, Language: "English"}, nil
	}
	if err != nil {
		return reputation.Config{}, err
	}
	c.UpdatedAt = updated.Format(time.RFC3339)
	return c, nil
}

// SaveReputationConfig upserts the config (input already normalised by the caller).
func (s *PostgresStore) SaveReputationConfig(wsID string, in reputation.ConfigInput) error {
	_, err := s.pool.Exec(context.Background(),
		`insert into reputation_config
		   (workspace_id, connector, place_id, review_url, business_name, category,
		    intercept_threshold, enabled, show_on_website, guidance, language, updated_at)
		 values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		 on conflict (workspace_id) do update set
		   connector=excluded.connector, place_id=excluded.place_id, review_url=excluded.review_url,
		   business_name=excluded.business_name, category=excluded.category,
		   intercept_threshold=excluded.intercept_threshold, enabled=excluded.enabled,
		   show_on_website=excluded.show_on_website, guidance=excluded.guidance,
		   language=excluded.language, updated_at=excluded.updated_at`,
		wsID, in.Connector, in.PlaceID, in.ReviewURL, in.BusinessName, in.Category,
		in.InterceptThreshold, in.Enabled, in.ShowOnWebsite, in.Guidance, in.Language, time.Now())
	return err
}

// IncrementReputationScans bumps the scan counter, creating the row if needed.
func (s *PostgresStore) IncrementReputationScans(wsID string) error {
	_, err := s.pool.Exec(context.Background(),
		`insert into reputation_config (workspace_id, scans) values ($1, 1)
		 on conflict (workspace_id) do update set scans = reputation_config.scans + 1`, wsID)
	return err
}

// CreateReputationResponse records a rating submission.
func (s *PostgresStore) CreateReputationResponse(wsID string, r reputation.Response) (reputation.Response, error) {
	r.Normalise()
	var at time.Time
	err := s.pool.QueryRow(context.Background(),
		`insert into reputation_responses (workspace_id, rating, route, review_text, feedback, contact)
		 values ($1,$2,$3,$4,$5,$6) returning id, created_at`,
		wsID, r.Rating, r.Route, r.ReviewText, r.Feedback, r.Contact).Scan(&r.ID, &at)
	if err != nil {
		return reputation.Response{}, err
	}
	r.CreatedAt = at.Format(time.RFC3339)
	// Unified spine: link this response to the one customer profile (best-effort).
	s.linkReputationProfile(wsID, r.ID, r.Contact)
	return r, nil
}

// ListReputationResponses returns responses newest-first; route "" = all.
func (s *PostgresStore) ListReputationResponses(wsID, route string, limit int) ([]reputation.Response, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := s.pool.Query(context.Background(),
		`select id::text, rating, route, review_text, feedback, contact, approved, handled, created_at
		   from reputation_responses
		  where workspace_id=$1 and ($2='' or route=$2)
		  order by created_at desc limit $3`, wsID, route, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanResponses(rows)
}

// ApprovedReviews returns approved high-star reviews with text (for the storefront).
func (s *PostgresStore) ApprovedReviews(wsID string, limit int) ([]reputation.Response, error) {
	if limit <= 0 || limit > 50 {
		limit = 12
	}
	rows, err := s.pool.Query(context.Background(),
		`select id::text, rating, route, review_text, feedback, contact, approved, handled, created_at
		   from reputation_responses
		  where workspace_id=$1 and approved and review_text <> ''
		  order by created_at desc limit $2`, wsID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanResponses(rows)
}

func scanResponses(rows pgx.Rows) ([]reputation.Response, error) {
	var out []reputation.Response
	for rows.Next() {
		var r reputation.Response
		var at time.Time
		if err := rows.Scan(&r.ID, &r.Rating, &r.Route, &r.ReviewText, &r.Feedback,
			&r.Contact, &r.Approved, &r.Handled, &at); err != nil {
			return nil, err
		}
		r.CreatedAt = at.Format(time.RFC3339)
		out = append(out, r)
	}
	return out, rows.Err()
}

// AggregateReputation computes the dashboard widget numbers in one pass.
func (s *PostgresStore) AggregateReputation(wsID string) (reputation.Aggregate, error) {
	var a reputation.Aggregate
	cfg, err := s.GetReputationConfig(wsID)
	if err != nil {
		return a, err
	}
	a.Scans = cfg.Scans
	err = s.pool.QueryRow(context.Background(),
		`select count(*),
		        count(*) filter (where route='google'),
		        count(*) filter (where route='feedback'),
		        count(*) filter (where route='feedback' and not handled),
		        coalesce(avg(rating),0)
		   from reputation_responses where workspace_id=$1`, wsID).
		Scan(&a.Responses, &a.GoogleRouted, &a.Feedback, &a.NeedsReply, &a.AvgRating)
	if err != nil {
		return a, err
	}
	if a.Scans > 0 {
		a.Conversion = float64(a.GoogleRouted) / float64(a.Scans)
	}
	return a, nil
}

// SetReputationApproved toggles a response's website-approval (workspace-scoped).
func (s *PostgresStore) SetReputationApproved(wsID, id string, approved bool) error {
	_, err := s.pool.Exec(context.Background(),
		`update reputation_responses set approved=$3 where workspace_id=$1 and id=$2`, wsID, id, approved)
	return err
}

// SetReputationHandled toggles a feedback response's handled flag (workspace-scoped).
func (s *PostgresStore) SetReputationHandled(wsID, id string, handled bool) error {
	_, err := s.pool.Exec(context.Background(),
		`update reputation_responses set handled=$3 where workspace_id=$1 and id=$2`, wsID, id, handled)
	return err
}
