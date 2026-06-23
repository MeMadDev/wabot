"use client";

import { useCallback, useEffect, useRef, useState } from "react";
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

const STATUS_OPTS = [
  { value: "", label: "All statuses" },
  { value: "2xx", label: "2xx — Success" },
  { value: "3xx", label: "3xx — Redirect" },
  { value: "4xx", label: "4xx — Client error" },
  { value: "5xx", label: "5xx — Server error" },
  { value: "error", label: "Any error (4xx/5xx)" },
];
const PROVIDERS = ["whatsapp", "gemini", "openai", "razorpay", "cashfree", "shiprocket", "nimbuspost", "google_places", "supabase"];
const PAGE_SIZES = [10, 25, 50, 100];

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

const TABS = ["Ask AI", "Overview", "API", "Webhooks", "Outbound", "AI calls"] as const;
type Tab = (typeof TABS)[number];

// ── Ask-AI panel ───────────────────────────────────────────────────────────────

const SUGGESTIONS = [
  "How many users visited the website in the last 24 hours?",
  "How many WhatsApp messages did we send today?",
  "How many payment API calls did we make today, and how many succeeded?",
  "How many times was the admin panel opened today?",
  "How many AI calls and tokens did we use today, and the cost?",
  "Show the journey of the most active user today.",
];

type AskTurn = { q: string; answer: string; sql: string; result?: { columns: string[]; rows: unknown[][] }; loading?: boolean; showSql?: boolean };

function AskAI() {
  const [q, setQ] = useState("");
  const [turns, setTurns] = useState<AskTurn[]>([]);
  const [busy, setBusy] = useState(false);
  const [listening, setListening] = useState(false);
  /* eslint-disable @typescript-eslint/no-explicit-any */
  const recRef = useRef<any>(null);
  const stopTimer = useRef<ReturnType<typeof setTimeout> | null>(null);

  async function ask(question: string) {
    const text = question.trim();
    if (!text || busy) return;
    setBusy(true);
    setQ("");
    // Carry recent completed turns so follow-ups ("list these") have context.
    const history = turns
      .filter((t) => !t.loading && t.answer)
      .slice(-5)
      .map((t) => ({ question: t.q, sql: t.sql, answer: t.answer }));
    setTurns((t) => [...t, { q: text, answer: "", sql: "", loading: true }]);
    const last = (t: AskTurn[]) => t.length - 1;
    try {
      const r = await api.adminLogsAsk(text, history);
      setTurns((t) => t.map((x, i) => (i === last(t) ? { q: text, answer: r.answer, sql: r.sql, result: r.result } : x)));
    } catch (e) {
      setTurns((t) => t.map((x, i) => (i === last(t) ? { q: text, answer: e instanceof Error ? e.message : "Failed", sql: "" } : x)));
    } finally {
      setBusy(false);
    }
  }

  // Voice input via Web Speech API (graceful if unsupported). The API isn't in
  // the standard TS DOM lib, so we treat it loosely. Listens continuously for up
  // to 20s; clicking the mic again stops early.
  function toggleVoice() {
    if (listening) { stopVoice(); return; }
    const w = window as any;
    const Ctor = w.SpeechRecognition || w.webkitSpeechRecognition;
    if (!Ctor) { alert("Voice input isn't supported in this browser."); return; }
    const rec = new Ctor();
    rec.lang = "en-IN";
    rec.continuous = true;
    rec.interimResults = true;
    let finalText = "";
    rec.onresult = (e: any) => {
      let interim = "";
      for (let i = e.resultIndex; i < e.results.length; i++) {
        const seg = e.results[i][0].transcript;
        if (e.results[i].isFinal) finalText += seg + " "; else interim += seg;
      }
      setQ((finalText + interim).trim());
    };
    rec.onend = () => { setListening(false); recRef.current = null; if (stopTimer.current) clearTimeout(stopTimer.current); };
    rec.onerror = () => { setListening(false); };
    recRef.current = rec;
    setListening(true);
    rec.start();
    stopTimer.current = setTimeout(() => stopVoice(), 20000); // keep open ~20s
  }
  function stopVoice() {
    if (stopTimer.current) { clearTimeout(stopTimer.current); stopTimer.current = null; }
    try { recRef.current?.stop(); } catch { /* ignore */ }
    setListening(false);
  }
  // Stop listening if the panel unmounts.
  useEffect(() => () => stopVoice(), []);
  /* eslint-enable @typescript-eslint/no-explicit-any */

  // Auto-scroll to the newest message.
  const endRef = useRef<HTMLDivElement>(null);
  useEffect(() => { endRef.current?.scrollIntoView({ behavior: "smooth" }); }, [turns]);

  return (
    <div className="mx-auto w-full max-w-3xl">
      <div className="flex flex-col rounded-3xl overflow-hidden h-[72vh] min-h-[480px] max-h-[820px]"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)", boxShadow: "0 8px 30px rgba(0,0,0,0.18)" }}>

        {/* Header */}
        <div className="flex items-center gap-3 px-4 py-3 shrink-0" style={{ borderBottom: "1px solid var(--border)" }}>
          <span className="grid h-9 w-9 place-items-center rounded-xl text-base"
            style={{ background: "linear-gradient(135deg, var(--brand), #8b5cf6)", color: "#fff" }}>✨</span>
          <div className="min-w-0">
            <p className="text-sm font-bold leading-tight" style={{ color: "var(--text-primary)" }}>Log Assistant</p>
            <p className="text-[11px] leading-tight" style={{ color: "var(--text-muted)" }}>Ask anything about your logs — in plain English</p>
          </div>
          {turns.length > 0 && (
            <button onClick={() => setTurns([])} className="ml-auto text-xs font-medium rounded-lg px-2.5 py-1.5"
              style={{ color: "var(--text-muted)", border: "1px solid var(--border)" }}>Clear</button>
          )}
        </div>

        {/* Messages */}
        <div className="flex-1 overflow-y-auto px-4 py-5 space-y-4">
          {turns.length === 0 ? (
            <div className="h-full flex flex-col items-center justify-center text-center px-4">
              <span className="grid h-14 w-14 place-items-center rounded-2xl text-2xl mb-3"
                style={{ background: "linear-gradient(135deg, var(--brand), #8b5cf6)", color: "#fff" }}>✨</span>
              <p className="text-base font-bold" style={{ color: "var(--text-primary)" }}>Hi! Ask me about your logs</p>
              <p className="text-sm mt-1 mb-4 max-w-sm" style={{ color: "var(--text-muted)" }}>
                I can read the request, webhook, outbound and AI logs and answer in plain language — counts, payments, WhatsApp sends, even a user&apos;s journey.
              </p>
              <div className="flex flex-wrap gap-2 justify-center">
                {SUGGESTIONS.map((s) => (
                  <button key={s} onClick={() => ask(s)}
                    className="rounded-full px-3 py-1.5 text-xs transition-colors hover:opacity-80"
                    style={{ backgroundColor: "var(--bg-app)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>
                    {s}
                  </button>
                ))}
              </div>
            </div>
          ) : (
            turns.map((t, i) => (
              <div key={i} className="space-y-3">
                {/* User bubble */}
                <div className="flex justify-end">
                  <div className="max-w-[82%] rounded-2xl rounded-br-md px-3.5 py-2.5 text-sm font-medium"
                    style={{ backgroundColor: "var(--brand)", color: "#fff" }}>{t.q}</div>
                </div>
                {/* Assistant bubble */}
                <div className="flex gap-2.5">
                  <span className="grid h-7 w-7 shrink-0 place-items-center rounded-lg text-xs"
                    style={{ background: "linear-gradient(135deg, var(--brand), #8b5cf6)", color: "#fff" }}>✨</span>
                  <div className="max-w-[85%] rounded-2xl rounded-tl-md px-3.5 py-3"
                    style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
                    {t.loading ? (
                      <div className="flex items-center gap-1.5 py-0.5">
                        <span className="h-1.5 w-1.5 rounded-full animate-bounce" style={{ backgroundColor: "var(--text-muted)", animationDelay: "0ms" }} />
                        <span className="h-1.5 w-1.5 rounded-full animate-bounce" style={{ backgroundColor: "var(--text-muted)", animationDelay: "150ms" }} />
                        <span className="h-1.5 w-1.5 rounded-full animate-bounce" style={{ backgroundColor: "var(--text-muted)", animationDelay: "300ms" }} />
                      </div>
                    ) : (
                      <>
                        <p className="text-sm whitespace-pre-wrap leading-relaxed" style={{ color: "var(--text-primary)" }}>{t.answer}</p>
                        {t.result && t.result.rows.length > 0 && (
                          <div className="mt-3 overflow-x-auto rounded-xl" style={{ border: "1px solid var(--border)" }}>
                            <table className="w-full text-xs">
                              <thead><tr style={{ backgroundColor: "var(--bg-card)" }}>
                                {t.result.columns.map((c) => <th key={c} className="text-left px-2.5 py-1.5 font-semibold" style={{ color: "var(--text-muted)" }}>{c}</th>)}
                              </tr></thead>
                              <tbody>
                                {t.result.rows.slice(0, 30).map((row, ri) => (
                                  <tr key={ri} style={{ borderTop: "1px solid var(--border)" }}>
                                    {row.map((cell, ci) => <td key={ci} className="px-2.5 py-1.5 font-mono" style={{ color: "var(--text-secondary)" }}>{cell === null ? "—" : String(cell)}</td>)}
                                  </tr>
                                ))}
                              </tbody>
                            </table>
                          </div>
                        )}
                        {t.sql && (
                          <details className="mt-2">
                            <summary className="text-xs cursor-pointer" style={{ color: "var(--text-muted)" }}>View SQL</summary>
                            <pre className="text-[11px] mt-1 whitespace-pre-wrap" style={{ color: "var(--text-muted)" }}>{t.sql}</pre>
                          </details>
                        )}
                      </>
                    )}
                  </div>
                </div>
              </div>
            ))
          )}
          <div ref={endRef} />
        </div>

        {/* Composer */}
        <div className="px-3 py-3 shrink-0" style={{ borderTop: "1px solid var(--border)" }}>
          <div className="flex items-end gap-2 rounded-2xl px-2 py-1.5" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
            <textarea
              value={q}
              onChange={(e) => setQ(e.target.value)}
              onKeyDown={(e) => { if (e.key === "Enter" && !e.shiftKey) { e.preventDefault(); ask(q); } }}
              rows={1}
              placeholder="Ask anything… e.g. how many payments today?"
              className="flex-1 bg-transparent resize-none px-2 py-2 text-sm focus:outline-none max-h-32"
              style={{ color: "var(--text-primary)" }}
            />
            <button onClick={toggleVoice} title={listening ? "Stop listening" : "Voice input (listens ~20s)"}
              className={`grid h-9 w-9 shrink-0 place-items-center rounded-xl ${listening ? "animate-pulse" : ""}`}
              style={{ backgroundColor: listening ? "#f8717122" : "var(--bg-card)", color: listening ? "#f87171" : "var(--text-muted)", border: `1px solid ${listening ? "#f87171" : "var(--border)"}` }}>
              {listening ? "⏹" : "🎤"}
            </button>
            <button onClick={() => ask(q)} disabled={busy || !q.trim()}
              title="Send"
              className="grid h-9 w-9 shrink-0 place-items-center rounded-xl text-white disabled:opacity-40 transition-opacity"
              style={{ backgroundColor: "var(--brand)" }}>
              {busy ? "…" : "➤"}
            </button>
          </div>
          <p className="text-[10px] text-center mt-1.5" style={{ color: "var(--text-muted)" }}>
            Enter to send · Shift+Enter for a new line
          </p>
        </div>
      </div>
    </div>
  );
}

// ── Page ──────────────────────────────────────────────────────────────────────

export default function AdminLogs() {
  const [tab, setTab] = useState<Tab>("Ask AI");
  const [hours, setHours] = useState(24);
  const [search, setSearch] = useState("");
  const [statusFilter, setStatusFilter] = useState("");
  const [provider, setProvider] = useState("");
  const [aiSuccess, setAiSuccess] = useState("");
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(25);
  const [total, setTotal] = useState(0);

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
    } else if (tab === "API" || tab === "Webhooks") {
      api.adminLogRequests({ kind: tab === "API" ? "api" : "webhook", status: statusFilter, q: search, page, pageSize })
        .then((r) => { setReqRows(r.rows); setTotal(r.total); }).catch((e) => setError(e.message));
    } else if (tab === "Outbound") {
      api.adminLogOutbound({ provider, status: statusFilter, page, pageSize })
        .then((r) => { setOutRows(r.rows); setTotal(r.total); }).catch((e) => setError(e.message));
    } else if (tab === "AI calls") {
      api.adminLogAI({ success: aiSuccess, page, pageSize })
        .then((r) => { setAiRows(r.rows); setTotal(r.total); }).catch((e) => setError(e.message));
    }
    // "Ask AI" tab loads nothing up-front.
  }, [tab, hours, statusFilter, search, provider, aiSuccess, page, pageSize]);

  useEffect(() => { refresh(); }, [refresh]);
  // Any filter/tab/page-size change resets to page 1.
  useEffect(() => { setPage(1); }, [tab, statusFilter, search, provider, aiSuccess, pageSize]);

  const currentCount = tab === "Outbound" ? outRows.length : tab === "AI calls" ? aiRows.length : reqRows.length;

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

      {/* Ask AI */}
      {tab === "Ask AI" && <AskAI />}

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

      {/* Filters + pagination for table tabs */}
      {tab !== "Overview" && tab !== "Ask AI" && (() => {
        const selectStyle = { backgroundColor: "var(--bg-card)", color: "var(--text-secondary)", border: "1px solid var(--border)" };
        const totalPages = Math.max(1, Math.ceil(total / pageSize));
        const start = total === 0 ? 0 : (page - 1) * pageSize + 1;
        const end = (page - 1) * pageSize + currentCount;
        return (
          <div className="flex items-center gap-2 flex-wrap">
            {(tab === "API" || tab === "Webhooks") && (
              <input className="rounded-xl px-3 py-2 text-sm flex-1 min-w-[150px] sm:flex-none sm:w-56 focus:outline-none"
                style={{ backgroundColor: "var(--bg-card)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
                placeholder="Search path or email…" value={search} onChange={(e) => setSearch(e.target.value)} />
            )}
            {tab === "Outbound" && (
              <select value={provider} onChange={(e) => setProvider(e.target.value)} className="rounded-xl px-3 py-2 text-sm focus:outline-none" style={selectStyle}>
                <option value="">All providers</option>
                {PROVIDERS.map((p) => <option key={p} value={p}>{p}</option>)}
              </select>
            )}
            {tab !== "AI calls" && (
              <select value={statusFilter} onChange={(e) => setStatusFilter(e.target.value)} className="rounded-xl px-3 py-2 text-sm focus:outline-none" style={selectStyle}>
                {STATUS_OPTS.map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
              </select>
            )}
            {tab === "AI calls" && (
              <select value={aiSuccess} onChange={(e) => setAiSuccess(e.target.value)} className="rounded-xl px-3 py-2 text-sm focus:outline-none" style={selectStyle}>
                <option value="">All</option>
                <option value="ok">Success only</option>
                <option value="fail">Failed only</option>
              </select>
            )}

            {/* Pagination (right) */}
            <div className="flex items-center gap-2 ml-auto">
              <select value={pageSize} onChange={(e) => setPageSize(Number(e.target.value))} className="rounded-xl px-2 py-2 text-xs focus:outline-none" style={selectStyle} title="Rows per page">
                {PAGE_SIZES.map((n) => <option key={n} value={n}>{n} / page</option>)}
              </select>
              <span className="text-xs whitespace-nowrap" style={{ color: "var(--text-muted)" }}>
                {start}–{end} of {num(total)}
              </span>
              <div className="flex rounded-xl overflow-hidden" style={{ border: "1px solid var(--border)" }}>
                <button onClick={() => setPage((p) => Math.max(1, p - 1))} disabled={page <= 1}
                  className="px-2.5 py-2 text-xs disabled:opacity-40" style={{ backgroundColor: "var(--bg-card)", color: "var(--text-secondary)" }}>‹ Prev</button>
                <button onClick={() => setPage((p) => Math.min(totalPages, p + 1))} disabled={page >= totalPages}
                  className="px-2.5 py-2 text-xs disabled:opacity-40" style={{ backgroundColor: "var(--bg-card)", color: "var(--text-secondary)", borderLeft: "1px solid var(--border)" }}>Next ›</button>
              </div>
            </div>
          </div>
        );
      })()}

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
                  detail={<BodyDetail sections={[{ label: "Request body", text: r.body }, { label: "Response body", text: r.response_body }, { label: "Error", text: r.error }]} />}>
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
                <RowGroup key={r.id} expanded={expanded === r.id} onClick={() => setExpanded(expanded === r.id ? null : r.id)}
                  detail={<BodyDetail sections={[{ label: "Request body", text: r.request_body }, { label: "Response body", text: r.response_body }, { label: "Error", text: r.error }]} />}>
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

// RowGroup renders a clickable row + an expandable detail row.
function RowGroup({ children, detail, expanded, onClick }: { children: React.ReactNode; detail?: React.ReactNode; expanded: boolean; onClick: () => void }) {
  return (
    <>
      <tr onClick={onClick} className="cursor-pointer transition-colors hover:opacity-90"
        style={{ borderTop: "1px solid var(--border)", backgroundColor: "var(--bg-app)" }}>
        {children}
      </tr>
      {expanded && detail && (
        <tr style={{ backgroundColor: "var(--bg-card)" }}>
          <td colSpan={7} className="px-3 py-3">{detail}</td>
        </tr>
      )}
    </>
  );
}

// BodyDetail renders labeled request/response/error sections; null if all empty.
function BodyDetail({ sections }: { sections: { label: string; text?: string }[] }) {
  const shown = sections.filter((s) => s.text && s.text.trim());
  if (shown.length === 0) return null;
  return (
    <div className="space-y-2">
      {shown.map((s) => (
        <div key={s.label}>
          <p className="text-[10px] font-semibold uppercase tracking-wider mb-0.5" style={{ color: "var(--text-muted)" }}>{s.label}</p>
          <pre className="text-[11px] whitespace-pre-wrap break-all max-h-56 overflow-auto rounded-lg p-2"
            style={{ color: "var(--text-secondary)", backgroundColor: "var(--bg-app)" }}>{s.text}</pre>
        </div>
      ))}
    </div>
  );
}
