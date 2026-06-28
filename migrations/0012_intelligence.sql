-- 0012_intelligence.sql — the Brain (Growth Intelligence Engine), INTELLIGENCE_PLAN.
--
-- Data-driven, admin-editable, per-business-customizable agent roster + the persisted
-- Daily Brief and recommendations. Additive + idempotent.

-- Global default specialist roster (admin-editable skills, like bots).
create table if not exists intel_agents (
    slug          text        primary key,              -- stable id: retention, sales, insights, marketing…
    name          text        not null,
    description   text        not null default '',
    skill_prompt  text        not null default '',       -- the editable role / "skill"
    model_tier    text        not null default 'fast',   -- fast | smart  (flash | pro now; Claude later)
    data_scope    text        not null default 'all',    -- all|customers|orders|marketing|website|ads
    enabled       boolean     not null default true,
    position      int         not null default 0,
    updated_at    timestamptz not null default now()
);
drop trigger if exists intel_agents_set_updated_at on intel_agents;
create trigger intel_agents_set_updated_at before update on intel_agents
    for each row execute function set_updated_at();

-- Per-business override of a global agent (one-on-one mapping). NULL = inherit global.
create table if not exists workspace_intel_agents (
    workspace_id uuid        not null references workspaces(id) on delete cascade,
    agent_slug   text        not null references intel_agents(slug) on delete cascade,
    skill_prompt text,                                   -- null => inherit global skill
    enabled      boolean,                                -- null => inherit global enabled
    goal         text        not null default '',        -- this business's goal for this agent
    updated_at   timestamptz not null default now(),
    primary key (workspace_id, agent_slug)
);

-- Per-business overall goal the whole roster pulls toward (owner-set).
alter table workspaces add column if not exists growth_goals text not null default '';

-- The persisted Daily Business Brief per workspace.
create table if not exists business_briefs (
    id           uuid        primary key default gen_random_uuid(),
    workspace_id uuid        not null references workspaces(id) on delete cascade,
    metrics      jsonb       not null default '{}',
    summary      text        not null default '',
    generated_at timestamptz not null default now()
);
create index if not exists business_briefs_ws_idx on business_briefs (workspace_id, generated_at desc);

-- Actionable next-best-actions (approve-first). target = audience/customer the action applies to.
create table if not exists recommendations (
    id            uuid        primary key default gen_random_uuid(),
    workspace_id  uuid        not null references workspaces(id) on delete cascade,
    agent_slug    text        not null default '',
    capability_id text        not null default '',
    title         text        not null default '',
    rationale     text        not null default '',
    target        jsonb       not null default '{}',
    impact_score  int         not null default 0,
    status        text        not null default 'suggested', -- suggested|approved|dismissed|executed
    outcome       jsonb       not null default '{}',
    created_at    timestamptz not null default now(),
    acted_at      timestamptz
);
create index if not exists recommendations_ws_idx on recommendations (workspace_id, status, created_at desc);

-- Seed the default roster (idempotent). Skills are starter prompts; admin/owner edit them.
insert into intel_agents (slug, name, description, skill_prompt, model_tier, data_scope, position) values
 ('retention','Retention Specialist',
  'Wins back lapsing customers and grows repeat purchases.',
  'You are a customer-retention specialist for an Indian small business. From the business data, find specific lapsing or at-risk customers and repeat-purchase opportunities. Prefer concrete, named targets (a segment or specific customers) and recommend a real action the platform can take (e.g. a win-back message). Be precise and revenue-focused.',
  'smart','customers',10),
 ('sales','Sales Specialist',
  'Recovers abandoned checkouts and finds upsell / high-intent opportunities.',
  'You are a sales specialist for an Indian small business. Find abandoned checkouts, high-intent customers, and upsell/cross-sell opportunities in the data. Recommend a concrete action the platform can take to convert them. Focus on near-term revenue.',
  'smart','orders',20),
 ('insights','Insights Analyst',
  'Summarizes performance, flags anomalies and what changed.',
  'You are a business analyst for an Indian small business. Summarize what changed recently (revenue, orders, conversations), flag any anomaly worth the owner''s attention, and surface the single most important thing to look at today. Be brief and plain-spoken.',
  'fast','all',30),
 ('marketing','Marketing Strategist',
  'Suggests campaigns and audiences to bring customers back.',
  'You are a marketing strategist for an Indian small business. Suggest a high-impact campaign or audience to engage right now, grounded in the data (who to target and why). Recommend an action the platform can run. Later you will also analyze ad-platform data.',
  'smart','marketing',40)
on conflict (slug) do nothing;
