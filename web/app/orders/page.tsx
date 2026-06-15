"use client";

import { useEffect, useState } from "react";
import { api, formatINR, type Order, type OrderStatus } from "@/lib/api";

const STATUS_FLOW: OrderStatus[] = ["pending", "confirmed", "packed", "shipped", "delivered"];

const statusColor: Record<string, string> = {
  pending: "var(--text-muted)",
  confirmed: "#3b82f6",
  packed: "#a78bfa",
  shipped: "#f59e0b",
  delivered: "var(--emerald)",
  cancelled: "#ef4444",
};

const payColor: Record<string, string> = {
  paid: "var(--emerald)",
  unpaid: "var(--text-muted)",
  failed: "#ef4444",
  refunded: "#f59e0b",
};

const statusLabel: Record<string, string> = {
  pending: "Pending", confirmed: "Confirmed", packed: "Packed",
  shipped: "Shipped", delivered: "Delivered", cancelled: "Cancelled",
};

function formatDate(iso: string): string {
  try {
    return new Date(iso).toLocaleString("en-IN", {
      day: "numeric", month: "short", year: "numeric", hour: "numeric", minute: "2-digit", hour12: true,
    });
  } catch { return iso; }
}

function waHref(phone: string): string | null {
  const digits = (phone || "").replace(/[^\d]/g, "");
  return digits.length >= 8 ? `https://wa.me/${digits}` : null;
}

export default function Orders() {
  const [orders, setOrders] = useState<Order[] | null>(null);
  const [selected, setSelected] = useState<Order | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [updating, setUpdating] = useState(false);

  const load = () => api.listOrders().then(setOrders).catch((e) => setError(e.message));
  useEffect(() => { load(); }, []);

  const advance = async (o: Order, status: OrderStatus) => {
    setUpdating(true);
    try {
      const updated = await api.updateOrderStatus(o.id, status);
      setSelected(updated);
      load();
    } catch (e) {
      alert((e as Error).message);
    } finally {
      setUpdating(false);
    }
  };

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-5xl mx-auto animate-fade-up space-y-6">
      <div>
        <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>Commerce</p>
        <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Orders</h1>
        <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>
          Orders &amp; bookings from your website. Update the status and the customer is notified on WhatsApp.
        </p>
      </div>

      {error && <div className="rounded-xl px-4 py-3 text-sm text-red-300" style={{ backgroundColor: "rgba(248,113,113,0.1)", border: "1px solid rgba(248,113,113,0.2)" }}>{error}</div>}

      {orders && orders.length === 0 && (
        <div className="rounded-2xl p-10 text-center" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
          <p className="text-sm" style={{ color: "var(--text-muted)" }}>No orders yet. When customers buy or book on your website, they&apos;ll appear here.</p>
        </div>
      )}

      <div className="space-y-2.5">
        {orders?.map((o) => (
          <button
            key={o.id}
            onClick={() => setSelected(o)}
            className="flex w-full items-center gap-4 rounded-2xl p-4 text-left transition-all hover:opacity-90"
            style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
          >
            <div className="min-w-0 flex-1">
              <div className="flex items-center gap-2">
                <span className="truncate text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{o.customer_name || "Customer"}</span>
                <Tag>{o.kind === "booking" ? "Booking" : "Order"}</Tag>
                <Tag>{o.source}</Tag>
              </div>
              <div className="mt-0.5 truncate text-xs" style={{ color: "var(--text-muted)" }}>
                {o.items.map((it) => `${it.qty}× ${it.name}`).join(", ")}
              </div>
            </div>
            <div className="text-right shrink-0">
              <div className="text-sm font-bold" style={{ color: "var(--text-primary)" }}>{formatINR(o.amount)}</div>
              <div className="text-xs font-medium" style={{ color: payColor[o.payment_status] }}>{o.payment_status}</div>
            </div>
            <span className="shrink-0 rounded-full px-2.5 py-1 text-xs font-semibold capitalize" style={{ backgroundColor: "var(--bg-hover)", color: statusColor[o.status] }}>
              {o.status}
            </span>
          </button>
        ))}
      </div>

      {/* Detail modal */}
      {selected && (
        <div className="fixed inset-0 z-50 flex items-center justify-center p-4" style={{ backgroundColor: "rgba(0,0,0,0.7)" }} onClick={() => setSelected(null)}>
          <div
            className="flex max-h-[88vh] w-full max-w-xl flex-col overflow-hidden rounded-2xl"
            style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
            onClick={(e) => e.stopPropagation()}
          >
            {/* Header */}
            <div className="flex shrink-0 items-start justify-between gap-4 border-b px-6 py-4" style={{ borderColor: "var(--border)" }}>
              <div>
                <div className="flex items-center gap-2">
                  <h2 className="text-base font-bold" style={{ color: "var(--text-primary)" }}>
                    Order #{selected.id.slice(0, 6).toUpperCase()}
                  </h2>
                  <span className="rounded-full px-2 py-0.5 text-[10px] font-semibold capitalize" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-muted)" }}>
                    {selected.kind === "booking" ? "Booking" : "Order"}
                  </span>
                  <span className="rounded-full px-2 py-0.5 text-[10px] font-semibold capitalize" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-muted)" }}>
                    {selected.source}
                  </span>
                </div>
                <p className="mt-1 text-xs" style={{ color: "var(--text-muted)" }}>{formatDate(selected.created_at)}</p>
              </div>
              <button onClick={() => setSelected(null)} className="text-lg leading-none" style={{ color: "var(--text-muted)" }}>✕</button>
            </div>

            <div className="flex-1 space-y-5 overflow-y-auto p-6">
              {/* Status + payment badges */}
              <div className="flex flex-wrap items-center gap-2">
                <span className="rounded-full px-3 py-1 text-xs font-semibold capitalize" style={{ backgroundColor: `${statusColor[selected.status]}22`, color: statusColor[selected.status] }}>
                  {statusLabel[selected.status] ?? selected.status}
                </span>
                <span className="rounded-full px-3 py-1 text-xs font-semibold capitalize" style={{ backgroundColor: `${payColor[selected.payment_status]}22`, color: payColor[selected.payment_status] }}>
                  {selected.payment_status === "paid" ? "Paid" : selected.payment_status}
                </span>
                <span className="ml-auto text-lg font-extrabold" style={{ color: "var(--text-primary)" }}>{formatINR(selected.amount)}</span>
              </div>

              {/* Customer card */}
              <div className="rounded-xl p-4" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
                <div className="flex items-center justify-between gap-3">
                  <div className="min-w-0">
                    <div className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{selected.customer_name || "Customer"}</div>
                    {selected.customer_phone && <div className="text-xs" style={{ color: "var(--text-muted)" }}>{selected.customer_phone}</div>}
                  </div>
                  {waHref(selected.customer_phone) && (
                    <a href={waHref(selected.customer_phone)!} target="_blank" rel="noreferrer" className="shrink-0 rounded-lg px-3 py-1.5 text-xs font-semibold" style={{ backgroundColor: "rgba(16,185,129,0.12)", color: "var(--emerald)" }}>
                      Message on WhatsApp
                    </a>
                  )}
                </div>
                {selected.customer_addr && <p className="mt-2 text-xs" style={{ color: "var(--text-secondary)" }}>📍 {selected.customer_addr}</p>}
                {selected.note && <p className="mt-1 text-xs" style={{ color: "var(--text-secondary)" }}>📝 {selected.note}</p>}
              </div>

              {/* Items */}
              <div className="rounded-xl" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
                {selected.items.map((it, i) => (
                  <div key={i} className="flex items-center justify-between gap-3 px-4 py-2.5 text-sm" style={i > 0 ? { borderTop: "1px solid var(--border)" } : {}}>
                    <span style={{ color: "var(--text-secondary)" }}>
                      <span className="font-semibold" style={{ color: "var(--text-primary)" }}>{it.qty}×</span> {it.name}
                      {it.variant && <span className="ml-1 text-xs" style={{ color: "var(--text-muted)" }}>· {it.variant}</span>}
                      {it.kind === "service" && <span className="ml-1 text-xs" style={{ color: "var(--text-muted)" }}>(booking)</span>}
                    </span>
                    <span className="shrink-0 font-medium" style={{ color: "var(--text-primary)" }}>{formatINR(it.amount_each * it.qty)}</span>
                  </div>
                ))}
                {/* Charge breakdown (Tier 2) — shown only when there's more than the subtotal. */}
                {(!!selected.discount || !!selected.delivery_fee || !!selected.tax) && (
                  <div className="space-y-1 px-4 py-2.5 text-sm" style={{ borderTop: "1px solid var(--border)", color: "var(--text-secondary)" }}>
                    {!!selected.subtotal && <div className="flex justify-between"><span>Subtotal</span><span>{formatINR(selected.subtotal)}</span></div>}
                    {!!selected.discount && <div className="flex justify-between"><span>Discount{selected.coupon_code ? ` (${selected.coupon_code})` : ""}</span><span>− {formatINR(selected.discount)}</span></div>}
                    {!!selected.delivery_fee && <div className="flex justify-between"><span>Delivery</span><span>{formatINR(selected.delivery_fee)}</span></div>}
                    {!!selected.tax && <div className="flex justify-between"><span>{selected.tax_label || "Tax"}</span><span>{formatINR(selected.tax)}</span></div>}
                  </div>
                )}
                <div className="flex items-center justify-between px-4 py-2.5 text-sm font-bold" style={{ borderTop: "1px solid var(--border)", color: "var(--text-primary)" }}>
                  <span>Total</span><span>{formatINR(selected.amount)}</span>
                </div>
              </div>

              {/* Fulfilment timeline */}
              <div>
                <p className="mb-3 text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Fulfilment</p>
                {selected.status === "cancelled" ? (
                  <div className="rounded-xl px-4 py-3 text-sm" style={{ backgroundColor: "rgba(239,68,68,0.1)", color: "#f87171", border: "1px solid rgba(239,68,68,0.2)" }}>
                    This order was cancelled.
                  </div>
                ) : (
                  <Stepper order={selected} updating={updating} onSet={(s) => advance(selected, s)} />
                )}
                <p className="mt-3 flex items-center gap-1.5 text-xs" style={{ color: "var(--text-muted)" }}>
                  <span>💬</span> Each step sends a WhatsApp update to the customer (if a number is connected).
                </p>
              </div>
            </div>

            {/* Footer actions */}
            <div className="flex shrink-0 items-center justify-between gap-2 border-t px-6 py-4" style={{ borderColor: "var(--border)" }}>
              {selected.status !== "cancelled" && selected.status !== "delivered" ? (
                <button onClick={() => { if (confirm("Cancel this order? The customer will be notified.")) advance(selected, "cancelled"); }} disabled={updating} className="text-sm font-medium text-red-400 disabled:opacity-40">
                  Cancel order
                </button>
              ) : <span />}
              <button onClick={() => setSelected(null)} className="rounded-lg px-4 py-2 text-sm font-medium" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>Close</button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

/* ── Fulfilment stepper ───────────────────────────────────────────────────────
   A visual timeline (Pending → Confirmed → Packed → Shipped → Delivered) with a
   clear primary "Mark as <next>" action, plus tap-a-step to jump. */
function Stepper({ order, updating, onSet }: { order: Order; updating: boolean; onSet: (s: OrderStatus) => void }) {
  const current = STATUS_FLOW.indexOf(order.status as OrderStatus);
  const next = current >= 0 && current < STATUS_FLOW.length - 1 ? STATUS_FLOW[current + 1] : null;
  return (
    <div>
      <div className="flex items-start">
        {STATUS_FLOW.map((s, i) => {
          const done = i <= current;
          const isCurrent = i === current;
          return (
            <div key={s} className="relative flex flex-1 flex-col items-center">
              {/* connector from the previous circle's centre to this one */}
              {i > 0 && (
                <span
                  className="absolute h-0.5"
                  style={{ top: 15, left: "-50%", right: "50%", backgroundColor: i <= current ? statusColor[s] : "var(--border)" }}
                />
              )}
              <button
                onClick={() => !updating && i !== current && onSet(s)}
                disabled={updating || isCurrent}
                title={isCurrent ? "Current status" : `Mark as ${statusLabel[s]}`}
                className="relative z-10 grid h-8 w-8 place-items-center rounded-full text-xs font-bold transition-all"
                style={{
                  backgroundColor: done ? statusColor[s] : "var(--bg-card)",
                  color: done ? "#fff" : "var(--text-muted)",
                  border: `2px solid ${done ? statusColor[s] : "var(--border)"}`,
                  boxShadow: isCurrent ? `0 0 0 4px ${statusColor[s]}33` : "none",
                  cursor: updating || isCurrent ? "default" : "pointer",
                }}
              >
                {i < current ? "✓" : i + 1}
              </button>
              <span className="mt-2 text-center text-[10px] font-medium leading-tight" style={{ color: done ? "var(--text-primary)" : "var(--text-muted)" }}>
                {statusLabel[s]}
              </span>
            </div>
          );
        })}
      </div>
      {next && (
        <button
          onClick={() => onSet(next)}
          disabled={updating}
          className="mt-4 w-full rounded-xl py-2.5 text-sm font-semibold text-white transition-all disabled:opacity-50"
          style={{ backgroundColor: statusColor[next] }}
        >
          {updating ? "Updating…" : `Mark as ${statusLabel[next]} →`}
        </button>
      )}
      {!next && (
        <div className="mt-4 rounded-xl py-2.5 text-center text-sm font-semibold" style={{ backgroundColor: "rgba(16,185,129,0.1)", color: "var(--emerald)" }}>
          🎉 Order delivered
        </div>
      )}
    </div>
  );
}

function Tag({ children }: { children: React.ReactNode }) {
  return (
    <span className="rounded-full px-1.5 py-0.5 text-[10px] font-semibold capitalize" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-muted)" }}>
      {children}
    </span>
  );
}
