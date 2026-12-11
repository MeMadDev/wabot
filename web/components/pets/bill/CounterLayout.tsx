"use client";

import { useLayoutEffect, useRef, useState, type ReactNode } from "react";
import type { Bill } from "@/lib/petApi";
import { useIsMac } from "@/lib/dom";
import { useFloatDock } from "@/lib/floating";
import { moneyOrFree } from "@/lib/pets/format";
import PetSetupBanners from "../PetSetupBanners";
import { CARD_STYLE, ReceiptChip } from "../ui";

// The counter bill's two shells. ≥768: item picker left, ticket panel right with the
// send bar pinned at its foot. 375: one column (customer → picker → lines → payment)
// and a fixed bottom dock (toast + send bar) the page pads for. Both publish the send
// bar's height so the floating Meera / Setup buttons sit above it, never on Send or the total.

export type CounterSlots = {
  strip: ReactNode;
  customer: ReactNode;
  picker: ReactNode;
  ticketLines: ReactNode;
  payment: ReactNode;
  consent: ReactNode;
  language: ReactNode;
  toast: ReactNode;
  sendBar: ReactNode;
  sheets: ReactNode;
  /** Sending / unknown outcome: the form can't change. */
  locked: boolean;
};

const CARD = "rounded-[var(--radius-card,1rem)] p-4 sm:p-5";

function Header() {
  return (
    <header className="flex items-start justify-between gap-3">
      <div>
        <p className="pet-mono" style={{ color: "var(--text-muted)" }}>New bill</p>
        <h1 className="mt-1 text-2xl font-bold sm:text-[28px] lg:text-[32px]" style={{ color: "var(--text-primary)" }}>Counter bill</h1>
      </div>
      <p className="mt-1 text-right text-xs" style={{ color: "var(--text-muted)" }}>Not a GST invoice</p>
    </header>
  );
}

/** "Just now": this session's bills, each with its live receipt chip. */
export function SessionStrip({ bills, onOpen }: { bills: Bill[]; onOpen: (b: Bill) => void }) {
  if (!bills.length) return null;
  return (
    <div className="-mx-4 flex items-center gap-2 overflow-x-auto px-4 pb-1 sm:mx-0 sm:px-0" aria-label="Bills from this session">
      <span className="pet-mono shrink-0" style={{ color: "var(--text-muted)" }}>Just now</span>
      {bills.map((b) => (
        <button
          key={b.id}
          type="button"
          onClick={() => onOpen(b)}
          className="pet-btn-secondary inline-flex min-h-[44px] shrink-0 items-center gap-2 rounded-full px-3 text-sm"
        >
          <span className="pet-mono" style={{ color: "var(--text-secondary)" }}>#{b.number.slice(0, 4)}…</span>
          <span className={`pet-tabular font-semibold ${b.status === "cancelled" ? "line-through" : ""}`}>{moneyOrFree(b.total_paise, b.total)}</span>
          <ReceiptChip receipt={b.receipt} billStatus={b.status} />
        </button>
      ))}
    </div>
  );
}

function ItemsLabel() {
  return <p className="pet-mono mb-1" style={{ color: "var(--text-muted)" }}>Items</p>;
}

export function WideLayout(s: CounterSlots) {
  const mac = useIsMac();
  const footRef = useRef<HTMLDivElement>(null);
  useFloatDock(footRef);
  return (
    <div className="grid h-[calc(100dvh-53px-var(--tabbar-h,0px))] grid-cols-[1fr_340px] lg:h-dvh xl:grid-cols-[1fr_400px]">
      <div className="min-h-0 space-y-5 overflow-y-auto p-6 lg:p-8">
        <Header />
        {s.strip}
        <PetSetupBanners compact />
        <div inert={s.locked} className={CARD} style={CARD_STYLE}>
          {s.picker}
        </div>
        {/* Closed by default: a list of keys reads like instructions to a new owner. */}
        <details className="hidden lg:block">
          <summary className="inline-flex min-h-11 cursor-pointer items-center text-sm font-semibold" style={{ color: "var(--text-secondary)" }}>
            Keyboard shortcuts
          </summary>
          <p className="pet-mono" style={{ color: "var(--text-muted)" }}>
            / search · Enter add · {mac ? "⌘" : "Ctrl"}+Enter send · U undo
          </p>
        </details>
      </div>
      <aside aria-label="Bill" className="flex min-h-0 flex-col" style={{ backgroundColor: "var(--bg-card)", borderLeft: "1px solid var(--border)" }}>
        {/* pb-32: the floating Meera / Setup buttons sit over this pane's foot, above the
            send bar — the last row can always scroll clear of them. */}
        <div inert={s.locked} className="min-h-0 flex-1 overflow-y-auto p-5 pb-32">
          <div className="space-y-5">
            {s.customer}
            <div>
              <ItemsLabel />
              {s.ticketLines}
            </div>
            {s.payment}
            {s.consent}
            {s.language}
          </div>
        </div>
        <div ref={footRef} className="space-y-3 p-5" style={{ borderTop: "1px solid var(--border)" }}>
          {s.toast}
          {s.sendBar}
        </div>
      </aside>
      {s.sheets}
    </div>
  );
}

export function NarrowLayout({ showLines, ...s }: CounterSlots & { showLines: boolean }) {
  // The page pads by the fixed bar + toast so nothing hides behind them.
  const dockRef = useRef<HTMLDivElement>(null);
  const [dockH, setDockH] = useState(0);
  useLayoutEffect(() => {
    const el = dockRef.current;
    if (!el) return;
    const ro = new ResizeObserver(() => setDockH(el.offsetHeight));
    ro.observe(el);
    return () => ro.disconnect();
  }, []);
  useFloatDock(dockRef);

  return (
    // Pads for the fixed dock, which sits on top of the phone bottom tabs (--tabbar-h), plus a
    // little air (the floating buttons live in the top bar below lg).
    <div
      className="space-y-4 p-4 pb-[calc(var(--dock-h)_+_var(--tabbar-h,0px)_+_1.5rem)]"
      style={{ "--dock-h": `${dockH}px` } as React.CSSProperties}
    >
      <Header />
      {s.strip}
      <PetSetupBanners compact />
      <div inert={s.locked} className="space-y-4">
        <section className={CARD} style={CARD_STYLE} aria-label="Customer">
          {s.customer}
        </section>
        {/* Search + products right after the phone: the counter's next move. */}
        <section className={CARD} style={CARD_STYLE} aria-label="Add items">
          {s.picker}
        </section>
        {showLines && (
          <section className={CARD} style={CARD_STYLE} aria-label="Items on this bill">
            <ItemsLabel />
            {s.ticketLines}
          </section>
        )}
        <section className={`${CARD} space-y-2`} style={CARD_STYLE} aria-label="Payment and receipt">
          {s.payment}
          {s.consent}
          {s.language}
        </section>
      </div>
      <div ref={dockRef} className="fixed inset-x-0 bottom-(--tabbar-h) z-30">
        {s.toast && <div className="px-4 pb-2">{s.toast}</div>}
        <div
          className="pet-shadow-float px-4 pt-3"
          style={{ backgroundColor: "var(--bg-card)", borderTop: "1px solid var(--border)", paddingBottom: "max(0.75rem, calc(env(safe-area-inset-bottom) - var(--tabbar-h, 0px)))" }}
        >
          {s.sendBar}
        </div>
      </div>
      {s.sheets}
    </div>
  );
}
