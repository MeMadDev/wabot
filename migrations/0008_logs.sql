-- 0008_logs.sql — observability tables (ADMIN_TASKS_LOGGING_PLAN.md Part B).
-- Three append-only streams: inbound HTTP (api + webhooks), outbound third-party
-- calls, and AI/LLM calls. Written async + batched (internal/obs.Writer); pruned
-- to 30 days by a background job. Idempotent: create-if-not-exists.

-- Stream 1+2: inbound HTTP requests (api + webhooks).
create table if not exists request_logs (
    id           bigserial   primary key,
    ts           timestamptz not null default now(),
    request_id   text        not null default '',
    kind         text        not null default 'api',   -- api | webhook | public
    method       text        not null,
    path         text        not null,
    status       int         not null,
    latency_ms   int         not null default 0,
    bytes_out    int         not null default 0,
    ip           text        not null default '',
    user_agent   text        not null default '',
    email        text        not null default '',
    owner_id     text        not null default '',
    workspace_id text        not null default '',
    source       text        not null default '',
    error        text        not null default '',
    body         text                                    -- webhook payload (redacted, capped); null for api
);
create index if not exists idx_request_logs_ts     on request_logs(ts desc);
create index if not exists idx_request_logs_status on request_logs(status);
create index if not exists idx_request_logs_kind   on request_logs(kind);

-- Stream 3: outbound third-party calls.
create table if not exists outbound_logs (
    id          bigserial   primary key,
    ts          timestamptz not null default now(),
    request_id  text        not null default '',
    provider    text        not null,
    host        text        not null default '',
    method      text        not null,
    path        text        not null default '',
    status      int         not null default 0,
    latency_ms  int         not null default 0,
    error       text        not null default ''
);
create index if not exists idx_outbound_logs_ts       on outbound_logs(ts desc);
create index if not exists idx_outbound_logs_provider on outbound_logs(provider);

-- Stream 4: AI/LLM calls (per-call; complements aggregate bot_usage).
create table if not exists ai_call_logs (
    id            bigserial   primary key,
    ts            timestamptz not null default now(),
    request_id    text        not null default '',
    provider      text        not null,
    model         text        not null default '',
    purpose       text        not null default '',
    bot_id        text        not null default '',
    workspace_id  text        not null default '',
    prompt_tokens int         not null default 0,
    output_tokens int         not null default 0,
    total_tokens  int         not null default 0,
    cost_micros   bigint      not null default 0,
    latency_ms    int         not null default 0,
    success       boolean     not null default true,
    error         text        not null default ''
);
create index if not exists idx_ai_call_logs_ts    on ai_call_logs(ts desc);
create index if not exists idx_ai_call_logs_model on ai_call_logs(model);
