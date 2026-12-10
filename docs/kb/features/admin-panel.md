# Admin panel (`/admin/*`) — the operator's screens

verified: 2026-12-10 (pages, menu and routes checked in the code; screens not opened in a browser)

## What it does, for whom
Where we, the operator, run the platform for customers: see accounts, grant or revoke products,
set a workspace's mode, set prices, watch logs and AI health, track work. Status: **live.**
Only platform admins (Supabase `app_metadata.role == "admin"`).

## Journeys
**Customer / Owner:** never see it. An owner who is also an admin gets an "Admin Panel" menu
entry (`web/lib/nav.ts`) and the `/payments` page.

**Operator** — full table with files and endpoints: `docs/kb/product/SURFACES.md` §3
| I want to… | Go to | Control |
|---|---|---|
| Find a customer | `/admin/users` | search + filters (plan, WhatsApp; pet filters *in flight*) |
| Make a product live for them, free | `/admin/users/[userId]` | product row **Grant** |
| Take a product away | same | **Revoke** |
| Put them in pet mode, grant pet tools or a trial | same → Pet shop card | `docs/kb/features/pet-mode.md` |
| See their usage, give more messages | same → WhatsApp usage card | add messages |
| See what they paid | same → payments ledger | read-only |
| Wipe their test content | same → Danger zone | type the email to confirm |
| Change a price or mark a product sellable | `/admin/pricing` | edit + Save |
| See every bot / tenant | `/admin/bots`, `/admin/workspaces` | read; clean up orphans |
| Check whether replies are failing | red banner on every admin page; `/admin/logs` | read; ask-the-logs |
| Tune the Brain | `/admin/agents` | default skills, per-workspace overrides |
| Per-client reviews settings | `/admin/reviews` | edit |
| Our to-dos / the agent ticket board | `/admin/tasks`, `/admin/dev-flow` | tasks: edit; dev-flow: read-only |
NO SCREEN (do not tell anyone to "do it in admin"): edit a customer's bot, facts or templates;
refunds; move a WhatsApp number; change env switches; impersonate a user; a clinic mode.

## Data and endpoints
- Shell and gate: `web/app/admin/layout.tsx` (asks `GET /api/admin/me`), `web/components/AdminShell.tsx`.
- Server: `internal/httpapi/platform_admin.go` (`requirePlatformAdmin` group), `admin_pet.go`,
  `admin_tasks.go`, `admin_devflow.go`, `admin_logs.go`, `admin_logs_ask.go`, `ai_health.go`.
- API methods: the `admin…` functions in `web/lib/api.ts`.
- Older reference (2026-06, partly stale): `docs/reference/ADMIN_FEATURES.md`.

## Truth sources
The price book is edited here and nowhere else (`docs/kb/product/TRUTH_SOURCES.md` §1).

## Invariants
- Every `/api/admin/*` route except `/me` is behind `requirePlatformAdmin`; a normal user gets 403.
- The server never runs without auth in production (`AUTH_DISABLED=dev` is refused on Render).
- CORS preflight for this subrouter comes from the router middleware `answerPreflight` (`docs/kb/code/GOTCHAS.md`).
- A grant is explicit: nothing is auto-granted on boot. Reset keeps the workspace,
  entitlements and the billing ledger.
- The dev-flow board is read-only over HTTP; writes go through `cmd/ticket`.
- An admin action that a customer feels (grant, revoke, mode, trial) shows its result on the
  same screen, and the customer's screen reflects it on the next page load.

## Tests and evals
`internal/httpapi/admin_authz_test.go` (*in flight*), `admin_pet_test.go` (*in flight*),
`idor_test.go`, `billing_quota_test.go` (admin top-up). Manual: `docs/reference/TEST.md` §3 E.

## Known gaps
- No list of pending requests across customers other than the `/admin/users` filter (*in flight*).
- No audit trail screen for admin actions (ledger rows exist for billing only).
- `ADMIN_FEATURES.md` predates pet mode and the price terms.
