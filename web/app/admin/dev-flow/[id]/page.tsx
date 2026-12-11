"use client";

import { useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import {
  api,
  type Development,
  type Ticket,
  type Comment,
} from "@/lib/api";
import { agentLabel, ticketStatus, devStatus, STAGES } from "../meta";

// ── Atoms ─────────────────────────────────────────────────────────────────────

function StatusChip({ status }: { status: Ticket["status"] }) {
  const s = ticketStatus(status);
  return (
    <span
      className="inline-flex items-center rounded-full px-2 py-0.5 text-[11px] font-semibold"
      style={{ backgroundColor: `${s.color}1f`, color: s.color }}
    >
      {s.label}
    </span>
  );
}

// from_agent → to_agent hand-off line.
function HandOff({ ticket }: { ticket: Ticket }) {
  return (
    <div className="flex items-center gap-1.5 text-[11px] font-semibold flex-wrap">
      <span style={{ color: "var(--text-secondary)" }}>{agentLabel(ticket.from_agent)}</span>
      <span style={{ color: "var(--brand)" }}>→</span>
      <span style={{ color: "var(--text-secondary)" }}>{agentLabel(ticket.to_agent)}</span>
    </div>
  );
}

function CommentsTrail({ comments }: { comments: Comment[] }) {
  const [open, setOpen] = useState(false);
  if (comments.length === 0) return null;
  return (
    <div className="mt-3 pt-3" style={{ borderTop: "1px solid var(--border)" }}>
      <button
        onClick={() => setOpen((o) => !o)}
        className="flex items-center gap-1.5 text-[11px] font-semibold"
        style={{ color: "var(--text-muted)" }}
      >
        <span>{open ? "▾" : "▸"}</span>
        {comments.length} comment{comments.length === 1 ? "" : "s"}
      </button>
      {open && (
        <div className="mt-2 space-y-2">
          {comments.map((c) => (
            <div
              key={c.id}
              className="rounded-lg px-2.5 py-2"
              style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}
            >
              <div className="flex items-center justify-between gap-2">
                <span className="text-[11px] font-semibold" style={{ color: "var(--text-secondary)" }}>
                  {agentLabel(c.from_agent)}
                </span>
                <span className="text-[10px]" style={{ color: "var(--text-muted)" }}>
                  {new Date(c.created_at).toLocaleString("en-IN", {
                    day: "numeric",
                    month: "short",
                    hour: "2-digit",
                    minute: "2-digit",
                  })}
                </span>
              </div>
              <p className="text-xs mt-1 whitespace-pre-wrap" style={{ color: "var(--text-muted)" }}>
                {c.body}
              </p>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

// ── Ticket card ───────────────────────────────────────────────────────────────

function TicketCard({
  ticket,
  dependsOnTitle,
}: {
  ticket: Ticket;
  dependsOnTitle?: string;
}) {
  const [detailOpen, setDetailOpen] = useState(false);
  return (
    <div
      className="rounded-xl p-3.5"
      style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
    >
      <div className="flex items-start justify-between gap-2">
        <HandOff ticket={ticket} />
        <StatusChip status={ticket.status} />
      </div>

      <button onClick={() => ticket.detail && setDetailOpen((o) => !o)} className="text-left w-full">
        <p className="text-sm font-semibold mt-2" style={{ color: "var(--text-primary)" }}>
          {ticket.title}
        </p>
      </button>
      {detailOpen && ticket.detail && (
        <p className="text-xs mt-1.5 whitespace-pre-wrap" style={{ color: "var(--text-muted)" }}>
          {ticket.detail}
        </p>
      )}

      {ticket.depends_on && (
        <div className="flex items-center gap-1.5 mt-2 text-[11px]" style={{ color: "var(--text-muted)" }}>
          <span aria-hidden>⛓</span>
          <span>after: {dependsOnTitle ?? ticket.depends_on}</span>
        </div>
      )}

      <CommentsTrail comments={ticket.comments ?? []} />
    </div>
  );
}

// ── Page ──────────────────────────────────────────────────────────────────────

export default function DevFlowDetail() {
  // Next 16: client component → useParams() (params is a Promise in servers).
  const { id } = useParams<{ id: string }>();
  const [dev, setDev] = useState<Development | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!id) return;
    api
      .getDevelopment(id)
      .then((d) => {
        setDev(d);
        setLoading(false);
      })
      .catch((e) => {
        setError(e instanceof Error ? e.message : "Failed to load development");
        setLoading(false);
      });
  }, [id]);

  const tickets = dev?.tickets ?? [];

  // id → title, for the depends-on indicator.
  const titleById = useMemo(() => {
    const m: Record<string, string> = {};
    for (const t of tickets) m[t.id] = t.title;
    return m;
  }, [tickets]);

  // Group by stage, ordered by sort_order within each lane.
  const byStage = useMemo(() => {
    const m: Record<string, Ticket[]> = {};
    for (const t of tickets) (m[t.stage] ??= []).push(t);
    for (const k of Object.keys(m)) m[k].sort((a, b) => a.sort_order - b.sort_order);
    return m;
  }, [tickets]);

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-7xl mx-auto space-y-6 animate-fade-up">
      <Link
        href="/admin/dev-flow"
        className="inline-flex min-h-11 items-center gap-1.5 text-xs font-medium sm:min-h-0"
        style={{ color: "var(--text-muted)" }}
      >
        ← All developments
      </Link>

      {error && (
        <div
          className="rounded-xl px-4 py-3 text-sm"
          style={{
            backgroundColor: "rgba(248,113,113,0.08)",
            border: "1px solid rgba(248,113,113,0.2)",
            color: "#f87171",
          }}
        >
          {error}
        </div>
      )}

      {loading ? (
        <p className="text-sm py-8 text-center" style={{ color: "var(--text-muted)" }}>
          Loading flow…
        </p>
      ) : dev ? (
        <>
          {/* Development header */}
          <div>
            <div className="flex items-center gap-2 flex-wrap">
              <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>
                {dev.title}
              </h1>
              <span
                className="inline-flex items-center rounded-full px-2.5 py-0.5 text-[11px] font-semibold"
                style={{
                  backgroundColor: `${devStatus(dev.status).color}1f`,
                  color: devStatus(dev.status).color,
                }}
              >
                {devStatus(dev.status).label}
              </span>
            </div>
            {dev.description && (
              <p className="text-sm mt-1.5 max-w-3xl" style={{ color: "var(--text-muted)" }}>
                {dev.description}
              </p>
            )}
            <p className="text-[11px] font-mono mt-1.5" style={{ color: "var(--text-muted)" }}>
              {dev.slug} · {tickets.length} ticket{tickets.length === 1 ? "" : "s"}
            </p>
          </div>

          {/* Lanes */}
          {tickets.length === 0 ? (
            <div
              className="rounded-2xl p-8 text-center"
              style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
            >
              <p className="text-sm" style={{ color: "var(--text-muted)" }}>
                No tickets yet. They appear here as agents file hand-offs from the dev CLI.
              </p>
            </div>
          ) : (
            <div className="grid grid-cols-1 lg:grid-cols-3 gap-4">
              {STAGES.map((stage) => {
                const lane = byStage[stage.value] ?? [];
                return (
                  <div key={stage.value} className="flex flex-col min-w-0">
                    <div className="flex items-center justify-between gap-2 px-1 pb-2.5">
                      <div>
                        <h2
                          className="text-sm font-bold uppercase tracking-wide"
                          style={{ color: "var(--text-secondary)" }}
                        >
                          {stage.label}
                        </h2>
                        <p className="text-[11px]" style={{ color: "var(--text-muted)" }}>
                          {stage.hint}
                        </p>
                      </div>
                      <span
                        className="rounded-full px-2 py-0.5 text-[11px] font-semibold shrink-0"
                        style={{ backgroundColor: "var(--bg-app)", color: "var(--text-muted)" }}
                      >
                        {lane.length}
                      </span>
                    </div>
                    <div
                      className="flex-1 rounded-2xl p-2.5 space-y-2.5"
                      style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}
                    >
                      {lane.length === 0 ? (
                        <p className="text-xs italic text-center py-6" style={{ color: "var(--text-muted)" }}>
                          No tickets in {stage.label.toLowerCase()}.
                        </p>
                      ) : (
                        lane.map((t) => (
                          <TicketCard
                            key={t.id}
                            ticket={t}
                            dependsOnTitle={t.depends_on ? titleById[t.depends_on] : undefined}
                          />
                        ))
                      )}
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </>
      ) : (
        <p className="text-sm py-8 text-center" style={{ color: "var(--text-muted)" }}>
          Development not found.
        </p>
      )}
    </div>
  );
}
