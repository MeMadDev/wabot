"use client";

import { useEffect, useState } from "react";
import Script from "next/script";
import { supabase } from "@/lib/supabase";
import { api, isWhatsAppConnected, primaryBot, type ApiError, type ProductPrice, type BotConfig, type Entitlement, type BillingOverview, type WhatsAppUsage } from "@/lib/api";
import { SETUP_HREF, SUPPORT_EMAIL } from "@/lib/config";
import MySubscription from "@/components/billing/MySubscription";
import { PRODUCTS, PRODUCT_MAP, ALL_ACCESS, PET_SHOP_SKU, VERTICAL_PLAN_SKUS, planDisplayName, verticalPlanNote, type Product, type ProductSku } from "@/lib/products";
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
import { termTotal, perMonth, termLine, savingPct } from "@/lib/pricing";
import PageHeader from "@/components/PageHeader";
import ProductCard, { CheckIcon, IncludedList, SAVE_PILL, type Cfg } from "@/components/billing/ProductCard";
import { navLabel } from "@/lib/nav";
import "@/lib/razorpay"; // window.Razorpay type (Checkout.js loads via <Script> below)

type Period = "monthly" | "quarterly" | "yearly";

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

function rupees(paise?: number) {
  return paise == null ? "—" : `₹${Math.round(paise / 100).toLocaleString("en-IN")}`;
}

/** % saved on the annual plan vs the monthly plan. Both figures are per-month
 *  rates, so it's simply how much lower the annual monthly rate is (0 if none). */
function periodSavePct(p: ProductPrice | undefined, period: Period): number {
  return savingPct(p, period);
}

function fmtDate(iso?: string) {
  return iso ? new Date(iso).toLocaleDateString("en-IN", { day: "numeric", month: "short", year: "numeric" }) : "";
}

// ── The 5 channels as chips (on the All-Access gradient) ───────────────────────
type Chip = { sku: string; name: string; icon: string; soon: boolean };

function ChannelChips({ chips, small = false }: { chips: Chip[]; small?: boolean }) {
  return (
    <div className={`flex flex-wrap ${small ? "mt-4 gap-1" : "mt-5 gap-2"}`}>
      {chips.map((c) => (
        <span
          key={c.sku}
          className={`inline-flex items-center shadow-sm ${small ? "gap-1 rounded-lg px-1.5 py-0.5 text-[11px] font-medium" : "gap-1.5 rounded-xl px-3 py-1.5 text-sm font-medium"}`}
          style={{ backgroundColor: "#fff", color: "var(--slate)" }}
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

// ── All-Access CTA — the SAME actions as before, per bundle state ──────────────
// active → static "Active ✓"; past_due → Renew now (same confirm→Razorpay flow);
// none → "Go live with everything" (openConfirm("all_access")).
function AllAccessCta({ state, endDate, billed, busy, soon, canCancel, cancelScheduled, onCancel, onGo }: { state: string; endDate?: string; billed?: string; busy: boolean; soon?: boolean; canCancel?: boolean; cancelScheduled?: boolean; onCancel?: () => void; onGo: () => void }) {
  if (state === "active") {
    return (
      <>
        <span className="block w-full rounded-xl bg-white/20 px-6 py-3 text-center text-sm font-semibold text-white">Active ✓</span>
        {cancelScheduled ? (
          <p className="mt-2 text-center text-xs text-white/80">
            Cancels {fmtDate(endDate)} — you keep access until then
          </p>
        ) : (
          <>
            {endDate && (
              <p className="mt-2 text-center text-xs text-white/80">
                Renews {fmtDate(endDate)} · billed {billed || "monthly"}
              </p>
            )}
            {canCancel && (
              <button onClick={onCancel} disabled={busy} className="min-h-11 w-full text-center text-xs text-white/70 underline transition-opacity hover:opacity-80 disabled:opacity-50">
                {busy ? "…" : "Cancel plan"}
              </button>
            )}
          </>
        )}
      </>
    );
  }
  // Not live yet (price-book status) and not already owned → announce, don't sell.
  if (soon) {
    return (
      <p className="rounded-xl border border-dashed border-white/40 px-6 py-3 text-center text-sm font-medium text-white/90">
        Coming soon — every channel in one plan
      </p>
    );
  }
  if (state === "past_due") {
    return (
      <>
        <button
          onClick={onGo}
          disabled={busy}
          className="block min-h-11 w-full rounded-xl bg-white px-6 py-3 text-sm font-semibold transition-all hover:bg-white/90 disabled:opacity-60"
          style={{ color: "var(--brand)" }}
        >
          {busy ? "…" : "Renew now →"}
        </button>
        <p className="mt-2 text-center text-xs text-white">⚠ Renewal was due {fmtDate(endDate)} — renew to keep every channel live</p>
      </>
    );
  }
  return (
    <>
      <button
        onClick={onGo}
        disabled={busy}
        className="block min-h-11 w-full rounded-xl bg-white px-6 py-3 text-sm font-semibold transition-all hover:bg-white/90 disabled:opacity-60"
        style={{ color: "var(--brand)" }}
      >
        {busy ? "…" : "Go live with everything"}
      </button>
      <p className="mt-2 text-center text-xs text-white/70">One payment · every channel unlocked</p>
    </>
  );
}

/** Soft depth overlays shared by the All-Access banner + card (decorative only). */
function GradientDepth() {
  return (
    <div aria-hidden className="pointer-events-none absolute inset-0">
      <div className="absolute -inset-x-10 -top-32 h-64" style={{ background: "radial-gradient(60% 80% at 32% 0%, rgba(255,255,255,0.20), transparent 70%)" }} />
      <div className="absolute inset-x-0 bottom-0 h-1/2" style={{ background: "linear-gradient(to top, rgba(18,10,54,0.35), transparent)" }} />
    </div>
  );
}

type AaProps = {
  chips: Chip[];
  priceText: string;
  per: string;
  hint: string;
  savePct: number;
  soon: boolean;
  state: string;
  endDate?: string;
  billed?: string;
  busy: boolean;
  canCancel: boolean;
  cancelScheduled: boolean;
  onCancel: () => void;
  onGo: () => void;
};

/** Desktop (lg+) All-Access banner — the headline offer, site-Pricing style. */
function AllAccessBanner(a: AaProps) {
  return (
    <div className="on-dark relative overflow-hidden rounded-2xl p-6 sm:p-8" style={{ background: "var(--brand-gradient)", boxShadow: "0 25px 50px -12px var(--brand-glow)" }}>
      <GradientDepth />
      <div className="relative z-10 flex flex-col gap-8 lg:flex-row lg:items-center lg:justify-between">
        <div className="max-w-2xl">
          <div className="inline-block rounded-full bg-white/20 px-3 py-1 text-xs font-bold tracking-wide text-white">{a.soon ? "COMING SOON" : "EVERYTHING INCLUDED"}</div>
          <h2 className="mt-3 text-2xl font-bold text-white">{ALL_ACCESS.name}</h2>
          <p className="mt-1 text-sm text-white/80">{ALL_ACCESS.tagline}</p>
          <ChannelChips chips={a.chips} />
          <ul className="mt-6 grid grid-cols-1 gap-x-6 gap-y-2.5 sm:grid-cols-2">
            {ALL_ACCESS.included.map((f) => (
              <li key={f} className="flex items-start gap-2 text-sm leading-relaxed text-white/90">
                <CheckIcon tone="light" />
                <span>{f}</span>
              </li>
            ))}
          </ul>
        </div>
        <div className="shrink-0 text-center lg:min-w-55">
          {a.savePct > 0 && <div className="mb-2 inline-block rounded-full bg-white/15 px-3 py-1 text-xs font-semibold text-white">Save {a.savePct}% vs channels bought separately</div>}
          <div className="flex items-baseline justify-center gap-1">
            <span className="text-5xl font-bold tracking-tight text-white">{a.priceText}</span>
            <span className="text-white/70">/{a.per}</span>
          </div>
          {a.hint && <p className="mt-1 text-sm text-white/80">{a.hint}</p>}
          <div className="mt-5">
            <AllAccessCta state={a.state} endDate={a.endDate} billed={a.billed} busy={a.busy} soon={a.soon} canCancel={a.canCancel} cancelScheduled={a.cancelScheduled} onCancel={a.onCancel} onGo={a.onGo} />
          </div>
        </div>
      </div>
    </div>
  );
}

/** All-Access as a mobile card — the banner condensed to card format. */
/** Phones: the coming-soon products as one compact card instead of a tall card each.
 *  Desktop keeps the full cards in the grid. */
function ComingSoonList({ products }: { products: Product[] }) {
  return (
    <section
      aria-label="Coming soon"
      className="rounded-2xl p-5"
      style={{ backgroundColor: "var(--bg-card-alt)", border: "1px solid var(--border)" }}
    >
      <div className="flex items-center justify-between gap-3">
        <h3 className="text-base font-bold" style={{ color: "var(--text-secondary)" }}>Coming soon</h3>
        <span className="shrink-0 rounded-full px-2.5 py-0.5 text-[11px] font-semibold" style={{ backgroundColor: "var(--brand-soft)", color: "var(--brand)" }}>
          {products.length} more {products.length === 1 ? "product" : "products"}
        </span>
      </div>
      <ul className="mt-3 divide-y" style={{ borderColor: "var(--border-soft)" }}>
        {products.map((p) => (
          <li key={p.sku} className="flex items-start gap-3 py-3 first:pt-0 last:pb-0" style={{ borderColor: "var(--border-soft)" }}>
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

function AllAccessCard(a: AaProps) {
  return (
    <div className="on-dark relative flex h-full flex-col overflow-hidden rounded-2xl p-6" style={{ background: "var(--brand-gradient)", boxShadow: "0 25px 50px -12px var(--brand-glow)" }}>
      <GradientDepth />
      <div className="relative z-10 flex h-full flex-col">
        <div className="flex items-start justify-between gap-3">
          <span className="grid h-11 w-11 shrink-0 place-items-center rounded-xl bg-white/15 text-xl" aria-hidden>
            ✨
          </span>
          <span className="inline-flex shrink-0 items-center rounded-full bg-white/20 px-2.5 py-0.5 text-[11px] font-bold tracking-wide text-white">{a.soon ? "COMING SOON" : "EVERYTHING INCLUDED"}</span>
        </div>

        <h3 className="mt-4 text-lg font-bold text-white">{ALL_ACCESS.name}</h3>
        <p className="mt-0.5 min-h-10 text-sm text-white/80">{ALL_ACCESS.tagline}</p>

        <div className="mt-4 flex items-baseline gap-1.5">
          <span className="text-3xl font-bold tracking-tight text-white">{a.priceText}</span>
          <span className="text-sm font-medium text-white/70">/{a.per}</span>
        </div>
        {a.hint && <p className="mt-1 text-xs text-white/70">{a.hint}</p>}
        {a.savePct > 0 && <p className="mt-2 self-start rounded-full bg-white/15 px-2.5 py-0.5 text-[11px] font-bold text-white">Save {a.savePct}% vs channels bought separately</p>}

        <ChannelChips chips={a.chips} small />

        <p className="mt-5 text-xs font-semibold uppercase tracking-wider text-white/70">What you get</p>
        <IncludedList items={ALL_ACCESS.included} tone="light" collapsible />

        <div className="mt-auto pt-6">
          <AllAccessCta state={a.state} endDate={a.endDate} billed={a.billed} busy={a.busy} soon={a.soon} canCancel={a.canCancel} cancelScheduled={a.cancelScheduled} onCancel={a.onCancel} onGo={a.onGo} />
        </div>
      </div>
    </div>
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
    if (paise <= 0) {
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
          api.listProductPrices().catch(() => ({ products: [] as ProductPrice[] })),
          api.myProducts().catch(() => ({ entitlements: [] as Entitlement[] })),
          api.listBots().catch(() => [] as BotConfig[]),
          api.billingOverview().catch(() => null),
          api.getWhatsAppUsage().catch(() => null),
        ]);
        if (!alive) return;
        setOverview(ov);
        setUsage(u);
        const pm: Record<string, ProductPrice> = {};
        (p.products ?? []).forEach((x) => (pm[x.sku] = x));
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
  const offered = (p: Period) =>
    p === "monthly" ||
    (onlySkus ?? [...PRODUCTS.map((x) => x.sku as string), "all_access"]).some(
      (s) => (prices[s]?.status ?? "live") === "live" && termTotal(prices[s], p) > 0,
    );
  const periods = (["monthly", "quarterly", "yearly"] as Period[]).filter(offered);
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

  // Live vs coming-soon partition — the price book's status wins over the code
  // default; "hidden" products drop out of the page entirely.
  const statusOf = (sku: string) => prices[sku]?.status ?? PRODUCT_MAP[sku as ProductSku]?.status ?? "live";
  const isSoon = (sku: string) => statusOf(sku) === "coming_soon";
  const visible = PRODUCTS.filter((p) => statusOf(p.sku) !== "hidden" && (!onlySkus || onlySkus.includes(p.sku)));
  const liveList = visible.filter((p) => !isSoon(p.sku));
  const soonList = visible.filter((p) => isSoon(p.sku));
  // All-Access respects its own status too — shown "Coming soon", not buyable, when set so.
  const aaStatus = prices["all_access"]?.status ?? "live";
  const aaSoon = aaStatus === "coming_soon" || aaStatus === "hidden";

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
    soon: aaSoon,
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
    const soon = isSoon(p.sku);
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
        soon={soon}
        state={state}
        priceText={rupees(bigPaise(p.sku))}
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
            {liveList.map((p) => productCard(p, true))}
          </div>
          <MetaBillingNote />
        </>
      ) : (
        <>
          {/* ── Mobile / tablet (<lg): simple vertical stack — All-Access first
              (featured), then live products, then coming-soon. Normal scroll. */}
          <div className="lg:hidden space-y-4">
            <p className="text-center text-sm" style={{ color: "var(--text-muted)" }}>
              <span className="font-semibold" style={{ color: "var(--text-secondary)" }}>All-Access</span> unlocks every channel
            </p>
            <AllAccessCard {...aaProps} />
            {liveList.map((p) => productCard(p, true))}
            {soonList.length > 0 && <ComingSoonList products={soonList} />}
          </div>

          {/* ── Desktop (lg+): All-Access banner + card grid (site Pricing layout). */}
          <div className="hidden lg:block space-y-6">
            <AllAccessBanner {...aaProps} />

            <p className="text-center text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>
              Or activate only the channels you need
            </p>

            <div className="grid grid-cols-3 gap-4 items-stretch">
              {[...liveList, ...soonList].map((p) => productCard(p, false))}
            </div>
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
