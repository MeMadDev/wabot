"use client";

import { useEffect, useState } from "react";
import Script from "next/script";
import { api, type ProductPrice } from "@/lib/api";
import { PRODUCTS, PRODUCT_MAP } from "@/lib/products";

type Period = "monthly" | "yearly";

// Razorpay Checkout.js is loaded via <Script> below; this is the global it adds.
declare global {
  interface Window {
    Razorpay?: new (options: Record<string, unknown>) => { open: () => void; on: (e: string, cb: (r: unknown) => void) => void };
  }
}

const STATE_BADGE: Record<string, { label: string; bg: string; text: string }> = {
  active:   { label: "Live", bg: "rgba(16,185,129,0.12)", text: "#10b981" },
  test:     { label: "Testing — free", bg: "rgba(59,130,246,0.12)", text: "#60a5fa" },
  past_due: { label: "Renewal due", bg: "rgba(234,179,8,0.12)", text: "#eab308" },
  canceled: { label: "Canceled", bg: "rgba(100,116,139,0.12)", text: "#94a3b8" },
};

function rupees(paise?: number) {
  return paise == null ? "—" : `₹${Math.round(paise / 100).toLocaleString("en-IN")}`;
}

export default function Billing() {
  const [prices, setPrices] = useState<Record<string, ProductPrice>>({});
  const [ents, setEnts] = useState<Record<string, string>>({});
  const [period, setPeriod] = useState<Period>("monthly");
  const [busy, setBusy] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [msg, setMsg] = useState<string | null>(null);
  const [scriptReady, setScriptReady] = useState(false);
  const [autoGo, setAutoGo] = useState<string | null>(null);

  // Arriving from the paywall modal as /billing?go=<sku> auto-opens checkout.
  useEffect(() => {
    const go = new URLSearchParams(window.location.search).get("go");
    if (go) setAutoGo(go);
  }, []);

  useEffect(() => {
    Promise.all([
      api.listProductPrices().catch(() => ({ products: [] as ProductPrice[] })),
      api.myProducts().catch(() => ({ entitlements: [] as { sku: string; state: string }[] })),
    ]).then(([p, e]) => {
      const pm: Record<string, ProductPrice> = {};
      p.products.forEach((x) => (pm[x.sku] = x));
      setPrices(pm);
      const em: Record<string, string> = {};
      e.entitlements.forEach((x) => (em[x.sku] = x.state));
      setEnts(em);
      setLoading(false);
    });
  }, []);

  const addProduct = async (sku: string) => {
    setBusy(sku);
    setMsg(null);
    try {
      await api.seedMyProducts([sku]);
      setEnts((p) => ({ ...p, [sku]: "test" }));
    } catch (e) {
      setMsg((e as Error).message);
    } finally {
      setBusy(null);
    }
  };

  // Go live: create a platform Razorpay order, open Checkout, verify the signature.
  const startCheckout = async (sku: string) => {
    setMsg(null);
    setBusy(sku);
    try {
      if (!window.Razorpay) throw new Error("Payment library still loading — try again in a moment.");
      const co = await api.billingCheckout(sku, period);
      const rzp = new window.Razorpay({
        key: co.key_id,
        order_id: co.razorpay_order_id,
        amount: co.amount,
        currency: co.currency,
        name: "SmartSeller",
        description: `${PRODUCT_MAP[sku as keyof typeof PRODUCT_MAP]?.name ?? sku} · ${period}`,
        theme: { color: "#f97316" },
        handler: async (resp: unknown) => {
          const r = resp as { razorpay_order_id: string; razorpay_payment_id: string; razorpay_signature: string };
          try {
            await api.billingVerify({
              sku,
              period,
              razorpay_order_id: r.razorpay_order_id,
              razorpay_payment_id: r.razorpay_payment_id,
              razorpay_signature: r.razorpay_signature,
            });
            setEnts((p) => ({ ...p, [sku]: "active" }));
            setMsg("You're live! 🎉 Your product is now active.");
          } catch (e) {
            setMsg((e as Error).message);
          } finally {
            setBusy(null);
          }
        },
        modal: { ondismiss: () => { setMsg("Payment cancelled."); setBusy(null); } },
      });
      rzp.on("payment.failed", (resp: unknown) => {
        const r = resp as { error?: { description?: string } };
        setMsg("Payment failed. " + (r.error?.description ?? "Please try again."));
        setBusy(null);
      });
      rzp.open();
    } catch (e) {
      setMsg((e as Error).message);
      setBusy(null);
    }
  };

  // Fire the deep-linked checkout once everything is ready (once).
  useEffect(() => {
    if (!autoGo || loading || !scriptReady) return;
    const state = ents["all_access"] === "active" ? "active" : ents[autoGo];
    if (state !== "active") startCheckout(autoGo);
    setAutoGo(null);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [autoGo, loading, scriptReady]);

  const priceFor = (sku: string) =>
    period === "monthly" ? prices[sku]?.monthly_paise : prices[sku]?.yearly_paise;

  const allAccessActive = ents["all_access"] === "active";
  const aa = prices["all_access"];

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-4xl mx-auto space-y-6 animate-fade-up">
      <Script
        src="https://checkout.razorpay.com/v1/checkout.js"
        strategy="afterInteractive"
        onLoad={() => setScriptReady(true)}
      />
      <div className="flex items-start justify-between gap-4 flex-wrap">
        <div>
          <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Plans &amp; products</h1>
          <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>
            Try any product free. Pay only when you go live.
          </p>
        </div>
        {/* Monthly / yearly toggle */}
        <div className="inline-flex rounded-xl p-1" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
          {(["monthly", "yearly"] as Period[]).map((p) => (
            <button
              key={p}
              onClick={() => setPeriod(p)}
              className="rounded-lg px-3 py-1.5 text-sm font-semibold transition-all"
              style={period === p
                ? { backgroundColor: "var(--brand)", color: "#fff" }
                : { color: "var(--text-muted)" }}
            >
              {p === "monthly" ? "Monthly" : "Yearly"}
            </button>
          ))}
        </div>
      </div>

      {msg && (
        <div className="rounded-xl px-4 py-3 text-sm" style={{ backgroundColor: "rgba(249,115,22,0.08)", border: "1px solid rgba(249,115,22,0.2)", color: "var(--brand)" }}>
          {msg}
        </div>
      )}

      {loading ? (
        <p className="text-sm py-8 text-center" style={{ color: "var(--text-muted)" }}>Loading…</p>
      ) : (
        <>
          {/* All-Access bundle */}
          {aa && (
            <div className="overflow-hidden rounded-2xl p-6 sm:p-7" style={{ background: "linear-gradient(135deg, #f97316, #ea580c)" }}>
              <div className="flex flex-col gap-5 sm:flex-row sm:items-center sm:justify-between">
                <div>
                  <div className="inline-block rounded-full bg-white/20 px-2.5 py-0.5 text-xs font-bold text-white">BEST VALUE</div>
                  <h2 className="mt-2 text-xl font-bold text-white">All-Access</h2>
                  <p className="text-sm text-orange-100">Every product unlocked — one renewal.</p>
                </div>
                <div className="text-center">
                  <div className="flex items-baseline justify-center gap-1">
                    <span className="text-4xl font-bold text-white">{rupees(priceFor("all_access"))}</span>
                    <span className="text-orange-200">/{period === "monthly" ? "mo" : "yr"}</span>
                  </div>
                  {allAccessActive ? (
                    <span className="mt-3 inline-block rounded-xl bg-white/20 px-6 py-2.5 text-sm font-semibold text-white">Active ✓</span>
                  ) : (
                    <button
                      onClick={() => startCheckout("all_access")}
                      disabled={busy === "all_access"}
                      className="mt-3 block rounded-xl bg-white px-6 py-2.5 text-sm font-semibold text-orange-600 transition-all hover:bg-orange-50 disabled:opacity-60"
                    >
                      Go live with everything
                    </button>
                  )}
                </div>
              </div>
            </div>
          )}

          {/* Per-product grid */}
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            {PRODUCTS.map((p) => {
              const meta = PRODUCT_MAP[p.sku];
              const soon = (prices[p.sku]?.status ?? meta.status) === "coming_soon";
              const state = allAccessActive ? "active" : (ents[p.sku] ?? "none");
              const badge = STATE_BADGE[state];
              return (
                <div key={p.sku} className="rounded-2xl p-5 flex flex-col" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
                  <div className="flex items-start justify-between gap-3">
                    <div className="flex items-center gap-3 min-w-0">
                      <span className="text-2xl" aria-hidden>{meta.icon}</span>
                      <div className="min-w-0">
                        <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{p.name}</p>
                        <p className="text-xs truncate" style={{ color: "var(--text-muted)" }}>{p.tagline}</p>
                      </div>
                    </div>
                    {badge && (
                      <span className="text-[11px] font-semibold px-2 py-0.5 rounded-full shrink-0" style={{ backgroundColor: badge.bg, color: badge.text }}>
                        {badge.label}
                      </span>
                    )}
                  </div>

                  <p className="mt-3 text-sm" style={{ color: "var(--text-secondary)" }}>
                    {state === "active" ? meta.live : meta.test}
                  </p>

                  <div className="mt-4 pt-4 flex items-center justify-between gap-3" style={{ borderTop: "1px solid var(--border-soft)" }}>
                    <span className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>
                      {soon ? "Coming soon" : `${rupees(priceFor(p.sku))}/${period === "monthly" ? "mo" : "yr"}`}
                    </span>
                    {soon ? (
                      <span className="text-xs font-semibold px-3 py-1.5 rounded-lg" style={{ color: "var(--text-muted)", backgroundColor: "var(--bg-app)" }}>
                        Soon
                      </span>
                    ) : state === "active" ? (
                      <span className="text-xs font-semibold px-3 py-1.5 rounded-lg" style={{ color: "#10b981", backgroundColor: "rgba(16,185,129,0.10)" }}>
                        Live ✓
                      </span>
                    ) : state === "test" ? (
                      <button
                        onClick={() => startCheckout(p.sku)}
                        disabled={busy === p.sku}
                        className="text-xs font-semibold px-3 py-1.5 rounded-lg text-white transition-all disabled:opacity-60 hover:opacity-90"
                        style={{ backgroundColor: "var(--brand)" }}
                      >
                        Go live →
                      </button>
                    ) : (
                      <button
                        onClick={() => addProduct(p.sku)}
                        disabled={busy === p.sku}
                        className="text-xs font-semibold px-3 py-1.5 rounded-lg transition-all disabled:opacity-60"
                        style={{ color: "var(--brand)", backgroundColor: "rgba(249,115,22,0.10)" }}
                      >
                        {busy === p.sku ? "…" : "Add — free"}
                      </button>
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        </>
      )}
    </div>
  );
}
