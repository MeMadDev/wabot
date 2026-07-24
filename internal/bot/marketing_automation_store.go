package bot

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/marketing"
)

// PostgresStore implements marketing.AutomationStore — order-event automations (M3).
var _ marketing.AutomationStore = (*PostgresStore)(nil)

const marketingAutomationCols = `workspace_id::text, event, enabled, freeform_body, coalesce(template_id::text,''), variables, created_at, updated_at`

func scanAutomation(row interface{ Scan(...any) error }) (marketing.Automation, error) {
	var a marketing.Automation
	var vars []byte
	var created, updated time.Time
	if err := row.Scan(&a.WorkspaceID, &a.Event, &a.Enabled, &a.FreeformBody, &a.TemplateID, &vars, &created, &updated); err != nil {
		return marketing.Automation{}, err
	}
	if len(vars) > 0 {
		_ = json.Unmarshal(vars, &a.Variables)
	}
	a.CreatedAt = created.Format(time.RFC3339)
	a.UpdatedAt = updated.Format(time.RFC3339)
	return a, nil
}

func (s *PostgresStore) ListMarketingAutomations(wsID string) ([]marketing.Automation, error) {
	rows, err := s.pool.Query(context.Background(),
		`select `+marketingAutomationCols+` from marketing_automations where workspace_id=$1`, wsID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []marketing.Automation
	for rows.Next() {
		a, err := scanAutomation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// GetMarketingAutomation returns the saved automation for an event, or a zero-value
// (disabled) Automation when none exists — so callers can treat "no row" as off.
func (s *PostgresStore) GetMarketingAutomation(wsID, event string) (marketing.Automation, error) {
	row := s.pool.QueryRow(context.Background(),
		`select `+marketingAutomationCols+` from marketing_automations where workspace_id=$1 and event=$2`, wsID, event)
	a, err := scanAutomation(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return marketing.Automation{WorkspaceID: wsID, Event: event, Enabled: false}, nil
	}
	return a, err
}

func (s *PostgresStore) SaveMarketingAutomation(wsID string, a marketing.Automation) error {
	_, err := s.pool.Exec(context.Background(),
		`insert into marketing_automations (workspace_id, event, enabled, freeform_body, template_id, variables)
		 values ($1,$2,$3,$4,$5,$6)
		 on conflict (workspace_id, event) do update set
		   enabled=excluded.enabled, freeform_body=excluded.freeform_body,
		   template_id=excluded.template_id, variables=excluded.variables`,
		wsID, a.Event, a.Enabled, a.FreeformBody, nullUUID(a.TemplateID), marshalBindings(a.Variables))
	return err
}
