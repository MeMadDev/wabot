"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { api, formatINR, isWhatsAppConnected, primaryBot, type DeliveryAccount, type Order, type OrderStatus } from "@/lib/api";
import Modal from "@/components/Modal";
import { useVertical } from "@/components/VerticalProvider";
import { dateTimeIST, displayPhone, moneyOrFree } from "@/lib/pets/format";
import { getBill, type Bill } from "@/lib/petApi";
import PaymentPanel from "@/components/pets/PaymentPanel";
import { ShipmentCard, Stepper, STATUS_FLOW, courierName, statusColor, statusLabel } from "@/components/orders/ShipmentCard";
import { connectOrSetupHref } from "@/lib/connectWhatsApp";
import { SETUP_HREF } from "@/lib/config";
import { orderRowPayment } from "@/lib/pets/payment";
import { PET_PAGE_WIDTH } from "@/lib/pets";
import PageHeader from "@/components/PageHeader";

/* ── filters ──────────────────────────────────────────────────────────────── */
type DatePreset = "all" | "today" | "7d" | "month" | "custom";
interface ActiveDate { preset: DatePreset; from: string; to: string } // from/to = YYYY-MM-DD
const DEFAULT_DATE: ActiveDate = { preset: "all", from: "", to: "" };

const DATE_PRESETS: { value: DatePreset; label: string }[] = [
  { value: "all", label: "All time" },
  { value: "today", label: "Today" },
  { value: "7d", label: "Last 7 days" },
  { value: "month", label: "Last month" },
  { value: "custom", label: "Custom range" },
];

function withinDate(iso: string, d: ActiveDate): boolean {
  if (d.preset === "all") return true;
  const at = new Date(iso).getTime();
  const now = new Date();
  if (d.preset === "today") { const s = new Date(now); s.setHours(0, 0, 0, 0); return at >= s.getTime(); }
  if (d.preset === "7d") { const s = new Date(now); s.setDate(s.getDate() - 7); s.setHours(0, 0, 0, 0); return at >= s.getTime(); }
  if (d.preset === "month") { const s = new Date(now); s.setMonth(s.getMonth() - 1); return at >= s.getTime(); }
  if (d.preset === "custom") {
    if (d.from && at < new Date(d.from + "T00:00:00").getTime()) return false;
    if (d.to && at > new Date(d.to + "T23:59:59").getTime()) return false;
    return true;
  }
  return true;
}

function dateLabel(d: ActiveDate): string {
  if (d.preset === "custom") {
    if (d.from && d.to) return `${d.from} → ${d.to}`;
    if (d.from) return `From ${d.from}`;
    if (d.to) return `Until ${d.to}`;
    return "Custom range";
  }
  return DATE_PRESETS.find((p) => p.value === d.preset)?.label ?? "All time";
}

// Compact filter dropdown (matches the WhatsApp Orders & Enquiries look).
function FilterDropdown<T extends string>({
  label, value, options, onChange,
}: {
  label: string;
  value: T;
  options: { value: T; label: string; count?: number }[];
  onChange: (v: T) => void;
}) {
  const [open, setOpen] = useState(false);
  // Anchor the menu to whichever edge keeps it fully on-screen (matters at 375px).
  const [alignRight, setAlignRight] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  const isActive = value !== "all";
  useEffect(() => {
    if (!open) return;
    const r = ref.current?.getBoundingClientRect();
    setAlignRight(!!r && r.left + 200 > window.innerWidth && r.right - 200 > 0);
    const handler = (e: MouseEvent) => { if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false); };
    document.addEventListener("mousedown", handler);
    return () => document.removeEventListener("mousedown", handler);
  }, [open]);
  const selected = options.find((o) => o.value === value);
  return (
    <div ref={ref} className="relative">
      <button
        onClick={() => setOpen((o) => !o)}
        className="flex items-center gap-2 h-11 sm:h-9 px-3.5 rounded-xl text-sm font-medium transition-all select-none"
        style={{
          backgroundColor: isActive ? "color-mix(in srgb, var(--brand) 10%, transparent)" : "var(--bg-hover)",
          border: `1px solid ${isActive ? "color-mix(in srgb, var(--brand) 40%, transparent)" : "var(--border)"}`,
          color: isActive ? "var(--brand)" : "var(--text-secondary)",
        }}
      >
        <span style={{ color: "var(--text-muted)", fontWeight: 400 }}>{label}</span>
        <span style={{ color: isActive ? "var(--brand)" : "var(--text-primary)", fontWeight: 600 }}>{isActive ? selected?.label : "All"}</span>
        <svg className="w-3.5 h-3.5 shrink-0 transition-transform" style={{ transform: open ? "rotate(180deg)" : "rotate(0deg)", color: isActive ? "var(--brand)" : "var(--text-muted)" }} fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2.5}>
          <path strokeLinecap="round" strokeLinejoin="round" d="M19 9l-7 7-7-7" />
        </svg>
      </button>
      {open && (
        <div className={`absolute top-full mt-2 z-50 min-w-[170px] max-w-[calc(100vw-2rem)] rounded-xl overflow-hidden py-1 ${alignRight ? "right-0" : "left-0"}`} style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)", boxShadow: "0 8px 24px rgba(0,0,0,0.4)" }}>
          {options.map((o) => (
            <button key={o.value} onClick={() => { onChange(o.value); setOpen(false); }} className="w-full flex items-center justify-between gap-4 px-4 py-2.5 text-sm transition-all text-left" style={{ backgroundColor: value === o.value ? "var(--brand-soft)" : "transparent", color: value === o.value ? "var(--brand)" : "var(--text-secondary)" }}>
              <span className="font-medium">{o.label}</span>
              {o.count !== undefined && (
                <span className="text-xs font-semibold px-2 py-0.5 rounded-full" style={{ backgroundColor: value === o.value ? "color-mix(in srgb, var(--brand) 20%, transparent)" : "var(--bg-hover)", color: value === o.value ? "var(--brand)" : "var(--text-muted)" }}>{o.count}</span>
              )}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

// Date filter with preset list + a custom from/to range.
function DateDropdown({ value, onChange }: { value: ActiveDate; onChange: (v: ActiveDate) => void }) {
  const [open, setOpen] = useState(false);
  // Right-anchored by default; flip to left when that would push the menu off-screen (375px).
  const [alignLeft, setAlignLeft] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  const isActive = value.preset !== "all";
  useEffect(() => {
    if (!open) return;
    const r = ref.current?.getBoundingClientRect();
    setAlignLeft(!!r && r.right - 264 < 8 && r.left + 264 < window.innerWidth);
    const handler = (e: MouseEvent) => { if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false); };
    document.addEventListener("mousedown", handler);
    return () => document.removeEventListener("mousedown", handler);
  }, [open]);
  const inputStyle: React.CSSProperties = { backgroundColor: "var(--bg-hover)", border: "1px solid var(--border)", borderRadius: 8, padding: "6px 10px", fontSize: 13, color: "var(--text-primary)", colorScheme: "dark", outline: "none", width: "100%" };
  return (
    <div ref={ref} className="relative">
      <button
        onClick={() => setOpen((o) => !o)}
        className="flex items-center gap-2 h-11 sm:h-9 px-3.5 rounded-xl text-sm font-medium transition-all select-none"
        style={{ backgroundColor: isActive ? "color-mix(in srgb, var(--brand) 10%, transparent)" : "var(--bg-hover)", border: `1px solid ${isActive ? "color-mix(in srgb, var(--brand) 40%, transparent)" : "var(--border)"}`, color: isActive ? "var(--brand)" : "var(--text-secondary)" }}
      >
        <span style={{ color: "var(--text-muted)", fontWeight: 400 }}>Date</span>
        <span style={{ color: isActive ? "var(--brand)" : "var(--text-primary)", fontWeight: 600 }}>{isActive ? dateLabel(value) : "All time"}</span>
        <svg className="w-3.5 h-3.5 shrink-0 transition-transform" style={{ transform: open ? "rotate(180deg)" : "rotate(0deg)", color: isActive ? "var(--brand)" : "var(--text-muted)" }} fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2.5}>
          <path strokeLinecap="round" strokeLinejoin="round" d="M19 9l-7 7-7-7" />
        </svg>
      </button>
      {open && (
        <div className={`absolute top-full mt-2 z-50 w-64 max-w-[calc(100vw-2rem)] rounded-xl overflow-hidden ${alignLeft ? "left-0" : "right-0"}`} style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)", boxShadow: "0 8px 24px rgba(0,0,0,0.4)" }}>
          <div className="py-1">
            {DATE_PRESETS.map((p) => (
              <button
                key={p.value}
                onClick={() => onChange({ preset: p.value, from: p.value === "custom" ? value.from : "", to: p.value === "custom" ? value.to : "" })}
                className="w-full flex items-center justify-between px-4 py-2.5 text-sm text-left transition-all"
                style={{ backgroundColor: value.preset === p.value ? "var(--brand-soft)" : "transparent", color: value.preset === p.value ? "var(--brand)" : "var(--text-secondary)" }}
              >
                <span className="font-medium">{p.label}</span>
                {value.preset === p.value && <svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2.5}><path strokeLinecap="round" strokeLinejoin="round" d="M5 13l4 4L19 7" /></svg>}
              </button>
            ))}
          </div>
          {value.preset === "custom" && (
            <div className="px-4 pb-4 pt-2 space-y-2 border-t" style={{ borderColor: "var(--border)" }}>
              <p className="text-xs font-semibold pt-1" style={{ color: "var(--text-muted)" }}>DATE RANGE</p>
              <div>
                <label className="text-xs mb-1 block" style={{ color: "var(--text-muted)" }}>From</label>
                <input type="date" value={value.from} max={value.to || undefined} onChange={(e) => onChange({ ...value, from: e.target.value })} style={inputStyle} />
              </div>
              <div>
                <label className="text-xs mb-1 block" style={{ color: "var(--text-muted)" }}>To</label>
                <input type="date" value={value.to} min={value.from || undefined} onChange={(e) => onChange({ ...value, to: e.target.value })} style={inputStyle} />
              </div>
            </div>
          )}
        </div>
      )}
    </div>
  );
}

const payColor: Record<string, string> = {
  paid: "var(--emerald)",
  unpaid: "var(--text-muted)",
  failed: "#ef4444",
  refunded: "#7b42e5",
};

// Order source → badge label + tone. A CLOSED enum matching what the API actually emits
// (web = storefront checkout, whatsapp = the bot, brain = the Assistant's growth loop,
// recovery = win-back). An unknown value renders no badge (never a blank pill).
const SOURCE_META: Record<string, { label: string; tone: "success" | "info" | "neutral" }> = {
  web: { label: "Storefront", tone: "neutral" },
  whatsapp: { label: "WhatsApp", tone: "success" },
  brain: { label: "Assistant", tone: "info" },
  recovery: { label: "Win-back", tone: "neutral" },
  counter: { label: "Counter bill", tone: "neutral" },
};

/** Money on an order: a counter bill (pet mode) never reads "₹0" — it reads "Free". */
function orderMoney(o: Pick<Order, "source">, paise: number): string {
  return o.source === "counter" ? moneyOrFree(paise, formatINR(paise)) : formatINR(paise);
}

function waHref(phone: string): string | null {
  const digits = (phone || "").replace(/[^\d]/g, "");
  return digits.length >= 8 ? `https://wa.me/${digits}` : null;
}

export default function Orders() {
  const { isPet } = useVertical();
  const [orders, setOrders] = useState<Order[] | null>(null);
  const [selected, setSelected] = useState<Order | null>(null);
  /** The counter bill behind the open order (payment state + Record payment). */
  const [selBill, setSelBill] = useState<Bill | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [updating, setUpdating] = useState(false);

  // filters
  const [query, setQuery] = useState("");
  const [statusFilter, setStatusFilter] = useState<"all" | OrderStatus>("all");
  const [payFilter, setPayFilter] = useState<"all" | "paid" | "unpaid" | "failed" | "refunded">("all");
  const [sourceFilter, setSourceFilter] = useState<"all" | Order["source"]>("all");
  const [dateFilter, setDateFilter] = useState<ActiveDate>(DEFAULT_DATE);
  const [catFilter, setCatFilter] = useState<string>("all");

  // Delivery connection (drives the shipment card's ready/connect states). Admin-gated
  // server-side; a non-admin owner's request errors → treated as not connected.
  const [delivery, setDelivery] = useState<DeliveryAccount | null>(null);
  const [shipping, setShipping] = useState(false);
  const [shipError, setShipError] = useState<string | null>(null);
  // order id → the specific courier name captured from a ship response this session.
  const [courierByOrder, setCourierByOrder] = useState<Record<string, string>>({});
  const deliveryReady = !!delivery?.connected && !!delivery?.enabled;
  // product_id → category name (to filter orders by the category of their items)
  const [prodCat, setProdCat] = useState<Record<number, string>>({});
  const [catNames, setCatNames] = useState<string[]>([]);

  // WhatsApp-connected state drives the stepper footnote's copy. Same rule as the
  // dashboard (a real phone_number_id on a bot); indeterminate degrades to the
  // connected copy so we never wrongly tell a connected owner to connect.
  const [waConnected, setWaConnected] = useState<boolean | null>(null);
  const [connectHref, setConnectHref] = useState(SETUP_HREF);

  const load = () => api.listOrders().then(setOrders).catch((e) => setError(e.message));
  useEffect(() => {
    load();
    api.listBots().then((bs) => {
      const bot = primaryBot(bs);
      setConnectHref(connectOrSetupHref(bot?.id));
      setWaConnected(isWhatsAppConnected(bot));
    }).catch(() => {});
    api.listCatalogue().then((ps) => {
      const m: Record<number, string> = {};
      ps.forEach((p) => { if (p.id) m[p.id] = (p.category || "").trim(); });
      setProdCat(m);
    }).catch(() => {});
    api.listCategories().then((cs) => setCatNames(cs.map((c) => c.name))).catch(() => {});
    // Not connected (or 403 for a non-admin) → the shipment card shows the subtle
    // "connect a courier" hint rather than the ship action.
    api.getDelivery().then(setDelivery).catch(() => setDelivery(null));
  }, []);

  // Deep link (?order=<id>, e.g. "Open in Orders" from a pet counter bill): open that
  // order's drawer once, when the list first arrives.
  const deepLinked = useRef(false);
  useEffect(() => {
    if (!orders || deepLinked.current) return;
    deepLinked.current = true;
    const id = new URLSearchParams(window.location.search).get("order");
    const o = id ? orders.find((x) => x.id === id) : undefined;
    if (o) setSelected(o);
  }, [orders]);

  const all = orders ?? [];
  const count = (pred: (o: Order) => boolean) => all.filter(pred).length;
  const orderInCategory = (o: Order, cat: string) => o.items.some((it) => (prodCat[it.product_id] || "") === cat);
  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return all.filter((o) => {
      if (statusFilter !== "all" && o.status !== statusFilter) return false;
      if (payFilter !== "all" && o.payment_status !== payFilter) return false;
      if (sourceFilter !== "all" && o.source !== sourceFilter) return false;
      if (catFilter !== "all" && !orderInCategory(o, catFilter)) return false;
      if (!withinDate(o.created_at, dateFilter)) return false;
      if (q) {
        const hay = `${o.customer_name} ${o.customer_phone} ${o.id} ${o.coupon_code ?? ""} ${o.awb ?? ""} ${o.items.map((i) => i.name).join(" ")}`.toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [all, query, statusFilter, payFilter, sourceFilter, catFilter, dateFilter, prodCat]);
  // Sources present in the data — the Source filter only shows when there's a real choice.
  const sourcesPresent = useMemo(() => Array.from(new Set(all.map((o) => o.source))), [all]);
  const filtersOn = !!query.trim() || statusFilter !== "all" || payFilter !== "all" || sourceFilter !== "all" || catFilter !== "all" || dateFilter.preset !== "all";
  const clearFilters = () => { setQuery(""); setStatusFilter("all"); setPayFilter("all"); setSourceFilter("all"); setCatFilter("all"); setDateFilter(DEFAULT_DATE); };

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

  // Create a courier shipment. Flips the card to the shipped state on success; surfaces
  // the server's human-readable message on failure (never raw JSON).
  const ship = async (o: Order) => {
    setShipping(true); setShipError(null);
    try {
      const res = await api.shipOrder(o.id);
      setCourierByOrder((m) => ({ ...m, [res.order_id]: res.courier }));
      const updated = await api.getOrder(o.id).catch(() => null);
      setSelected(updated ?? {
        ...o,
        status: (res.status as OrderStatus) || "shipped",
        awb: res.awb,
        shipment_id: res.shipment_id,
        tracking_url: res.tracking_url,
        delivery_provider: o.delivery_provider || delivery?.provider || "shiprocket",
      });
      load();
    } catch (e) {
      setShipError((e as Error).message);
    } finally {
      setShipping(false);
    }
  };

  // Open instantly with the list row's data, then fill in detail-only fields
  // (currently just the source lead link) once the full record loads.
  const openOrder = (o: Order) => {
    setShipError(null);
    setSelected(o);
    api.getOrder(o.id)
      .then((full) => setSelected((cur) => (cur?.id === o.id ? full : cur)))
      .catch(() => {});
  };

  const counter = selected?.source === "counter";
  const selId = selected?.id;
  useEffect(() => {
    setSelBill(null);
    if (!selId || !counter) return;
    let alive = true;
    getBill(selId).then((b) => alive && setSelBill(b)).catch(() => {});
    return () => {
      alive = false;
    };
  }, [selId, counter]);
  const onBillPaid = (b: Bill) => {
    setSelBill(b);
    const patch = (o: Order) => (o.id === b.id ? { ...o, payment_status: b.payment_status as Order["payment_status"] } : o);
    setSelected((o) => (o ? patch(o) : o));
    setOrders((list) => (list ? list.map(patch) : list));
  };

  return (
    <div className={`p-4 sm:p-6 lg:p-8 ${isPet ? PET_PAGE_WIDTH : "max-w-5xl"} mx-auto animate-fade-up space-y-6`}>
      <PageHeader
        eyebrow={isPet ? "Shop" : "Commerce"}
        title="Orders"
        sub={
          isPet
            ? "Counter bills and WhatsApp orders. Counter bills never send status messages to the customer."
            : "Orders and bookings from your WhatsApp chats. Update the status and the customer is notified on WhatsApp."
        }
      />

      {error && <div className="rounded-xl px-4 py-3 text-sm text-red-300" style={{ backgroundColor: "rgba(248,113,113,0.1)", border: "1px solid rgba(248,113,113,0.2)" }}>{error}</div>}

      {orders && orders.length === 0 && (
        <div className="rounded-2xl p-10 text-center" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
          <p className="text-sm" style={{ color: "var(--text-muted)" }}>
            {isPet
              ? "No bills or orders yet. Counter bills you send and orders from your WhatsApp chats appear here."
              : "No orders yet. Orders and bookings from your WhatsApp chats appear here. Convert a lead into an order from Leads."}
          </p>
        </div>
      )}

      {/* Filter bar */}
      {orders && orders.length > 0 && (
        <div className="flex flex-wrap items-center gap-2.5">
          <div className="relative flex-1 min-w-[180px]">
            <svg className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2" fill="none" stroke="var(--text-muted)" strokeWidth="2" viewBox="0 0 24 24"><circle cx="11" cy="11" r="7" /><path d="m20 20-3.5-3.5" strokeLinecap="round" /></svg>
            <input
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Search orders"
              aria-label="Search by name, phone, item or order number"
              className="h-11 sm:h-9 w-full rounded-xl pl-9 pr-3 text-sm outline-none"
              style={{ backgroundColor: "var(--bg-hover)", border: "1px solid var(--border)", color: "var(--text-primary)" }}
            />
          </div>
          <FilterDropdown
            label="Status" value={statusFilter} onChange={setStatusFilter}
            options={[
              { value: "all", label: "All" },
              ...STATUS_FLOW.map((s) => ({ value: s, label: statusLabel[s], count: count((o) => o.status === s) })),
              { value: "cancelled" as OrderStatus, label: "Cancelled", count: count((o) => o.status === "cancelled") },
            ]}
          />
          <FilterDropdown
            label="Payment" value={payFilter} onChange={setPayFilter}
            options={[
              { value: "all", label: "All" },
              { value: "paid", label: "Paid", count: count((o) => o.payment_status === "paid") },
              { value: "unpaid", label: "Unpaid", count: count((o) => o.payment_status === "unpaid") },
              { value: "failed", label: "Failed", count: count((o) => o.payment_status === "failed") },
              { value: "refunded", label: "Refunded", count: count((o) => o.payment_status === "refunded") },
            ]}
          />
          {sourcesPresent.length >= 2 && (
            <FilterDropdown
              label="Source" value={sourceFilter} onChange={setSourceFilter}
              options={[
                { value: "all" as "all" | Order["source"], label: "All" },
                ...sourcesPresent.map((s) => ({
                  value: s as "all" | Order["source"],
                  label: SOURCE_META[s]?.label ?? s,
                  count: count((o) => o.source === s),
                })),
              ]}
            />
          )}
          {catNames.length > 0 && (
            <FilterDropdown
              label="Category" value={catFilter} onChange={setCatFilter}
              options={[
                { value: "all", label: "All" },
                ...catNames.map((c) => ({ value: c, label: c, count: count((o) => orderInCategory(o, c)) })),
              ]}
            />
          )}
          <DateDropdown value={dateFilter} onChange={setDateFilter} />
          <span className="ml-auto text-xs tabular-nums" style={{ color: "var(--text-muted)" }}>
            {filtersOn ? `${filtered.length} of ${orders.length}` : `${orders.length} order${orders.length === 1 ? "" : "s"}`}
          </span>
          {filtersOn && (
            <button onClick={clearFilters} className="text-xs font-medium" style={{ color: "var(--brand)" }}>Clear</button>
          )}
        </div>
      )}

      {orders && orders.length > 0 && filtered.length === 0 && (
        <div className="rounded-2xl p-10 text-center" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
          <p className="text-sm font-medium mb-1" style={{ color: "var(--text-primary)" }}>No orders match these filters</p>
          <button onClick={clearFilters} className="text-xs font-medium" style={{ color: "var(--brand)" }}>Clear all filters</button>
        </div>
      )}

      <div className="space-y-2.5">
        {filtered.map((o) => {
          const pay = orderRowPayment(o);
          return (
          <button
            key={o.id}
            onClick={() => openOrder(o)}
            className="flex w-full items-center gap-4 rounded-2xl p-4 text-left transition-all hover:opacity-90"
            style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
          >
            <div className="min-w-0 flex-1">
              <div className="flex flex-wrap items-center gap-x-2 gap-y-1 sm:flex-nowrap">
                <span className="max-w-full truncate text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{o.customer_name || "Customer"}</span>
                {/* One tag: a counter bill is just "Counter bill". */}
                {o.source !== "counter" && <Tag>{o.kind === "booking" ? "Booking" : "Order"}</Tag>}
                <SourceTag source={o.source} />
              </div>
              <div className="mt-0.5 flex items-center gap-2 text-xs" style={{ color: "var(--text-muted)" }}>
                <span className="shrink-0">{dateTimeIST(o.created_at)}</span>
                <span className="font-mono shrink-0" style={{ color: "var(--text-muted)" }}>#{o.id.slice(0, 8).toUpperCase()}</span>
                <span className="truncate">{o.items.map((it) => `${it.qty}× ${it.name}`).join(", ")}</span>
              </div>
              {o.awb && (
                <div className="mt-1 flex items-center gap-1 overflow-hidden text-xs" style={{ color: "var(--text-muted)" }}>
                  <span aria-hidden className="shrink-0">🚚</span>
                  <span className="truncate whitespace-nowrap">
                    {courierName(o, courierByOrder[o.id])} · {statusLabel[o.status] ?? o.status} · #{o.awb}
                  </span>
                </div>
              )}
            </div>
            <div className="text-right shrink-0">
              <div className={`text-sm font-bold ${o.status === "cancelled" ? "line-through" : ""}`} style={{ color: o.status === "cancelled" ? "var(--text-muted)" : "var(--text-primary)" }}>{orderMoney(o, o.amount)}</div>
              {pay && <div className="text-xs font-medium" style={{ color: payColor[o.payment_status] }}>{pay}</div>}
            </div>
            <span className="shrink-0 rounded-full px-2.5 py-1 text-xs font-semibold capitalize" style={{ backgroundColor: "var(--bg-hover)", color: statusColor[o.status] }}>
              {o.status}
            </span>
          </button>
          );
        })}
      </div>

      {/* Detail modal */}
      {selected && (
        <Modal
          onClose={() => setSelected(null)}
          className="flex max-h-[88vh] w-full max-w-xl flex-col overflow-hidden rounded-2xl"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
            {/* Header */}
            <div className="flex shrink-0 items-start justify-between gap-4 border-b px-6 py-4" style={{ borderColor: "var(--border)" }}>
              <div>
                <div className="flex items-center gap-2">
                  <h2 className="text-base font-bold" style={{ color: "var(--text-primary)" }}>
                    {counter ? <>Bill #{selected.id.slice(0, 8).toUpperCase()}</> : <>Order #{selected.id.slice(0, 6).toUpperCase()}</>}
                  </h2>
                  {!counter && (
                  <span className="rounded-full px-2 py-0.5 text-[10px] font-semibold capitalize" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-muted)" }}>
                    {selected.kind === "booking" ? "Booking" : "Order"}
                  </span>
                  )}
                  <SourceTag source={selected.source} />
                </div>
                <p className="mt-1 text-xs" style={{ color: "var(--text-muted)" }}>{dateTimeIST(selected.created_at, true)}</p>
              </div>
              <button onClick={() => setSelected(null)} className="grid h-11 w-11 -m-2.5 shrink-0 place-items-center text-lg leading-none sm:h-auto sm:w-auto sm:m-0" style={{ color: "var(--text-muted)" }}>✕</button>
            </div>

            <div className="flex-1 space-y-5 overflow-y-auto p-6">
              {/* Status + payment badges */}
              <div className="flex flex-wrap items-center gap-2">
                {counter ? (
                  <CounterBadges order={selected} />
                ) : (
                <>
                <span className="rounded-full px-3 py-1 text-xs font-semibold capitalize" style={{ backgroundColor: `${statusColor[selected.status]}22`, color: statusColor[selected.status] }}>
                  {statusLabel[selected.status] ?? selected.status}
                </span>
                <span className="rounded-full px-3 py-1 text-xs font-semibold capitalize" style={{ backgroundColor: `${payColor[selected.payment_status]}22`, color: payColor[selected.payment_status] }}>
                  {selected.payment_status === "paid" ? "Paid" : selected.payment_status}
                </span>
                </>
                )}
                <span className="ml-auto text-lg font-extrabold" style={{ color: "var(--text-primary)" }}>{orderMoney(selected, selected.amount)}</span>
              </div>

              {counter && selBill && <PaymentPanel bill={selBill} onPaid={onBillPaid} />}

              {/* Customer card */}
              <div className="rounded-xl p-4" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
                <div className="flex items-center justify-between gap-3">
                  <div className="min-w-0">
                    <div className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{selected.customer_name || "Customer"}</div>
                    {selected.customer_phone && <div className="text-xs" style={{ color: "var(--text-muted)" }}>{counter ? displayPhone(selected.customer_phone) : selected.customer_phone}</div>}
                  </div>
                  {waHref(selected.customer_phone) && (
                    <a href={waHref(selected.customer_phone)!} target="_blank" rel="noreferrer" className="shrink-0 rounded-lg px-3 py-1.5 text-xs font-semibold" style={counter ? { backgroundColor: "var(--success-soft)", color: "var(--success)" } : { backgroundColor: "rgba(16,185,129,0.12)", color: "var(--emerald)" }}>
                      Message on WhatsApp
                    </a>
                  )}
                </div>
                {selected.customer_addr && <p className="mt-2 text-xs" style={{ color: "var(--text-secondary)" }}>📍 {selected.customer_addr}</p>}
                {selected.note && <p className="mt-1 text-xs" style={{ color: "var(--text-secondary)" }}>📝 {selected.note}</p>}
                {selected.source_bot_id && selected.source_wa_id && (
                  <Link
                    href={`/bots/${selected.source_bot_id}/chats?wa=${encodeURIComponent(selected.source_wa_id)}`}
                    className="mt-2 inline-flex items-center gap-1 text-xs font-semibold hover:underline"
                    style={{ color: "var(--brand)" }}
                  >
                    View original conversation
                  </Link>
                )}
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
                    <span className="shrink-0 font-medium" style={{ color: "var(--text-primary)" }}>{orderMoney(selected, it.amount_each * it.qty)}</span>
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
                  <span>Total</span><span>{orderMoney(selected, selected.amount)}</span>
                </div>
              </div>

              {/* Shipment (courier) — sits between Items and Fulfilment. Not for a counter bill. */}
              {!counter && (
              <ShipmentCard
                order={selected}
                connected={deliveryReady}
                courier={courierName(selected, courierByOrder[selected.id])}
                shipping={shipping}
                error={shipError}
                onShip={() => ship(selected)}
              />
              )}

              {/* Counter bill: handed over at the counter — no fulfilment steps. */}
              {counter ? (
                <div className="space-y-3">
                  {selected.status === "cancelled" && (
                    <div className="rounded-xl px-4 py-3 text-sm" style={{ backgroundColor: "var(--danger-soft)", color: "var(--danger)", border: "1px solid var(--danger-border)" }}>
                      This bill was cancelled.
                    </div>
                  )}
                  <p className="text-xs" style={{ color: "var(--text-muted)" }}>
                    Counter bill — changing it here sends no WhatsApp message. Cancelling before the receipt goes stops the receipt.
                  </p>
                </div>
              ) : (
              /* Fulfilment timeline */
              <div>
                <p className="mb-3 text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Fulfilment</p>
                {selected.status === "cancelled" || selected.status === "returned" ? (
                  <div className="rounded-xl px-4 py-3 text-sm" style={{ backgroundColor: "var(--danger-soft)", color: "var(--danger)", border: "1px solid var(--danger-border)" }}>
                    {selected.status === "returned" ? "This order was returned." : "This order was cancelled."}
                  </div>
                ) : (
                  <Stepper
                    order={selected}
                    updating={updating}
                    hasCourier={!!selected.awb}
                    courier={courierName(selected, courierByOrder[selected.id])}
                    onSet={(s) => advance(selected, s)}
                  />
                )}
                <p className="mt-3 flex items-start gap-1.5 text-xs" style={{ color: "var(--text-muted)" }}>
                  <span aria-hidden>💬</span>
                  {waConnected === false ? (
                    <span>
                      <Link href={connectHref} className="font-semibold hover:underline" style={{ color: "var(--brand)" }}>
                        Connect WhatsApp
                      </Link>{" "}
                      and we&rsquo;ll update the customer at every step.
                    </span>
                  ) : (
                    <span>The customer gets a WhatsApp update at each step — no extra work for you.</span>
                  )}
                </p>
              </div>
              )}
            </div>

            {/* Footer actions */}
            <div className="flex shrink-0 items-center justify-between gap-2 border-t px-6 py-4" style={{ borderColor: "var(--border)" }}>
              {counter ? (
                selected.status !== "cancelled" ? (
                  <button onClick={() => { if (confirm("Cancel this bill? No WhatsApp message is sent. If its receipt hasn't gone yet, it won't go.")) advance(selected, "cancelled"); }} disabled={updating} className="min-h-11 text-sm font-medium disabled:opacity-40" style={{ color: "var(--danger)" }}>
                    Cancel bill
                  </button>
                ) : <span />
              ) : selected.status !== "cancelled" && selected.status !== "delivered" && selected.status !== "returned" ? (
                <button onClick={() => { if (confirm("Cancel this order? The customer will be notified.")) advance(selected, "cancelled"); }} disabled={updating} className="text-sm font-medium text-red-400 disabled:opacity-40">
                  Cancel order
                </button>
              ) : <span />}
              <button onClick={() => setSelected(null)} className="rounded-lg px-4 py-2 text-sm font-medium" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>Close</button>
            </div>
        </Modal>
      )}
    </div>
  );
}

function Tag({ children, plain = false }: { children: React.ReactNode; plain?: boolean }) {
  return (
    <span className={`rounded-full px-1.5 py-0.5 text-[10px] font-semibold ${plain ? "" : "capitalize"}`} style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-muted)" }}>
      {children}
    </span>
  );
}

// Order-source badge — a CLOSED enum (SOURCE_META). WhatsApp conversions get the success
// tint (the bot's wins), courier-synced orders the info tint, the rest neutral. An
// unknown source renders nothing — never a blank pill.
function SourceTag({ source }: { source: Order["source"] }) {
  const meta = SOURCE_META[source];
  if (!meta) return null;
  // "Counter bill" reads as written (sentence case), not title-cased.
  if (meta.tone === "neutral") return <Tag plain={source === "counter"}>{meta.label}</Tag>;
  const c = meta.tone === "success"
    ? { bg: "var(--success-soft)", fg: "var(--success)", bd: "var(--success-border)" }
    : { bg: "var(--info-soft)", fg: "var(--info)", bd: "var(--info-border)" };
  return (
    <span className="rounded-full px-1.5 py-0.5 text-[10px] font-semibold" style={{ backgroundColor: c.bg, color: c.fg, border: `1px solid ${c.bd}` }}>
      {meta.label}
    </span>
  );
}

// A counter bill's badges: Paid or Due (and Cancelled) — no fulfilment status.
function CounterBadges({ order }: { order: Order }) {
  const paid = order.payment_status === "paid";
  return (
    <>
      {order.status === "cancelled" && (
        <span className="rounded-full px-3 py-1 text-xs font-semibold" style={{ backgroundColor: "var(--danger-soft)", color: "var(--danger)" }}>Cancelled</span>
      )}
      <span
        className="rounded-full px-3 py-1 text-xs font-semibold"
        style={paid ? { backgroundColor: "var(--success-soft)", color: "var(--success)" } : { backgroundColor: "var(--warn-soft)", color: "var(--warn)" }}
      >
        {paid ? "Paid" : "Due"}
      </span>
    </>
  );
}
