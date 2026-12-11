"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { api, type AdminAttention, type AdminTrialRequest, type AdminUser, type AdminWorkspaceDetail, type AIHealth, type LogStats } from "@/lib/api";
import { accessInputFor, accessSummary, type AccessKind } from "@/lib/adminStatus";
import { BUSINESSES_HREF } from "@/lib/adminSearch";
import { timeIST } from "@/lib/pets/format";
import StatusBadge, { type StatusTone } from "@/components/StatusBadge";
import AttentionList, { AttentionSkeleton, attentionRows } from "@/components/admin/AttentionList";

// Admin home, "Today" (ADMIN_UX_AUDIT §3.2): what needs the operator now, platform health,
// and a few platform counts. Every source loads on its own; one failing never blanks the page.

type Source<T> = { data: T | null; error: boolean; loading: boolean };
const START = { data: null, error: false, loading: true };

function useSource<T>(load: () => Promise<T>): [Source<T>, () => void] {
  const [s, setS] = useState<Source<T>>(START);
  const reload = useCallback(() => {
    setS((p) => ({ ...p, loading: true, error: false }));
    load()
      .then((data) => setS({ data, error: false, loading: false }))
      .catch(() => setS({ data: null, error: true, loading: false }));
  }, [load]);
  useEffect(reload, [reload]);
  return [s, reload];
}

const loadUsers = () => api.adminListUsers().then((r) => r.users);
const loadWorkspaces = () => api.adminListWorkspaces().then((r) => r.workspaces);
const loadRequests = () => api.adminTrialRequests().then((r) => r.requests);
const loadHealth = () => api.adminAIHealth();
const loadLogStats = () => api.adminLogStats(24);
const loadAttention = () => api.adminAttention();

const WEEK_MS = 7 * 86_400_000;
const card = { backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" };

function todayLabel() {
  return new Intl.DateTimeFormat("en-IN", { timeZone: "Asia/Kolkata", weekday: "long", day: "numeric", month: "long" }).format(new Date());
}

function SourceError({ what, onRetry }: { what: string; onRetry: () => void }) {
  return (
    <div className="flex flex-col gap-2 rounded-xl px-4 py-3 sm:flex-row sm:items-center" style={{ backgroundColor: "var(--danger-soft)", border: "1px solid var(--danger-border)" }}>
      <p className="flex-1 text-sm" style={{ color: "var(--text-primary)" }}>Couldn&apos;t load {what}.</p>
      <button
        type="button"
        onClick={onRetry}
        className="min-h-11 rounded-lg px-3 text-xs font-semibold sm:min-h-8"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)", color: "var(--text-primary)" }}
      >
        Try again
      </button>
    </div>
  );
}

function aiState(h: AIHealth | null): { label: string; tone: StatusTone; failing: boolean } | null {
  if (!h) return null;
  if (!h.tracked || (!h.last_success && !h.last_failure)) return { label: "No data yet", tone: "muted", failing: false };
  if (h.unavailable) {
    const since = timeIST(h.last_success ?? h.last_failure ?? undefined);
    return { label: since ? `Failing since ${since}` : "Failing", tone: "danger", failing: true };
  }
  return { label: "Working", tone: "success", failing: false };
}

function HealthRow({ label, children, href }: { label: string; children: React.ReactNode; href?: string }) {
  const inner = (
    <>
      <span className="min-w-0 flex-1 text-sm" style={{ color: "var(--text-secondary)" }}>{label}</span>
      <span className="shrink-0">{children}</span>
    </>
  );
  const cls = "flex min-h-11 items-center gap-3 px-4 py-2";
  return href ? (
    <Link href={href} className={`${cls} transition-colors hover:bg-[var(--bg-hover)]`}>{inner}</Link>
  ) : (
    <div className={cls}>{inner}</div>
  );
}

function HealthCard({
  health,
  stats,
  onRetryHealth,
  onRetryStats,
}: {
  health: Source<AIHealth>;
  stats: Source<LogStats>;
  onRetryHealth: () => void;
  onRetryStats: () => void;
}) {
  const ai = aiState(health.data);
  const red = !!ai?.failing;
  const count = (n: number) => <StatusBadge tone={n > 0 ? "danger" : "success"}>{n.toLocaleString("en-IN")}</StatusBadge>;
  const skel = <span className="inline-block h-4 w-12 rounded animate-pulse" style={{ backgroundColor: "var(--bg-hover)" }} />;
  return (
    <section
      aria-labelledby="health-h"
      className="overflow-hidden rounded-2xl"
      style={red ? { backgroundColor: "var(--bg-card)", border: "1px solid var(--danger-border)" } : card}
    >
      <h2 id="health-h" className="px-4 pt-4 pb-2 text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Health</h2>
      <div style={{ borderTop: "1px solid var(--border-soft)" }}>
        {health.error ? (
          <div className="p-3"><SourceError what="AI health" onRetry={onRetryHealth} /></div>
        ) : (
          <HealthRow label="AI replies" href="/admin/logs">{health.loading || !ai ? skel : <StatusBadge tone={ai.tone}>{ai.label}</StatusBadge>}</HealthRow>
        )}
        {stats.error ? (
          <div className="p-3"><SourceError what="log counts" onRetry={onRetryStats} /></div>
        ) : (
          <>
            <HealthRow label="WhatsApp sends failed (24 h)" href="/admin/logs">{stats.data ? count(stats.data.whatsapp_errors) : skel}</HealthRow>
            <HealthRow label="API errors (24 h)" href="/admin/logs">{stats.data ? count(stats.data.request_errors) : skel}</HealthRow>
          </>
        )}
      </div>
    </section>
  );
}

type Fact = { label: string; value: number | null; href?: string };

function PlatformCard({ facts }: { facts: Fact[] }) {
  return (
    <section aria-labelledby="platform-h" className="overflow-hidden rounded-2xl" style={card}>
      <h2 id="platform-h" className="px-4 pt-4 pb-2 text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Platform</h2>
      <dl style={{ borderTop: "1px solid var(--border-soft)" }}>
        {facts.map((f) => {
          const body = (
            <>
              <dt className="min-w-0 flex-1 text-sm" style={{ color: "var(--text-secondary)" }}>{f.label}</dt>
              <dd className="text-sm font-semibold tabular-nums" style={{ color: "var(--text-primary)" }}>
                {f.value == null ? "—" : f.value.toLocaleString("en-IN")}
              </dd>
            </>
          );
          const cls = "flex min-h-11 items-center gap-3 px-4 py-2";
          return f.href ? (
            <Link key={f.label} href={f.href} className={`${cls} transition-colors hover:bg-[var(--bg-hover)]`}>{body}</Link>
          ) : (
            <div key={f.label} className={cls}>{body}</div>
          );
        })}
      </dl>
    </section>
  );
}

export default function AdminToday() {
  const [users, reloadUsers] = useSource<AdminUser[]>(loadUsers);
  const [workspaces, reloadWorkspaces] = useSource<AdminWorkspaceDetail[]>(loadWorkspaces);
  const [requests, reloadRequests] = useSource<AdminTrialRequest[]>(loadRequests);
  const [health, reloadHealth] = useSource<AIHealth>(loadHealth);
  const [stats, reloadStats] = useSource<LogStats>(loadLogStats);
  const [attention, reloadAttention] = useSource<AdminAttention>(loadAttention);

  const reloadAll = () => {
    reloadUsers();
    reloadWorkspaces();
    reloadRequests();
    reloadAttention();
  };

  const listLoading = attention.loading && !attention.data;
  const now = Date.now();
  const rows = attentionRows(attention.data?.items ?? [], workspaces.data, now);
  const failed = [
    attention.error && { what: "what needs you", retry: reloadAttention },
    users.error && { what: "businesses", retry: reloadUsers },
    workspaces.error && { what: "workspaces and bots", retry: reloadWorkspaces },
    requests.error && { what: "trial requests", retry: reloadRequests },
  ].filter(Boolean) as { what: string; retry: () => void }[];

  // Access per business, from the same rule as every admin list (lib/adminStatus).
  const wsById = new Map((workspaces.data ?? []).map((w) => [w.id, w]));
  const kinds: AccessKind[] | null =
    users.data && workspaces.data
      ? users.data.map((u) => accessSummary(accessInputFor(u, u.workspace_id ? wsById.get(u.workspace_id) : null), new Date(now)).kind)
      : null;
  const count = (k: AccessKind) => (kinds ? kinds.filter((x) => x === k).length : null);
  const live = count("live");
  const onTrial = count("trial");
  const businesses = users.data?.length ?? null;
  const waiting = requests.data?.length ?? null;
  const thisWeek = users.data ? users.data.filter((u) => now - Date.parse(u.created_at) < WEEK_MS).length : null;

  const sub = businesses == null
    ? users.loading ? "Loading…" : ""
    : [
        `${businesses} business${businesses === 1 ? "" : "es"}`,
        live != null && `${live} live`,
        onTrial != null && `${onTrial} on a free trial`,
      ].filter(Boolean).join(" · ");

  const red = !!aiState(health.data)?.failing;
  const healthCard = <HealthCard health={health} stats={stats} onRetryHealth={reloadHealth} onRetryStats={reloadStats} />;
  const platform = (
    <PlatformCard
      facts={[
        { label: "Live businesses", value: live, href: BUSINESSES_HREF },
        { label: "On a free trial", value: onTrial, href: BUSINESSES_HREF },
        { label: "Waiting on us", value: waiting, href: BUSINESSES_HREF },
        { label: "Signed up this week", value: thisWeek, href: BUSINESSES_HREF },
      ] satisfies Fact[]}
    />
  );

  return (
    <div className="mx-auto max-w-7xl space-y-6 p-4 sm:p-6 lg:p-8 animate-fade-up">
      <header>
        <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Today</h1>
        <p className="mt-1 text-sm" style={{ color: "var(--text-muted)" }}>
          {todayLabel()}
          {sub && <> · {sub}</>}
        </p>
      </header>

      {red && <div className="lg:hidden">{healthCard}</div>}

      <div className="grid grid-cols-1 items-start gap-6 lg:grid-cols-12">
        <section aria-labelledby="needs-h" className="min-w-0 space-y-3 lg:col-span-8">
          <h2 id="needs-h" className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Needs you</h2>
          {failed.map((f) => <SourceError key={f.what} what={f.what} onRetry={f.retry} />)}
          {listLoading ? (
            <AttentionSkeleton />
          ) : rows.length === 0 ? (
            !attention.error && (
              <div className="rounded-2xl px-5 py-8 text-center" style={card}>
                <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Nothing needs you right now.</p>
                <p className="mt-1 text-sm" style={{ color: "var(--text-muted)" }}>
                  New trial requests, trials ending and bots that stop replying show up here.
                </p>
              </div>
            )
          ) : (
            <AttentionList rows={rows} onChanged={reloadAll} />
          )}
        </section>

        <aside className="min-w-0 space-y-6 lg:col-span-4">
          <div className={red ? "hidden lg:block" : undefined}>{healthCard}</div>
          {platform}
        </aside>
      </div>
    </div>
  );
}
