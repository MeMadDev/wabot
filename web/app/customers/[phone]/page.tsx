"use client";

import { useEffect, useState } from "react";
import { useParams } from "next/navigation";
import Link from "next/link";
import { api, type CustomerProfile, type CustomerEvent } from "@/lib/api";

const CHANNEL_LABEL: Record<string, string> = { whatsapp: "WhatsApp", website: "Website", marketing: "Marketing" };
const CHANNEL_COLOR: Record<string, string> = { whatsapp: "#25D366", website: "#3b82f6", marketing: "#5448d9" };

function rupees(paise: number) {
  return `₹${Math.round((paise || 0) / 100).toLocaleString("en-IN")}`;
}
function fmtDate(iso: string) {
  if (!iso) return "";
  const d = new Date(iso);
  return isNaN(d.getTime()) ? "" : d.toLocaleString("en-IN", { day: "numeric", month: "short", hour: "numeric", minute: "2-digit" });
}

function EventRow({ e }: { e: CustomerEvent }) {
  const conf: Record<string, { dot: string; label: string }> = {
    order: { dot: "#10b981", label: "Order" },
    message_in: { dot: "#3b82f6", label: "Customer" },
    message_out: { dot: "#5448d9", label: "You / bot" },
    review: { dot: "#f59e0b", label: "Review" },
    feedback: { dot: "#f59e0b", label: "Feedback" },
  };
  const c = conf[e.kind] ?? { dot: "#64748b", label: e.kind };
  return (
    <div className="flex gap-3">
      <div className="flex flex-col items-center">
        <span className="mt-1.5 h-2.5 w-2.5 shrink-0 rounded-full" style={{ backgroundColor: c.dot }} />
        <span className="w-px flex-1" style={{ backgroundColor: "var(--border)" }} />
      </div>
      <div className="pb-5 min-w-0 flex-1">
        <div className="flex items-center gap-2">
          <span className="text-[11px] font-semibold uppercase tracking-wide" style={{ color: c.dot }}>{c.label}</span>
          <span className="text-[11px]" style={{ color: "var(--text-muted)" }}>{fmtDate(e.at)}</span>
        </div>
        <p className="mt-0.5 text-sm whitespace-pre-line break-words" style={{ color: "var(--text-secondary)" }}>{e.text || "—"}</p>
      </div>
    </div>
  );
}

export default function CustomerProfilePage() {
  const params = useParams();
  const phone = decodeURIComponent(String(params.phone ?? ""));
  const [p, setP] = useState<CustomerProfile | null>(null);
  const [err, setErr] = useState<string | null>(null);

  useEffect(() => {
    if (!phone) return;
    api.getCustomer(phone).then(setP).catch((e) => setErr((e as Error).message));
  }, [phone]);

  const waNum = phone.replace(/\D/g, "");

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-4xl mx-auto space-y-6 animate-fade-up">
      <Link href="/customers" className="inline-flex items-center gap-1.5 text-sm" style={{ color: "var(--text-muted)" }}>
        ← Customers
      </Link>

      {err && (
        <div className="rounded-xl px-4 py-3 text-sm" style={{ backgroundColor: "rgba(248,113,113,0.08)", border: "1px solid rgba(248,113,113,0.2)", color: "#f87171" }}>
          Couldn&apos;t load this customer: {err}
        </div>
      )}

      {!p && !err ? (
        <div className="rounded-2xl h-40 animate-pulse" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }} />
      ) : p ? (
        <>
          {/* Header / identity */}
          <div className="rounded-2xl p-5 sm:p-6" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
            <div className="flex items-start gap-4">
              <div className="grid h-14 w-14 shrink-0 place-items-center rounded-full text-lg font-bold text-white" style={{ backgroundColor: "var(--brand)" }}>
                {(p.name || p.phone).charAt(p.name ? 0 : 2).toUpperCase()}
              </div>
              <div className="min-w-0 flex-1">
                <h1 className="text-xl font-bold" style={{ color: "var(--text-primary)" }}>{p.name || p.phone}</h1>
                <p className="text-sm" style={{ color: "var(--text-muted)" }}>{p.phone}</p>
                <div className="mt-2 flex flex-wrap items-center gap-1.5">
                  {p.channels.map((ch) => (
                    <span key={ch} className="rounded-full px-2 py-0.5 text-[11px] font-semibold" style={{ backgroundColor: `${CHANNEL_COLOR[ch] ?? "#64748b"}18`, color: CHANNEL_COLOR[ch] ?? "#94a3b8" }}>
                      {CHANNEL_LABEL[ch] ?? ch}
                    </span>
                  ))}
                  {p.opt_in_status && (
                    <span className="rounded-full px-2 py-0.5 text-[11px] font-semibold" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-muted)" }}>
                      {p.opt_in_status === "opted_in" ? "✓ opted in" : p.opt_in_status === "opted_out" ? "opted out" : "opt-in unknown"}
                    </span>
                  )}
                  {(p.tags ?? []).map((t) => (
                    <span key={t} className="rounded-full px-2 py-0.5 text-[11px]" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)" }}>#{t}</span>
                  ))}
                </div>
              </div>
              {waNum && (
                <a href={`https://wa.me/${waNum}`} target="_blank" className="shrink-0 rounded-xl px-3 py-2 text-xs font-semibold text-white" style={{ backgroundColor: "#25D366" }}>
                  Message →
                </a>
              )}
            </div>

            {/* Quick stats */}
            <div className="mt-5 grid grid-cols-3 gap-3">
              <div className="rounded-xl px-3 py-2.5" style={{ backgroundColor: "var(--bg-hover)" }}>
                <p className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>{rupees(p.total_spent)}</p>
                <p className="text-[11px]" style={{ color: "var(--text-muted)" }}>Total spent</p>
              </div>
              <div className="rounded-xl px-3 py-2.5" style={{ backgroundColor: "var(--bg-hover)" }}>
                <p className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>{p.orders.length}</p>
                <p className="text-[11px]" style={{ color: "var(--text-muted)" }}>Orders</p>
              </div>
              <div className="rounded-xl px-3 py-2.5" style={{ backgroundColor: "var(--bg-hover)" }}>
                <p className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>{p.messages.length}</p>
                <p className="text-[11px]" style={{ color: "var(--text-muted)" }}>Messages</p>
              </div>
            </div>
          </div>

          {/* Orders */}
          {p.orders.length > 0 && (
            <div className="rounded-2xl p-5" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
              <h2 className="mb-3 text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Orders</h2>
              <div className="space-y-2">
                {p.orders.map((o) => (
                  <Link key={o.id} href={`/orders`} className="flex items-center justify-between gap-3 rounded-xl px-3 py-2.5" style={{ backgroundColor: "var(--bg-hover)" }}>
                    <div className="min-w-0">
                      <p className="text-sm font-medium truncate" style={{ color: "var(--text-secondary)" }}>{o.items?.map((i) => i.name).filter(Boolean).join(", ") || "Order"}</p>
                      <p className="text-[11px]" style={{ color: "var(--text-muted)" }}>{fmtDate(o.created_at)} · {o.status}</p>
                    </div>
                    <span className="shrink-0 text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{rupees(o.amount)}</span>
                  </Link>
                ))}
              </div>
            </div>
          )}

          {/* Unified timeline */}
          <div className="rounded-2xl p-5" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
            <h2 className="mb-4 text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Activity timeline</h2>
            {p.timeline.length === 0 ? (
              <p className="text-sm" style={{ color: "var(--text-muted)" }}>No activity recorded yet.</p>
            ) : (
              <div>
                {p.timeline.map((e, i) => (
                  <EventRow key={i} e={e} />
                ))}
              </div>
            )}
          </div>
        </>
      ) : null}
    </div>
  );
}
