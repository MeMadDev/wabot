package bot

import (
	"context"
	"time"

	"github.com/memaddev/wabot/internal/consent"
	"github.com/memaddev/wabot/internal/petshop"
	"github.com/memaddev/wabot/internal/subjects"
)

// PetParent is a customer of a pet shop with their pets (the "Pet parents" list).
type PetParent struct {
	Profile Profile
	Pets    []subjects.Subject
	// Reminders is the customer's reminders consent; nil = never asked.
	Reminders *consent.Consent
	// WhatsAppOptedOut: the customer opted out of WhatsApp from Pets (a STOP to
	// the Pets number) or of every mode.
	WhatsAppOptedOut bool
}

// MaxPetParentsList caps one ListPetParents page (also the default).
const MaxPetParentsList = 200

// ListPetParents returns the workspace's customers that have at least one pet or
// at least one live (not voided) counter bill, most recently active first (limit
// <= 0 or above MaxPetParentsList = the cap), each with every pet, the reminders
// consent and the full WhatsApp opt-out. Driven from the pet / bill side, so the
// workspace's other contacts are never scanned. Three queries per page.
func (s *PostgresStore) ListPetParents(ctx context.Context, wsID string, limit int) ([]PetParent, error) {
	if limit <= 0 || limit > MaxPetParentsList {
		limit = MaxPetParentsList
	}
	rows, err := s.pool.Query(ctx, `with parents as (
		  select customer_profile_id as pid from subjects where workspace_id = $1
		  union
		  select customer_profile_id from orders
		   where workspace_id = $1 and source = $3 and status <> $4 and customer_profile_id is not null)
		`+profileSelectBase+`
		  join parents on parents.pid = customer_profiles.id
		 where workspace_id = $1
		 order by last_activity_at desc nulls last, id limit $2`,
		wsID, limit, petshop.OrderSource, petshop.OrderVoidStatus)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PetParent{}
	idx := map[string]int{}
	ids := []string{}
	for rows.Next() {
		p, err := scanProfileRow(rows)
		if err != nil {
			return nil, err
		}
		idx[p.ID] = len(out)
		ids = append(ids, p.ID)
		out = append(out, PetParent{Profile: p, Pets: []subjects.Subject{}})
	}
	if err := rows.Err(); err != nil || len(ids) == 0 {
		return out, err
	}
	if err := s.fillPetParentPets(ctx, wsID, ids, idx, out); err != nil {
		return nil, err
	}
	if err := s.fillPetParentConsent(ctx, wsID, ids, idx, out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *PostgresStore) fillPetParentPets(ctx context.Context, wsID string, ids []string, idx map[string]int, out []PetParent) error {
	rows, err := s.pool.Query(ctx, `select `+subjectColumns+` from subjects
		 where workspace_id=$1 and customer_profile_id = any($2::uuid[])
		 order by (status <> 'active'), lower(name), id`, wsID, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		sub, err := scanSubject(rows)
		if err != nil {
			return err
		}
		if i, ok := idx[sub.CustomerProfileID]; ok {
			out[i].Pets = append(out[i].Pets, sub)
		}
	}
	return rows.Err()
}

// fillPetParentConsent loads each profile's reminders consent and Pets opt-out.
func (s *PostgresStore) fillPetParentConsent(ctx context.Context, wsID string, ids []string, idx map[string]int, out []PetParent) error {
	rows, err := s.pool.Query(ctx, `
		select cp.id::text, coalesce(rc.status, ''), coalesce(rc.source, ''), coalesce(rc.captured_by, ''), rc.captured_at,
		       `+whatsAppOptedOutSQL("cp.workspace_id", "cp.phone_normalized", "$4::text[]", 5)+`
		  from customer_profiles cp
		  left join contact_consents rc
		         on rc.workspace_id = cp.workspace_id and rc.customer_profile_id = cp.id and rc.category = $3
		 where cp.workspace_id = $1 and cp.id = any($2::uuid[])`,
		append([]any{wsID, ids, consent.CategoryReminders, []string{VerticalPetShop}}, whatsAppOptedOutArgs()...)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var status, source, by string
		var at *time.Time
		var optedOut bool
		if err := rows.Scan(&id, &status, &source, &by, &at, &optedOut); err != nil {
			return err
		}
		i, ok := idx[id]
		if !ok {
			continue
		}
		out[i].WhatsAppOptedOut = optedOut
		if status != "" && at != nil {
			out[i].Reminders = &consent.Consent{WorkspaceID: wsID, CustomerProfileID: id,
				Category: consent.CategoryReminders, Status: consent.Status(status), Source: consent.Source(source),
				CapturedBy: by, CapturedAt: *at}
		}
	}
	return rows.Err()
}
