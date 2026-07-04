"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { PRODUCT_MAP, type ProductSku } from "@/lib/products";

// Listens for the global "smartseller:paywall" event (dispatched by api.ts on a 402
// from a go-live endpoint) and shows an upgrade modal that deep-links to /billing.
type PaywallDetail = { product?: string; upgradeUrl?: string; message?: string };

export default function PaywallModal() {
  const router = useRouter();
  const [detail, setDetail] = useState<PaywallDetail | null>(null);

  useEffect(() => {
    const handler = (e: Event) => setDetail((e as CustomEvent<PaywallDetail>).detail ?? {});
    window.addEventListener("smartseller:paywall", handler);
    return () => window.removeEventListener("smartseller:paywall", handler);
  }, []);

  if (!detail) return null;

  const product = detail.product ? PRODUCT_MAP[detail.product as ProductSku] : undefined;
  const name = product?.name ?? "this product";
  const upgradeUrl = detail.upgradeUrl || "/billing";
  const close = () => setDetail(null);
  const goToBilling = () => {
    close();
    router.push(detail.product ? `${upgradeUrl}?go=${detail.product}` : upgradeUrl);
  };

  return (
    <div className="fixed inset-0 z-[100] flex items-center justify-center p-4" role="dialog" aria-modal="true">
      <button aria-label="Close" onClick={close} className="absolute inset-0 bg-black/60 backdrop-blur-sm" />
      <div
        className="relative w-full max-w-md max-h-[90dvh] overflow-y-auto rounded-2xl p-6 animate-fade-up"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      >
        <div
          className="w-12 h-12 rounded-2xl flex items-center justify-center text-2xl mb-4"
          style={{ backgroundColor: "var(--brand-soft)" }}
        >
          {product?.icon ?? "🚀"}
        </div>
        <h2 className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>
          Go live with {name}
        </h2>
        <p className="mt-2 text-sm" style={{ color: "var(--text-muted)" }}>
          You&apos;ve been trying {name} for free. To take it live, activate a subscription —
          pay only for what you go live with.
        </p>

        <div className="mt-6 flex items-center gap-3">
          <button
            onClick={goToBilling}
            className="flex-1 rounded-xl py-3 text-sm font-semibold text-white transition-all hover:opacity-90"
            style={{ backgroundColor: "var(--brand)" }}
          >
            View subscriptions →
          </button>
          <button
            onClick={close}
            className="rounded-xl px-4 py-3 text-sm font-semibold transition-all hover:bg-[var(--bg-hover)]"
            style={{ color: "var(--text-muted)", border: "1px solid var(--border)" }}
          >
            Maybe later
          </button>
        </div>
      </div>
    </div>
  );
}
