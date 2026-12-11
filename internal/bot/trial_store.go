package bot

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/products"
	"github.com/memaddev/wabot/internal/trial"
)

// Free-trial requests and admin-granted timed trials (internal/trial,
// migration 0060). The trial itself is a workspace_products row.

const trialRequestCols = `id::text, workspace_id::text, sku, shop_name, city, whatsapp_phone, note, requested_by, status, created_at`

func scanTrialRequest(row pgx.Row) (trial.Request, error) {
	var r trial.Request
	err := row.Scan(&r.ID, &r.WorkspaceID, &r.SKU, &r.ShopName, &r.City, &r.WhatsAppPhone, &r.Note,
		&r.RequestedBy, &r.Status, &r.CreatedAt)
	return r, err
}

// CreateTrialRequest files a (cleaned) request. A workspace holds at most one
// open request per product (index trial_requests_one_open); once an admin has
// answered it (approved or declined) the owner may ask again at once — every new
// request waits on an admin, so the inbox can't be flooded. trial.ErrRequestOpen
// comes with the open request; trial.ErrNotFound for an unknown workspace.
func (s *PostgresStore) CreateTrialRequest(ctx context.Context, r trial.Request) (trial.Request, error) {
	for attempt := 0; ; attempt++ {
		out, err := scanTrialRequest(s.pool.QueryRow(ctx,
			`insert into trial_requests (workspace_id, sku, shop_name, city, whatsapp_phone, note, requested_by)
			 values ($1,$2,$3,$4,$5,$6,$7) returning `+trialRequestCols,
			r.WorkspaceID, r.SKU, r.ShopName, r.City, r.WhatsAppPhone, r.Note, r.RequestedBy))
		if err == nil {
			return out, nil
		}
		if pgCode(err) != "23505" {
			return trial.Request{}, notFoundIfBadRef(err, trial.ErrNotFound)
		}
		open, found, lerr := s.LatestTrialRequest(ctx, r.WorkspaceID, r.SKU)
		switch {
		case lerr != nil:
			return trial.Request{}, lerr
		case found && open.Status == trial.StatusOpen:
			return open, trial.ErrRequestOpen
		case attempt > 0:
			return trial.Request{}, fmt.Errorf("trial request: open request kept changing: %w", err)
		}
		// Answered between the insert and the lookup: file it now.
	}
}

// LatestTrialRequest is the workspace's newest request for sku. An open request
// is always the newest (a new one can't be filed while one is open).
func (s *PostgresStore) LatestTrialRequest(ctx context.Context, wsID, sku string) (trial.Request, bool, error) {
	r, err := scanTrialRequest(s.pool.QueryRow(ctx,
		`select `+trialRequestCols+` from trial_requests
		  where workspace_id=$1 and sku=$2 order by created_at desc limit 1`, wsID, sku))
	if isMissing(err) {
		return trial.Request{}, false, nil
	}
	return r, err == nil, err
}

// ListTrialRequests is the admin inbox: requests in status ("" = every status)
// newest first, with the workspace owner, plus the count of open requests.
func (s *PostgresStore) ListTrialRequests(ctx context.Context, status string, limit int) ([]trial.AdminRequest, int, error) {
	rows, err := s.pool.Query(ctx,
		`select t.id::text, t.workspace_id::text, t.sku, t.shop_name, t.city, t.whatsapp_phone, t.note,
		        t.requested_by, t.status, t.created_at, w.owner_id::text, coalesce(u.email, '')
		   from trial_requests t
		   join workspaces w on w.id = t.workspace_id
		   left join auth.users u on u.id = w.owner_id
		  where ($1 = '' or t.status = $1)
		  order by t.created_at desc limit $2`, status, limit)
	if err != nil {
		return nil, 0, err
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (trial.AdminRequest, error) {
		var r trial.AdminRequest
		err := row.Scan(&r.ID, &r.WorkspaceID, &r.SKU, &r.ShopName, &r.City, &r.WhatsAppPhone, &r.Note,
			&r.RequestedBy, &r.Status, &r.CreatedAt, &r.OwnerID, &r.OwnerEmail)
		return r, err
	})
	if err != nil {
		return nil, 0, err
	}
	var open int
	err = s.pool.QueryRow(ctx, `select count(*) from trial_requests where status=$1`, trial.StatusOpen).Scan(&open)
	return out, open, err
}

// DeclineTrialRequest closes an open request. trial.ErrNotFound when id is not
// an open request.
func (s *PostgresStore) DeclineTrialRequest(ctx context.Context, id, by string) error {
	tag, err := s.pool.Exec(ctx,
		`update trial_requests set status=$3, resolved_by=$2, resolved_at=now() where id=$1 and status=$4`,
		id, by, trial.StatusDeclined, trial.StatusOpen)
	if err != nil {
		return notFoundIfBadRef(err, trial.ErrNotFound)
	}
	if tag.RowsAffected() == 0 {
		return trial.ErrNotFound
	}
	return nil
}

// trialRow reads (and locks) the workspace's entitlement row for sku.
func trialRow(ctx context.Context, tx pgx.Tx, wsID string, sku products.SKU) (state products.State, period string, err error) {
	var st string
	err = tx.QueryRow(ctx, `select state, period from workspace_products where workspace_id=$1 and sku=$2 for update`,
		wsID, string(sku)).Scan(&st, &period)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", nil
	}
	return products.State(st), period, err
}

func logTrialAdjustment(ctx context.Context, tx pgx.Tx, wsID string, sku products.SKU) error {
	_, err := tx.Exec(ctx, `insert into billing_events (workspace_id, sku, kind, period) values ($1,$2,'adjustment',$3)`,
		wsID, string(sku), products.PeriodTrial)
	return err
}

// StartTrial starts — or, when one is running, re-dates — the workspace's free
// trial of sku to end at endsAt, in one transaction: the sku row becomes
// active/trial (Razorpay linkage kept), an empty vertical is set to vertical
// (when vertical != ""), the open request is approved with days, and the
// ledger gets an adjustment row. No other product's row is written.
//
// trial.ErrNotFound: unknown workspace. trial.ErrVerticalConflict: vertical
// asked for but the workspace runs another. trial.ErrPaidPlan: sku is live on a
// non-trial row.
func (s *PostgresStore) StartTrial(ctx context.Context, wsID string, sku products.SKU, endsAt time.Time, days int, vertical, by string) (trial.Grant, error) {
	g := trial.Grant{EndsAt: endsAt}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `select vertical from workspaces where id=$1 for update`, wsID).Scan(&g.Vertical); err != nil {
			return notFoundIfBadRef(err, trial.ErrNotFound)
		}
		if vertical != "" && g.Vertical != vertical {
			if g.Vertical != VerticalNone {
				return trial.ErrVerticalConflict
			}
			if _, err := tx.Exec(ctx, `update workspaces set vertical=$2 where id=$1`, wsID, vertical); err != nil {
				return err
			}
			g.Vertical = vertical
		}
		state, period, err := trialRow(ctx, tx, wsID, sku)
		if err != nil {
			return err
		}
		if products.Live(state) && period != products.PeriodTrial {
			return trial.ErrPaidPlan
		}
		if err := adjustEntitlement(ctx, tx, wsID, products.Entitlement{
			SKU: sku, State: products.StateActive, Period: products.PeriodTrial,
			CurrentPeriodEnd: endsAt.Format(time.RFC3339),
		}); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx,
			`select exists (select 1 from workspace_products wp
			                 where wp.workspace_id=$1 and `+liveEntitlementSQL("wp")+` and wp.sku = any($2) and wp.sku<>$3)`,
			wsID, skuStrings(products.Satisfies(products.WhatsApp)), string(sku)).Scan(&g.OwnWhatsApp); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx,
			`update trial_requests set status=$3, trial_days=$4, resolved_by=$5, resolved_at=now()
			  where workspace_id=$1 and sku=$2 and status=$6`,
			wsID, string(sku), trial.StatusApproved, days, by, trial.StatusOpen); err != nil {
			return err
		}
		return logTrialAdjustment(ctx, tx, wsID, sku)
	})
	if err != nil {
		return trial.Grant{}, err
	}
	return g, nil
}

// EndTrial cancels a running trial of sku now (state canceled, end = now; the
// row stays a trial row). A workspace with no running trial is a no-op.
// trial.ErrNotFound: unknown workspace. trial.ErrPaidPlan: sku is live on a
// non-trial row, which is left alone.
func (s *PostgresStore) EndTrial(ctx context.Context, wsID string, sku products.SKU) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var one int
		if err := tx.QueryRow(ctx, `select 1 from workspaces where id=$1`, wsID).Scan(&one); err != nil {
			return notFoundIfBadRef(err, trial.ErrNotFound)
		}
		state, period, err := trialRow(ctx, tx, wsID, sku)
		switch {
		case err != nil:
			return err
		case !products.Live(state):
			return nil
		case period != products.PeriodTrial:
			return trial.ErrPaidPlan
		}
		if _, err := tx.Exec(ctx,
			`update workspace_products set state='canceled', current_period_end=now(), updated_at=now()
			  where workspace_id=$1 and sku=$2`, wsID, string(sku)); err != nil {
			return err
		}
		return logTrialAdjustment(ctx, tx, wsID, sku)
	})
}
