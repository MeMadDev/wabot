"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import Modal from "@/components/Modal";
import Alert from "@/components/Alert";
import { api, formatINR, type BotEvent, type Product } from "@/lib/api";
import { inputToPaise, paiseToRupees, priceToPaise } from "@/lib/money";

// Limits mirror the backend contract (POST /api/orders) so the owner gets an
// instant local stop instead of a round-trip 400.
const MAX_NAME = 120;
const MAX_ADDR = 500;
const MAX_NOTE = 500;
const MAX_ITEMS = 50;
const MAX_QTY = 99;
const MAX_AMOUNT_PAISE = 100000000; // ₹10,00,000
const DROPDOWN_ROWS = 6;

type Line = { product: Product; qty: number };
type Payment = "unpaid" | "paid";

const inputStyle: React.CSSProperties = {
  backgroundColor: "var(--bg-hover)",
  border: "1px solid var(--border)",
  color: "var(--text-primary)",
};

// ConvertOrderModal turns an enquiry event into a real order: prefilled customer,
// catalogue item picker, an editable final amount that tracks the catalogue total
// until the owner detaches it, and a paid/unpaid choice. The server owns pricing.
export default function ConvertOrderModal({ event, whatsappConnected, onClose, onCreated }: {
  event: BotEvent;
  /** null = unknown; the WhatsApp footer line only renders when explicitly true. */
  whatsappConnected: boolean | null;
  onClose: () => void;
  onCreated: () => void;
}) {
  // ── customer prefill ──
  const [loading, setLoading] = useState(true);
  const [prefillFailed, setPrefillFailed] = useState(false);
  const [name, setName] = useState("");
  const [addr, setAddr] = useState("");
  const [addrHint, setAddrHint] = useState(false); // one-time "from their last order" nudge
  const initial = useRef({ name: "", addr: "" }); // prefilled values, for the discard guard

  // ── items ──
  const [catalogue, setCatalogue] = useState<Product[] | null>(null);
  const [catErr, setCatErr] = useState(false);
  const [lines, setLines] = useState<Line[]>([]);
  const [query, setQuery] = useState("");
  const [ddOpen, setDdOpen] = useState(false);
  const [hi, setHi] = useState(0); // highlighted dropdown row
  const searchWrap = useRef<HTMLDivElement>(null);

  // ── amount / payment / note ──
  const [amountStr, setAmountStr] = useState("0");
  // The final amount TRACKS the catalogue total until the owner edits it; the
  // first manual edit sets this flag and detaches it, so later item adds/removals
  // never clobber a hand-set value. "Reset" clears the flag and re-links.
  const [amountDirty, setAmountDirty] = useState(false);
  const [payment, setPayment] = useState<Payment>("unpaid");
  const [note, setNote] = useState("");

  // ── lifecycle ──
  const [busy, setBusy] = useState(false);
  const [saveErr, setSaveErr] = useState<string | null>(null);
  const [confirmDiscard, setConfirmDiscard] = useState(false);
  const panelRef = useRef<HTMLDivElement>(null);
  const discardRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    let live = true;
    api.getCustomer(event.wa_id)
      .then((p) => {
        if (!live) return;
        const nm = (p.name || "").trim();
        setName(nm);
        initial.current.name = nm;
        // Address = first non-empty customer_addr in their orders, newest first.
        const newest = [...(p.orders ?? [])].sort(
          (a, b) => +new Date(b.created_at) - +new Date(a.created_at),
        );
        const a = (newest.find((o) => (o.customer_addr || "").trim())?.customer_addr ?? "").trim();
        setAddr(a);
        initial.current.addr = a;
        if (a) setAddrHint(true);
      })
      .catch(() => { if (live) setPrefillFailed(true); })
      .finally(() => { if (live) setLoading(false); });
    api.listCatalogue()
      .then((ps) => { if (live) setCatalogue(ps.filter((p) => p.id != null && p.active !== false)); })
      .catch(() => { if (live) { setCatalogue([]); setCatErr(true); } });
    return () => { live = false; };
  }, [event.wa_id]);

  // Focus the product search once the prefill skeleton is gone.
  useEffect(() => {
    if (!loading) panelRef.current?.querySelector<HTMLElement>("[data-autofocus]")?.focus();
  }, [loading]);

  // Close the search dropdown on outside click.
  useEffect(() => {
    if (!ddOpen) return;
    const handler = (e: MouseEvent) => {
      if (searchWrap.current && !searchWrap.current.contains(e.target as Node)) setDdOpen(false);
    };
    document.addEventListener("mousedown", handler);
    return () => document.removeEventListener("mousedown", handler);
  }, [ddOpen]);

  // Tab-trap within the dialog — SendReviewModal's pattern, extended to inputs,
  // textareas and links. While the discard confirm is up, the trap scopes to it.
  const onKeyDown = (e: React.KeyboardEvent) => {
    if (e.key !== "Tab") return;
    const root = confirmDiscard ? discardRef.current : panelRef.current;
    const nodes = root?.querySelectorAll<HTMLElement>(
      "button:not([disabled]), input:not([disabled]), textarea:not([disabled]), a[href]",
    );
    if (!nodes || nodes.length === 0) return;
    const first = nodes[0];
    const last = nodes[nodes.length - 1];
    if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus(); }
    else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus(); }
  };

  // ── derived amounts (display only — the server recomputes) ──
  const cataloguePaise = useMemo(
    () => lines.reduce((s, l) => s + priceToPaise(l.product.price) * l.qty, 0),
    [lines],
  );
  useEffect(() => {
    if (!amountDirty) setAmountStr(paiseToRupees(cataloguePaise));
  }, [cataloguePaise, amountDirty]);

  const finalPaise = inputToPaise(amountStr);
  const amountValid = !Number.isNaN(finalPaise) && finalPaise >= 0 && finalPaise <= MAX_AMOUNT_PAISE;
  const overCap = !Number.isNaN(finalPaise) && finalPaise > MAX_AMOUNT_PAISE;
  const diff = amountValid && lines.length > 0 && finalPaise !== cataloguePaise;
  const lower = diff && finalPaise < cataloguePaise;
  const unpricedCount = lines.filter((l) => priceToPaise(l.product.price) === 0).length;

  const relinkAmount = () => {
    setAmountDirty(false);
    setAmountStr(paiseToRupees(cataloguePaise));
  };

  // ── item picker ──
  const q = query.trim().toLowerCase();
  const matches = useMemo(() => {
    const all = catalogue ?? [];
    const m = q
      ? all.filter((p) => p.name.toLowerCase().includes(q) || (p.category || "").toLowerCase().includes(q))
      : all;
    return m.slice(0, DROPDOWN_ROWS);
  }, [catalogue, q]);
  useEffect(() => { setHi(0); }, [q, ddOpen]);

  const inOrder = (p: Product) => lines.some((l) => l.product.id === p.id);

  const addProduct = (p: Product) => {
    setSaveErr(null);
    if (!inOrder(p) && lines.length >= MAX_ITEMS) {
      setSaveErr(`You can add up to ${MAX_ITEMS} items to one order.`);
      return;
    }
    setLines((ls) => {
      const i = ls.findIndex((l) => l.product.id === p.id);
      if (i >= 0) {
        const next = [...ls];
        next[i] = { ...next[i], qty: Math.min(MAX_QTY, next[i].qty + 1) };
        return next;
      }
      return [...ls, { product: p, qty: 1 }];
    });
    setQuery("");
  };

  const setQty = (id: number | undefined, delta: number) =>
    setLines((ls) => ls.map((l) =>
      l.product.id === id ? { ...l, qty: Math.min(MAX_QTY, Math.max(1, l.qty + delta)) } : l,
    ));
  const removeLine = (id: number | undefined) =>
    setLines((ls) => ls.filter((l) => l.product.id !== id));

  const onSearchKey = (e: React.KeyboardEvent) => {
    if (e.key === "Escape" && ddOpen) { e.stopPropagation(); setDdOpen(false); return; }
    if (!ddOpen) return;
    if (e.key === "ArrowDown") { e.preventDefault(); setHi((h) => Math.min(matches.length - 1, h + 1)); }
    else if (e.key === "ArrowUp") { e.preventDefault(); setHi((h) => Math.max(0, h - 1)); }
    else if (e.key === "Enter") { e.preventDefault(); if (matches[hi]) addProduct(matches[hi]); }
  };

  // ── submit ──
  const canConfirm = !busy && !loading && lines.length > 0 && amountValid;
  const doCreate = async () => {
    if (!canConfirm) return;
    setBusy(true); // before the call = double-fire guard
    setSaveErr(null);
    try {
      await api.createStaffOrder({
        customer_name: name.trim(),
        customer_phone: event.wa_id,
        customer_addr: addr.trim(),
        items: lines.map((l) => ({ product_id: l.product.id!, qty: l.qty })),
        ...(finalPaise !== cataloguePaise ? { amount_override: finalPaise } : {}),
        payment_status: payment,
        note: note.trim(),
        enquiry_event_id: event.id,
      });
      onCreated();
    } catch (e) {
      const err = e as Error & { status?: number };
      // Already-converted (a stale tab re-posting) self-heals: close and let the
      // parent's refetch morph the card to Converted instead of showing a dead error.
      if (err.status === 409 || /already converted/i.test(err.message)) {
        onCreated();
        return;
      }
      setSaveErr(err.message); // modal stays open, edits preserved
      setBusy(false);
    }
  };

  // ── close guard ──
  const hasEdits =
    lines.length > 0 || note.trim() !== "" || amountDirty || payment !== "unpaid" ||
    name !== initial.current.name || addr !== initial.current.addr;
  const requestClose = () => {
    if (busy) return;
    if (confirmDiscard) { setConfirmDiscard(false); return; } // Esc/backdrop on the confirm = keep editing
    if (hasEdits) setConfirmDiscard(true);
    else onClose();
  };

  const emptyCatalogue = catalogue !== null && catalogue.length === 0 && !catErr;

  return (
    <Modal
      sheet
      onClose={busy ? undefined : requestClose}
      className="relative flex max-h-[92dvh] w-full flex-col overflow-hidden rounded-t-[24px] sm:max-w-lg sm:rounded-[24px]"
      style={{ backgroundColor: "var(--bg-card)" }}
    >
      <div
        ref={panelRef}
        onKeyDown={onKeyDown}
        role="dialog"
        aria-modal="true"
        aria-labelledby="convert-order-title"
        className="flex min-h-0 flex-1 flex-col"
      >
        {/* Header */}
        <div className="shrink-0 px-5 py-4 sm:px-6" style={{ borderBottom: "1px solid var(--border-soft)" }}>
          <h2 id="convert-order-title" className="text-base font-bold" style={{ color: "var(--text-primary)" }}>
            Convert to order
          </h2>
          <p className="mt-0.5 truncate text-sm" style={{ color: "var(--text-muted)" }}>
            {name.trim() || "Customer"} · {event.wa_id}
          </p>
        </div>

        {/* Body */}
        <div className="min-h-0 flex-1 space-y-5 overflow-y-auto px-5 py-4 sm:p-6">
          {saveErr && <Alert variant="error" size="sm">{saveErr}</Alert>}

          {loading ? (
            <div className="space-y-3">
              <div className="skeleton-line w-2/3" style={{ height: 14 }} />
              <div className="skeleton-line w-full" style={{ height: 14 }} />
              <div className="skeleton-line w-1/2" style={{ height: 14 }} />
              <p className="pt-1 text-sm" style={{ color: "var(--text-muted)" }}>Getting the customer&rsquo;s details…</p>
            </div>
          ) : (
            <>
              {prefillFailed && (
                <Alert variant="info" size="sm">Couldn&rsquo;t fetch their details — fill them in from the chat.</Alert>
              )}

              {/* ── Customer ── */}
              <section className="space-y-3">
                <p className="text-[11px] font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Customer</p>
                <div>
                  <label htmlFor="co-name" className="mb-1 block text-xs font-medium" style={{ color: "var(--text-muted)" }}>Name</label>
                  <input
                    id="co-name"
                    value={name}
                    maxLength={MAX_NAME}
                    onChange={(e) => setName(e.target.value)}
                    placeholder="Customer's name"
                    className="h-11 w-full rounded-lg px-3 text-sm outline-none"
                    style={inputStyle}
                  />
                </div>
                <div>
                  <label className="mb-1 block text-xs font-medium" style={{ color: "var(--text-muted)" }}>Phone</label>
                  <div
                    className="flex h-11 items-center justify-between gap-2 rounded-lg px-3"
                    style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}
                  >
                    <span className="truncate text-sm font-medium tabular-nums" style={{ color: "var(--text-primary)" }}>{event.wa_id}</span>
                    <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="var(--text-muted)" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
                      <rect width="18" height="11" x="3" y="11" rx="2" ry="2" />
                      <path d="M7 11V7a5 5 0 0 1 10 0v4" />
                    </svg>
                  </div>
                  <p className="mt-1 text-xs" style={{ color: "var(--text-muted)" }}>This is the WhatsApp number the chat came from.</p>
                </div>
                <div>
                  <label htmlFor="co-addr" className="mb-1 block text-xs font-medium" style={{ color: "var(--text-muted)" }}>Address</label>
                  <textarea
                    id="co-addr"
                    value={addr}
                    rows={3}
                    maxLength={MAX_ADDR}
                    onChange={(e) => { setAddr(e.target.value); setAddrHint(false); }}
                    placeholder="Delivery address (ask in chat if you don't have it)"
                    className="w-full resize-none rounded-lg px-3 py-2.5 text-sm outline-none"
                    style={inputStyle}
                  />
                  {addrHint && (
                    <p className="mt-1 text-xs" style={{ color: "var(--text-muted)" }}>From their last order — check it&rsquo;s still right.</p>
                  )}
                </div>
              </section>

              {/* ── Items ── */}
              <section className="space-y-3">
                <p className="text-[11px] font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Items</p>

                {catalogue === null && <div className="skeleton-line w-full" style={{ height: 44 }} />}

                {catErr && (
                  <Alert variant="error" size="sm">Couldn&rsquo;t load your products — close this and try again.</Alert>
                )}

                {emptyCatalogue && (
                  <Alert variant="info" size="sm" action={{ label: "Add products", href: "/products" }}>
                    You don&rsquo;t have products yet. Add them once and converting takes seconds.
                  </Alert>
                )}

                {catalogue !== null && catalogue.length > 0 && (
                  <div ref={searchWrap} className="relative">
                    <svg className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2" fill="none" stroke="var(--text-muted)" strokeWidth="2" viewBox="0 0 24 24" aria-hidden>
                      <circle cx="11" cy="11" r="7" /><path d="m20 20-3.5-3.5" strokeLinecap="round" />
                    </svg>
                    <input
                      data-autofocus
                      value={query}
                      onChange={(e) => { setQuery(e.target.value); setDdOpen(true); }}
                      onFocus={() => setDdOpen(true)}
                      onKeyDown={onSearchKey}
                      placeholder="Search your products…"
                      aria-label="Search your products"
                      className="h-11 w-full rounded-lg pl-9 pr-3 text-sm outline-none"
                      style={inputStyle}
                    />
                    {ddOpen && (
                      <div
                        className="absolute left-0 right-0 top-full z-20 mt-1 overflow-y-auto rounded-xl py-1"
                        style={{
                          backgroundColor: "var(--bg-card)",
                          border: "1px solid var(--border)",
                          boxShadow: "0 8px 24px rgba(0,0,0,0.4)",
                          maxHeight: DROPDOWN_ROWS * 44 + 40,
                        }}
                      >
                        {matches.map((p, i) => {
                          const paise = priceToPaise(p.price);
                          const added = inOrder(p);
                          return (
                            <button
                              key={p.id}
                              onClick={() => addProduct(p)}
                              onMouseEnter={() => setHi(i)}
                              className="flex min-h-11 w-full items-center justify-between gap-3 px-3.5 text-left text-sm transition-all"
                              style={{ backgroundColor: i === hi ? "var(--brand-soft)" : "transparent" }}
                            >
                              <span className="flex min-w-0 items-center gap-1.5">
                                <span className="truncate font-medium" style={{ color: i === hi ? "var(--brand)" : "var(--text-secondary)" }}>{p.name}</span>
                                {added && <span aria-label="Already in this order" style={{ color: "var(--success)" }}>✓</span>}
                              </span>
                              <span className="shrink-0 text-xs tabular-nums" style={{ color: paise ? "var(--text-muted)" : "var(--warn)" }}>
                                {paise ? formatINR(paise) : "No price"}
                              </span>
                            </button>
                          );
                        })}
                        {q !== "" && matches.length === 0 && (
                          <p className="px-3.5 py-2.5 text-sm" style={{ color: "var(--text-muted)" }}>No products match — try another name.</p>
                        )}
                        {q === "" && catalogue.length > DROPDOWN_ROWS && (
                          <p className="px-3.5 pb-1.5 pt-2 text-xs" style={{ color: "var(--text-muted)", borderTop: "1px solid var(--border-soft)" }}>
                            Type to search {catalogue.length} products
                          </p>
                        )}
                      </div>
                    )}
                  </div>
                )}

                {lines.length === 0 && catalogue !== null && catalogue.length > 0 && (
                  <div
                    className="rounded-xl px-4 py-6 text-center text-sm"
                    style={{ border: "2px dashed var(--border)", color: "var(--text-muted)" }}
                  >
                    Add what they&rsquo;re buying — search above.
                  </div>
                )}

                {lines.map((l) => {
                  const unit = priceToPaise(l.product.price);
                  return (
                    <div
                      key={l.product.id}
                      className="rounded-xl border p-3"
                      style={{ backgroundColor: "var(--bg-app)", borderColor: "var(--border)" }}
                    >
                      <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:gap-3">
                        <div className="flex min-w-0 items-center justify-between gap-3 sm:flex-1">
                          <span className="truncate text-sm font-medium" style={{ color: "var(--text-primary)" }}>{l.product.name}</span>
                          <span className="shrink-0 text-xs tabular-nums" style={{ color: unit ? "var(--text-muted)" : "var(--warn)" }}>
                            {unit ? formatINR(unit) : "No price"}
                          </span>
                        </div>
                        <div className="flex items-center justify-between gap-3 sm:justify-end">
                          <div
                            className="flex items-center rounded-lg"
                            style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
                          >
                            <button
                              onClick={() => setQty(l.product.id, -1)}
                              disabled={l.qty <= 1}
                              aria-label={`Decrease quantity of ${l.product.name}`}
                              className="grid h-11 w-11 place-items-center text-base disabled:opacity-40 sm:h-8 sm:w-8"
                              style={{ color: "var(--text-secondary)" }}
                            >
                              −
                            </button>
                            <span className="w-8 text-center text-sm font-semibold tabular-nums" style={{ color: "var(--text-primary)" }}>{l.qty}</span>
                            <button
                              onClick={() => setQty(l.product.id, 1)}
                              disabled={l.qty >= MAX_QTY}
                              aria-label={`Increase quantity of ${l.product.name}`}
                              className="grid h-11 w-11 place-items-center text-base disabled:opacity-40 sm:h-8 sm:w-8"
                              style={{ color: "var(--text-secondary)" }}
                            >
                              +
                            </button>
                          </div>
                          <span className="min-w-16 text-right text-sm font-semibold tabular-nums" style={{ color: "var(--text-primary)" }}>
                            {unit ? formatINR(unit * l.qty) : "—"}
                          </span>
                          <button
                            onClick={() => removeLine(l.product.id)}
                            aria-label={`Remove ${l.product.name}`}
                            className="grid h-11 w-11 shrink-0 place-items-center rounded-lg text-sm"
                            style={{ color: "var(--text-muted)" }}
                          >
                            ✕
                          </button>
                        </div>
                      </div>
                    </div>
                  );
                })}

                {unpricedCount > 0 && (
                  <Alert variant="warning" size="sm">
                    {unpricedCount === 1
                      ? "1 item has no catalogue price — set the final amount yourself."
                      : `${unpricedCount} items have no catalogue price — set the final amount yourself.`}
                  </Alert>
                )}
              </section>

              {/* ── Amount ── */}
              <section className="space-y-2">
                <p className="text-[11px] font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Amount</p>
                <div className="rounded-xl" style={{ border: "1px solid var(--border)" }}>
                  <div className="flex items-center justify-between px-4 py-2.5 text-sm">
                    <span style={{ color: "var(--text-secondary)" }}>Catalogue total</span>
                    <span className="tabular-nums" style={{ color: "var(--text-secondary)" }}>{formatINR(cataloguePaise)}</span>
                  </div>
                  <div className="flex items-center justify-between gap-3 px-4 py-2.5" style={{ borderTop: "1px solid var(--border-soft)" }}>
                    <label htmlFor="co-amount" className="text-sm font-medium" style={{ color: "var(--text-primary)" }}>Final amount</label>
                    <div className="flex items-center gap-1.5">
                      <span className="text-sm font-bold" style={{ color: "var(--text-primary)" }}>₹</span>
                      <input
                        id="co-amount"
                        inputMode="decimal"
                        value={amountStr}
                        onChange={(e) => { setAmountStr(e.target.value); setAmountDirty(true); }}
                        className="h-11 w-28 rounded-lg px-2.5 text-right text-sm font-bold tabular-nums outline-none"
                        style={inputStyle}
                      />
                    </div>
                  </div>
                </div>
                {diff && (
                  <p className="text-xs" style={{ color: lower ? "var(--success)" : "var(--info)" }}>
                    Catalogue total {formatINR(cataloguePaise)} · you&rsquo;re charging {formatINR(finalPaise)} (
                    {formatINR(Math.abs(cataloguePaise - finalPaise))} {lower ? "off" : "extra"})
                    <button
                      onClick={relinkAmount}
                      className="-my-3 ml-2 inline-block py-3 font-semibold underline"
                      style={{ color: "inherit" }}
                    >
                      Reset
                    </button>
                  </p>
                )}
                {overCap && (
                  <p className="text-xs" style={{ color: "var(--danger)" }}>The amount can&rsquo;t be more than ₹10,00,000.</p>
                )}
                {amountValid && finalPaise === 0 && lines.length > 0 && (
                  <Alert variant="warning" size="sm">This order is free — the customer pays nothing.</Alert>
                )}
              </section>

              {/* ── Payment ── */}
              <section className="space-y-1.5">
                <p className="text-[11px] font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Payment</p>
                <div
                  role="radiogroup"
                  aria-label="Payment status"
                  className="grid grid-cols-2 gap-1 rounded-xl p-1"
                  style={{ backgroundColor: "var(--bg-hover)" }}
                >
                  {([["unpaid", "Not paid yet"], ["paid", "Already paid"]] as [Payment, string][]).map(([v, label]) => (
                    <button
                      key={v}
                      role="radio"
                      aria-checked={payment === v}
                      onClick={() => setPayment(v)}
                      className="h-11 rounded-lg text-sm font-semibold transition-all"
                      style={
                        payment === v
                          ? { backgroundColor: "var(--bg-card)", color: "var(--text-primary)", boxShadow: "0 1px 3px rgba(0,0,0,0.18)" }
                          : { color: "var(--text-secondary)" }
                      }
                    >
                      {label}
                    </button>
                  ))}
                </div>
                <p className="text-xs" style={{ color: "var(--text-muted)" }}>
                  {payment === "unpaid" ? "Collect on delivery or in chat." : "They’ve paid you directly (UPI, cash…)."}
                </p>
              </section>

              {/* ── Note ── */}
              <input
                value={note}
                maxLength={MAX_NOTE}
                onChange={(e) => setNote(e.target.value)}
                placeholder="Note for this order (only you see it)"
                aria-label="Note for this order"
                className="h-11 w-full rounded-lg px-3 text-sm outline-none"
                style={inputStyle}
              />
            </>
          )}
        </div>

        {/* Footer */}
        <div className="flex shrink-0 flex-wrap items-center gap-2 px-5 pt-3 sm:px-6" style={{ borderTop: "1px solid var(--border-soft)", paddingBottom: "max(1rem, env(safe-area-inset-bottom))" }}>
          {!saveErr && whatsappConnected === true && (
            <p className="min-w-0 flex-1 basis-full text-xs sm:basis-0" style={{ color: "var(--text-muted)" }}>
              We&rsquo;ll tell the customer on WhatsApp once you confirm.
            </p>
          )}
          <div className="ml-auto flex gap-2">
            <button
              onClick={requestClose}
              disabled={busy}
              className="min-h-11 rounded-lg px-4 text-sm font-medium disabled:opacity-50"
              style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
            >
              Cancel
            </button>
            <button
              onClick={doCreate}
              disabled={!canConfirm}
              className="inline-flex min-h-11 items-center gap-2 rounded-lg px-4 text-sm font-semibold text-white disabled:opacity-50"
              style={{ backgroundColor: "var(--brand)" }}
            >
              {busy && (
                <svg className="h-4 w-4 animate-spin" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2} aria-hidden>
                  <path strokeLinecap="round" d="M12 3a9 9 0 109 9" />
                </svg>
              )}
              {busy ? "Creating order…" : "Confirm order"}
            </button>
          </div>
        </div>

        {/* Discard confirm — an in-dialog layer so edits are never lost by accident. */}
        {confirmDiscard && (
          <div className="absolute inset-0 z-10 grid place-items-center p-6" style={{ backgroundColor: "rgba(0,0,0,0.55)" }}>
            <div
              ref={discardRef}
              role="alertdialog"
              aria-modal="true"
              aria-label="Discard this order?"
              className="w-full max-w-xs rounded-xl p-5"
              style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
            >
              <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Discard this order?</p>
              <p className="mt-1 text-sm" style={{ color: "var(--text-secondary)" }}>Nothing has been saved.</p>
              <div className="mt-4 flex justify-end gap-2">
                <button
                  autoFocus
                  onClick={() => setConfirmDiscard(false)}
                  className="min-h-11 rounded-lg px-4 text-sm font-medium"
                  style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
                >
                  Keep editing
                </button>
                <button
                  onClick={onClose}
                  className="min-h-11 rounded-lg px-4 text-sm font-semibold text-white"
                  style={{ backgroundColor: "var(--danger)" }}
                >
                  Discard
                </button>
              </div>
            </div>
          </div>
        )}
      </div>
    </Modal>
  );
}
