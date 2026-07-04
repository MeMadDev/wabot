"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import Script from "next/script";
import { supabase } from "@/lib/supabase";
import { api, type ProductPrice, type BotConfig, type Entitlement } from "@/lib/api";
import { PRODUCTS, PRODUCT_MAP, ALL_ACCESS } from "@/lib/products";
import CheckoutModal, { type CheckoutItem } from "@/components/CheckoutModal";

type Period = "monthly" | "yearly";

declare global {
  interface Window {
    Razorpay?: new (options: Record<string, unknown>) => { open: () => void; on: (e: string, cb: (r: unknown) => void) => void };
  }
}

const STATE_BADGE: Record<string, { label: string; bg: string; text: string }> = {
  active: { label: "Live", bg: "rgba(16,185,129,0.14)", text: "#10b981" },
  test: { label: "Testing — free", bg: "rgba(59,130,246,0.14)", text: "#60a5fa" },
  past_due: { label: "Renewal due", bg: "rgba(234,179,8,0.14)", text: "#eab308" },
  canceled: { label: "Canceled", bg: "rgba(100,116,139,0.14)", text: "#94a3b8" },
  none: { label: "Not added", bg: "rgba(100,116,139,0.12)", text: "#94a3b8" },
};

function rupees(paise?: number) {
  return paise == null ? "—" : `₹${Math.round(paise / 100).toLocaleString("en-IN")}`;
}

function Check() {
  return (
    <svg className="mt-0.5 h-4 w-4 shrink-0" fill="none" viewBox="0 0 24 24" stroke="#10b981" strokeWidth={2.5}>
      <path strokeLinecap="round" strokeLinejoin="round" d="M5 13l4 4L19 7" />
    </svg>
  );
}

export default function Billing() {
  const [prices, setPrices] = useState<Record<string, ProductPrice>>({});
  const [ents, setEnts] = useState<Record<string, Entitlement>>({});
  const [waBot, setWaBot] = useState<BotConfig | null>(null);
  const [period, setPeriod] = useState<Period>("monthly");
  const [busy, setBusy] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadErr, setLoadErr] = useState<string | null>(null);
  const [msg, setMsg] = useState<string | null>(null);
  const [autoGo, setAutoGo] = useState<string | null>(null);
  const [confirm, setConfirm] = useState<CheckoutItem | null>(null);
  const [buyer, setBuyer] = useState<{ name: string; email: string }>({ name: "", email: "" });

  useEffect(() => {
    const go = new URLSearchParams(window.location.search).get("go");
    if (go) setAutoGo(go);
    supabase.auth.getUser().then(({ data }) => {
      const u = data.user;
      if (u) setBuyer({ name: (u.user_metadata?.business_name as string) || "", email: u.email || "" });
    });
  }, []);

  // Build the checkout summary for a product and open the branded confirm modal.
  const openConfirm = (sku: string) => {
    const paise = (period === "monthly" ? prices[sku]?.monthly_paise : prices[sku]?.yearly_paise) ?? 0;
    const isBundle = sku === "all_access";
    setMsg(null);
    setConfirm({
      sku,
      name: isBundle ? ALL_ACCESS.name : (PRODUCT_MAP[sku as keyof typeof PRODUCT_MAP]?.name ?? sku),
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
        const [p, e, bots] = await Promise.all([
          api.listProductPrices().catch(() => ({ products: [] as ProductPrice[] })),
          api.myProducts().catch(() => ({ entitlements: [] as Entitlement[] })),
          api.listBots().catch(() => [] as BotConfig[]),
        ]);
        if (!alive) return;
        const pm: Record<string, ProductPrice> = {};
        (p.products ?? []).forEach((x) => (pm[x.sku] = x));
        setPrices(pm);
        const em: Record<string, Entitlement> = {};
        (e.entitlements ?? []).forEach((x) => (em[x.sku] = x));
        setEnts(em);
        setWaBot(bots.find((b) => !b.disabled) ?? bots[0] ?? null);
      } catch (err) {
        if (alive) setLoadErr((err as Error).message);
      } finally {
        if (alive) setLoading(false);
      }
    })();
    return () => { alive = false; };
  }, []);

  const addProduct = async (sku: string) => {
    setBusy(sku); setMsg(null);
    try {
      await api.seedMyProducts([sku]);
      setEnts((p) => ({ ...p, [sku]: { sku, state: "test" } }));
    } catch (e) { setMsg((e as Error).message); } finally { setBusy(null); }
  };

  const startCheckout = async (sku: string) => {
    setMsg(null); setBusy(sku);
    try {
      if (!window.Razorpay) throw new Error("Payment is still loading — try again in a moment.");
      const co = await api.billingCheckout(sku, period);
      const rzp = new window.Razorpay({
        key: co.key_id,
        order_id: co.razorpay_order_id,
        amount: co.amount,
        currency: co.currency,
        name: "SmartSeller",
        description: `${sku === "all_access" ? "All-Access" : (PRODUCT_MAP[sku as keyof typeof PRODUCT_MAP]?.name ?? sku)} · ${period === "monthly" ? "Monthly" : "Yearly"} plan`,
        prefill: { name: buyer.name, email: buyer.email },
        theme: { color: "#5448d9", backdrop_color: "#110E1C" },
        handler: async (resp: unknown) => {
          const r = resp as { razorpay_order_id: string; razorpay_payment_id: string; razorpay_signature: string };
          try {
            await api.billingVerify({ sku, period, razorpay_order_id: r.razorpay_order_id, razorpay_payment_id: r.razorpay_payment_id, razorpay_signature: r.razorpay_signature });
            const end = new Date();
            if (period === "yearly") end.setFullYear(end.getFullYear() + 1); else end.setDate(end.getDate() + 30);
            setEnts((p) => ({ ...p, [sku]: { sku, state: "active", period, current_period_end: end.toISOString() } }));
            setMsg(`You're live! 🎉 ${PRODUCT_MAP[sku as keyof typeof PRODUCT_MAP]?.name ?? "Your product"} is active until ${end.toLocaleDateString("en-IN", { day: "numeric", month: "short", year: "numeric" })}.`);
          } catch (e) { setMsg((e as Error).message); } finally { setBusy(null); }
        },
        modal: { ondismiss: () => { setMsg("Payment cancelled."); setBusy(null); } },
      });
      rzp.on("payment.failed", (resp: unknown) => {
        const r = resp as { error?: { description?: string } };
        setMsg("Payment failed. " + (r.error?.description ?? "Please try again."));
        setBusy(null);
      });
      rzp.open();
    } catch (e) { setMsg((e as Error).message); setBusy(null); }
  };

  useEffect(() => {
    if (!autoGo || loading) return;
    const aaActive = ents["all_access"]?.state === "active" || ents["all_access"]?.state === "past_due";
    const state = aaActive ? "active" : ents[autoGo]?.state;
    if (state !== "active" && prices[autoGo]) openConfirm(autoGo);
    setAutoGo(null);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [autoGo, loading]);

  const priceFor = (sku: string) => (period === "monthly" ? prices[sku]?.monthly_paise : prices[sku]?.yearly_paise);
  const per = period === "monthly" ? "mo" : "yr";
  const fmtDate = (iso?: string) => (iso ? new Date(iso).toLocaleDateString("en-IN", { day: "numeric", month: "short", year: "numeric" }) : "");
  const allAccessActive = ents["all_access"]?.state === "active" || ents["all_access"]?.state === "past_due";
  const aaPaise = period === "monthly" ? prices["all_access"]?.monthly_paise : prices["all_access"]?.yearly_paise;

  // Config status for a live product (what the owner still needs to do to actually use it).
  const configStatus = (sku: string, state: string): { ok: boolean; text: string; href?: string } | null => {
    if (state !== "active" && state !== "past_due") return null;
    if (sku === "whatsapp") {
      if (waBot?.whatsapp_connected && waBot?.phone_number_id) return { ok: true, text: "Connected to WhatsApp" };
      return { ok: false, text: "Not connected yet — add your Phone Number ID & token", href: waBot ? `/bots/${waBot.id}/settings` : "/setup" };
    }
    return null;
  };

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-5xl mx-auto space-y-6 animate-fade-up">
      <Script src="https://checkout.razorpay.com/v1/checkout.js" strategy="afterInteractive" />

      <div className="flex items-start justify-between gap-4 flex-wrap">
        <div>
          <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Subscriptions</h1>
          <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>Try any product free. Pay only when you go live.</p>
        </div>
        <div className="inline-flex rounded-xl p-1" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
          {(["monthly", "yearly"] as Period[]).map((p) => (
            <button key={p} onClick={() => setPeriod(p)} className="inline-flex min-h-11 items-center justify-center sm:min-h-0 rounded-lg px-4 py-1.5 text-sm font-semibold transition-all"
              style={period === p ? { backgroundColor: "var(--brand)", color: "#fff" } : { color: "var(--text-muted)" }}>
              {p === "monthly" ? "Monthly" : "Yearly"}
            </button>
          ))}
        </div>
      </div>

      {msg && (
        <div className="rounded-xl px-4 py-3 text-sm" style={{ backgroundColor: "rgba(84, 72, 217,0.08)", border: "1px solid rgba(84, 72, 217,0.2)", color: "var(--brand)" }}>{msg}</div>
      )}
      {loadErr && (
        <div className="rounded-xl px-4 py-3 text-sm" style={{ backgroundColor: "rgba(248,113,113,0.08)", border: "1px solid rgba(248,113,113,0.2)", color: "#f87171" }}>
          Couldn&apos;t load your subscriptions: {loadErr}. <button onClick={() => location.reload()} className="underline font-semibold">Retry</button>
        </div>
      )}

      {loading ? (
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
          {[0, 1, 2, 3].map((i) => (
            <div key={i} className="rounded-2xl h-56 animate-pulse" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }} />
          ))}
        </div>
      ) : (
        <>
          {/* All-Access bundle */}
          <div className="on-dark overflow-hidden rounded-2xl p-6 sm:p-7" style={{ background: "linear-gradient(135deg, #5448d9, #4a3fc4)" }}>
            <div className="flex flex-col gap-5 lg:flex-row lg:items-center lg:justify-between">
              <div className="max-w-xl">
                <div className="inline-block rounded-full bg-white/20 px-2.5 py-0.5 text-xs font-bold text-white">BEST VALUE</div>
                <h2 className="mt-2 text-xl font-bold text-white">{ALL_ACCESS.name}</h2>
                <p className="text-sm text-orange-100">{ALL_ACCESS.tagline}</p>
                <ul className="mt-4 grid gap-1.5 sm:grid-cols-2">
                  {ALL_ACCESS.features.map((f) => (
                    <li key={f} className="flex items-start gap-2 text-sm text-white">
                      <svg className="mt-0.5 h-4 w-4 shrink-0 text-orange-200" fill="currentColor" viewBox="0 0 20 20"><path fillRule="evenodd" d="M16.707 5.293a1 1 0 010 1.414l-8 8a1 1 0 01-1.414 0l-4-4a1 1 0 011.414-1.414L8 12.586l7.293-7.293a1 1 0 011.414 0z" clipRule="evenodd" /></svg>
                      <span>{f}</span>
                    </li>
                  ))}
                </ul>
              </div>
              <div className="shrink-0 text-center">
                <div className="flex items-baseline justify-center gap-1">
                  <span className="text-4xl font-bold text-white">{rupees(aaPaise)}</span>
                  <span className="text-orange-200">/{per}</span>
                </div>
                {allAccessActive ? (
                  <span className="mt-3 inline-block rounded-xl bg-white/20 px-6 py-2.5 text-sm font-semibold text-white">Active ✓</span>
                ) : (
                  <button onClick={() => openConfirm("all_access")} disabled={busy === "all_access"}
                    className="mt-3 block w-full rounded-xl bg-white px-6 py-2.5 text-sm font-semibold text-orange-600 transition-all hover:bg-orange-50 disabled:opacity-60">
                    {busy === "all_access" ? "…" : "Go live with everything"}
                  </button>
                )}
              </div>
            </div>
          </div>

          <p className="text-center text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Or activate only the channels you need</p>

          {/* Per-product cards */}
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            {PRODUCTS.map((p) => {
              const meta = PRODUCT_MAP[p.sku];
              const soon = (prices[p.sku]?.status ?? meta.status) === "coming_soon";
              const state = allAccessActive ? "active" : (ents[p.sku]?.state ?? "none");
              const badge = STATE_BADGE[state];
              const cfg = configStatus(p.sku, state);
              const endDate = allAccessActive ? ents["all_access"]?.current_period_end : ents[p.sku]?.current_period_end;
              return (
                <div key={p.sku} className="rounded-2xl p-5 flex flex-col" style={{ backgroundColor: "var(--bg-card)", border: `1px solid ${state === "active" ? "rgba(16,185,129,0.3)" : "var(--border)"}` }}>
                  <div className="flex items-start justify-between gap-3">
                    <div className="flex items-center gap-3 min-w-0">
                      <span className="text-2xl" aria-hidden>{meta.icon}</span>
                      <div className="min-w-0">
                        <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{p.name}</p>
                        <p className="text-xs" style={{ color: "var(--text-muted)" }}>{p.tagline}</p>
                      </div>
                    </div>
                    <span className="text-[11px] font-semibold px-2 py-0.5 rounded-full shrink-0" style={{ backgroundColor: badge.bg, color: badge.text }}>
                      {soon ? "Coming soon" : badge.label}
                    </span>
                  </div>

                  {/* What's included */}
                  <ul className="mt-4 space-y-1.5 flex-1">
                    {meta.features.map((f) => (
                      <li key={f} className="flex items-start gap-2 text-sm" style={{ color: "var(--text-secondary)" }}>
                        <Check />{f}
                      </li>
                    ))}
                  </ul>

                  {/* Tenure / renewal date for a paid product */}
                  {(state === "active" || state === "past_due") && endDate && (
                    <p className="mt-3 text-xs" style={{ color: "var(--text-muted)" }}>
                      {state === "past_due" ? "⚠ Renewal was due " : "Active until "}
                      <strong style={{ color: "var(--text-secondary)" }}>{fmtDate(endDate)}</strong>
                      {" · billed "}{(allAccessActive ? ents["all_access"]?.period : ents[p.sku]?.period) || "monthly"}
                    </p>
                  )}

                  {/* Config status for a live product */}
                  {cfg && (
                    <div className="mt-3 rounded-lg px-3 py-2 text-xs flex items-center gap-2"
                      style={{ backgroundColor: cfg.ok ? "rgba(16,185,129,0.08)" : "rgba(234,179,8,0.10)", color: cfg.ok ? "#10b981" : "#eab308" }}>
                      <span>{cfg.ok ? "✓" : "⚠"}</span>
                      <span className="flex-1">{cfg.text}</span>
                      {cfg.href && <Link href={cfg.href} className="font-semibold underline shrink-0">Set up</Link>}
                    </div>
                  )}

                  {/* Price + action */}
                  <div className="mt-4 pt-4 flex items-center justify-between gap-3" style={{ borderTop: "1px solid var(--border-soft)" }}>
                    <span className="text-sm font-bold" style={{ color: "var(--text-primary)" }}>
                      {soon ? "Coming soon" : <>{rupees(priceFor(p.sku))}<span className="text-xs font-normal" style={{ color: "var(--text-muted)" }}>/{per}</span></>}
                    </span>
                    {soon ? (
                      <span className="text-xs font-semibold px-3 py-1.5 rounded-lg" style={{ color: "var(--text-muted)", backgroundColor: "var(--bg-app)" }}>Soon</span>
                    ) : state === "active" || state === "past_due" ? (
                      <span className="text-xs font-semibold px-3 py-1.5 rounded-lg" style={{ color: "#10b981", backgroundColor: "rgba(16,185,129,0.10)" }}>Live ✓</span>
                    ) : state === "test" ? (
                      <button onClick={() => openConfirm(p.sku)} disabled={busy === p.sku}
                        className="text-xs font-semibold px-4 py-2 rounded-lg text-white transition-all disabled:opacity-60 hover:opacity-90" style={{ backgroundColor: "var(--brand)" }}>
                        {busy === p.sku ? "…" : "Go live →"}
                      </button>
                    ) : (
                      <button onClick={() => addProduct(p.sku)} disabled={busy === p.sku}
                        className="text-xs font-semibold px-4 py-2 rounded-lg transition-all disabled:opacity-60" style={{ color: "var(--brand)", backgroundColor: "rgba(84, 72, 217,0.12)" }}>
                        {busy === p.sku ? "…" : "Start free →"}
                      </button>
                    )}
                  </div>
                </div>
              );
            })}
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
