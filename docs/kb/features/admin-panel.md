# Admin panel (`/admin/*`) — the operator's screens

verified: 2026-12-11 (business page built and opened against mocked APIs at 1440/390, light/dark; the Today, Businesses, Workspaces, Bots and search rows are written from the spec and not yet checked against their code)

## What it does, for whom
Where we, the operator, run the platform for customers: see accounts, grant or revoke products,
set a workspace's mode, set prices, watch logs and AI health, track work. Status: **live.**
Only platform admins (Supabase `app_metadata.role == "admin"`).

## Journeys
**Customer / Owner:** never see it. An owner who is also an admin gets an "Admin Panel" menu
entry (`web/lib/nav.ts`) and the `/payments` page.

**Operator** — full table with files and endpoints: `docs/kb/product/SURFACES.md` §3.
***In flight 2026-12-11 (dev `demo-data-mobile-qa`, spec `docs/plans/ADMIN_UX_AUDIT.md` §3):***
the rows below describe the reworked panel; on `main` the business page still has one-tap
Grant / Revoke and the Overview is a snapshot.
| I want to… | Go to | Control |
|---|---|---|
| See what needs me today | `/admin` (Today) | "Needs you" rows Now / Soon / FYI, each with one action; Health card |
| Find a business | `/admin/users` (Businesses) or the sidebar search (⌘K) | business name, email or WhatsApp number; Status / Mode / Sort dropdowns |
| See a shop's state at a glance | `/admin/users/[userId]` header | mode, access and problem chips; WhatsApp · Messages this month · Trial |
| Make WhatsApp AI live for them, free | same → **Access** tab | **Turn on free** → confirm |
| Turn WhatsApp AI off | same → Access | **Turn off** → confirm (back to test: test chat kept, nothing sends). A paid plan can't be turned off here: the owner cancels on Billing |
| Products not sold yet (Website, Reviews, Instagram, Marketing, All-Access) | same → Access → **Other products (not sold yet)** | Turn on free / Turn off, confirmed |
| Put them in pet mode, start / extend / end a trial | same → **Pet shop** tab (or Access → **Set up as a pet shop…** on a non-pet shop) | `docs/kb/features/pet-mode.md` |
| See their usage, give more messages | same → **WhatsApp** tab | type an amount (1–50,000) → **Add…** → confirm; can't be taken back |
| Pause / resume a customer's bot | same → WhatsApp → Bots | **Pause replies** / **Resume replies**, both confirmed (also on `/admin/bots`); B3 (a 409 shows the server text + "Nothing changed.") |
| Check a shop's push notifications (devices, last 20 pings, why one was held) | same → WhatsApp → **Notifications** card | **Send a test to the owner's phones**; **Remove all devices…** → confirm (lost or sold phone). `web/components/admin/NotificationsCard.tsx`, `internal/httpapi/notifications_admin.go` |
| See what they paid | same → **Payments** | read-only |
| Keep a note on a shop | same → **Notes** | Admin notes + Save notes |
| Wipe their test content | same → Notes → Danger zone | type the email to confirm |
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
- *(in flight)* Every such action asks first with an inline `ConfirmRow`
  (`web/components/admin/petAdminUi.tsx`: says what the owner will notice; Esc or Cancel changes
  nothing) and ends in a `role="status"` line. Admin buttons are 44 px tall below `sm`.
- *(in flight)* Access and problem chips come from one place, `web/lib/adminStatus.ts`; search
  from `web/lib/adminSearch.ts`. The legacy `workspaces.plan` field plays no part in go-live and
  is shown only in the closed "Old plan field" disclosure (founder decision D1 pending).

## Tests and evals
`internal/httpapi/admin_authz_test.go` (*in flight*), `admin_pet_test.go` (*in flight*),
`idor_test.go`, `billing_quota_test.go` (admin top-up). Manual: `docs/reference/TEST.md` §3 E.

## Known gaps
- B4 (admin action log) is not built; there is no History card. B1–B3 are required by the screens
  (no feature detection). An admin pause (`bots.admin_paused`, 0067) survives owner saves,
  reconnects and delete; it stops replies only, not owner-started broadcasts (founder decision open).
- No audit trail of admin actions until B4 (ledger rows exist for billing only).
- No undo for a message top-up (D5); no admin turn-off of a paid plan (D3); a free WhatsApp grant
  has no end date (D4).
- `ADMIN_FEATURES.md` predates pet mode and the price terms.
