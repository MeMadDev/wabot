"use client";

import { useEffect, useRef, useMemo, useState } from "react";
import { useParams } from "next/navigation";
import Link from "next/link";
import Alert from "@/components/Alert";
import ConvertOrderModal from "@/components/orders/ConvertOrderModal";
import { api, isWhatsAppConnected, type BotEvent } from "@/lib/api";
import { contactPrimaryLabel } from "@/lib/customerDisplay";
import { fireInboxUpdated } from "@/lib/inboxEvents";
import { dateTimeIST } from "@/lib/pets/format";

/* ── types ──────────────────────────────────────────────────────────────── */

type StatusFilter = "all" | "new" | "handled";
type TypeFilter = "all" | "order" | "enquiry" | "complaint";
type IntentFilter = "all" | "high" | "medium" | "low" | "none";
type DatePreset = "all" | "today" | "7d" | "month" | "custom";

/* ── intent badge ────────────────────────────────────────────────────────── */

// Buying-intent chip: how close this customer is to buying, as classified by
// the bot when it flagged the event. Unclassified (older events) shows nothing.
const INTENT_STYLES: Record<string, { label: string; bg: string; fg: string; border: string }> = {
  high: { label: "🔥 High intent", bg: "var(--danger-soft)", fg: "var(--danger)", border: "var(--danger-border)" },
  medium: { label: "Medium intent", bg: "var(--warn-soft)", fg: "var(--warn)", border: "var(--warn-border)" },
  low: { label: "Low intent", bg: "var(--info-soft)", fg: "var(--info)", border: "var(--info-border)" },
  none: { label: "No buying signal", bg: "var(--bg-hover)", fg: "var(--text-secondary)", border: "var(--border)" },
};

// Kind chip: order (green), enquiry (blue), complaint (red — an unhappy
// customer to call back, never a sales lead).
const KIND_STYLES: Record<BotEvent["kind"], { label: string; style: React.CSSProperties }> = {
  order: { label: "order", style: { backgroundColor: "var(--success-soft)", color: "var(--success)", border: "1px solid var(--success-border)" } },
  enquiry: { label: "enquiry", style: { backgroundColor: "var(--info-soft)", color: "var(--info)", border: "1px solid var(--info-border)" } },
  complaint: { label: "Complaint", style: { backgroundColor: "var(--danger-soft)", color: "var(--danger)", border: "1px solid var(--danger-border)" } },
};

function KindBadge({ kind }: { kind: BotEvent["kind"] }) {
  const s = KIND_STYLES[kind] ?? KIND_STYLES.enquiry;
  return (
    <span className="rounded-full text-[11px] font-semibold px-2.5 py-0.5" style={s.style}>
      {s.label}
    </span>
  );
}

function IntentBadge({ intent }: { intent?: string }) {
  const s = intent ? INTENT_STYLES[intent] : undefined;
  if (!s) return null;
  return (
    <span
      className="rounded-full text-[11px] font-semibold px-2.5 py-0.5"
      style={{ backgroundColor: s.bg, color: s.fg, border: `1px solid ${s.border}` }}
    >
      {s.label}
    </span>
  );
}

interface ActiveDate {
  preset: DatePreset;
  from: string; // YYYY-MM-DD, only used when preset==="custom"
  to: string;
}

/* ── date helpers ────────────────────────────────────────────────────────── */

function startOfDay(d: Date): Date {
  const out = new Date(d);
  out.setHours(0, 0, 0, 0);
  return out;
}

function inRange(event: BotEvent, date: ActiveDate): boolean {
  if (date.preset === "all") return true;
  const at = new Date(event.created_at).getTime();
  const now = new Date();
  if (date.preset === "today") {
    return at >= startOfDay(now).getTime();
  }
  if (date.preset === "7d") {
    const d = new Date(now);
    d.setDate(d.getDate() - 7);
    d.setHours(0, 0, 0, 0);
    return at >= d.getTime();
  }
  if (date.preset === "month") {
    const first = new Date(now.getFullYear(), now.getMonth() - 1, 1);
    const last = new Date(now.getFullYear(), now.getMonth(), 0, 23, 59, 59, 999);
    return at >= first.getTime() && at <= last.getTime();
  }
  if (date.preset === "custom") {
    if (date.from) {
      const from = new Date(date.from + "T00:00:00");
      if (at < from.getTime()) return false;
    }
    if (date.to) {
      const to = new Date(date.to + "T23:59:59");
      if (at > to.getTime()) return false;
    }
    return true;
  }
  return true;
}

function dateLabel(d: ActiveDate): string {
  if (d.preset === "all") return "All time";
  if (d.preset === "today") return "Today";
  if (d.preset === "7d") return "Last 7 days";
  if (d.preset === "month") return "Last month";
  if (d.preset === "custom") {
    if (d.from && d.to) return `${d.from} → ${d.to}`;
    if (d.from) return `From ${d.from}`;
    if (d.to) return `Until ${d.to}`;
    return "Custom range";
  }
  return "All time";
}

/* ── generic filter dropdown ─────────────────────────────────────────────── */

function FilterDropdown<T extends string>({
  label,
  value,
  options,
  onChange,
}: {
  label: string;
  value: T;
  options: { value: T; label: string; count?: number; tone?: "danger" }[];
  onChange: (v: T) => void;
}) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  const isActive = value !== "all";

  useEffect(() => {
    if (!open) return;
    const handler = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", handler);
    return () => document.removeEventListener("mousedown", handler);
  }, [open]);

  const selected = options.find((o) => o.value === value);

  return (
    // Static at base so the menu anchors to the (relative) filter bar and spans
    // its full width — it can never clip off-screen at 375px. sm+ anchors to the
    // button as before.
    <div ref={ref} className="sm:relative">
      <button
        onClick={() => setOpen((o) => !o)}
        className="flex items-center gap-2 h-11 sm:h-9 px-3.5 rounded-xl text-sm font-medium transition-all select-none"
        style={{
          backgroundColor: isActive ? "color-mix(in srgb, var(--brand) 10%, transparent)" : "var(--bg-hover)",
          border: `1px solid ${isActive ? "color-mix(in srgb, var(--brand) 40%, transparent)" : "var(--border)"}`,
          color: isActive ? "var(--brand)" : "var(--text-secondary)",
        }}
      >
        <span style={{ color: "var(--text-muted)", fontWeight: 400 }}>{label}</span>
        <span style={{ color: isActive ? "var(--brand)" : "var(--text-primary)", fontWeight: 600 }}>
          {isActive ? selected?.label : "All"}
        </span>
        <svg
          className="w-3.5 h-3.5 shrink-0 transition-transform"
          style={{
            transform: open ? "rotate(180deg)" : "rotate(0deg)",
            color: isActive ? "var(--brand)" : "var(--text-muted)",
          }}
          fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2.5}
        >
          <path strokeLinecap="round" strokeLinejoin="round" d="M19 9l-7 7-7-7" />
        </svg>
      </button>

      {open && (
        <div
          className="absolute left-0 right-0 sm:right-auto top-full mt-2 z-50 min-w-[160px] rounded-xl overflow-hidden py-1"
          style={{
            backgroundColor: "var(--bg-card)",
            border: "1px solid var(--border)",
            boxShadow: "0 8px 24px rgba(0,0,0,0.4)",
          }}
        >
          {options.map((o) => {
            const selected = value === o.value;
            const danger = o.tone === "danger";
            return (
              <button
                key={o.value}
                onClick={() => { onChange(o.value); setOpen(false); }}
                className="w-full flex items-center justify-between gap-4 px-4 py-2.5 text-sm transition-all text-left"
                style={{
                  backgroundColor: selected ? (danger ? "var(--danger-soft)" : "var(--brand-soft)") : "transparent",
                  color: danger ? "var(--danger)" : selected ? "var(--brand)" : "var(--text-secondary)",
                }}
              >
                <span className="font-medium">{o.label}</span>
                {o.count !== undefined && (
                  <span
                    className="text-xs font-semibold px-2 py-0.5 rounded-full"
                    style={{
                      backgroundColor: danger
                        ? (selected ? "var(--danger-border)" : "var(--bg-hover)")
                        : (selected ? "color-mix(in srgb, var(--brand) 20%, transparent)" : "var(--bg-hover)"),
                      color: danger ? "var(--danger)" : selected ? "var(--brand)" : "var(--text-muted)",
                    }}
                  >
                    {o.count}
                  </span>
                )}
              </button>
            );
          })}
        </div>
      )}
    </div>
  );
}

/* ── date filter dropdown ────────────────────────────────────────────────── */

const DATE_PRESETS: { value: DatePreset; label: string }[] = [
  { value: "all", label: "All time" },
  { value: "today", label: "Today" },
  { value: "7d", label: "Last 7 days" },
  { value: "month", label: "Last month" },
  { value: "custom", label: "Custom range" },
];

function DateDropdown({
  value,
  onChange,
}: {
  value: ActiveDate;
  onChange: (v: ActiveDate) => void;
}) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  const isActive = value.preset !== "all";

  useEffect(() => {
    if (!open) return;
    const handler = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", handler);
    return () => document.removeEventListener("mousedown", handler);
  }, [open]);

  const inputStyle: React.CSSProperties = {
    backgroundColor: "var(--bg-hover)",
    border: "1px solid var(--border)",
    borderRadius: 8,
    padding: "6px 10px",
    fontSize: 13,
    color: "var(--text-primary)",
    colorScheme: "dark",
    outline: "none",
    width: "100%",
  };

  return (
    // Same base-static / sm-relative pattern as FilterDropdown: the w-64 menu
    // clipped off the right edge at 375px when anchored to the button.
    <div ref={ref} className="sm:relative">
      <button
        onClick={() => setOpen((o) => !o)}
        className="flex items-center gap-2 h-11 sm:h-9 px-3.5 rounded-xl text-sm font-medium transition-all select-none"
        style={{
          backgroundColor: isActive ? "color-mix(in srgb, var(--brand) 10%, transparent)" : "var(--bg-hover)",
          border: `1px solid ${isActive ? "color-mix(in srgb, var(--brand) 40%, transparent)" : "var(--border)"}`,
          color: isActive ? "var(--brand)" : "var(--text-secondary)",
        }}
      >
        <span style={{ color: "var(--text-muted)", fontWeight: 400 }}>Date</span>
        <span style={{ color: isActive ? "var(--brand)" : "var(--text-primary)", fontWeight: 600 }}>
          {isActive ? dateLabel(value) : "All time"}
        </span>
        <svg
          className="w-3.5 h-3.5 shrink-0 transition-transform"
          style={{
            transform: open ? "rotate(180deg)" : "rotate(0deg)",
            color: isActive ? "var(--brand)" : "var(--text-muted)",
          }}
          fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2.5}
        >
          <path strokeLinecap="round" strokeLinejoin="round" d="M19 9l-7 7-7-7" />
        </svg>
      </button>

      {open && (
        <div
          className="absolute left-0 right-0 sm:right-auto top-full mt-2 z-50 sm:w-64 rounded-xl overflow-hidden"
          style={{
            backgroundColor: "var(--bg-card)",
            border: "1px solid var(--border)",
            boxShadow: "0 8px 24px rgba(0,0,0,0.4)",
          }}
        >
          {/* Preset list */}
          <div className="py-1">
            {DATE_PRESETS.map((p) => (
              <button
                key={p.value}
                onClick={() =>
                  onChange({
                    preset: p.value,
                    from: p.value === "custom" ? value.from : "",
                    to: p.value === "custom" ? value.to : "",
                  })
                }
                className="w-full flex items-center justify-between px-4 py-2.5 text-sm text-left transition-all"
                style={{
                  backgroundColor: value.preset === p.value ? "var(--brand-soft)" : "transparent",
                  color: value.preset === p.value ? "var(--brand)" : "var(--text-secondary)",
                }}
              >
                <span className="font-medium">{p.label}</span>
                {value.preset === p.value && (
                  <svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2.5}>
                    <path strokeLinecap="round" strokeLinejoin="round" d="M5 13l4 4L19 7" />
                  </svg>
                )}
              </button>
            ))}
          </div>

          {/* Custom range inputs */}
          {value.preset === "custom" && (
            <div
              className="px-4 pb-4 pt-2 space-y-2 border-t"
              style={{ borderColor: "var(--border)" }}
            >
              <p className="text-xs font-semibold pt-1" style={{ color: "var(--text-muted)" }}>
                DATE RANGE
              </p>
              <div className="space-y-2">
                <div>
                  <label className="text-xs mb-1 block" style={{ color: "var(--text-muted)" }}>From</label>
                  <input
                    type="date"
                    value={value.from}
                    max={value.to || undefined}
                    onChange={(e) => onChange({ ...value, from: e.target.value })}
                    style={inputStyle}
                  />
                </div>
                <div>
                  <label className="text-xs mb-1 block" style={{ color: "var(--text-muted)" }}>To</label>
                  <input
                    type="date"
                    value={value.to}
                    min={value.from || undefined}
                    onChange={(e) => onChange({ ...value, to: e.target.value })}
                    style={inputStyle}
                  />
                </div>
              </div>
            </div>
          )}
        </div>
      )}
    </div>
  );
}

/* ── page ────────────────────────────────────────────────────────────────── */

const DEFAULT_DATE: ActiveDate = { preset: "all", from: "", to: "" };

export default function Orders() {
  const { id } = useParams<{ id: string }>();
  const [events, setEvents] = useState<BotEvent[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  const [statusFilter, setStatusFilter] = useState<StatusFilter>("all");
  const [typeFilter, setTypeFilter] = useState<TypeFilter>("all");
  const [intentFilter, setIntentFilter] = useState<IntentFilter>("all");
  const [dateFilter, setDateFilter] = useState<ActiveDate>(DEFAULT_DATE);

  // Convert-to-order: which event the modal is open for, whether this bot's
  // WhatsApp number is live (drives the modal's "we'll tell the customer" line),
  // and the button that opened it (focus returns there on cancel).
  const [convertFor, setConvertFor] = useState<BotEvent | null>(null);
  const [waConnected, setWaConnected] = useState<boolean | null>(null);
  const convertTrigger = useRef<HTMLElement | null>(null);
  // After a successful conversion the Convert button unmounts (the card morphs),
  // so focus lands on the new "Converted to order" link instead of <body>.
  const pendingFocusId = useRef<number | null>(null);

  const load = () =>
    api.listEvents(id).then(setEvents).catch((e) => setError(e.message));

  // Deep links (the Brain's "reply to complaints" card) preselect a type: ?type=complaint.
  useEffect(() => {
    const t = new URLSearchParams(window.location.search).get("type");
    if (t === "order" || t === "enquiry" || t === "complaint") setTypeFilter(t);
  }, []);

  useEffect(() => {
    load();
    api.getBot(id).then((b) => setWaConnected(isWhatsAppConnected(b))).catch(() => {});
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id]);

  useEffect(() => {
    if (pendingFocusId.current == null) return;
    const el = document.querySelector<HTMLElement>(`[data-converted-link="${pendingFocusId.current}"]`);
    pendingFocusId.current = null; // one attempt, on the post-conversion refetch
    (el ?? convertTrigger.current)?.focus();
  }, [events]);

  // Mark handled closes EVERY open lead of that customer (a grouped card can hold an
  // enquiry + an order) — otherwise the chat would still count as "needs reply".
  // The ids come from ALL of the customer's events, not the filtered card, so a
  // filter never leaves a hidden lead open.
  const markHandled = async (waId: string) => {
    const ids = (events ?? []).filter((x) => x.wa_id === waId && x.status === "new").map((x) => x.id);
    const results = await Promise.allSettled(ids.map((eid) => api.handleEvent(id, eid)));
    const failed = results.find((r): r is PromiseRejectedResult => r.status === "rejected");
    if (failed) setError((failed.reason as Error)?.message ?? "Couldn't mark every lead handled");
    if (results.some((r) => r.status === "fulfilled")) fireInboxUpdated();
    load();
  };

  const closeConvert = () => {
    setConvertFor(null);
    setTimeout(() => convertTrigger.current?.focus(), 0); // after the modal unmounts
  };
  const convertCreated = () => {
    pendingFocusId.current = convertFor?.id ?? null;
    setConvertFor(null);
    load(); // the refetched event carries order_id → the card morphs to Converted
  };

  /* filtered list */
  const filtered = useMemo(() => {
    if (!events) return [];
    return events.filter((e) => {
      if (statusFilter !== "all" && e.status !== statusFilter) return false;
      if (typeFilter !== "all" && e.kind !== typeFilter) return false;
      // Intent is a buying signal; a complaint has none, so it never matches an intent filter.
      if (intentFilter !== "all" && (e.kind === "complaint" || (e.intent ?? "") !== intentFilter)) return false;
      if (!inRange(e, dateFilter)) return false;
      return true;
    });
  }, [events, statusFilter, typeFilter, intentFilter, dateFilter]);

  /* One card per customer: the filtered leads grouped by wa_id (list order is open
     first, newest first, so group[0] is the customer's latest open lead). Counts and
     the hot pill stay event-level — the same definitions as the sidebar badge. */
  const groups = useMemo(() => {
    const byWa = new Map<string, BotEvent[]>();
    for (const e of filtered) {
      const g = byWa.get(e.wa_id);
      if (g) g.push(e);
      else byWa.set(e.wa_id, [e]);
    }
    return [...byWa.values()];
  }, [filtered]);

  /* counts (on the full list, unaffected by other filters) */
  const counts = useMemo(() => {
    const all = events ?? [];
    // Intent counts cover leads only — a complaint is never a hot lead (same as
    // the server's hotLeadsFilter).
    const leads = all.filter((e) => e.kind !== "complaint");
    return {
      newCount: all.filter((e) => e.status === "new").length,
      handledCount: all.filter((e) => e.status === "handled").length,
      orderCount: all.filter((e) => e.kind === "order").length,
      enquiryCount: all.filter((e) => e.kind === "enquiry").length,
      complaintCount: all.filter((e) => e.kind === "complaint").length,
      highCount: leads.filter((e) => e.intent === "high").length,
      // Hot leads (E2): open, high-intent events — the SAME predicate the
      // dashboard/sidebar's hot_leads stat uses server-side (intent='high' AND
      // status='new'). Must stay filtered to unhandled leads, or this pill and
      // the sidebar badge show two different numbers for "hot leads".
      hotLeadsCount: leads.filter((e) => e.intent === "high" && e.status === "new").length,
      mediumCount: leads.filter((e) => e.intent === "medium").length,
      lowCount: leads.filter((e) => e.intent === "low").length,
      noneCount: leads.filter((e) => e.intent === "none").length,
    };
  }, [events]);

  const hasFilter =
    statusFilter !== "all" || typeFilter !== "all" || intentFilter !== "all" ||
    dateFilter.preset !== "all";

  const clearAll = () => {
    setStatusFilter("all");
    setTypeFilter("all");
    setIntentFilter("all");
    setDateFilter(DEFAULT_DATE);
  };

  return (
    <div className="space-y-5">
      {error && <Alert variant="error" dismissible onDismiss={() => setError(null)}>{error}</Alert>}

      {/* ── filter bar ─────────────────────────────────────────────── */}
      <div
        className="relative rounded-2xl px-4 py-3 flex items-center gap-3 flex-wrap"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      >
        {/* Hot leads — the star of the page. A prominent one-tap toggle to the same
            (intent=high, status=new) set the badge counts, so the number on the pill
            always matches what clicking it reveals. */}
        <button
          onClick={() => {
            const active = intentFilter === "high" && statusFilter === "new";
            setIntentFilter(active ? "all" : "high");
            setStatusFilter(active ? "all" : "new");
          }}
          className="flex items-center gap-2 h-11 sm:h-9 px-3.5 rounded-xl text-sm font-semibold transition-all select-none"
          style={
            intentFilter === "high" && statusFilter === "new"
              ? { backgroundColor: "var(--danger-soft)", border: "1px solid var(--danger-border)", color: "var(--danger)" }
              : { backgroundColor: "var(--bg-hover)", border: "1px solid var(--border)", color: "var(--text-secondary)" }
          }
        >
          <span aria-hidden>🔥</span>
          Hot leads
          <span
            className="text-xs font-bold px-2 py-0.5 rounded-full tabular-nums"
            style={
              intentFilter === "high" && statusFilter === "new"
                ? { backgroundColor: "var(--danger-border)", color: "var(--danger)" }
                : { backgroundColor: "var(--bg-card)", color: "var(--text-muted)" }
            }
          >
            {counts.hotLeadsCount}
          </span>
        </button>

        <div className="h-5 w-px" style={{ backgroundColor: "var(--border)" }} />

        <FilterDropdown<StatusFilter>
          label="Status:"
          value={statusFilter}
          onChange={setStatusFilter}
          options={[
            { value: "all", label: "All" },
            { value: "new", label: "New", count: counts.newCount },
            { value: "handled", label: "Handled", count: counts.handledCount },
          ]}
        />

        <FilterDropdown<TypeFilter>
          label="Type:"
          value={typeFilter}
          onChange={setTypeFilter}
          options={[
            { value: "all", label: "All" },
            { value: "order", label: "Orders", count: counts.orderCount },
            { value: "enquiry", label: "Enquiries", count: counts.enquiryCount },
            { value: "complaint", label: "Complaints", count: counts.complaintCount, tone: "danger" },
          ]}
        />

        <FilterDropdown<IntentFilter>
          label="Intent:"
          value={intentFilter}
          onChange={setIntentFilter}
          options={[
            { value: "all", label: "All" },
            { value: "high", label: "🔥 High", count: counts.highCount, tone: "danger" },
            { value: "medium", label: "Medium", count: counts.mediumCount },
            { value: "low", label: "Low", count: counts.lowCount },
            { value: "none", label: "No signal", count: counts.noneCount },
          ]}
        />

        <DateDropdown value={dateFilter} onChange={setDateFilter} />

        {/* divider */}
        {hasFilter && (
          <div
            className="h-5 w-px"
            style={{ backgroundColor: "var(--border)" }}
          />
        )}

        {hasFilter && (
          <button
            onClick={clearAll}
            className="min-h-11 text-xs font-medium transition-colors hover:opacity-70 sm:min-h-0"
            style={{ color: "var(--text-muted)" }}
          >
            Clear all
          </button>
        )}

        {/* result count — push to right */}
        <div className="flex-1" />
        {events !== null && (
          <span className="text-xs tabular-nums" style={{ color: "var(--text-muted)" }}>
            {`${groups.length} ${groups.length === 1 ? "customer" : "customers"} · `}
            {hasFilter
              ? `${filtered.length} of ${events.length} leads`
              : `${events.length} lead${events.length !== 1 ? "s" : ""}`}
          </span>
        )}
      </div>

      {/* ── empty states ───────────────────────────────────────────── */}
      {events && events.length === 0 && (
        <div
          className="rounded-2xl p-10 text-center"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
          <p className="text-sm font-medium mb-1" style={{ color: "var(--text-primary)" }}>No leads yet</p>
          <p className="text-xs" style={{ color: "var(--text-muted)" }}>
            When a customer asks to buy or places an order, they show up here as a lead — hottest first.
          </p>
        </div>
      )}

      {events && events.length > 0 && filtered.length === 0 && (
        <div
          className="rounded-2xl p-8 text-center"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
          <p className="text-sm font-medium mb-1" style={{ color: "var(--text-primary)" }}>No results for this filter</p>
          <p className="text-xs mb-3" style={{ color: "var(--text-muted)" }}>
            Try a different date range or remove a filter.
          </p>
          <button
            onClick={clearAll}
            className="text-xs font-semibold"
            style={{ color: "var(--brand)" }}
          >
            Clear all filters
          </button>
        </div>
      )}

      {/* ── event list ─────────────────────────────────────────────── */}
      <div className="space-y-3">
        {groups.map((group) => {
          // The card leads with an open complaint (most urgent), else the customer's open
          // order (so Convert targets it), else their latest lead; the rest are listed underneath.
          const e =
            group.find((x) => x.kind === "complaint" && x.status === "new") ??
            group.find((x) => x.kind === "order" && x.status === "new" && !x.order_id) ??
            group[0];
          const others = group.filter((x) => x.id !== e.id);
          const kinds = [...new Set(group.map((x) => x.kind))];
          return (
          <div
            key={e.wa_id}
            className="rounded-2xl p-4 transition-all"
            style={{
              backgroundColor: "var(--bg-card)",
              border: `1px solid ${e.status === "new" ? "color-mix(in srgb, var(--brand) 30%, transparent)" : "var(--border)"}`,
            }}
          >
            <div className="min-w-0">
              <div className="mb-2 flex items-center gap-2 flex-wrap">
                <KindBadge kind={e.kind} />
                {kinds.filter((k) => k !== e.kind).map((k) => (
                  <span key={k} className="inline-flex items-center gap-0.5 text-[11px] font-semibold" style={{ color: "var(--text-muted)" }}>
                    +<KindBadge kind={k} />
                  </span>
                ))}
                {/* A complaint carries no buying signal by definition — the
                    "No buying signal" chip would only add noise. */}
                {e.kind !== "complaint" && <IntentBadge intent={e.intent} />}
                {e.status === "new" && (
                  <span
                    className="rounded-full text-[11px] font-semibold px-2.5 py-0.5"
                    style={{ backgroundColor: "var(--brand-soft)", color: "var(--brand)" }}
                  >
                    new
                  </span>
                )}
                <span className="text-xs" style={{ color: "var(--text-muted)" }}>
                  {dateTimeIST(e.created_at)}
                </span>
              </div>
              <p className="text-sm" style={{ color: "var(--text-primary)" }}>{e.summary}</p>
              {/* Same helper the chats page uses (E1): a saved name, else a
                  channel-appropriate label — never a web:/ig: id run through
                  phone formatting, which would look like a real number. */}
              <p className="mt-1 text-xs" style={{ color: "var(--text-muted)" }}>
                {contactPrimaryLabel(e.wa_id, e.name)}
              </p>
              {others.length > 0 && (
                <ul className="mt-2 space-y-1 border-l-2 pl-3" style={{ borderColor: "var(--border)" }}>
                  {others.map((o) => (
                    <li key={o.id} className="text-xs" style={{ color: "var(--text-secondary)" }}>
                      <span className="font-semibold capitalize">{o.kind}</span>
                      {o.status === "new" ? " · open" : " · handled"}
                      {" · "}
                      {new Date(o.created_at).toLocaleDateString("en-IN", { day: "numeric", month: "short" })}
                      {" — "}
                      {o.summary}
                    </li>
                  ))}
                </ul>
              )}
            </div>

            {/* Actions footer. Converted → the ✓ morph; new + unconverted → the
                full trio (row-reverse at sm+ packs them right: Mark handled ·
                Open chat · Convert); handled-but-unconverted → Open chat only. */}
            {e.order_id ? (
              <div className="mt-3 flex flex-wrap items-center justify-between gap-2 pt-3" style={{ borderTop: "1px solid var(--border-soft)" }}>
                <Link
                  href="/orders"
                  data-converted-link={e.id}
                  className="inline-flex min-h-11 items-center gap-1.5 text-[13px] font-semibold hover:underline"
                  style={{ color: "var(--success)" }}
                >
                  <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" aria-hidden>
                    <circle cx="12" cy="12" r="10" />
                    <path d="m9 12 2 2 4-4" />
                  </svg>
                  Converted to order #{e.order_id.slice(0, 8).toUpperCase()}
                </Link>
                <OpenChatLink botId={id} waId={e.wa_id} />
              </div>
            ) : e.status === "new" ? (
              <div className="mt-3 flex flex-wrap gap-2 pt-3 sm:flex-row-reverse" style={{ borderTop: "1px solid var(--border-soft)" }}>
                {e.kind !== "complaint" && (
                  <button
                    onClick={(ev) => { convertTrigger.current = ev.currentTarget; setConvertFor(e); }}
                    className="inline-flex min-h-11 flex-1 items-center justify-center rounded-xl px-4 text-[13px] font-semibold text-white transition-all focus-visible:ring-4 sm:flex-none"
                    style={{ backgroundColor: "var(--brand)", "--tw-ring-color": "var(--brand-soft)" } as React.CSSProperties}
                  >
                    Convert to order
                  </button>
                )}
                <OpenChatLink botId={id} waId={e.wa_id} />
                <button
                  onClick={() => markHandled(e.wa_id)}
                  className="min-h-11 px-2 text-[13px] font-medium transition-colors hover:underline"
                  style={{ color: "var(--text-secondary)" }}
                >
                  Mark handled
                </button>
              </div>
            ) : (
              <div className="mt-3 flex justify-end pt-3" style={{ borderTop: "1px solid var(--border-soft)" }}>
                <OpenChatLink botId={id} waId={e.wa_id} />
              </div>
            )}
          </div>
          );
        })}
      </div>

      {convertFor && (
        <ConvertOrderModal
          event={convertFor}
          whatsappConnected={waConnected}
          onClose={closeConvert}
          onCreated={convertCreated}
        />
      )}
    </div>
  );
}

/* ── shared "Open chat" ghost button ─────────────────────────────────────────── */

function OpenChatLink({ botId, waId }: { botId: string; waId: string }) {
  return (
    <Link
      href={`/bots/${botId}/chats?wa=${encodeURIComponent(waId)}`}
      className="inline-flex min-h-11 items-center justify-center rounded-xl px-4 text-[13px] font-semibold transition-colors"
      style={{ color: "var(--brand)", border: "1px solid var(--border)" }}
    >
      Open chat
    </Link>
  );
}
