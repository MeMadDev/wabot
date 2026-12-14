"use client";

import { useEffect, useState } from "react";
import { useParams } from "next/navigation";
import Link from "next/link";
import { api, type CustomerProfile, type CustomerEvent, type Order } from "@/lib/api";
import ResubscribeButton from "@/components/ResubscribeButton";
import { EditContactModal } from "@/components/contacts/ContactModals";
import { channelLabel } from "@/lib/customerDisplay";

const CHANNEL_COLOR: Record<string, string> = { whatsapp: "#25D366", instagram: "#E1306C", website: "#3b82f6", marketing: "#5448d9", reviews: "#f59e0b" };

function rupees(paise: number) {
  return `₹${Math.round((paise || 0) / 100).toLocaleString("en-IN")}`;
}
function fmtDate(iso: string) {
  if (!iso) return "";
  const d = new Date(iso);
  return isNaN(d.getTime()) ? "" : d.toLocaleString("en-IN", { day: "numeric", month: "short", hour: "numeric", minute: "2-digit" });
}

/* ── Inline icons (no icon dep — matches the repo convention) ─────────────── */
function ChatBubbleIcon({ size = 15 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
      <path d="M21 11.5a8.38 8.38 0 0 1-.9 3.8 8.5 8.5 0 0 1-7.6 4.7 8.38 8.38 0 0 1-3.8-.9L3 21l1.9-5.7a8.38 8.38 0 0 1-.9-3.8 8.5 8.5 0 0 1 4.7-7.6 8.38 8.38 0 0 1 3.8-.9h.5a8.48 8.48 0 0 1 8 8v.5z" />
    </svg>
  );
}
function BagIcon({ size = 14 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
      <path d="M6 2 3 6v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2V6l-3-4z" />
      <path d="M3 6h18" />
      <path d="M16 10a4 4 0 0 1-8 0" />
    </svg>
  );
}
function ChatIcon({ size = 14 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
      <path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z" />
    </svg>
  );
}
function StarIcon({ size = 14 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="currentColor" aria-hidden>
      <path d="M12 2l2.9 6.1 6.6.9-4.8 4.6 1.2 6.6L12 17.8 6.1 20.8l1.2-6.6L2.5 9l6.6-.9z" />
    </svg>
  );
}
function WaveIcon({ size = 14 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
      <path d="M18 11V6a2 2 0 0 0-2-2 2 2 0 0 0-2 2" />
      <path d="M14 10V4a2 2 0 0 0-2-2 2 2 0 0 0-2 2v2" />
      <path d="M10 10.5V6a2 2 0 0 0-2-2 2 2 0 0 0-2 2v8" />
      <path d="M18 8a2 2 0 1 1 4 0v6a8 8 0 0 1-8 8h-2c-2.8 0-4.5-.86-5.99-2.34l-3.6-3.6a2 2 0 0 1 2.83-2.82L7 15" />
    </svg>
  );
}

// Per-kind timeline styling: a theme-aware token colour + a soft tint + the icon.
type KindConf = { color: string; soft: string; label: string; Icon: (p: { size?: number }) => React.ReactElement };
const KIND: Record<string, KindConf> = {
  order: { color: "var(--success)", soft: "var(--success-soft)", label: "Order", Icon: BagIcon },
  enquiry: { color: "var(--info)", soft: "var(--info-soft)", label: "Enquiry", Icon: ChatIcon },
  review: { color: "var(--warn)", soft: "var(--warn-soft)", label: "Review", Icon: StarIcon },
  feedback: { color: "var(--warn)", soft: "var(--warn-soft)", label: "Feedback", Icon: StarIcon },
  first_contact: { color: "var(--text-muted)", soft: "var(--bg-hover)", label: "First contact", Icon: WaveIcon },
};

// orderLine derives the timeline row for an order event from the order object (looked up
// by id via CustomerEvent.meta) — robust, no string-parsing of the backend text.
function orderLine(o: Order | undefined, fallback: string): { text: string; amount?: number } {
  if (!o) return { text: fallback || "Order" };
  const items = (o.items ?? []).map((i) => i.name).filter(Boolean).join(", ");
  return { text: `${items || "Order"} · ${o.status}`, amount: o.amount };
}

function EventRow({ e, amount, isLast }: { e: CustomerEvent; amount?: number; isLast: boolean }) {
  const c = KIND[e.kind] ?? { color: "var(--text-muted)", soft: "var(--bg-hover)", label: e.kind, Icon: WaveIcon };
  const hot = e.kind === "enquiry" && e.meta === "high";
  return (
    <div className="flex gap-3">
      <div className="flex flex-col items-center">
        <span className="grid h-7 w-7 shrink-0 place-items-center rounded-full" style={{ backgroundColor: c.soft, color: c.color }}>
          <c.Icon />
        </span>
        {!isLast && <span className="mt-1 w-px flex-1" style={{ backgroundColor: "var(--border)" }} />}
      </div>
      <div className="min-w-0 flex-1 pb-5">
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-[11px] font-semibold uppercase tracking-wide" style={{ color: c.color }}>{c.label}</span>
          {hot && (
            <span className="rounded-full px-1.5 py-0.5 text-[10px] font-bold uppercase tracking-wide" style={{ backgroundColor: "var(--warn-soft)", color: "var(--warn)" }}>High intent</span>
          )}
          <span className="text-[11px]" style={{ color: "var(--text-muted)" }}>{fmtDate(e.at)}</span>
        </div>
        <div className="mt-0.5 flex items-start gap-2">
          <p className="min-w-0 flex-1 text-sm break-words" style={{ color: "var(--text-secondary)" }}>{e.text || "—"}</p>
          {amount != null && (
            <span className="mt-0.5 shrink-0 rounded-full px-2 py-0.5 text-[11px] font-semibold tabular-nums" style={{ backgroundColor: "var(--success-soft)", color: "var(--success)" }}>{rupees(amount)}</span>
          )}
        </div>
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
  const [contactOpen, setContactOpen] = useState(false);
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

  const waDigits = phone.replace(/\D/g, "");
  // In-app deep link to the customer's WhatsApp thread. Needs the owning bot; empty for
  // web/IG-only contacts (then the Message button is disabled).
  const canMessage = !!p?.bot_id;
  const chatHref = p?.bot_id ? `/bots/${p.bot_id}/chats?wa=${waDigits}` : "";
  const ordersById = new Map((p?.orders ?? []).map((o) => [o.id, o]));
  const inputStyle = { backgroundColor: "var(--bg-hover)", border: "1px solid var(--border)", color: "var(--text-primary)" };

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-4xl mx-auto space-y-6 animate-fade-up">
      <Link href="/customers" className="inline-flex min-h-11 items-center gap-1.5 text-sm" style={{ color: "var(--text-muted)" }}>
        ← Customers
      </Link>

      {err && (
        <div className="rounded-xl px-4 py-3 text-sm" style={{ backgroundColor: "rgba(248,113,113,0.08)", border: "1px solid rgba(248,113,113,0.2)", color: "#f87171" }}>
          Couldn&apos;t load this customer: {err}
        </div>
      )}

      {contactOpen && (
        <EditContactModal phone={phone} onClose={() => setContactOpen(false)} onSaved={() => { setContactOpen(false); load(); }} />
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
                {p.name && <p className="text-sm" style={{ color: "var(--text-muted)" }}>{p.phone}</p>}
                <div className="mt-2 flex flex-wrap items-center gap-1.5">
                  {p.channels.map((ch) => (
                    <span key={ch} className="rounded-full px-2 py-0.5 text-[11px] font-semibold" style={{ backgroundColor: `${CHANNEL_COLOR[ch] ?? "#64748b"}18`, color: CHANNEL_COLOR[ch] ?? "#94a3b8" }}>
                      {channelLabel(ch)}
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
                <button type="button" onClick={() => setContactOpen(true)} className="mt-2 inline-flex min-h-11 items-center rounded-lg px-3 text-xs font-semibold" style={{ color: "var(--text-secondary)", border: "1px solid var(--border)" }}>
                  WhatsApp contact details
                </button>
              </div>
              <div className="flex w-full shrink-0 flex-col gap-1.5 sm:w-auto sm:items-end">
                <div className="flex items-center gap-2">
                  <button onClick={openEditor} className="min-h-11 flex-1 rounded-xl px-3 py-3 text-center text-xs font-semibold sm:flex-none sm:py-2" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>
                    Edit
                  </button>
                  {canMessage ? (
                    <Link href={chatHref} className="flex min-h-11 flex-1 items-center justify-center gap-1.5 rounded-xl px-3 py-3 text-center text-xs font-semibold text-white sm:flex-none sm:py-2" style={{ backgroundColor: "var(--wa-green)" }}>
                      <ChatBubbleIcon /> Message
                    </Link>
                  ) : (
                    <span title="Connect a WhatsApp number to message from here" aria-disabled="true" className="flex flex-1 cursor-not-allowed items-center justify-center gap-1.5 rounded-xl px-3 py-3 text-center text-xs font-semibold text-white opacity-50 sm:flex-none sm:py-2" style={{ backgroundColor: "var(--wa-green)" }}>
                      <ChatBubbleIcon /> Message
                    </span>
                  )}
                </div>
                {waDigits && (
                  <a href={`https://wa.me/${waDigits}`} target="_blank" rel="noopener noreferrer" className="inline-flex min-h-11 items-center justify-center text-[11px] hover:underline sm:justify-end" style={{ color: "var(--text-muted)" }}>
                    Open in WhatsApp app
                  </a>
                )}
              </div>
            </div>

            {/* Opted out of WhatsApp messages: staff can turn them back on for this mode. The
                result line stays after the refetch, so it sits outside the opted-out note. */}
            <div className="mt-5 space-y-3 empty:hidden">
              {p.opt_in_status === "opted_out" && (
                <p className="text-sm" style={{ color: "var(--text-secondary)" }}>
                  This customer stopped WhatsApp messages from your business. If they asked to hear from you again, turn messages back on.
                </p>
              )}
              <ResubscribeButton phone={p.phone} optedOut={p.opt_in_status === "opted_out"} onDone={() => load()} />
            </div>

            {/* Edit / merge panel */}
            {editing && (
              <div className="mt-5 space-y-4 rounded-xl p-4" style={{ backgroundColor: "var(--bg-hover)", border: "1px solid var(--border)" }}>
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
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
                  <button onClick={saveEdit} disabled={busy} className="min-h-11 rounded-lg px-3 py-2 text-xs font-semibold text-white disabled:opacity-50" style={{ backgroundColor: "var(--brand)" }}>
                    {busy ? "Saving…" : "Save changes"}
                  </button>
                  <button onClick={() => setEditing(false)} disabled={busy} className="min-h-11 rounded-lg px-3 py-2 text-xs font-semibold" style={{ color: "var(--text-muted)" }}>
                    Cancel
                  </button>
                </div>
                <div className="border-t pt-3" style={{ borderColor: "var(--border)" }}>
                  <p className="text-[11px] font-semibold uppercase tracking-wide" style={{ color: "var(--text-muted)" }}>Merge a duplicate</p>
                  <p className="mt-0.5 text-[11px]" style={{ color: "var(--text-muted)" }}>Same person under another number? Fold their record into this one.</p>
                  <div className="mt-2 flex flex-wrap items-center gap-2">
                    <input value={mergePhone} onChange={(e) => setMergePhone(e.target.value)} className="flex-1 rounded-lg px-3 py-2 text-sm" style={inputStyle} placeholder="Other number, e.g. 9198…" />
                    <button onClick={doMerge} disabled={busy || !mergePhone.trim()} className="min-h-11 rounded-lg px-3 py-2 text-xs font-semibold disabled:opacity-50" style={{ backgroundColor: "rgba(245,158,11,0.12)", color: "#f59e0b", border: "1px solid rgba(245,158,11,0.25)" }}>
                      Merge in
                    </button>
                  </div>
                </div>
                {actionErr && <p className="text-xs" style={{ color: "#f87171" }}>{actionErr}</p>}
              </div>
            )}

            {/* Quick stats */}
            <div className="mt-5 grid grid-cols-2 gap-3 sm:grid-cols-3">
              <div className="col-span-2 min-w-0 rounded-xl px-3 py-2.5 sm:col-span-1" style={{ backgroundColor: "var(--bg-hover)" }}>
                <p className="break-words text-base font-bold tabular-nums sm:text-lg" style={{ color: "var(--text-primary)" }}>{rupees(p.total_spent)}</p>
                <p className="text-[11px]" style={{ color: (p.total_due ?? 0) > 0 ? "var(--warn)" : "var(--text-muted)" }}>
                  {(p.total_due ?? 0) > 0 ? `Spent · ${rupees(p.total_due ?? 0)} due` : "Total spent"}
                </p>
              </div>
              <div className="min-w-0 rounded-xl px-3 py-2.5" style={{ backgroundColor: "var(--bg-hover)" }}>
                <p className="truncate text-base font-bold tabular-nums sm:text-lg" style={{ color: "var(--text-primary)" }}>{p.orders.length}</p>
                <p className="text-[11px]" style={{ color: "var(--text-muted)" }}>Orders</p>
              </div>
              <div className="min-w-0 rounded-xl px-3 py-2.5" style={{ backgroundColor: "var(--bg-hover)" }}>
                <p className="truncate text-base font-bold tabular-nums sm:text-lg" style={{ color: "var(--text-primary)" }}>{p.message_count}</p>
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

          {/* Activity — key events only; the full thread lives behind "Open full chat" */}
          <div className="rounded-2xl p-5" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
            <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
              <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Activity</h2>
              {canMessage && (
                <Link href={chatHref} className="inline-flex min-h-11 items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-semibold text-white" style={{ backgroundColor: "var(--wa-green)" }}>
                  Open full chat →
                </Link>
              )}
            </div>

            {/* Latest message preview (one row, not the thread) */}
            {p.last_message && (
              <div className="mb-4 flex items-start gap-3 rounded-xl px-3 py-2.5" style={{ backgroundColor: "var(--bg-hover)" }}>
                <span className="grid h-7 w-7 shrink-0 place-items-center rounded-full" style={{ backgroundColor: "var(--info-soft)", color: "var(--info)" }}>
                  <ChatIcon />
                </span>
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="text-[11px] font-semibold uppercase tracking-wide" style={{ color: "var(--text-muted)" }}>
                      Last message · {p.last_message.direction === "out" ? "you" : "customer"}
                    </span>
                    <span className="text-[11px]" style={{ color: "var(--text-muted)" }}>{fmtDate(p.last_message.created_at)}</span>
                  </div>
                  <p className="mt-0.5 truncate text-sm" style={{ color: "var(--text-secondary)" }}>{p.last_message.body || "—"}</p>
                </div>
              </div>
            )}

            {p.timeline.length === 0 ? (
              <div className="rounded-xl px-4 py-8 text-center" style={{ backgroundColor: "var(--bg-hover)" }}>
                <p className="mx-auto max-w-sm text-sm" style={{ color: "var(--text-muted)" }}>
                  No activity yet — when {p.name || "this customer"}{" "}messages you or places an order, it&apos;ll show here.
                </p>
                {canMessage && (
                  <Link href={chatHref} className="mt-3 inline-flex min-h-11 items-center justify-center gap-1.5 rounded-xl px-4 py-2 text-xs font-semibold text-white" style={{ backgroundColor: "var(--wa-green)" }}>
                    <ChatBubbleIcon /> Message
                  </Link>
                )}
              </div>
            ) : (
              <div>
                {p.timeline.map((e, i) => {
                  const isLast = i === p.timeline.length - 1;
                  if (e.kind === "order") {
                    const line = orderLine(ordersById.get(e.meta ?? ""), e.text);
                    return <EventRow key={i} e={{ ...e, text: line.text }} amount={line.amount} isLast={isLast} />;
                  }
                  return <EventRow key={i} e={e} isLast={isLast} />;
                })}
              </div>
            )}
          </div>
        </>
      ) : null}
    </div>
  );
}
