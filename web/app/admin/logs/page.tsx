"use client";

import { useCallback, useEffect, useState } from "react";
import {
  api,
  type LogStats,
  type TimeBucket,
  type CountRow,
  type RequestLogRow,
  type OutboundLogRow,
  type AICallLogRow,
} from "@/lib/api";

// ── Helpers ─────────────────────────────────────────────────────────────────

const RANGES = [
  { label: "1h", hours: 1 },
  { label: "24h", hours: 24 },
  { label: "7d", hours: 168 },
  { label: "30d", hours: 720 },
];

function rupees(micros: number) {
  return "₹" + (micros / 1_000_000).toLocaleString("en-IN", { maximumFractionDigits: 2 });
}
function num(n: number) {
  return n.toLocaleString("en-IN");
}
function fmtTime(iso: string) {
  return new Date(iso).toLocaleString("en-IN", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });
}
function statusColor(s: number) {
  if (s === 0) return "#f87171";
  if (s >= 500) return "#f87171";
  if (s >= 400) return "#fb923c";
  if (s >= 300) return "#fbbf24";
  return "#10b981";
}

// ── Mini charts (inline SVG) ──────────────────────────────────────────────────

function BarChart({ data, label }: { data: TimeBucket[]; label: string }) {
  const max = Math.max(1, ...data.map((d) => d.value));
  return (
    <div className="rounded-2xl p-4" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      <p className="text-xs font-semibold mb-3" style={{ color: "var(--text-muted)" }}>{label}</p>
      {data.length === 0 ? (
        <p className="text-xs py-8 text-center" style={{ color: "var(--text-muted)" }}>No data in this window.</p>
      ) : (
        <div className="flex items-end gap-0.5 h-28">
          {data.map((d, i) => {
            const h = Math.round((d.value / max) * 100);
            const errH = d.value ? Math.round((d.value2 / d.value) * h) : 0;
            return (
              <div key={i} className="flex-1 flex flex-col justify-end group relative" title={`${fmtTime(d.hour)} · ${num(d.value)}${d.value2 ? ` (${num(d.value2)} err)` : ""}`}>
                <div className="w-full rounded-t" style={{ height: `${h}%`, backgroundColor: "var(--brand)", minHeight: d.value ? 2 : 0 }}>
                  {errH > 0 && <div className="w-full rounded-t" style={{ height: `${errH}%`, backgroundColor: "#f87171" }} />}
                </div>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}

function Breakdown({ title, rows, accent = "var(--brand)" }: { title: string; rows: CountRow[]; accent?: string }) {
  const max = Math.max(1, ...rows.map((r) => r.count));
  return (
    <div className="rounded-2xl p-4" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      <p className="text-xs font-semibold mb-3" style={{ color: "var(--text-muted)" }}>{title}</p>
      {rows.length === 0 ? (
        <p className="text-xs py-3" style={{ color: "var(--text-muted)" }}>—</p>
      ) : (
        <div className="space-y-2">
          {rows.map((r, i) => (
            <div key={i}>
              <div className="flex justify-between text-xs mb-0.5">
                <span className="truncate font-mono" style={{ color: "var(--text-secondary)" }}>{r.label || "—"}</span>
                <span className="shrink-0 ml-2 font-semibold" style={{ color: "var(--text-primary)" }}>{num(r.count)}</span>
              </div>
              <div className="h-1.5 rounded-full overflow-hidden" style={{ backgroundColor: "var(--bg-app)" }}>
                <div className="h-full rounded-full" style={{ width: `${(r.count / max) * 100}%`, backgroundColor: accent }} />
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

function StatCard({ label, value, sub, danger }: { label: string; value: string; sub?: string; danger?: boolean }) {
  return (
    <div className="rounded-2xl p-4" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      <p className="text-[11px] font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>{label}</p>
      <p className="text-2xl font-bold mt-1" style={{ color: danger ? "#f87171" : "var(--text-primary)" }}>{value}</p>
      {sub && <p className="text-[11px] mt-0.5" style={{ color: "var(--text-muted)" }}>{sub}</p>}
    </div>
  );
}

// ── Tables ──────────────────────────────────────────────────────────────────

function StatusPill({ status }: { status: number }) {
  return (
    <span className="inline-flex items-center rounded-md px-1.5 py-0.5 text-[11px] font-semibold font-mono"
      style={{ backgroundColor: `${statusColor(status)}22`, color: statusColor(status) }}>
      {status || "ERR"}
    </span>
  );
}

const TABS = ["Overview", "API", "Webhooks", "Outbound", "AI calls"] as const;
type Tab = (typeof TABS)[number];

// ── Page ──────────────────────────────────────────────────────────────────────

export default function AdminLogs() {
  const [tab, setTab] = useState<Tab>("Overview");
  const [hours, setHours] = useState(24);
  const [errorsOnly, setErrorsOnly] = useState(false);
  const [search, setSearch] = useState("");

  const [stats, setStats] = useState<LogStats | null>(null);
  const [reqRows, setReqRows] = useState<RequestLogRow[]>([]);
  const [outRows, setOutRows] = useState<OutboundLogRow[]>([]);
  const [aiRows, setAiRows] = useState<AICallLogRow[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [expanded, setExpanded] = useState<number | null>(null);

  const refresh = useCallback(() => {
    setError(null);
    if (tab === "Overview") {
      api.adminLogStats(hours).then(setStats).catch((e) => setError(e.message));
    } else if (tab === "API") {
      api.adminLogRequests({ kind: "api", errors: errorsOnly, q: search, limit: 300 }).then((r) => setReqRows(r.rows)).catch((e) => setError(e.message));
    } else if (tab === "Webhooks") {
      api.adminLogRequests({ kind: "webhook", errors: errorsOnly, q: search, limit: 300 }).then((r) => setReqRows(r.rows)).catch((e) => setError(e.message));
    } else if (tab === "Outbound") {
      api.adminLogOutbound({ errors: errorsOnly, limit: 300 }).then((r) => setOutRows(r.rows)).catch((e) => setError(e.message));
    } else if (tab === "AI calls") {
      api.adminLogAI(300).then((r) => setAiRows(r.rows)).catch((e) => setError(e.message));
    }
  }, [tab, hours, errorsOnly, search]);

  useEffect(() => { refresh(); }, [refresh]);

  const errRate = stats && stats.requests ? Math.round((stats.request_errors / stats.requests) * 100) : 0;

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-7xl mx-auto space-y-5 animate-fade-up">
      {/* Header */}
      <div className="flex items-start justify-between gap-4 flex-wrap">
        <div>
          <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Logs &amp; Analytics</h1>
          <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>
            Every API call, webhook, outbound call and AI request — last {hours >= 24 ? `${hours / 24}d` : `${hours}h`}.
          </p>
        </div>
        <div className="flex items-center gap-2 flex-wrap">
          <div className="flex rounded-xl overflow-hidden" style={{ border: "1px solid var(--border)" }}>
            {RANGES.map((r) => (
              <button key={r.hours} onClick={() => setHours(r.hours)}
                className="px-3 py-2 text-xs font-semibold transition-colors"
                style={{ backgroundColor: hours === r.hours ? "var(--brand)" : "var(--bg-card)", color: hours === r.hours ? "#fff" : "var(--text-muted)" }}>
                {r.label}
              </button>
            ))}
          </div>
          <button onClick={refresh} className="rounded-xl px-3 py-2 text-xs font-semibold" style={{ backgroundColor: "var(--bg-card)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>↻ Refresh</button>
        </div>
      </div>

      {/* Tabs */}
      <div className="flex gap-1 overflow-x-auto" style={{ borderBottom: "1px solid var(--border)" }}>
        {TABS.map((t) => (
          <button key={t} onClick={() => { setTab(t); setExpanded(null); }}
            className="shrink-0 px-3.5 py-2.5 text-sm font-medium transition-colors"
            style={{ color: tab === t ? "var(--brand)" : "var(--text-muted)", borderBottom: `2px solid ${tab === t ? "var(--brand)" : "transparent"}` }}>
            {t}
          </button>
        ))}
      </div>

      {error && (
        <div className="rounded-xl px-4 py-3 text-sm" style={{ backgroundColor: "rgba(248,113,113,0.08)", border: "1px solid rgba(248,113,113,0.2)", color: "#f87171" }}>{error}</div>
      )}

      {/* Overview */}
      {tab === "Overview" && stats && (
        <div className="space-y-5">
          <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
            <StatCard label="Requests" value={num(stats.requests)} sub={`${num(stats.webhooks)} webhooks`} />
            <StatCard label="Error rate" value={`${errRate}%`} sub={`${num(stats.request_errors)} failed`} danger={errRate > 5} />
            <StatCard label="Outbound calls" value={num(stats.outbound)} sub={`${num(stats.outbound_errors)} failed`} danger={stats.outbound_errors > 0} />
            <StatCard label="AI calls" value={num(stats.ai_calls)} sub={`${num(stats.ai_tokens)} tokens · ${rupees(stats.ai_cost_micros)}`} />
          </div>
          <div className="grid lg:grid-cols-2 gap-4">
            <BarChart data={stats.request_series ?? []} label="Requests / hour (red = errors)" />
            <BarChart data={stats.ai_series ?? []} label="AI tokens / hour" />
          </div>
          <div className="grid sm:grid-cols-2 lg:grid-cols-4 gap-4">
            <Breakdown title="Top paths" rows={stats.top_paths ?? []} />
            <Breakdown title="Outbound by provider" rows={stats.by_provider ?? []} accent="#a78bfa" />
            <Breakdown title="Webhooks by source" rows={stats.by_source ?? []} accent="#34d399" />
            <Breakdown title="AI by model" rows={stats.by_model ?? []} accent="#fbbf24" />
          </div>
        </div>
      )}

      {/* Filters for table tabs */}
      {tab !== "Overview" && (
        <div className="flex items-center gap-2 flex-wrap">
          {(tab === "API" || tab === "Webhooks") && (
            <input className="rounded-xl px-3 py-2 text-sm flex-1 min-w-[160px] sm:flex-none sm:w-64 focus:outline-none"
              style={{ backgroundColor: "var(--bg-card)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
              placeholder="Search path or email…" value={search} onChange={(e) => setSearch(e.target.value)} />
          )}
          <label className="flex items-center gap-1.5 text-xs cursor-pointer" style={{ color: "var(--text-secondary)" }}>
            <input type="checkbox" checked={errorsOnly} onChange={(e) => setErrorsOnly(e.target.checked)} /> Errors only
          </label>
        </div>
      )}

      {/* API / Webhooks table */}
      {(tab === "API" || tab === "Webhooks") && (
        <div className="rounded-2xl overflow-hidden" style={{ border: "1px solid var(--border)" }}>
          <table className="w-full text-sm">
            <thead>
              <tr style={{ backgroundColor: "var(--bg-card)" }}>
                {["Time", "Method", "Path", tab === "Webhooks" ? "Source" : "Caller", "Status", "ms"].map((h) => (
                  <th key={h} className="text-left px-3 py-2.5 text-[11px] font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>{h}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {reqRows.map((r) => (
                <RowGroup key={r.id} expanded={expanded === r.id} onClick={() => setExpanded(expanded === r.id ? null : r.id)}
                  detail={tab === "Webhooks" && (r.body || r.error) ? (r.error || r.body) : r.error}>
                  <td className="px-3 py-2 whitespace-nowrap" style={{ color: "var(--text-muted)" }}>{fmtTime(r.ts)}</td>
                  <td className="px-3 py-2 font-mono text-xs" style={{ color: "var(--text-secondary)" }}>{r.method}</td>
                  <td className="px-3 py-2 font-mono text-xs truncate max-w-[280px]" style={{ color: "var(--text-primary)" }}>{r.path}</td>
                  <td className="px-3 py-2 text-xs truncate max-w-[180px]" style={{ color: "var(--text-secondary)" }}>{tab === "Webhooks" ? r.source : (r.email || "—")}</td>
                  <td className="px-3 py-2"><StatusPill status={r.status} /></td>
                  <td className="px-3 py-2 text-xs" style={{ color: "var(--text-muted)" }}>{r.latency_ms}</td>
                </RowGroup>
              ))}
              {reqRows.length === 0 && <tr><td colSpan={6} className="px-3 py-8 text-center text-sm" style={{ color: "var(--text-muted)" }}>No matching log rows.</td></tr>}
            </tbody>
          </table>
        </div>
      )}

      {/* Outbound table */}
      {tab === "Outbound" && (
        <div className="rounded-2xl overflow-hidden" style={{ border: "1px solid var(--border)" }}>
          <table className="w-full text-sm">
            <thead>
              <tr style={{ backgroundColor: "var(--bg-card)" }}>
                {["Time", "Provider", "Method", "Path", "Status", "ms"].map((h) => (
                  <th key={h} className="text-left px-3 py-2.5 text-[11px] font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>{h}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {outRows.map((r) => (
                <RowGroup key={r.id} expanded={expanded === r.id} onClick={() => setExpanded(expanded === r.id ? null : r.id)} detail={r.error}>
                  <td className="px-3 py-2 whitespace-nowrap" style={{ color: "var(--text-muted)" }}>{fmtTime(r.ts)}</td>
                  <td className="px-3 py-2 text-xs font-semibold" style={{ color: "var(--text-primary)" }}>{r.provider}</td>
                  <td className="px-3 py-2 font-mono text-xs" style={{ color: "var(--text-secondary)" }}>{r.method}</td>
                  <td className="px-3 py-2 font-mono text-xs truncate max-w-[280px]" style={{ color: "var(--text-secondary)" }}>{r.path}</td>
                  <td className="px-3 py-2"><StatusPill status={r.status} /></td>
                  <td className="px-3 py-2 text-xs" style={{ color: "var(--text-muted)" }}>{r.latency_ms}</td>
                </RowGroup>
              ))}
              {outRows.length === 0 && <tr><td colSpan={6} className="px-3 py-8 text-center text-sm" style={{ color: "var(--text-muted)" }}>No outbound calls logged.</td></tr>}
            </tbody>
          </table>
        </div>
      )}

      {/* AI table */}
      {tab === "AI calls" && (
        <div className="rounded-2xl overflow-hidden" style={{ border: "1px solid var(--border)" }}>
          <table className="w-full text-sm">
            <thead>
              <tr style={{ backgroundColor: "var(--bg-card)" }}>
                {["Time", "Model", "Purpose", "Tokens", "Cost", "ms", "OK"].map((h) => (
                  <th key={h} className="text-left px-3 py-2.5 text-[11px] font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>{h}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {aiRows.map((r) => (
                <RowGroup key={r.id} expanded={expanded === r.id} onClick={() => setExpanded(expanded === r.id ? null : r.id)} detail={r.error}>
                  <td className="px-3 py-2 whitespace-nowrap" style={{ color: "var(--text-muted)" }}>{fmtTime(r.ts)}</td>
                  <td className="px-3 py-2 text-xs font-mono" style={{ color: "var(--text-primary)" }}>{r.model}</td>
                  <td className="px-3 py-2 text-xs" style={{ color: "var(--text-secondary)" }}>{r.purpose || "—"}</td>
                  <td className="px-3 py-2 text-xs" style={{ color: "var(--text-secondary)" }}>{num(r.total_tokens)}</td>
                  <td className="px-3 py-2 text-xs" style={{ color: "var(--text-secondary)" }}>{rupees(r.cost_micros)}</td>
                  <td className="px-3 py-2 text-xs" style={{ color: "var(--text-muted)" }}>{r.latency_ms}</td>
                  <td className="px-3 py-2">{r.success ? <span style={{ color: "#10b981" }}>✓</span> : <span style={{ color: "#f87171" }}>✕</span>}</td>
                </RowGroup>
              ))}
              {aiRows.length === 0 && <tr><td colSpan={7} className="px-3 py-8 text-center text-sm" style={{ color: "var(--text-muted)" }}>No AI calls logged.</td></tr>}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}

// RowGroup renders a clickable row + an expandable detail row (body/error).
function RowGroup({ children, detail, expanded, onClick }: { children: React.ReactNode; detail?: string; expanded: boolean; onClick: () => void }) {
  return (
    <>
      <tr onClick={onClick} className="cursor-pointer transition-colors hover:opacity-90"
        style={{ borderTop: "1px solid var(--border)", backgroundColor: "var(--bg-app)" }}>
        {children}
      </tr>
      {expanded && detail && (
        <tr style={{ backgroundColor: "var(--bg-card)" }}>
          <td colSpan={7} className="px-3 py-3">
            <pre className="text-[11px] whitespace-pre-wrap break-all max-h-64 overflow-auto" style={{ color: "var(--text-secondary)" }}>{detail}</pre>
          </td>
        </tr>
      )}
    </>
  );
}
