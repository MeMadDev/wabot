"use client";

import { useState } from "react";
import Link from "next/link";
import type { Order, OrderStatus } from "@/lib/api";

// The fulfilment flow, in order. Terminal states (cancelled/returned) are OFF-flow and
// handled by a banner at the call site — they are deliberately absent here.
export const STATUS_FLOW: OrderStatus[] = ["pending", "confirmed", "packed", "shipped", "out_for_delivery", "delivered"];
// The steps a connected courier controls: once a shipment exists these advance from the
// Shiprocket webhook, not a manual tap.
export const COURIER_STEPS: OrderStatus[] = ["shipped", "out_for_delivery", "delivered"];

// Hex (not tokens) on purpose: these values are also used with a `${color}22` alpha
// suffix for the pill tint, which is only valid on hex literals — so every entry MUST be
// a hex colour (a `var(--…)` would make `var(--…)22` invalid and silently drop the tint).
export const statusColor: Record<string, string> = {
  pending: "#94a3b8",
  confirmed: "#3b82f6",
  packed: "#a78bfa",
  shipped: "#7b42e5",
  out_for_delivery: "#0891b2",
  delivered: "#10b981",
  cancelled: "#ef4444",
  returned: "#ef4444",
};

export const statusLabel: Record<string, string> = {
  pending: "Pending", confirmed: "Confirmed", packed: "Packed",
  shipped: "Shipped", out_for_delivery: "Out for delivery",
  delivered: "Delivered", cancelled: "Cancelled", returned: "Returned",
};

// courierName resolves a display carrier for an order. The specific courier is only
// returned on the ship response (never persisted), so after a fresh ship we prefer the
// captured name; otherwise fall back to the stored provider (title-cased).
export function courierName(o: Order, override?: string): string {
  if (override) return override;
  const p = o.delivery_provider || "";
  return p ? p.charAt(0).toUpperCase() + p.slice(1) : "Courier";
}

// shipmentCardState decides which of the 4 honest shipment states an order is in
// (or none). connected = a delivery account is connected AND enabled.
type ShipCardState = "shipped" | "ready" | "connect" | "terminal" | null;
export function shipmentCardState(o: Order, connected: boolean): ShipCardState {
  const terminal = o.status === "cancelled" || o.status === "returned";
  if (o.awb) return terminal ? "terminal" : "shipped"; // real shipment exists
  // No AWB below — never fabricate a courier.
  if (terminal || o.status === "delivered") return null; // banner / no card
  if (connected) return o.status === "confirmed" || o.status === "packed" ? "ready" : null;
  return "connect";
}

/* ── Fulfilment stepper ───────────────────────────────────────────────────────
   A visual timeline (Pending → Confirmed → Packed → Shipped → Out for delivery →
   Delivered) with a clear primary "Mark as <next>" action, plus tap-a-step to jump.
   With a courier shipment (hasCourier) the shipped→delivered steps become read-only —
   the Shiprocket webhook advances them — while pre-ship steps stay manually tappable.
   Terminal statuses (cancelled/returned) aren't in STATUS_FLOW; the caller shows a
   banner instead, but we guard against a -1 index defensively. */
export function Stepper({ order, updating, hasCourier, courier, onSet }: {
  order: Order; updating: boolean; hasCourier: boolean; courier: string; onSet: (s: OrderStatus) => void;
}) {
  const current = STATUS_FLOW.indexOf(order.status as OrderStatus);
  if (current < 0) return null; // terminal / unknown status — no progress track
  const next = current < STATUS_FLOW.length - 1 ? STATUS_FLOW[current + 1] : null;
  const nextIsCourier = !!next && hasCourier && COURIER_STEPS.includes(next);
  const delivered = current >= STATUS_FLOW.length - 1;
  return (
    <div>
      <div className="flex items-start">
        {STATUS_FLOW.map((s, i) => {
          const done = i <= current;
          const isCurrent = i === current;
          const readOnly = hasCourier && COURIER_STEPS.includes(s);
          const locked = updating || isCurrent || readOnly;
          return (
            <div key={s} className="relative flex flex-1 flex-col items-center">
              {/* connector from the previous circle's centre to this one */}
              {i > 0 && (
                <span
                  className="absolute h-0.5 top-[21px] sm:top-[15px]"
                  style={{ left: "-50%", right: "50%", backgroundColor: i <= current ? statusColor[s] : "var(--border)" }}
                />
              )}
              <button
                onClick={() => !locked && onSet(s)}
                disabled={locked}
                title={isCurrent ? "Current status" : readOnly ? `Updated automatically by ${courier}` : `Mark as ${statusLabel[s]}`}
                className="relative z-10 grid h-11 w-11 sm:h-8 sm:w-8 place-items-center rounded-full text-xs font-bold transition-all"
                style={{
                  backgroundColor: done ? statusColor[s] : "var(--bg-card)",
                  color: done ? "#fff" : "var(--text-muted)",
                  border: `2px solid ${done ? statusColor[s] : "var(--border)"}`,
                  boxShadow: isCurrent ? `0 0 0 4px ${statusColor[s]}33` : "none",
                  cursor: locked ? "default" : "pointer",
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
      {next && !nextIsCourier && (
        <button
          onClick={() => onSet(next)}
          disabled={updating}
          className="mt-4 min-h-11 w-full rounded-xl py-2.5 text-sm font-semibold text-white transition-all disabled:opacity-50"
          style={{ backgroundColor: statusColor[next] }}
        >
          {updating ? "Updating…" : `Mark as ${statusLabel[next]} →`}
        </button>
      )}
      {hasCourier && !delivered && (
        <p className="mt-3 text-center text-xs" style={{ color: "var(--text-muted)" }}>Updated automatically by {courier}</p>
      )}
      {delivered && (
        <div className="mt-4 rounded-xl py-2.5 text-center text-sm font-semibold" style={{ backgroundColor: "var(--success-soft)", color: "var(--emerald)" }}>
          🎉 Order delivered
        </div>
      )}
    </div>
  );
}

/* ── Shipment card ─────────────────────────────────────────────────────────────
   Between Items and Fulfilment. Renders one of 4 honest states (shipmentCardState),
   or nothing (delivered/cancelled without a courier → no fabricated AWB). */
export function ShipmentCard({ order, connected, courier, shipping, error, onShip }: {
  order: Order; connected: boolean; courier: string; shipping: boolean; error: string | null; onShip: () => void;
}) {
  const state = shipmentCardState(order, connected);
  if (!state) return null;

  // (c) delivery not connected — a subtle, non-warning nudge to the Connections page.
  if (state === "connect") {
    return (
      <Link href="/connector" className="flex items-center gap-2 rounded-xl px-4 py-3 text-xs transition-all hover:opacity-90" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)", color: "var(--text-muted)" }}>
        <span aria-hidden className="shrink-0">🚚</span>
        <span className="min-w-0">Connect a courier to auto-create labels + track on WhatsApp</span>
        <span aria-hidden className="ml-auto shrink-0 font-semibold" style={{ color: "var(--brand)" }}>→</span>
      </Link>
    );
  }

  // (b) ready to ship — the primary Approve & ship action.
  if (state === "ready") {
    return (
      <div className="rounded-xl p-4" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
        <div className="mb-1 flex items-center gap-2">
          <span aria-hidden>🚚</span>
          <span className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Ready to ship</span>
        </div>
        <p className="mb-3 text-xs" style={{ color: "var(--text-muted)" }}>Create a courier label now — the customer gets the tracking link on WhatsApp.</p>
        {error && <p className="mb-2 text-xs" style={{ color: "var(--danger)" }}>{error}</p>}
        <button onClick={onShip} disabled={shipping} className="flex w-full items-center justify-center gap-2 rounded-xl py-2.5 text-sm font-semibold text-white transition-all disabled:opacity-60" style={{ backgroundColor: "var(--brand)" }}>
          {shipping ? (<><Spinner /> Creating shipment…</>) : "Approve & ship →"}
        </button>
      </div>
    );
  }

  // (a) shipped (active) or (d) terminal (cancelled/returned with a real shipment).
  return (
    <div className="space-y-3 rounded-xl p-4" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
      <div className="flex items-center justify-between gap-3">
        <div className="flex min-w-0 items-center gap-2">
          <span aria-hidden>🚚</span>
          <span className="truncate text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{courier}</span>
        </div>
        <span className="shrink-0 rounded-full px-2.5 py-1 text-xs font-semibold" style={{ backgroundColor: `${statusColor[order.status]}22`, color: statusColor[order.status] }}>
          {statusLabel[order.status] ?? order.status}
        </span>
      </div>
      <div className="flex items-end justify-between gap-3">
        <div className="min-w-0">
          <p className="text-[10px] uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>AWB</p>
          <div className="flex items-center gap-2">
            <span className="truncate font-mono text-sm" style={{ color: "var(--text-secondary)" }}>#{order.awb}</span>
            {order.awb && <CopyButton value={order.awb} />}
          </div>
        </div>
        {order.tracking_url && (
          <a href={order.tracking_url} target="_blank" rel="noreferrer" className="shrink-0 rounded-lg px-3 py-1.5 text-xs font-semibold" style={{ backgroundColor: "var(--info-soft)", color: "var(--info)", border: "1px solid var(--info-border)" }}>
            Track shipment →
          </a>
        )}
      </div>
    </div>
  );
}

function Spinner() {
  return <span className="inline-block h-3.5 w-3.5 animate-spin rounded-full border-2 border-white/40 border-t-white" aria-hidden />;
}

// CopyButton — copies a value (AWB) to the clipboard; stops the row/modal click.
function CopyButton({ value }: { value: string }) {
  const [copied, setCopied] = useState(false);
  return (
    <button
      onClick={(e) => { e.preventDefault(); e.stopPropagation(); navigator.clipboard?.writeText(value); setCopied(true); setTimeout(() => setCopied(false), 1500); }}
      className="shrink-0 rounded-md px-2 py-0.5 text-[11px] font-medium transition-all"
      style={{ backgroundColor: copied ? "var(--success-soft)" : "var(--bg-hover)", color: copied ? "var(--success)" : "var(--text-muted)", border: "1px solid var(--border)" }}
    >
      {copied ? "Copied ✓" : "Copy"}
    </button>
  );
}
