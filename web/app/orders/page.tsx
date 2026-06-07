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
    <div className="p-8 max-w-5xl mx-auto animate-fade-up space-y-6">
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
          <div className="w-full max-w-lg space-y-5 rounded-2xl p-6" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }} onClick={(e) => e.stopPropagation()}>
            <div className="flex items-start justify-between">
              <div>
                <h2 className="text-base font-bold" style={{ color: "var(--text-primary)" }}>{selected.customer_name || "Customer"}</h2>
                <p className="text-xs" style={{ color: "var(--text-muted)" }}>{selected.customer_phone}</p>
              </div>
              <div className="text-right">
                <div className="text-lg font-extrabold" style={{ color: "var(--brand)" }}>{formatINR(selected.amount)}</div>
                <div className="text-xs font-medium" style={{ color: payColor[selected.payment_status] }}>Payment: {selected.payment_status}</div>
              </div>
            </div>

            {selected.customer_addr && <p className="text-sm" style={{ color: "var(--text-secondary)" }}>📍 {selected.customer_addr}</p>}
            {selected.note && <p className="text-sm" style={{ color: "var(--text-secondary)" }}>📝 {selected.note}</p>}

            {/* Items */}
            <div className="space-y-1.5 rounded-xl p-3" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
              {selected.items.map((it, i) => (
                <div key={i} className="flex items-center justify-between text-sm">
                  <span style={{ color: "var(--text-secondary)" }}>{it.qty}× {it.name}{it.kind === "service" ? " (booking)" : ""}</span>
                  <span style={{ color: "var(--text-muted)" }}>{it.price}</span>
                </div>
              ))}
            </div>

            {/* Status stepper */}
            <div>
              <p className="mb-2 text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Fulfilment status</p>
              {selected.status === "cancelled" ? (
                <p className="text-sm text-red-400">This order was cancelled.</p>
              ) : (
                <div className="flex flex-wrap gap-2">
                  {STATUS_FLOW.map((s) => {
                    const active = STATUS_FLOW.indexOf(s) <= STATUS_FLOW.indexOf(selected.status as OrderStatus);
                    return (
                      <button
                        key={s}
                        disabled={updating || s === selected.status}
                        onClick={() => advance(selected, s)}
                        className="rounded-lg px-3 py-1.5 text-xs font-semibold capitalize transition-all disabled:opacity-100"
                        style={
                          active
                            ? { backgroundColor: statusColor[s], color: "#fff" }
                            : { backgroundColor: "var(--bg-app)", color: "var(--text-secondary)", border: "1px solid var(--border)" }
                        }
                      >
                        {s}
                      </button>
                    );
                  })}
                </div>
              )}
              <p className="mt-2 text-xs" style={{ color: "var(--text-muted)" }}>
                Changing the status sends a WhatsApp update to the customer (if a number is connected).
              </p>
            </div>

            <div className="flex justify-between gap-2 pt-1">
              {selected.status !== "cancelled" && selected.status !== "delivered" && (
                <button onClick={() => advance(selected, "cancelled")} disabled={updating} className="text-sm font-medium text-red-400 disabled:opacity-40">Cancel order</button>
              )}
              <button onClick={() => setSelected(null)} className="ml-auto rounded-lg px-4 py-2 text-sm font-medium" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>Close</button>
            </div>
          </div>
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
