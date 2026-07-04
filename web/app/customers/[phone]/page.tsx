"use client";

import { useEffect, useState } from "react";
import { useParams } from "next/navigation";
import Link from "next/link";
import { api, type CustomerProfile, type CustomerEvent } from "@/lib/api";

const CHANNEL_LABEL: Record<string, string> = { whatsapp: "WhatsApp", instagram: "Instagram", website: "Website", marketing: "Marketing", reviews: "Reviews" };
const CHANNEL_COLOR: Record<string, string> = { whatsapp: "#25D366", instagram: "#E1306C", website: "#3b82f6", marketing: "#5448d9", reviews: "#f59e0b" };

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

  // Writable 360: edit name/email + merge a duplicate profile into this one.
  const [editing, setEditing] = useState(false);
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [mergePhone, setMergePhone] = useState("");
  const [busy, setBusy] = useState(false);
  const [actionErr, setActionErr] = useState<string | null>(null);

  const load = () => api.getCustomer(phone).then(setP).catch((e) => setErr((e as Error).message));

  useEffect(() => {
    if (!phone) return;
    load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [phone]);

  function openEditor() {
    setName(p?.name ?? "");
    setEmail(p?.email ?? "");
    setMergePhone("");
    setActionErr(null);
    setEditing(true);
  }

  async function saveEdit() {
    setBusy(true);
    setActionErr(null);
    try {
      await api.updateCustomer(phone, { name: name.trim(), email: email.trim() });
      await load();
      setEditing(false);
    } catch (e) {
      setActionErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  async function doMerge() {
    if (!mergePhone.trim()) return;
    if (!confirm(`Merge ${mergePhone.trim()} into this customer? This combines their orders, chats and reviews and cannot be undone.`)) return;
    setBusy(true);
    setActionErr(null);
    try {
      await api.mergeCustomer(phone, mergePhone.trim());
      await load();
      setEditing(false);
    } catch (e) {
      setActionErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  const waNum = phone.replace(/\D/g, "");
  const inputStyle = { backgroundColor: "var(--bg-hover)", border: "1px solid var(--border)", color: "var(--text-primary)" };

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
            <div className="flex flex-wrap items-start gap-4 sm:flex-nowrap">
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
              <div className="flex w-full shrink-0 items-center gap-2 sm:w-auto">
                <button onClick={openEditor} className="flex-1 rounded-xl px-3 py-3 text-center text-xs font-semibold sm:flex-none sm:py-2" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>
                  Edit
                </button>
                {waNum && (
                  <a href={`https://wa.me/${waNum}`} target="_blank" className="flex-1 rounded-xl px-3 py-3 text-center text-xs font-semibold text-white sm:flex-none sm:py-2" style={{ backgroundColor: "#25D366" }}>
                    Message →
                  </a>
                )}
              </div>
            </div>

            {/* Edit / merge panel */}
            {editing && (
              <div className="mt-5 space-y-4 rounded-xl p-4" style={{ backgroundColor: "var(--bg-hover)", border: "1px solid var(--border)" }}>
                <div className="grid gap-3 sm:grid-cols-2">
                  <label className="block">
                    <span className="text-[11px] font-semibold uppercase tracking-wide" style={{ color: "var(--text-muted)" }}>Name</span>
                    <input value={name} onChange={(e) => setName(e.target.value)} className="mt-1 w-full rounded-lg px-3 py-2 text-sm" style={inputStyle} placeholder="Customer name" />
                  </label>
                  <label className="block">
                    <span className="text-[11px] font-semibold uppercase tracking-wide" style={{ color: "var(--text-muted)" }}>Email</span>
                    <input value={email} onChange={(e) => setEmail(e.target.value)} className="mt-1 w-full rounded-lg px-3 py-2 text-sm" style={inputStyle} placeholder="name@example.com" />
                  </label>
                </div>
                <div className="flex items-center gap-2">
                  <button onClick={saveEdit} disabled={busy} className="rounded-lg px-3 py-2 text-xs font-semibold text-white disabled:opacity-50" style={{ backgroundColor: "var(--brand)" }}>
                    {busy ? "Saving…" : "Save changes"}
                  </button>
                  <button onClick={() => setEditing(false)} disabled={busy} className="rounded-lg px-3 py-2 text-xs font-semibold" style={{ color: "var(--text-muted)" }}>
                    Cancel
                  </button>
                </div>
                <div className="border-t pt-3" style={{ borderColor: "var(--border)" }}>
                  <p className="text-[11px] font-semibold uppercase tracking-wide" style={{ color: "var(--text-muted)" }}>Merge a duplicate</p>
                  <p className="mt-0.5 text-[11px]" style={{ color: "var(--text-muted)" }}>Same person under another number? Fold their record into this one.</p>
                  <div className="mt-2 flex flex-wrap items-center gap-2">
                    <input value={mergePhone} onChange={(e) => setMergePhone(e.target.value)} className="flex-1 rounded-lg px-3 py-2 text-sm" style={inputStyle} placeholder="Other number, e.g. 9198…" />
                    <button onClick={doMerge} disabled={busy || !mergePhone.trim()} className="rounded-lg px-3 py-2 text-xs font-semibold disabled:opacity-50" style={{ backgroundColor: "rgba(245,158,11,0.12)", color: "#f59e0b", border: "1px solid rgba(245,158,11,0.25)" }}>
                      Merge in
                    </button>
                  </div>
                </div>
                {actionErr && <p className="text-xs" style={{ color: "#f87171" }}>{actionErr}</p>}
              </div>
            )}

            {/* Quick stats */}
            <div className="mt-5 grid grid-cols-3 gap-3">
              <div className="min-w-0 rounded-xl px-3 py-2.5" style={{ backgroundColor: "var(--bg-hover)" }}>
                <p className="truncate text-base font-bold tabular-nums sm:text-lg" style={{ color: "var(--text-primary)" }}>{rupees(p.total_spent)}</p>
                <p className="text-[11px]" style={{ color: "var(--text-muted)" }}>Total spent</p>
              </div>
              <div className="min-w-0 rounded-xl px-3 py-2.5" style={{ backgroundColor: "var(--bg-hover)" }}>
                <p className="truncate text-base font-bold tabular-nums sm:text-lg" style={{ color: "var(--text-primary)" }}>{p.orders.length}</p>
                <p className="text-[11px]" style={{ color: "var(--text-muted)" }}>Orders</p>
              </div>
              <div className="min-w-0 rounded-xl px-3 py-2.5" style={{ backgroundColor: "var(--bg-hover)" }}>
                <p className="truncate text-base font-bold tabular-nums sm:text-lg" style={{ color: "var(--text-primary)" }}>{p.messages.length}</p>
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
