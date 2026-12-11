"use client";

import { useEffect, useState } from "react";
import Script from "next/script";
import { supabase } from "@/lib/supabase";
import { api, isWhatsAppConnected, primaryBot, type ApiError, type ProductPrice, type BotConfig, type Entitlement, type BillingOverview, type WhatsAppUsage } from "@/lib/api";
import { SETUP_HREF, SUPPORT_EMAIL } from "@/lib/config";
import MySubscription from "@/components/billing/MySubscription";
import { PRODUCTS, PRODUCT_MAP, ALL_ACCESS, PET_SHOP_SKU, VERTICAL_PLAN_SKUS, planDisplayName, verticalPlanNote, type Product } from "@/lib/products";
import { useVertical } from "@/components/VerticalProvider";
import MetaBillingNote from "@/components/MetaBillingNote";
import PetToolsPlanRow from "@/components/pets/PetToolsPlanRow";
import { PET_HOME, PET_PAGE_WIDTH } from "@/lib/pets";
import { dateIST } from "@/lib/pets/format";
import { TRIAL_COPY } from "@/lib/pets/trial";
import { isAdminGranted, whatsappPlan } from "@/lib/entitlements";
import { botHref, connectHref } from "@/lib/connectWhatsApp";
import CheckoutModal, { type CheckoutItem } from "@/components/CheckoutModal";
import Alert from "@/components/Alert";
import { termTotal, perMonth, termLine, savingPct, TERM_MONTHS, type Term } from "@/lib/pricing";
import PageHeader from "@/components/PageHeader";
import ProductCard, { CheckIcon, IncludedList, SAVE_PILL, type Cfg } from "@/components/billing/ProductCard";
import { navLabel } from "@/lib/nav";
import "@/lib/razorpay"; // window.Razorpay type (Checkout.js loads via <Script> below)

type Period = Term;
const PERIODS = Object.keys(TERM_MONTHS) as Period[];
// Desktop live-plan grid by plan count: one plan takes half the row, never a third
// (full class literals so Tailwind generates them).
const LIVE_GRID_COLS: Record<number, string> = { 1: "grid-cols-2", 2: "grid-cols-2", 3: "grid-cols-3" };

/** The sticky line under the header. A refusal from the billing API (409 / 429) arrives with
 *  the server's own sentence in `error`; it is shown as a warning with a title naming what
 *  happened, a Refresh button where the server asks the owner to refresh, and the support
 *  address where it asks them to contact SmartSeller. */
type Notice = { text: string; variant: "info" | "warning" | "error"; title?: string; refresh?: boolean; contact?: boolean };
type BillingAction = "checkout" | "verify" | "cancel" | "other";

const info = (text: string): Notice => ({ text, variant: "info" });

// The Go answers each title covers (internal/httpapi):
//   checkout 409: msgAlreadyOnAutopay, msgOpenEndedGrant, msgPaidUntil, msgIncluded*/msgIncludes* (billing_checkout_guard.go)
//   verify 409:   msgPlanSuperseded, msgPlanCoveredByOn, msgPlanPaidTerm (billing_purchase.go), all "Contact SmartSeller"
//   verify 429:   msgVerifyTooMany (billing.go)
//   cancel 409:   msgPlanChangedDuringCancel (billing.go)
const REFUSAL_TITLE: Record<BillingAction, Partial<Record<number, string>>> = {
  checkout: { 409: "No payment needed" },
  verify: { 409: "Payment not applied", 429: "Payment not checked yet" },
  cancel: { 409: "Your plan changed" },
  other: {},
};

function noticeFrom(e: unknown, action: BillingAction = "other"): Notice {
  const err = e as ApiError;
  const text = err?.message || "Something went wrong. Please try again.";
  const title = err?.status ? REFUSAL_TITLE[action][err.status] : undefined;
  if (!title) return { text, variant: "error" };
  return { text, variant: "warning", title, refresh: action !== "checkout", contact: action === "verify" && err.status === 409 };
}



// Short pillar names for the All-Access channel chips (mirrors site Pricing).
const SHORT: Record<string, string> = {
  website: "Website",
  whatsapp: "WhatsApp",
  reviews: "Reviews",
  instagram: "Instagram",
  marketing: "Marketing",
};

/** A plan price for display. No price (missing row, or 0 for this term) reads "—", never ₹0. */
function rupees(paise?: number) {
  return paise == null || paise <= 0 ? "—" : `₹${Math.round(paise / 100).toLocaleString("en-IN")}`;
}

/** % saved on the annual plan vs the monthly plan. Both figures are per-month
 *  rates, so it's simply how much lower the annual monthly rate is (0 if none). */
function periodSavePct(p: ProductPrice | undefined, period: Period): number {
  return savingPct(p, period);
}

function fmtDate(iso?: string) {
  return iso ? new Date(iso).toLocaleDateString("en-IN", { day: "numeric", month: "short", year: "numeric" }) : "";
}

// ── The channels All-Access covers (display only, not a filter) ─────────────────
type Chip = { sku: string; name: string; icon: string; soon: boolean };

function ChannelChips({ chips }: { chips: Chip[] }) {
  return (
    <div className="mt-4 flex flex-wrap gap-1.5">
      {chips.map((c) => (
        <span
          key={c.sku}
          className="inline-flex items-center gap-1 rounded-lg px-2 py-1 text-xs font-medium"
          style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)" }}
        >
          <span aria-hidden>{c.icon}</span>
          {c.name}
          {c.soon && (
            <span className="rounded-full px-1.5 py-px text-[9px] font-bold uppercase tracking-wide" style={{ backgroundColor: "var(--brand-soft)", color: "var(--brand)" }}>
              Soon
            </span>
          )}
        </span>
      ))}
    </div>
  );
}

// ── All-Access CTA, per bundle state. Outlined: the page's filled button belongs to the
// owner's own plan (Go live / Renew on its card), never to the bundle. ───────────
const AA_BTN = "block min-h-11 w-full rounded-xl px-6 py-3 text-sm font-semibold transition-all hover:bg-(--bg-hover) disabled:opacity-60";

function AllAccessCta({ state, endDate, billed, busy, canCancel, cancelScheduled, onCancel, onGo }: { state: string; endDate?: string; billed?: string; busy: boolean; canCancel?: boolean; cancelScheduled?: boolean; onCancel?: () => void; onGo: () => void }) {
  const muted = { color: "var(--text-muted)" };
  if (state === "active") {
    return (
      <>
        <div className="w-full rounded-xl py-3 text-center text-sm font-semibold" style={{ color: "var(--success)", backgroundColor: "var(--success-soft)" }}>
          Plan active ✓
        </div>
        {cancelScheduled ? (
          <p className="mt-2 text-center text-xs" style={muted}>Cancels {fmtDate(endDate)} — you keep access until then</p>
        ) : (
          <>
            {endDate && <p className="mt-2 text-center text-xs" style={muted}>Renews {fmtDate(endDate)} · billed {billed || "monthly"}</p>}
            {canCancel && (
              <button onClick={onCancel} disabled={busy} className="min-h-11 w-full text-center text-xs underline transition-opacity hover:opacity-80 disabled:opacity-50" style={muted}>
                {busy ? "…" : "Cancel plan"}
              </button>
            )}
          </>
        )}
      </>
    );
  }
  if (state === "past_due") {
    return (
      <>
        <button onClick={onGo} disabled={busy} className={AA_BTN} style={{ color: "var(--brand)", border: "1px solid var(--brand)" }}>
          {busy ? "…" : "Renew now →"}
        </button>
        <p className="mt-2 text-center text-xs" style={{ color: "var(--warn)" }}>Renewal was due {fmtDate(endDate)} — renew to keep every channel live</p>
      </>
    );
  }
  return (
    <>
      <button onClick={onGo} disabled={busy} className={AA_BTN} style={{ color: "var(--brand)", border: "1px solid var(--brand)" }}>
        {busy ? "…" : "Go live with everything"}
      </button>
      <p className="mt-2 text-center text-xs" style={muted}>One payment · every channel unlocked</p>
    </>
  );
}

type AaProps = {
  chips: Chip[];
  priceText: string;
  per: string;
  hint: string;
  savePct: number;
  state: string;
  endDate?: string;
  billed?: string;
  busy: boolean;
  canCancel: boolean;
  cancelScheduled: boolean;
  onCancel: () => void;
  onGo: () => void;
};

/** The coming-soon products as one compact card instead of a tall card each. `wide`
 *  (the card spans the page at lg) lays the list out in two columns. */
function ComingSoonList({ products, wide = false }: { products: Product[]; wide?: boolean }) {
  return (
    <section
      aria-label="Coming soon"
      className="rounded-2xl p-5"
      style={{ backgroundColor: "var(--bg-card-alt)", border: "1px solid var(--border)" }}
    >
      <div className="flex items-center justify-between gap-3">
        <h3 className="text-base font-bold" style={{ color: "var(--text-secondary)" }}>Coming soon</h3>
        <span className="shrink-0 rounded-full px-2.5 py-0.5 text-[11px] font-semibold" style={{ backgroundColor: "var(--brand-soft)", color: "var(--brand-text)" }}>
          {products.length} more {products.length === 1 ? "product" : "products"}
        </span>
      </div>
      <ul className={`mt-1 grid grid-cols-1 ${wide ? "lg:grid-cols-2 lg:gap-x-8" : ""}`}>
        {products.map((p) => (
          <li
            key={p.sku}
            className={`flex items-start gap-3 border-t py-3 first:border-t-0 ${wide ? "lg:nth-2:border-t-0" : ""}`}
            style={{ borderColor: "var(--border-soft)" }}
          >
            <span className="grid h-9 w-9 shrink-0 place-items-center rounded-lg text-lg" style={{ backgroundColor: "var(--bg-app)" }} aria-hidden>
              {p.icon}
            </span>
            <div className="min-w-0">
              <p className="text-sm font-semibold" style={{ color: "var(--text-secondary)" }}>{p.name}</p>
              <p className="line-clamp-2 text-xs" style={{ color: "var(--text-muted)" }}>{p.tagline}</p>
            </div>
          </li>
        ))}
      </ul>
    </section>
  );
}

/** All-Access as an outlined card after the owner's own and live plans: stacked on
 *  phones, details left and price right from lg. Not rendered while it is coming soon. */
function AllAccessCard(a: AaProps) {
  const owned = a.state === "active" || a.state === "past_due";
  return (
    <section
      aria-label={ALL_ACCESS.name}
      className="rounded-2xl p-5 sm:p-6"
      style={{ backgroundColor: "var(--bg-card)", border: `1px solid ${a.state === "active" ? "var(--success-border)" : "var(--border)"}` }}
    >
      <div className="flex flex-col gap-6 lg:flex-row lg:items-start lg:justify-between">
        <div className="min-w-0 lg:max-w-2xl">
          <div className="flex items-center gap-3">
            <span className="grid h-11 w-11 shrink-0 place-items-center rounded-xl text-xl" style={{ backgroundColor: "var(--bg-app)" }} aria-hidden>✨</span>
            <div className="min-w-0">
              <h3 className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>{ALL_ACCESS.name}</h3>
              <p className="text-sm" style={{ color: "var(--text-muted)" }}>{ALL_ACCESS.tagline}</p>
            </div>
          </div>
          <ChannelChips chips={a.chips} />
          <p className="mt-5 text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>What you get</p>
          <IncludedList items={ALL_ACCESS.included} collapsible />
        </div>
        <div className="shrink-0 lg:min-w-55">
          {!owned && (
            <>
              <div className="flex items-baseline gap-1.5 lg:justify-center">
                <span className="text-3xl font-bold tracking-tight" style={{ color: "var(--text-primary)" }}>{a.priceText}</span>
                <span className="text-sm font-medium" style={{ color: "var(--text-muted)" }}>/{a.per}</span>
              </div>
              {a.hint && <p className="mt-1 text-xs lg:text-center" style={{ color: "var(--text-muted)" }}>{a.hint}</p>}
              {a.savePct > 0 && (
                <p className="mt-2 inline-block rounded-full px-2.5 py-0.5 text-[11px] font-bold" style={SAVE_PILL}>
                  Save {a.savePct}% vs channels bought separately
                </p>
              )}
            </>
          )}
          <div className={owned ? "" : "mt-4"}>
            <AllAccessCta state={a.state} endDate={a.endDate} billed={a.billed} busy={a.busy} canCancel={a.canCancel} cancelScheduled={a.cancelScheduled} onCancel={a.onCancel} onGo={a.onGo} />
          </div>
        </div>
      </div>
    </section>
  );
}

// ── The page ────────────────────────────────────────────────────────────────────
export default function Billing() {
  // A vertical (pet mode) shows only its own plans, no All-Access (App. B §7; founder 2026-12-10).
  const { vertical, isPet } = useVertical();
  const onlySkus = vertical ? (VERTICAL_PLAN_SKUS[vertical] ?? null) : null;
  const [prices, setPrices] = useState<Record<string, ProductPrice>>({});
  const [ents, setEnts] = useState<Record<string, Entitlement>>({});
  const [waBot, setWaBot] = useState<BotConfig | null>(null);
  const [period, setPeriod] = useState<Period>("monthly");
  const [busy, setBusy] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadErr, setLoadErr] = useState<string | null>(null);
  const [pricesErr, setPricesErr] = useState(false); // GET /api/plans failed: every plan reads "Coming soon"
  const [notice, setNotice] = useState<Notice | null>(null);
  const [reloadKey, setReloadKey] = useState(0);
  const [autoGo, setAutoGo] = useState<string | null>(null);
  const [confirm, setConfirm] = useState<CheckoutItem | null>(null);
  const [buyer, setBuyer] = useState<{ name: string; email: string }>({ name: "", email: "" });
  const [overview, setOverview] = useState<BillingOverview | null>(null);
  const [usage, setUsage] = useState<WhatsAppUsage | null>(null);

  const refreshOverview = () => {
    api.billingOverview().then(setOverview).catch(() => {});
    api.getWhatsAppUsage().then(setUsage).catch(() => {});
  };
  const scrollToPlans = () => document.getElementById("plans")?.scrollIntoView({ behavior: "smooth", block: "start" });
  const manageHref = (sku: string) =>
    sku === "whatsapp" ? (waBot?.id ? botHref(waBot.id) : SETUP_HREF) : sku === "all_access" ? "/" : sku === PET_SHOP_SKU ? PET_HOME : `/${sku}`;
  const paymentsOffMsg = `Online payment isn't enabled yet — contact us at ${SUPPORT_EMAIL} and we'll set up your plan.`;

  useEffect(() => {
    const go = new URLSearchParams(window.location.search).get("go");
    if (go) setAutoGo(go);
    supabase.auth.getUser().then(({ data }) => {
      const u = data.user;
      if (u) setBuyer({ name: (u.user_metadata?.business_name as string) || "", email: u.email || "" });
    });
  }, []);

  // Build the checkout summary for a product and open the branded confirm modal.
  // The ACTUAL charge: monthly = the per-month autopay rate; yearly = the
  // discounted per-month rate × 12, charged once.
  const openConfirm = (sku: string) => {
    const paise = termTotal(prices[sku], period); // the exact total charged for this plan
    const isBundle = sku === "all_access";
    if (paise <= 0 || statusOf(sku) !== "live") {
      setNotice(info("This plan isn't available for this product — choose another billing option."));
      return;
    }
    if (overview && !overview.can_buy) {
      setNotice(info(paymentsOffMsg));
      return;
    }
    setNotice(null);
    setConfirm({
      sku,
      name: isBundle ? ALL_ACCESS.name : planDisplayName(sku),
      icon: isBundle ? "✨" : (PRODUCT_MAP[sku as keyof typeof PRODUCT_MAP]?.icon ?? "🚀"),
      pricePaise: paise,
      period,
      features: isBundle ? [...ALL_ACCESS.features] : (PRODUCT_MAP[sku as keyof typeof PRODUCT_MAP]?.features ?? []),
    });
  };

  // Bulletproof load: each call has its own fallback, and loading ALWAYS ends.
  useEffect(() => {
    let alive = true;
    (async () => {
      try {
        const [p, e, bots, ov, u] = await Promise.all([
          api.listProductPrices().catch(() => null),
          api.myProducts().catch(() => ({ entitlements: [] as Entitlement[] })),
          api.listBots().catch(() => [] as BotConfig[]),
          api.billingOverview().catch(() => null),
          api.getWhatsAppUsage().catch(() => null),
        ]);
        if (!alive) return;
        setPricesErr(p === null);
        setOverview(ov);
        setUsage(u);
        const pm: Record<string, ProductPrice> = {};
        (p?.products ?? []).forEach((x) => (pm[x.sku] = x));
        setPrices(pm);
        const em: Record<string, Entitlement> = {};
        (e.entitlements ?? []).forEach((x) => (em[x.sku] = x));
        setEnts(em);
        setWaBot(primaryBot(bots));
      } catch (err) {
        if (alive) setLoadErr((err as Error).message);
      } finally {
        if (alive) setLoading(false);
      }
    })();
    return () => { alive = false; };
  }, [reloadKey]);
  /** Re-read plans, subscriptions and usage in place (no page reload). */
  const refreshAll = () => { setNotice(null); setReloadKey((k) => k + 1); };

  const addProduct = async (sku: string) => {
    setBusy(sku); setNotice(null);
    try {
      await api.seedMyProducts([sku]);
      setEnts((p) => ({ ...p, [sku]: { sku, state: "test" } }));
    } catch (e) { setNotice(noticeFrom(e)); } finally { setBusy(null); }
  };

  // Cancel a monthly autopay plan at the end of the current paid cycle — access
  // stays until then, nothing is deleted.
  const cancelPlan = async (sku: string) => {
    const ent = ents[sku];
    const until = ent?.current_period_end ? fmtDate(ent.current_period_end) : "the end of your paid period";
    const label = planDisplayName(sku);
    if (!window.confirm(`Cancel ${label}? It won't renew, but you keep full access until ${until}. Nothing is deleted.`)) return;
    setBusy(sku); setNotice(null);
    try {
      await api.billingCancel(sku);
      setEnts((p) => ({ ...p, [sku]: { ...(p[sku] ?? { sku, state: "active" }), cancel_at_period_end: true } }));
      setNotice(info(`${label} will cancel on ${until}. You keep access until then.`));
    } catch (e) { setNotice(noticeFrom(e, "cancel")); } finally { setBusy(null); }
  };

  const startCheckout = async (sku: string) => {
    setNotice(null); setBusy(sku);
    try {
      if (!window.Razorpay) throw new Error("Payment is still loading — try again in a moment.");
      let co: Awaited<ReturnType<typeof api.billingCheckout>>;
      try {
        co = await api.billingCheckout(sku, period);
      } catch (e) {
        setNotice(noticeFrom(e, "checkout"));
        setBusy(null);
        return;
      }
      const name = planDisplayName(sku);
      // Monthly opens Razorpay as a subscription (autopay mandate); yearly as a
      // one-time order. The two modes differ only in these id fields.
      const opts: Record<string, unknown> = {
        key: co.key_id,
        currency: co.currency,
        name: "SmartSeller",
        description: `${name} · ${period === "monthly" ? "Monthly (auto-renews)" : period === "quarterly" ? "3 months" : "Yearly"} plan`,
        prefill: { name: buyer.name, email: buyer.email },
        theme: { color: "#5448d9", backdrop_color: "#110E1C" },
        handler: async (resp: unknown) => {
          const r = resp as { razorpay_order_id?: string; razorpay_subscription_id?: string; razorpay_payment_id: string; razorpay_signature: string };
          try {
            await api.billingVerify({
              sku, period,
              razorpay_order_id: r.razorpay_order_id,
              razorpay_subscription_id: r.razorpay_subscription_id,
              razorpay_payment_id: r.razorpay_payment_id,
              razorpay_signature: r.razorpay_signature,
            });
            const end = new Date();
            if (period === "monthly") end.setMonth(end.getMonth() + 1);
            else if (period === "quarterly") end.setMonth(end.getMonth() + 3);
            else end.setFullYear(end.getFullYear() + 1);
            setEnts((p) => ({ ...p, [sku]: { sku, state: "active", period, current_period_end: end.toISOString() } }));
            refreshOverview();
            setNotice(info(
              period === "monthly"
                ? `You're live! 🎉 ${name} is active — billed monthly, auto-renews.`
                : `You're live! 🎉 ${name} is active until ${end.toLocaleDateString("en-IN", { day: "numeric", month: "short", year: "numeric" })}.`,
            ));
          } catch (e) {
            const n = noticeFrom(e, "verify");
            setNotice(n);
            // A refused payment may have stopped an autopay: show the plan as it is now.
            if (n.refresh) refreshOverview();
          } finally { setBusy(null); }
        },
        modal: { ondismiss: () => { setNotice(info("Payment cancelled.")); setBusy(null); } },
      };
      if (co.mode === "subscription") opts.subscription_id = co.razorpay_subscription_id;
      else { opts.order_id = co.razorpay_order_id; opts.amount = co.amount; }
      const rzp = new window.Razorpay(opts);
      rzp.on("payment.failed", (resp: unknown) => {
        const r = resp as { error?: { description?: string } };
        setNotice(info("Payment failed. " + (r.error?.description ?? "Please try again.")));
        setBusy(null);
      });
      rzp.open();
    } catch (e) { setNotice(noticeFrom(e)); setBusy(null); }
  };

  useEffect(() => {
    if (!autoGo || loading) return;
    const aaActive = ents["all_access"]?.state === "active" || ents["all_access"]?.state === "past_due";
    const state = aaActive ? "active" : ents[autoGo]?.state;
    if (state !== "active" && prices[autoGo]) openConfirm(autoGo);
    setAutoGo(null);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [autoGo, loading]);

  // Every plan shows its effective PER-MONTH price big, with the real total and
  // saving underneath ("₹8,999 a year · one payment · save ₹2,989").
  const priceFor = (sku: string) => termTotal(prices[sku], period);
  const per = "mo";
  const bigPaise = (sku: string) => perMonth(prices[sku], period);
  const subFor = (sku: string) => termLine(prices[sku], period);
  // Only offer a billing period some buyable product actually has a price for —
  // setting a period's price to 0 in /admin/pricing removes it from this toggle.
  const priced = (sku: string, p: Period) => termTotal(prices[sku], p) > 0;
  const offered = (p: Period) =>
    p === "monthly" ||
    (onlySkus ?? [...PRODUCTS.map((x) => x.sku as string), "all_access"]).some(
      (s) => prices[s]?.status === "live" && priced(s, p),
    );
  const periods = PERIODS.filter(offered);
  const allAccessActive = ents["all_access"]?.state === "active" || ents["all_access"]?.state === "past_due";
  /** WhatsApp live through SmartSeller Pets (trial or active): the WhatsApp AI card says so. */
  const waPlan = whatsappPlan(Object.values(ents));
  const waIncludedBy =
    waPlan.via === PET_SHOP_SKU
      ? {
          text: waPlan.trialEndsAt ? TRIAL_COPY.whatsappIncluded(dateIST(waPlan.trialEndsAt)) : TRIAL_COPY.whatsappIncludedActive,
          trial: !!waPlan.trialEndsAt,
        }
      : undefined;
  const aaState = ents["all_access"]?.state ?? "none";
  const aaPeriodPaise = priceFor("all_access");
  const aaOwned = aaState === "active" || aaState === "past_due";

  // Config status for a live product (what the owner still needs to do to actually use it).
  const configStatus = (sku: string, state: string): Cfg => {
    if (state !== "active" && state !== "past_due") return null;
    if (sku === "whatsapp") {
      // Same rule as everywhere: a real phone_number_id = connected (Embedded Signup).
      if (isWhatsAppConnected(waBot)) return { ok: true, text: "Connected to WhatsApp" };
      return waBot?.id
        ? { ok: false, text: "Connect your WhatsApp number to start replying to customers.", href: connectHref(waBot.id), cta: "Connect WhatsApp" }
        : { ok: false, text: "Set up your WhatsApp assistant, then connect your number.", href: SETUP_HREF, cta: "Set up" };
    }
    return null;
  };

  // The owner's own plan (paid, granted or due for renewal) leads, then the other live plans.
  const ownsPlan = (sku: string) => ents[sku]?.state === "active" || ents[sku]?.state === "past_due";
  // Live vs coming-soon partition — the price book's status wins over the code
  // default; "hidden" products drop out of the page entirely. A SKU with no price-book
  // row, or no positive price on any term, is not for sale: coming soon. A plan the owner
  // holds always stays live, so Renew and Cancel never disappear with a price row.
  const statusOf = (sku: string) => {
    if (ownsPlan(sku)) return "live";
    const row = prices[sku];
    if (!row) return "coming_soon";
    return row.status === "live" && !PERIODS.some((p) => priced(sku, p)) ? "coming_soon" : row.status;
  };
  const isSoon = (sku: string) => statusOf(sku) === "coming_soon";
  const visible = PRODUCTS.filter((p) => statusOf(p.sku) !== "hidden" && (!onlySkus || onlySkus.includes(p.sku)));
  const liveList = visible.filter((p) => !isSoon(p.sku));
  const soonList = visible.filter((p) => isSoon(p.sku));
  const ownFirst = (list: Product[]) => [...list.filter((p) => ownsPlan(p.sku)), ...list.filter((p) => !ownsPlan(p.sku))];
  const orderedLive = ownFirst(liveList);
  // All-Access respects its own status: while coming soon (or missing) it is not shown at
  // all, unless the owner already holds it.
  const aaSoon = statusOf("all_access") !== "live";
  // All-Access as an offer (not yet held) sits between the live plans and coming soon.
  const aaOffer = !aaOwned && !aaSoon;
  const soloRow = orderedLive.length === 1 && !aaOffer && soonList.length > 0;

  // Everything computed from the LIVE price book — never hard-coded numbers.
  const maxSavePct = (p: Period) =>
    Math.max(0, ...[...liveList.map((x) => x.sku as string), ...(aaSoon || onlySkus ? [] : ["all_access"])].map((s) => periodSavePct(prices[s], p)));
  const alaCartePaise = liveList.reduce((s, p) => s + (priceFor(p.sku) ?? 0), 0);
  const aaSavePct = !aaSoon && aaPeriodPaise && alaCartePaise > aaPeriodPaise ? Math.round((1 - aaPeriodPaise / alaCartePaise) * 100) : 0;
  const aaHint = termLine(prices["all_access"], period);

  const chips: Chip[] = visible.map((p) => ({ sku: p.sku, name: SHORT[p.sku] ?? p.name, icon: p.icon, soon: isSoon(p.sku) }));

  // A plan is cancellable only if it's the workspace's OWN monthly autopay
  // subscription (yearly one-time plans, and products granted via All-Access,
  // have no subscription to cancel).
  const cancelScheduledFor = (sku: string) => !!ents[sku]?.cancel_at_period_end;
  const canCancelPlan = (sku: string) => {
    const e = ents[sku];
    return !!e && (e.state === "active" || e.state === "past_due") && e.period === "monthly" && !e.cancel_at_period_end;
  };

  const aaProps: AaProps = {
    chips,
    priceText: rupees(bigPaise("all_access")),
    per,
    hint: aaHint,
    savePct: aaSavePct,
    state: aaState,
    endDate: ents["all_access"]?.current_period_end,
    billed: ents["all_access"]?.period,
    busy: busy === "all_access",
    canCancel: canCancelPlan("all_access"),
    cancelScheduled: cancelScheduledFor("all_access"),
    onCancel: () => cancelPlan("all_access"),
    onGo: () => openConfirm("all_access"),
  };

  // Monthly / 3 months / Yearly. Pet mode shows it inside the WhatsApp AI card (the only
  // card it changes); the standard page above the plans.
  const periodToggle = (
    <div className={onlySkus ? "grid w-full grid-cols-3 rounded-xl p-1" : "inline-flex rounded-xl p-1"} style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      {periods.map((p) => (
        <button
          key={p}
          onClick={() => setPeriod(p)}
          className={`inline-flex min-h-11 items-center justify-center sm:min-h-0 rounded-lg ${onlySkus ? "flex-col gap-0.5 whitespace-nowrap px-2 sm:flex-row sm:gap-0 sm:px-4" : "px-4"} py-1.5 text-sm font-semibold transition-all`}
          style={period === p ? { backgroundColor: "var(--seg-on-bg)", color: "var(--seg-on-fg)", boxShadow: "var(--period-on-shadow)" } : { color: "var(--text-muted)" }}
        >
          {p === "monthly" ? "Monthly" : p === "quarterly" ? "3 months" : "Yearly"}
          {p !== "monthly" && maxSavePct(p) > 0 && (
            <span
              className={`rounded-full px-1.5 py-0.5 ${onlySkus ? "text-[11px] sm:ml-1.5" : "ml-1.5 text-[10px]"} font-bold`}
              style={period === p ? { backgroundColor: "var(--period-save-on-bg)", color: "var(--period-save-on-fg)" } : SAVE_PILL}
            >
              save {maxSavePct(p)}%
            </span>
          )}
        </button>
      ))}
    </div>
  );

  const productCard = (p: Product, collapsible: boolean) => {
    const state = allAccessActive ? "active" : (ents[p.sku]?.state ?? "none");
    // WhatsApp replies come with SmartSeller Pets: say so. During a trial buying WhatsApp
    // AI on its own stays possible but secondary; once Pets is active there is nothing to buy.
    const whatsapp = p.sku === "whatsapp";

    return (
      <ProductCard
        key={p.sku}
        p={p}
        note={verticalPlanNote(p.sku, vertical)}
        includedBy={whatsapp ? waIncludedBy : undefined}
        termPicker={isPet && whatsapp ? periodToggle : undefined}
        state={state}
        priceText={bigPaise(p.sku) > 0 ? rupees(bigPaise(p.sku)) : ""}
        per={per}
        sub={subFor(p.sku)}
        savePct={periodSavePct(prices[p.sku], period)}
        endDate={allAccessActive ? ents["all_access"]?.current_period_end : ents[p.sku]?.current_period_end}
        billed={(allAccessActive ? ents["all_access"]?.period : ents[p.sku]?.period) || "monthly"}
        granted={isAdminGranted(allAccessActive ? ents["all_access"] : ents[p.sku])}
        cfg={configStatus(p.sku, state)}
        busy={busy === p.sku}
        collapsible={collapsible}
        canCancel={canCancelPlan(p.sku)}
        cancelScheduled={cancelScheduledFor(p.sku)}
        onTryFree={() => addProduct(p.sku)}
        onGoLive={() => openConfirm(p.sku)}
        onRenew={() => openConfirm(p.sku)}
        onCancel={() => cancelPlan(p.sku)}
      />
    );
  };

  return (
    <div className={`p-4 sm:p-6 lg:p-8 ${isPet ? PET_PAGE_WIDTH : "max-w-5xl"} mx-auto space-y-6 animate-fade-up`}>
      <Script src="https://checkout.razorpay.com/v1/checkout.js" strategy="afterInteractive" />

      <PageHeader
        eyebrow="Account"
        title={navLabel(vertical ?? "standard", "/billing")}
        sub="Your plan, message usage and payments — and every plan you can switch to."
      />

      {notice && (
        <div className="sticky top-2 z-20">
          <Alert
            key={`${notice.title ?? ""}${notice.text}`}
            variant={notice.variant}
            title={notice.title}
            dismissible
            onDismiss={() => setNotice(null)}
            action={notice.refresh ? { label: "Refresh", onClick: refreshAll } : undefined}
          >
            {notice.text}
            {notice.contact && (
              <>
                {" "}
                <a href={`mailto:${SUPPORT_EMAIL}?subject=Payment%20not%20applied`} className="font-semibold underline" style={{ color: "var(--link)" }}>
                  {SUPPORT_EMAIL}
                </a>
              </>
            )}
          </Alert>
        </div>
      )}

      {!loading && (
        <MySubscription
          overview={overview}
          usage={usage}
          ents={ents}
          prices={prices}
          busySku={busy}
          manageHref={manageHref}
          onChangePlan={scrollToPlans}
          onCancel={cancelPlan}
          onUsage={(u) => { setUsage(u); refreshOverview(); }}
        />
      )}

      <div id="plans" className="flex scroll-mt-4 items-start justify-between gap-4 flex-wrap pt-4">
        <div>
          <h2 className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>Plans</h2>
          <p className="text-sm mt-0.5" style={{ color: "var(--text-muted)" }}>{isPet ? TRIAL_COPY.plansHeader : onlySkus ? "Try it free. Pay only when you go live on WhatsApp." : "Try any product free. Pay only when you go live."}</p>
        </div>
        {!isPet && periodToggle}
      </div>

      {loadErr && (
        <Alert variant="error" dismissible onDismiss={() => setLoadErr(null)} action={{ label: "Retry", onClick: () => location.reload() }}>
          Couldn&apos;t load your subscriptions: {loadErr}.
        </Alert>
      )}

      {pricesErr && !loading && (
        <Alert variant="error" title="Couldn't load plan prices." action={{ label: "Try again", onClick: refreshAll }}>
          Check your internet and try again.
        </Alert>
      )}

      {loading ? (
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
          {(onlySkus ? [0, 1] : [0, 1, 2, 3]).map((i) => (
            <div key={i} className="rounded-2xl h-56 animate-pulse" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }} />
          ))}
        </div>
      ) : onlySkus ? (
        <>
          {/* ── A vertical: its own plan(s) beside the pet-shop tools status; no All-Access. */}
          <div className="grid grid-cols-1 items-start gap-4 lg:grid-cols-2">
            {isPet && <PetToolsPlanRow />}
            {orderedLive.map((p) => productCard(p, true))}
          </div>
          <MetaBillingNote />
        </>
      ) : (
        <>
          {/* Order: the owner's own plan(s) (All-Access first when held), the other live
              plans, All-Access as an outlined offer, then coming soon. */}
          {aaOwned && <AllAccessCard {...aaProps} />}

          {/* Mobile / tablet (<lg): one column; coming soon folds into one compact card. */}
          <div className="lg:hidden space-y-4">
            {orderedLive.map((p) => productCard(p, true))}
            {aaOffer && <AllAccessCard {...aaProps} />}
            {soonList.length > 0 && <ComingSoonList products={soonList} />}
          </div>

          {/* Desktop (lg+): live plans in the grid, All-Access full width, then coming soon
              as one list. A single live plan with nothing between shares its row with the list. */}
          <div className="hidden lg:block space-y-6">
            {soloRow ? (
              <div className="grid grid-cols-2 items-start gap-4">
                {productCard(orderedLive[0], false)}
                <ComingSoonList products={soonList} />
              </div>
            ) : (
              <>
                {orderedLive.length > 0 && (
                  <div className={`grid ${LIVE_GRID_COLS[Math.min(orderedLive.length, 3)]} gap-4 items-stretch`}>
                    {orderedLive.map((p) => productCard(p, false))}
                  </div>
                )}
                {aaOffer && <AllAccessCard {...aaProps} />}
                {soonList.length > 0 && <ComingSoonList products={soonList} wide />}
              </>
            )}
          </div>

          {/* Trust strip — matches the promises made on the marketing site. */}
          <div className="flex flex-wrap items-center justify-center gap-x-5 gap-y-2 pt-1">
            {["Free to build & test", "Pay only to go live", "Cancel auto-renew anytime"].map((t) => (
              <span key={t} className="inline-flex items-center gap-1.5 text-xs" style={{ color: "var(--text-muted)" }}>
                <CheckIcon /> {t}
              </span>
            ))}
          </div>
        </>
      )}

      <CheckoutModal
        item={confirm}
        busy={busy === confirm?.sku}
        onClose={() => setConfirm(null)}
        onPay={() => {
          const sku = confirm?.sku;
          setConfirm(null);
          if (sku) startCheckout(sku);
        }}
      />
    </div>
  );
}
