package bot

import (
	"context"

	"github.com/memaddev/wabot/internal/subjects"
)

// PetParent is a customer of a pet shop with their pets (the "Pet parents" list).
type PetParent struct {
	Profile Profile
	Pets    []subjects.Subject
}

// MaxPetParentsList caps one ListPetParents page (also the default).
const MaxPetParentsList = 200

// ListPetParents returns the workspace's customers that have at least one pet,
// most recently active first (limit <= 0 or above MaxPetParentsList = the cap),
// each with every pet.
func (s *PostgresStore) ListPetParents(ctx context.Context, wsID string, limit int) ([]PetParent, error) {
	if limit <= 0 || limit > MaxPetParentsList {
		limit = MaxPetParentsList
	}
	rows, err := s.pool.Query(ctx, profileSelectBase+`
		 where workspace_id=$1 and exists (select 1 from subjects su
		       where su.workspace_id = customer_profiles.workspace_id and su.customer_profile_id = customer_profiles.id)
		 order by last_activity_at desc nulls last, id limit $2`, wsID, limit)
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
	prow, err := s.pool.Query(ctx, `select `+subjectColumns+` from subjects
		 where workspace_id=$1 and customer_profile_id = any($2::uuid[])
		 order by (status <> 'active'), lower(name), id`, wsID, ids)
	if err != nil {
		return nil, err
	}
	defer prow.Close()
	for prow.Next() {
		sub, err := scanSubject(prow)
		if err != nil {
			return nil, err
		}
		if i, ok := idx[sub.CustomerProfileID]; ok {
			out[i].Pets = append(out[i].Pets, sub)
		}
	}
	return out, prow.Err()
}
