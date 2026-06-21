# Workspace Architecture Plan — SmartSeller
**Status**: Approved for implementation  
**Decision**: Option B — `workspaces` table (future-proof, team-ready)  
**Author**: Engineering team  
**Prerequisite reading**: [CLAUDE.md](../../CLAUDE.md), [HANDOFF.md](../../HANDOFF.md), [PRD.md](../../PRD.md)

---

## 1. Why Option B (not Option A)

Option A (`owner_id` on every table) works for "one user = one bot" but breaks the moment we need:
- Multiple team members on one account (salon owner + assistant both manage the same bot)
- One user with multiple sub-workspaces (an agency managing clients)
- Subscription plan attached to the workspace, not the user

Option B introduces a `workspaces` table that sits between the Supabase user and all their data. The user owns the workspace; the workspace owns the data. This is how Linear, Notion, Vercel, and Slack all work.

The extra migration effort now saves a painful refactor later when we have paying customers.

---

## 2. Conceptual Model

```
auth.users (Supabase)
    │
    │ 1 : 1 (for now; 1 : many later for teams)
    ▼
workspaces
    │  name, plan, billing info, settings
    │
    ├──── bots ──────── products
    │         └──────── messages
    │         └──────── events
    │         └──────── bot_usage
    │         └──────── public_usage
    │
    ├──── (future) website_config
    ├──── (future) instagram_config
    └──── (future) marketing_config
```

Key insight: **only `bots` needs a direct `workspace_id` column**. Every other table links to a bot via `bot_id`, so workspace membership is inherited through the bot chain. We avoid polluting every table with redundant foreign keys.

---

## 3. Database Schema (DB Engineer)

### 3.1 New table: `workspaces`

```sql
-- Migration 0006_workspaces.sql

CREATE TABLE IF NOT EXISTS workspaces (
    id           UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id     UUID        NOT NULL,          -- auth.users.id (Supabase sub claim)
    name         TEXT        NOT NULL DEFAULT '',
    plan         TEXT        NOT NULL DEFAULT 'free_trial',
    -- plan values: free_trial | starter | growth | pro
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- One workspace per user for now (enforced; relax for teams later)
CREATE UNIQUE INDEX IF NOT EXISTS workspaces_owner_uniq ON workspaces (owner_id);
CREATE INDEX        IF NOT EXISTS workspaces_owner_idx  ON workspaces (owner_id);

-- Auto-update updated_at
CREATE OR REPLACE FUNCTION set_workspace_updated_at()
RETURNS TRIGGER AS $$ BEGIN NEW.updated_at = now(); RETURN NEW; END; $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS workspaces_set_updated_at ON workspaces;
CREATE TRIGGER workspaces_set_updated_at
    BEFORE UPDATE ON workspaces
    FOR EACH ROW EXECUTE FUNCTION set_workspace_updated_at();
```

### 3.2 Add `workspace_id` to `bots`

```sql
-- Add workspace_id to bots (nullable first, required after backfill)
ALTER TABLE bots ADD COLUMN IF NOT EXISTS workspace_id UUID REFERENCES workspaces(id) ON DELETE CASCADE;
CREATE INDEX IF NOT EXISTS bots_workspace_idx ON bots (workspace_id);
```

### 3.3 Existing data backfill (one-time, run after migration)

```sql
-- Step 1: Create a workspace for the existing admin user
INSERT INTO workspaces (owner_id, name, plan)
SELECT id, 'SmartSeller Admin', 'pro'
FROM auth.users
WHERE email = 'devanshkhandelwal930@gmail.com'
ON CONFLICT (owner_id) DO NOTHING;

-- Step 2: Assign all existing bots to that workspace
UPDATE bots
SET workspace_id = (
    SELECT w.id FROM workspaces w
    JOIN auth.users u ON u.id = w.owner_id
    WHERE u.email = 'devanshkhandelwal930@gmail.com'
)
WHERE workspace_id IS NULL;

-- Step 3: Verify — should return 0 unassigned bots
SELECT COUNT(*) FROM bots WHERE workspace_id IS NULL;
```

### 3.4 Enforce NOT NULL after backfill

```sql
-- Run ONLY after backfill returns 0 from Step 3 above
ALTER TABLE bots ALTER COLUMN workspace_id SET NOT NULL;
```

### 3.5 What about plan storage?

Currently plan is stored in Supabase `raw_user_meta_data` (set by admin panel). After this migration, **plan moves to `workspaces.plan`**. The admin panel will write to `workspaces.plan` via a Go API endpoint instead of Supabase user_metadata. This is cleaner — plan is a business concept that belongs in our database, not in auth metadata.

---

## 4. Go Backend Implementation (Backend Engineer)

### 4.1 New types in `internal/bot/`

```go
// workspace.go (new file)
package bot

import "time"

type Workspace struct {
    ID        string    `json:"id"`
    OwnerID   string    `json:"owner_id"`
    Name      string    `json:"name"`
    Plan      string    `json:"plan"`
    CreatedAt time.Time `json:"created_at"`
    UpdatedAt time.Time `json:"updated_at"`
}

// WorkspaceStore is implemented by PostgresStore.
type WorkspaceStore interface {
    // GetOrCreateWorkspace returns the workspace for ownerID, creating one
    // if it doesn't exist yet. Safe to call on every request.
    GetOrCreateWorkspace(ownerID string) (Workspace, error)

    // GetWorkspace fetches by workspace ID (used by admin routes).
    GetWorkspace(id string) (Workspace, error)

    // UpdateWorkspace saves name/plan changes.
    UpdateWorkspace(ws Workspace) (Workspace, error)

    // ListWorkspaces returns all workspaces (admin only).
    ListWorkspaces() ([]Workspace, error)
}
```

### 4.2 Changes to `Store` interface

```go
// Current Store interface gets workspace-aware variants:

type Store interface {
    // Workspace-scoped (regular users)
    ListByWorkspace(workspaceID string) ([]BotConfig, error)
    GetInWorkspace(id, workspaceID string) (BotConfig, error)
    SaveInWorkspace(cfg BotConfig, workspaceID string) (BotConfig, error)
    DeleteInWorkspace(id, workspaceID string) error

    // Unscoped (admin panel — no workspace filter)
    List() ([]BotConfig, error)
    Get(id string) (BotConfig, error)
    Save(cfg BotConfig) (BotConfig, error)
    Delete(id string) error
}
```

### 4.3 Context keys — extend `auth.go`

```go
// Add to the existing context key set:
type ctxKeyOwnerType struct{}
var ctxKeyOwner = ctxKeyOwnerType{}

// ownerFromCtx returns the Supabase user UUID (JWT "sub" claim).
func ownerFromCtx(ctx context.Context) string {
    v, _ := ctx.Value(ctxKeyOwner).(string)
    return v
}

// In requireAuth, after JWT parse, add:
if sub, ok := claims["sub"].(string); ok && sub != "" {
    r = r.WithContext(context.WithValue(r.Context(), ctxKeyOwner, sub))
}
```

### 4.4 New middleware: `requireWorkspace`

```go
// Runs after requireAuth. Gets (or auto-creates) the workspace for the
// current user and stores it in context. Regular user routes use this.
func (s *Server) requireWorkspace(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        ownerID := ownerFromCtx(r.Context())
        if ownerID == "" {
            writeErr(w, http.StatusUnauthorized, errors.New("no owner in context"))
            return
        }
        ws, ok := s.store.(bot.WorkspaceStore)
        if !ok {
            writeErr(w, http.StatusInternalServerError, errors.New("workspace store not available"))
            return
        }
        workspace, err := ws.GetOrCreateWorkspace(ownerID)
        if err != nil {
            writeErr(w, http.StatusInternalServerError, err)
            return
        }
        r = r.WithContext(context.WithValue(r.Context(), ctxKeyWorkspace, workspace.ID))
        next.ServeHTTP(w, r)
    })
}
```

### 4.5 Route split: user routes vs admin routes

```go
// adminRoutes splits into two groups:
func (s *Server) adminRoutes(r chi.Router) {
    r.Use(s.cors)
    r.Use(s.requireAuth)
    r.Options("/*", ...)

    // Platform admin endpoints (no workspace filter)
    r.Route("/admin", s.platformAdminRoutes)

    // User-facing endpoints (workspace-scoped)
    r.Group(func(r chi.Router) {
        r.Use(s.requireWorkspace)  // ← auto creates workspace, stores ID in ctx

        r.Get("/stats", s.dashboardStats)        // scoped to workspace
        r.Get("/bots", s.listBots)               // scoped to workspace
        r.Post("/bots", s.saveBot)               // saved to workspace
        r.Post("/bots/generate", s.generateBot)  // saved to workspace
        r.Get("/bots/{id}", s.getBot)            // must be in workspace
        r.Put("/bots/{id}", s.saveBot)           // must be in workspace
        r.Delete("/bots/{id}", s.deleteBot)      // must be in workspace
        // ... all other user routes
    })
}
```

### 4.6 Handler changes (example — `listBots`)

```go
// Before:
func (s *Server) listBots(w http.ResponseWriter, _ *http.Request) {
    bots, err := s.store.List()
    // ...
}

// After:
func (s *Server) listBots(w http.ResponseWriter, r *http.Request) {
    workspaceID := workspaceFromCtx(r.Context())
    bots, err := s.store.ListByWorkspace(workspaceID)
    // ...
}
```

All other handlers follow the same pattern. Admin panel handlers continue using the unscoped `List()`, `Get()`, etc.

### 4.7 PostgresStore SQL changes

```go
func (s *PostgresStore) ListByWorkspace(wsID string) ([]BotConfig, error) {
    rows, err := s.pool.Query(ctx,
        `SELECT ... FROM bots WHERE workspace_id = $1 ORDER BY created_at DESC`,
        wsID,
    )
    // ...
}

func (s *PostgresStore) GetOrCreateWorkspace(ownerID string) (Workspace, error) {
    var ws Workspace
    err := s.pool.QueryRow(ctx, `
        INSERT INTO workspaces (owner_id, name, plan)
        VALUES ($1, '', 'free_trial')
        ON CONFLICT (owner_id) DO UPDATE SET owner_id = EXCLUDED.owner_id
        RETURNING id, owner_id, name, plan, created_at, updated_at
    `, ownerID).Scan(&ws.ID, &ws.OwnerID, &ws.Name, &ws.Plan, &ws.CreatedAt, &ws.UpdatedAt)
    return ws, err
}
```

---

## 5. Frontend Implementation (Frontend Engineer)

**Minimal changes required.** The backend transparently scopes data — the frontend doesn't need to know about workspaces for the MVP.

### 5.1 What changes

| File | Change |
|---|---|
| `lib/api.ts` | Add `getWorkspace()`, `updateWorkspace()` calls |
| `app/settings/page.tsx` | Show workspace name + plan (from API, not user_metadata) |
| `app/admin/users/[userId]/page.tsx` | Update plan via workspace API instead of Supabase metadata |
| `app/setup/page.tsx` | No changes — bot creation automatically goes into user's workspace |

### 5.2 What does NOT change

- Dashboard, Conversations, Orders, Products, Test Chat — all unchanged
- Sidebar navigation — unchanged
- Bot creation wizard — unchanged
- Admin panel pages — admin routes bypass workspace, already see everything

### 5.3 New `/api/workspace` endpoint (optional, Phase 2)

For the settings page to let users rename their workspace:
```
GET  /api/workspace       → returns current user's workspace
PUT  /api/workspace       → update name
```

---

## 6. Admin Panel Updates

The admin panel already has `ListWorkspaces()` and `UpdateWorkspace()` in mind. After this migration:

- `/admin/users` shows each user's workspace with their plan from `workspaces.plan`
- `/admin/users/[userId]` plan change writes to `workspaces.plan` (not user_metadata)
- `/admin/bots` shows `workspace_id` per bot (which user it belongs to)

This gives the admin panel proper per-customer visibility.

---

## 7. Build Order (Atomic — must ship as one deploy)

### Phase 1 — Database (do first, no code deploy yet)

```
[ ] 1a. Write migration 0006_workspaces.sql
[ ] 1b. Test migration on a local Postgres instance (not Supabase yet)
[ ] 1c. Run migration on Supabase via SQL editor (CREATE TABLE + ALTER TABLE)
[ ] 1d. Run backfill SQL (assign existing data to admin workspace)
[ ] 1e. Verify: SELECT COUNT(*) FROM bots WHERE workspace_id IS NULL → should be 0
[ ] 1f. ALTER TABLE bots ALTER COLUMN workspace_id SET NOT NULL
[ ] 1g. Verify admin can still see all bots in the CRM (old code still runs, workspace_id is just a new column it ignores)
```

### Phase 2 — Backend (Go)

```
[ ] 2a. Add workspace.go — Workspace type + WorkspaceStore interface
[ ] 2b. Implement GetOrCreateWorkspace, ListByWorkspace, GetInWorkspace, etc. in PostgresStore
[ ] 2c. Extend requireAuth to extract sub (owner_id) into context
[ ] 2d. Add requireWorkspace middleware
[ ] 2e. Split adminRoutes into workspace-scoped group + admin group
[ ] 2f. Update all handler functions to use workspaceID from context
[ ] 2g. go build ./... && go test ./... — all pass
[ ] 2h. Local test: two different JWT tokens (admin + test user) see separate data
```

### Phase 3 — Frontend

```
[ ] 3a. Add /signup page (email + password registration via Supabase)
[ ] 3b. Update settings/page.tsx to read plan from workspace API
[ ] 3c. Update admin plan editor to write to workspace API
[ ] 3d. Wire "Start Free Trial" on site/ → /signup
[ ] 3e. npm run build — zero errors
```

### Phase 4 — Deploy (single coordinated deploy)

```
[ ] 4a. Confirm DB migration + backfill done (from Phase 1)
[ ] 4b. Push backend + frontend together
[ ] 4c. Wait for Render + Vercel deploy
[ ] 4d. Smoke test as admin: all existing bots visible ✓
[ ] 4e. Smoke test as new test user: sees no bots, creates one, it's isolated ✓
[ ] 4f. Admin panel: both users visible with their workspaces ✓
```

---

## 8. Rollback Plan

If something goes wrong after deploy:

| Issue | Rollback |
|---|---|
| Migration broke the DB | Workspace table is additive — old code still works (just ignores workspace_id) |
| Bots disappeared for admin | Revert Go code to previous commit (Render re-deploys), data is untouched |
| New user can see old data | Bug in requireWorkspace middleware — revert backend, investigate |
| Backfill was wrong | Re-run backfill SQL, it's idempotent (ON CONFLICT DO UPDATE) |

The DB migration is **non-destructive** — it only adds columns and tables. Rolling back the code leaves the DB in a valid state with the old code running fine.

---

## 9. Testing Checklist (QA)

```
Admin account (devanshkhandelwal930@gmail.com):
  [ ] Sees all existing bots (Indian Block Prints etc.)
  [ ] Can create, edit, delete bots
  [ ] Admin panel (/admin) shows all workspaces
  [ ] Admin panel shows Indian Block Prints bot in the admin workspace

New test account (create one fresh):
  [ ] Signs up via /signup
  [ ] Sees empty dashboard (no bots)
  [ ] Creates a new bot via /setup
  [ ] New bot appears in their dashboard
  [ ] Admin's bots are NOT visible to this new user
  [ ] Admin panel shows this new user with 1 bot in their workspace

Cross-contamination check:
  [ ] Log in as admin, note bot count N
  [ ] Log in as test user in another browser, create a bot
  [ ] Log back in as admin — still see N bots (test user's bot not visible in user view)
  [ ] Admin PANEL (/admin/bots) shows N+1 bots total ✓
```

---

## 10. Future Extensibility

Because we used a `workspaces` table:

**Team collaboration** (Phase H):
```sql
CREATE TABLE workspace_members (
    workspace_id UUID REFERENCES workspaces(id),
    user_id      UUID NOT NULL,   -- auth.users.id
    role         TEXT NOT NULL DEFAULT 'member',  -- owner | admin | member
    invited_at   TIMESTAMPTZ DEFAULT now(),
    PRIMARY KEY (workspace_id, user_id)
);
```
One query change in `requireWorkspace`: instead of `WHERE owner_id = $1`, do `JOIN workspace_members WHERE user_id = $1`.

**Agency / multi-workspace** (Phase I):
Remove `UNIQUE` constraint on `workspaces(owner_id)`. The `requireWorkspace` middleware lets users switch active workspace (stored in a cookie or query param).

**All four pillars**:
```sql
ALTER TABLE website_config    ADD COLUMN workspace_id UUID REFERENCES workspaces(id);
ALTER TABLE instagram_config  ADD COLUMN workspace_id UUID REFERENCES workspaces(id);
ALTER TABLE marketing_config  ADD COLUMN workspace_id UUID REFERENCES workspaces(id);
```
Every new pillar gets `workspace_id` from day one — no retrofitting.

---

## 11. Open Questions (resolve before implementation)

| # | Question | Owner | Answer |
|---|---|---|---|
| 1 | Should `workspaces.name` default to the user's email or be blank until they set it? | Product | Blank — prompt on first login via onboarding |
| 2 | When `GetOrCreateWorkspace` creates a new workspace, should it send a welcome email? | Product | Not in MVP |
| 3 | Do we keep plan in `raw_user_meta_data` as a fallback during the transition? | Backend | Yes, for 2 weeks after deploy, then remove |
| 4 | Should the webhook route (`/webhook`) also scope messages to a workspace? | Backend | Webhooks are scoped via `bot_id` → `workspace_id` naturally — no change needed |
| 5 | What happens to `public_usage` rate limits — per bot or per workspace? | Backend | Keep per-bot for now |

---

## 12. Effort Estimate

| Phase | Engineer | Est. Time |
|---|---|---|
| DB migration + backfill | DB Engineer | 2 hours |
| Go backend (types, store, middleware, handlers) | Backend | 4-5 hours |
| Frontend (signup + settings update) | Frontend | 2 hours |
| Integration testing | All | 1-2 hours |
| **Total** | | **~1.5 days** |

---

## Sign-off

Before any code is written, the following must be agreed:

- [ ] Product: build order confirmed, rollback plan accepted
- [ ] DB Engineer: schema approved, backfill SQL reviewed
- [ ] Backend Engineer: interface design approved, middleware pattern agreed
- [ ] Frontend Engineer: no breaking UI changes confirmed

**Rule**: Do not merge Phase 3 (signup) until Phase 1 (DB) and Phase 2 (backend scoping) are fully deployed and smoke-tested. Data isolation must be live before new users can sign up.
