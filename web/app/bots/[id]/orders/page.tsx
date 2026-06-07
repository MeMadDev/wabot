"use client";

import { useEffect, useMemo, useState } from "react";
import { useParams } from "next/navigation";
import Link from "next/link";
import { api, type BotEvent } from "@/lib/api";

/* ── filter helpers ─────────────────────────────────────────────────────── */

type StatusFilter = "all" | "new" | "handled";
type TypeFilter = "all" | "order" | "enquiry";
type DateFilter = "all" | "today" | "7d" | "30d";

function FilterChip({
  label,
  active,
  count,
  onClick,
}: {
  label: string;
  active: boolean;
  count?: number;
  onClick: () => void;
}) {
  return (
    <button
      onClick={onClick}
      className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-semibold transition-all"
      style={{
        backgroundColor: active ? "var(--brand)" : "var(--bg-hover)",
        color: active ? "#fff" : "var(--text-secondary)",
        border: `1px solid ${active ? "transparent" : "var(--border)"}`,
      }}
    >
      {label}
      {count !== undefined && (
        <span
          className="rounded-full px-1.5 py-px text-[10px] font-bold leading-none"
          style={{
            backgroundColor: active ? "rgba(255,255,255,0.2)" : "var(--bg-card)",
            color: active ? "#fff" : "var(--text-muted)",
          }}
        >
          {count}
        </span>
      )}
    </button>
  );
}

function dayStart(daysAgo: number): Date {
  const d = new Date();
  d.setHours(0, 0, 0, 0);
  d.setDate(d.getDate() - daysAgo);
  return d;
}

/* ── page ────────────────────────────────────────────────────────────────── */

export default function Orders() {
  const { id } = useParams<{ id: string }>();
  const [events, setEvents] = useState<BotEvent[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  const [statusFilter, setStatusFilter] = useState<StatusFilter>("all");
  const [typeFilter, setTypeFilter] = useState<TypeFilter>("all");
  const [dateFilter, setDateFilter] = useState<DateFilter>("all");

  const load = () =>
    api.listEvents(id).then(setEvents).catch((e) => setError(e.message));

  useEffect(() => {
    load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id]);

  const markHandled = async (eventId: number) => {
    try {
      await api.handleEvent(id, eventId);
      load();
    } catch (e) {
      alert((e as Error).message);
    }
  };

  /* counts for status chips (unfiltered by status, respects type + date) */
  const countsByStatus = useMemo(() => {
    if (!events) return { all: 0, new: 0, handled: 0 };
    const base = events.filter((e) => {
      if (typeFilter !== "all" && e.kind !== typeFilter) return false;
      if (dateFilter !== "all") {
        const at = new Date(e.created_at);
        if (dateFilter === "today" && at < dayStart(0)) return false;
        if (dateFilter === "7d" && at < dayStart(7)) return false;
        if (dateFilter === "30d" && at < dayStart(30)) return false;
      }
      return true;
    });
    return {
      all: base.length,
      new: base.filter((e) => e.status === "new").length,
      handled: base.filter((e) => e.status === "handled").length,
    };
  }, [events, typeFilter, dateFilter]);

  /* counts for type chips (unfiltered by type, respects status + date) */
  const countsByType = useMemo(() => {
    if (!events) return { all: 0, order: 0, enquiry: 0 };
    const base = events.filter((e) => {
      if (statusFilter !== "all" && e.status !== statusFilter) return false;
      if (dateFilter !== "all") {
        const at = new Date(e.created_at);
        if (dateFilter === "today" && at < dayStart(0)) return false;
        if (dateFilter === "7d" && at < dayStart(7)) return false;
        if (dateFilter === "30d" && at < dayStart(30)) return false;
      }
      return true;
    });
    return {
      all: base.length,
      order: base.filter((e) => e.kind === "order").length,
      enquiry: base.filter((e) => e.kind === "enquiry").length,
    };
  }, [events, statusFilter, dateFilter]);

  /* final filtered list */
  const filtered = useMemo(() => {
    if (!events) return [];
    return events.filter((e) => {
      if (statusFilter !== "all" && e.status !== statusFilter) return false;
      if (typeFilter !== "all" && e.kind !== typeFilter) return false;
      if (dateFilter !== "all") {
        const at = new Date(e.created_at);
        if (dateFilter === "today" && at < dayStart(0)) return false;
        if (dateFilter === "7d" && at < dayStart(7)) return false;
        if (dateFilter === "30d" && at < dayStart(30)) return false;
      }
      return true;
    });
  }, [events, statusFilter, typeFilter, dateFilter]);

  const hasActiveFilter =
    statusFilter !== "all" || typeFilter !== "all" || dateFilter !== "all";

  return (
    <div className="space-y-4">
      {error && (
        <div
          className="rounded-xl px-4 py-3 text-sm text-red-300"
          style={{ backgroundColor: "rgba(248,113,113,0.1)", border: "1px solid rgba(248,113,113,0.2)" }}
        >
          {error}
        </div>
      )}

      {/* ── filters ──────────────────────────────────────────────────── */}
      <div
        className="rounded-2xl p-4 space-y-3"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      >
        {/* Status */}
        <div className="flex items-center gap-2 flex-wrap">
          <span className="text-xs font-medium w-14 shrink-0" style={{ color: "var(--text-muted)" }}>Status</span>
          <div className="flex gap-2 flex-wrap">
            <FilterChip label="All" active={statusFilter === "all"} count={countsByStatus.all} onClick={() => setStatusFilter("all")} />
            <FilterChip label="New" active={statusFilter === "new"} count={countsByStatus.new} onClick={() => setStatusFilter("new")} />
            <FilterChip label="Handled" active={statusFilter === "handled"} count={countsByStatus.handled} onClick={() => setStatusFilter("handled")} />
          </div>
        </div>

        {/* Type */}
        <div className="flex items-center gap-2 flex-wrap">
          <span className="text-xs font-medium w-14 shrink-0" style={{ color: "var(--text-muted)" }}>Type</span>
          <div className="flex gap-2 flex-wrap">
            <FilterChip label="All" active={typeFilter === "all"} count={countsByType.all} onClick={() => setTypeFilter("all")} />
            <FilterChip label="Orders" active={typeFilter === "order"} count={countsByType.order} onClick={() => setTypeFilter("order")} />
            <FilterChip label="Enquiries" active={typeFilter === "enquiry"} count={countsByType.enquiry} onClick={() => setTypeFilter("enquiry")} />
          </div>
        </div>

        {/* Date */}
        <div className="flex items-center gap-2 flex-wrap">
          <span className="text-xs font-medium w-14 shrink-0" style={{ color: "var(--text-muted)" }}>Date</span>
          <div className="flex gap-2 flex-wrap">
            <FilterChip label="All time" active={dateFilter === "all"} onClick={() => setDateFilter("all")} />
            <FilterChip label="Today" active={dateFilter === "today"} onClick={() => setDateFilter("today")} />
            <FilterChip label="Last 7 days" active={dateFilter === "7d"} onClick={() => setDateFilter("7d")} />
            <FilterChip label="Last 30 days" active={dateFilter === "30d"} onClick={() => setDateFilter("30d")} />
          </div>
        </div>

        {/* Clear */}
        {hasActiveFilter && (
          <div className="flex items-center pt-1">
            <button
              onClick={() => { setStatusFilter("all"); setTypeFilter("all"); setDateFilter("all"); }}
              className="text-xs font-medium transition-colors hover:underline"
              style={{ color: "var(--text-muted)" }}
            >
              Clear filters
            </button>
            <span className="ml-3 text-xs" style={{ color: "var(--text-muted)" }}>
              Showing {filtered.length} of {events?.length ?? 0}
            </span>
          </div>
        )}
      </div>

      {/* ── empty states ─────────────────────────────────────────────── */}
      {events && events.length === 0 && (
        <div
          className="rounded-2xl p-10 text-center"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
          <p className="text-sm" style={{ color: "var(--text-muted)" }}>
            No orders or enquiries yet. When the bot completes an order or flags an enquiry, it shows up here.
          </p>
        </div>
      )}

      {events && events.length > 0 && filtered.length === 0 && (
        <div
          className="rounded-2xl p-8 text-center"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
          <p className="text-sm font-medium text-white mb-1">No results for this filter</p>
          <p className="text-xs" style={{ color: "var(--text-muted)" }}>
            Try changing the Status, Type, or Date filter above.
          </p>
        </div>
      )}

      {/* ── event list ───────────────────────────────────────────────── */}
      <div className="space-y-3">
        {filtered.map((e) => (
          <div
            key={e.id}
            className="rounded-2xl p-4 transition-all"
            style={{
              backgroundColor: "var(--bg-card)",
              border: `1px solid ${e.status === "new" ? "rgba(249,115,22,0.3)" : "var(--border)"}`,
            }}
          >
            <div className="flex items-start justify-between gap-3">
              <div className="min-w-0">
                <div className="mb-2 flex items-center gap-2 flex-wrap">
                  <span
                    className="rounded-full text-[11px] font-semibold px-2.5 py-0.5"
                    style={{
                      backgroundColor: e.kind === "order" ? "rgba(16,185,129,0.12)" : "rgba(59,130,246,0.12)",
                      color: e.kind === "order" ? "#10b981" : "#60a5fa",
                    }}
                  >
                    {e.kind}
                  </span>
                  {e.status === "new" && (
                    <span
                      className="rounded-full text-[11px] font-semibold px-2.5 py-0.5"
                      style={{ backgroundColor: "rgba(249,115,22,0.12)", color: "var(--brand)" }}
                    >
                      new
                    </span>
                  )}
                  <span className="text-xs" style={{ color: "var(--text-muted)" }}>
                    {new Date(e.created_at).toLocaleString()}
                  </span>
                </div>
                <p className="text-sm text-white">{e.summary}</p>
                <p className="mt-1 font-mono text-xs" style={{ color: "var(--text-muted)" }}>{e.wa_id}</p>
              </div>
              <div className="flex shrink-0 flex-col items-end gap-2 text-sm">
                <Link
                  href={`/bots/${id}/chats`}
                  className="font-medium transition-colors hover:underline"
                  style={{ color: "var(--brand)" }}
                >
                  Open chat
                </Link>
                {e.status === "new" && (
                  <button
                    onClick={() => markHandled(e.id)}
                    className="font-medium transition-colors hover:underline"
                    style={{ color: "var(--text-secondary)" }}
                  >
                    Mark handled
                  </button>
                )}
              </div>
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}
