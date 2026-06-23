package bot

import (
	"context"
	"fmt"
	"time"
)

// AdminTask is one row of the platform-admin task board (ADMIN_TASKS_LOGGING_PLAN.md
// Part A). Tasks are platform-wide, not workspace-scoped. A task with ParentID set
// is a sub-task of that parent (one level of nesting).
type AdminTask struct {
	ID        string     `json:"id"`
	ParentID  string     `json:"parent_id,omitempty"`
	Title     string     `json:"title"`
	Detail    string     `json:"detail"`
	Category  string     `json:"category"`  // development|integration|uiux|partnership|marketing|infra
	Status    string     `json:"status"`    // backlog|todo|in_progress|blocked|done
	Priority  string     `json:"priority"`  // p0|p1|p2|medium|low
	SourceDoc string     `json:"source_doc"`
	SortOrder int        `json:"sort_order"`
	DueDate   *time.Time `json:"due_date,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// Allowed enum values — validated in the handler so the DB never holds junk.
var (
	TaskCategories = map[string]bool{"development": true, "integration": true, "uiux": true, "partnership": true, "marketing": true, "infra": true}
	TaskStatuses   = map[string]bool{"backlog": true, "todo": true, "in_progress": true, "blocked": true, "done": true}
	TaskPriorities = map[string]bool{"p0": true, "p1": true, "p2": true, "medium": true, "low": true}
)

// ListTasks returns every task ordered for stable display (parents and sub-tasks
// interleaved; the frontend nests by parent_id).
func (s *PostgresStore) ListTasks(ctx context.Context) ([]AdminTask, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, coalesce(parent_id::text,''), title, detail, category, status,
		       priority, source_doc, sort_order, due_date, created_at, updated_at
		FROM admin_tasks
		ORDER BY sort_order, created_at`)
	if err != nil {
		return nil, fmt.Errorf("list tasks: %w", err)
	}
	defer rows.Close()

	var out []AdminTask
	for rows.Next() {
		var t AdminTask
		if err := rows.Scan(&t.ID, &t.ParentID, &t.Title, &t.Detail, &t.Category,
			&t.Status, &t.Priority, &t.SourceDoc, &t.SortOrder, &t.DueDate,
			&t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// CreateTask inserts a task and returns it with the generated id + timestamps.
func (s *PostgresStore) CreateTask(ctx context.Context, t AdminTask) (AdminTask, error) {
	var parent any
	if t.ParentID != "" {
		parent = t.ParentID
	}
	err := s.pool.QueryRow(ctx, `
		INSERT INTO admin_tasks (parent_id, title, detail, category, status, priority, source_doc, sort_order, due_date)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id::text, created_at, updated_at`,
		parent, t.Title, t.Detail, t.Category, t.Status, t.Priority, t.SourceDoc, t.SortOrder, t.DueDate,
	).Scan(&t.ID, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return AdminTask{}, fmt.Errorf("create task: %w", err)
	}
	return t, nil
}

// UpdateTask updates the editable fields of a task.
func (s *PostgresStore) UpdateTask(ctx context.Context, id string, t AdminTask) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE admin_tasks
		SET title=$2, detail=$3, category=$4, status=$5, priority=$6, source_doc=$7,
		    sort_order=$8, due_date=$9, updated_at=now()
		WHERE id=$1::uuid`,
		id, t.Title, t.Detail, t.Category, t.Status, t.Priority, t.SourceDoc, t.SortOrder, t.DueDate)
	if err != nil {
		return fmt.Errorf("update task: %w", err)
	}
	return nil
}

// DeleteTask removes a task (and its sub-tasks via ON DELETE CASCADE).
func (s *PostgresStore) DeleteTask(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM admin_tasks WHERE id=$1::uuid`, id)
	if err != nil {
		return fmt.Errorf("delete task: %w", err)
	}
	return nil
}

// SeedTasksIfEmpty pre-loads the roadmap extracted from the plan docs, but only
// when the table is empty — so it never clobbers edited tasks (idempotent).
func (s *PostgresStore) SeedTasksIfEmpty(ctx context.Context) error {
	var n int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM admin_tasks`).Scan(&n); err != nil {
		return fmt.Errorf("count tasks: %w", err)
	}
	if n > 0 {
		return nil
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	order := 0
	for _, grp := range seedTaskGroups {
		order++
		var parentID string
		if err := tx.QueryRow(ctx, `
			INSERT INTO admin_tasks (title, detail, category, status, priority, source_doc, sort_order)
			VALUES ($1, $2, $3, 'backlog', $4, $5, $6) RETURNING id::text`,
			grp.Title, grp.Detail, grp.Category, grp.Priority, grp.SourceDoc, order,
		).Scan(&parentID); err != nil {
			return fmt.Errorf("seed parent %q: %w", grp.Title, err)
		}
		for _, c := range grp.Children {
			order++
			status := c.Status
			if status == "" {
				status = "backlog"
			}
			priority := c.Priority
			if priority == "" {
				priority = "medium"
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO admin_tasks (parent_id, title, detail, category, status, priority, source_doc, sort_order)
				VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8)`,
				parentID, c.Title, c.Detail, grp.Category, status, priority, c.SourceDoc, order); err != nil {
				return fmt.Errorf("seed child %q: %w", c.Title, err)
			}
		}
	}
	return tx.Commit(ctx)
}

// seedTask is a lightweight literal used only for SeedTasksIfEmpty.
type seedTask struct {
	Title, Detail, Category, Priority, SourceDoc, Status string
	Children                                             []seedTask
}

// seedTaskGroups is the roadmap inventory distilled from the plan docs, grouped by
// theme (parent) → tasks (children). Status/priority default at insert time.
var seedTaskGroups = []seedTask{
	{
		Title: "Meta Tech Provider / WhatsApp Embedded Signup", Category: "integration", Priority: "p0",
		SourceDoc: "INTEGRATIONS_PLAN", Detail: "One-click WhatsApp onboarding via Meta Embedded Signup. Platform approvals are the critical path — start them on day 0.",
		Children: []seedTask{
			{Title: "Meta Business Verification (gov-registry / GST docs)", Detail: "Submit FIRST — rejection = ~30-day lockout. Blocks all WhatsApp + IG App Review.", Priority: "p0", Category: "partnership"},
			{Title: "Create SmartSeller Business app + register as Tech Provider", Detail: "Add WhatsApp product, Privacy Policy URL live, icon, category. NOT BSP/Solution Partner.", Priority: "p0", Category: "partnership"},
			{Title: "FB Login for Business config → config_id", Detail: "Embedded Signup variation, System-User token type. Register webhook + OAuth redirect URIs (exact match).", Priority: "p1"},
			{Title: "App Review + Advanced Access (whatsapp_business_management/_messaging, business_management)", Detail: "Needs screen recordings + a live API call. Switch app to Live after approval.", Priority: "p1", Category: "partnership"},
			{Title: "Foundation: connections table + internal/integrations interface", Detail: "Migration for per-workspace per-provider encrypted tokens; extract shared internal/crypto; signed-state OAuth start/callback; token-refresh manager; GET /api/connections.", Priority: "p1"},
			{Title: "Embedded Signup feature (FB SDK + token exchange + register)", Detail: "Capture waba_id/phone_number_id; code→system-user token; subscribed_apps; phone register w/ PIN (≤14 days). Wire Processor.botToken to prefer connections row.", Priority: "p2"},
			{Title: "Interim concierge onboarding + guided wizard", Detail: "Manually connect first 10–50 sellers' WhatsApp while approvals pend; optional Settings setup wizard.", Priority: "p2", Category: "uiux"},
		},
	},
	{
		Title: "Partnerships — Payments & Delivery", Category: "partnership", Priority: "p1",
		SourceDoc: "PAYMENTS_DELIVERY_PLAN", Detail: "Per-merchant Razorpay shipped (A-1..A-4). Remaining: Cashfree adapter, delivery (Shiprocket/NimbusPost), Model B embedded onboarding. Partner-program approvals gate Model B.",
		Children: []seedTask{
			{Title: "A-5 — admin-gate Payments (shared adminGate middleware)", Detail: "Hide Payments nav for non-admins; /api/payments* → 403. Reused for Delivery.", Priority: "p1"},
			{Title: "A-6 — Cashfree payment adapter", Detail: "internal/payment/cashfree.go implementing Provider; provider picker on setup. Needs sandbox App ID+Secret+webhook secret. Lead provider for Model B.", Priority: "p1", Category: "integration"},
			{Title: "B-1 — delivery storage + status model + admin API", Detail: "delivery_accounts table (encrypted creds, pickup JSON); orders cols delivery_provider/shipment_id/awb/tracking_url; statuses out_for_delivery+returned; GET/PUT/DELETE /api/delivery/account.", Priority: "p1", Category: "development"},
			{Title: "B-2 — delivery abstraction + Shiprocket & NimbusPost adapters", Detail: "internal/delivery Provider interface; shiprocket.go + nimbuspost.go; POST /api/orders/{id}/ship. Needs Shiprocket API user + NimbusPost key.", Priority: "p1", Category: "integration"},
			{Title: "B-3 — delivery webhook + customer notify + CRM UI", Detail: "POST /public/delivery/{provider}/webhook (signed, idempotent) → status map → WhatsApp notify; CRM Delivery setup page; order Ship action + AWB display.", Priority: "p2", Category: "integration"},
			{Title: "Model B — embedded platform onboarding (apply to partner programs)", Detail: "Cashfree Partner/Easy-Onboarding (lead), Razorpay Route Linked Accounts, Shiprocket channel API, NimbusPost reseller API. Apply in parallel — longest lead.", Priority: "p1", Category: "partnership"},
			{Title: "Owner: open/confirm Razorpay, Cashfree, Shiprocket, NimbusPost test accounts", Detail: "Blocking dependency for all adapter work — provide sandbox creds.", Priority: "p0", Category: "partnership"},
		},
	},
	{
		Title: "Instagram pillar (unlock)", Category: "integration", Priority: "p2",
		SourceDoc: "INTEGRATIONS_PLAN §4 / P3", Detail: "Comment-to-DM funnels, DM auto-reply, unified inbox. Gated on Meta IG Advanced Access (~10 days, strict — budget ≥1 rejection round).",
		Children: []seedTask{
			{Title: "Meta IG App Review + Advanced Access", Detail: "instagram_business_basic, _manage_messages, _manage_comments. Gated on Business Verification.", Priority: "p1", Category: "partnership"},
			{Title: "IG connect (Instagram API w/ Instagram Login, 60-day token)", Detail: "OAuth → short-lived → 60-day long-lived; refresh before day 60. Merchant IG must be a Professional account.", Priority: "p2"},
			{Title: "DM auto-reply engine (24h-window aware)", Detail: "Customer-initiated; human-agent 7-day tag. Reuse channel-agnostic Processor.Reply + messages.channel.", Priority: "p2", Category: "development"},
			{Title: "Comment-to-DM funnels + IG webhooks", Detail: "Webhook on comment → one private reply via comment_id (≤7 days); subscribe messages/comments/mentions; anti-spam guardrails (~200 DMs/hr/account).", Priority: "p2", Category: "development"},
			{Title: "Unified inbox UI (IG beside WhatsApp)", Detail: "Surface IG threads in CRM. Note: IG→WhatsApp 'handoff' is OUR routing/wa.me CTA — no native Meta bridge.", Priority: "p2", Category: "uiux"},
		},
	},
	{
		Title: "Marketing pillar — remaining TODOs", Category: "marketing", Priority: "p1",
		SourceDoc: "MARKETING_PLAN", Detail: "M0–M3 + template builder shipped. Remaining are compliance/robustness TODOs; M5 wallet/markup deferred.",
		Children: []seedTask{
			{Title: "Inbound STOP → opt-out handler", Detail: "Compliance non-negotiable. Today opt-out is manual/at-import.", Priority: "p1", Category: "development"},
			{Title: "Set META_APP_ID on Render", Detail: "Required for image-header template submits.", Priority: "p1", Category: "infra"},
			{Title: "Durable queue / campaign resume", Detail: "MVP caveat: mid-send restart leaves a partial campaign; no resume yet.", Priority: "p2", Category: "development"},
			{Title: "Abandoned-cart automation (deferred)", Detail: "Needs cart-session tracking not yet built.", Priority: "low", Category: "development"},
			{Title: "M5 — wallet / markup (BSP phase, deferred)", Detail: "Only if Tech Provider → BSP. wallet + wallet_ledger tables, rate card, top-up (Razorpay), atomic reserve-then-debit.", Priority: "low", Category: "integration"},
		},
	},
	{
		Title: "Architecture & security hardening", Category: "infra", Priority: "p0",
		SourceDoc: "ARCHITECTURE_AUDIT / RESTRUCTURE_PLAN", Detail: "P0 schema/security debt. Schema single-source is the highest-priority latent DR/CI hazard.",
		Children: []seedTask{
			{Title: "A1/R2 — schema single-source (P0)", Detail: "Embed migrations + schema_migrations tracker, run idempotent at boot, delete schemaSQL constant. From-scratch rebuild currently FAILS.", Priority: "p0", Category: "development"},
			{Title: "A3 — add missing indexes (orders, workspace_products, events)", Detail: "", Priority: "p1", Category: "development"},
			{Title: "A4/S4 — throttle open public routes + tiered rate limits", Detail: "order-status/pay/confirm + review list currently unauthenticated/enumerable; per-IP + per-workspace + edge burst.", Priority: "p0", Category: "development"},
			{Title: "S1–S3 — crawler control + security headers + storefront CSP", Detail: "robots allow-list search engines, block AI scrapers (GPTBot/CCBot/ClaudeBot/Bytespider), per-store index toggle; Vercel Firewall edge verify.", Priority: "p1", Category: "integration"},
			{Title: "S5 — IDOR/authz test suite (cross-workspace 404s)", Detail: "", Priority: "p1", Category: "development"},
			{Title: "S7 — rotate Gemini key + secret/dep scan in CI", Detail: "Key was committed in history. Recurring reminder across ≥4 docs.", Priority: "p0", Category: "infra"},
			{Title: "Entitlement gate gaps — reputation go-live ungated; requireEntitlement fails open", Detail: "Reviews is paid but go-live not gated; backfill-aware fix.", Priority: "p1", Category: "development"},
		},
	},
	{
		Title: "Activation, restructure & product polish", Category: "uiux", Priority: "p1",
		SourceDoc: "PILLARS_PLAN / RESTRUCTURE_PLAN / PRODUCTS_PLAN", Detail: "Make the 2 live pillars best; repo restructure; finish per-product billing.",
		Children: []seedTask{
			{Title: "P1 — activation: dashboard setup checklist + share kit + workspace name in Settings", Detail: "5 re-entrant checklist items; storefront link/QR/wa.me at publish; workspace/business name (last open Phase-F item).", Priority: "p1", Category: "uiux"},
			{Title: "P3 — WhatsApp made easy: guided connect + 'send yourself a test' + unified Inbox", Detail: "Retire duplicate /bots/[id]/orders vs /orders.", Priority: "p1", Category: "uiux"},
			{Title: "P4 — storefront + bot analytics (analytics_events table, 0 LLM)", Detail: "Views/top products/conversion.", Priority: "p2", Category: "development"},
			{Title: "S5 (PRODUCTS) — billing lifecycle + Razorpay Subscriptions auto-renew", Detail: "Daily expiry check (active→past_due→canceled w/ grace + renew banner); e-mandate/UPI AutoPay; subscription.charged webhook; dunning; admin entitlement view.", Priority: "p1", Category: "development"},
			{Title: "R0/R1/R3 — docs reorg + split internal/bot + webapp route groups", Detail: "Build docs/ tree, extract internal/crypto, split postgres.go (1,151 LOC) & lib/api.ts (521 LOC), (public)/(auth)/(builder)/(crm) groups, centralise config/plans/brand.", Priority: "p2", Category: "development"},
			{Title: "Google OAuth connector for Reviews (replaces manual Place-ID)", Detail: "OAuth columns already reserved nullable in reputation_config; coordinate with Integrations verification gate.", Priority: "p2", Category: "integration"},
		},
	},
	{
		Title: "Infra / ops backlog", Category: "infra", Priority: "p2",
		SourceDoc: "CLAUDE.md / HANDOFF.md / PRD.md", Detail: "Standing operational backlog.",
		Children: []seedTask{
			{Title: "Custom domains: api.smartseller.in → Render, app. → Vercel", Detail: "Then set Meta webhook to the stable URL once.", Priority: "p2"},
			{Title: "River queue — move processor behind a durable queue", Detail: "Processor is already decoupled from HTTP for this.", Priority: "low", Category: "development"},
			{Title: "Per-conversation agent-mode (pause bot per conversation)", Detail: "", Priority: "low", Category: "development"},
			{Title: "Documents media type + native Shadow-DOM chat widget", Detail: "iframe widget ships first; native widget on demand.", Priority: "low", Category: "development"},
		},
	},
}
