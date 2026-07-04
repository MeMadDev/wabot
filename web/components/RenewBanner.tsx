"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { api } from "@/lib/api";
import { PRODUCT_MAP, type ProductSku } from "@/lib/products";

// Shows a "renew to stay live" banner when any product is in the past_due grace
// window (PRODUCTS_PLAN P-D8) — the product keeps working until grace ends.
export default function RenewBanner() {
  const router = useRouter();
  const [pastDue, setPastDue] = useState<string[]>([]);
  const [dismissed, setDismissed] = useState(false);

  useEffect(() => {
    api
      .myProducts()
      .then((r) => setPastDue(r.entitlements.filter((e) => e.state === "past_due").map((e) => e.sku)))
      .catch(() => {});
  }, []);

  if (dismissed || pastDue.length === 0) return null;
  const names = pastDue.map((s) => PRODUCT_MAP[s as ProductSku]?.name ?? s).join(", ");

  return (
    <div
      className="flex flex-wrap items-center gap-3 px-4 py-2.5 text-sm"
      style={{ backgroundColor: "rgba(234,179,8,0.12)", borderBottom: "1px solid rgba(234,179,8,0.25)" }}
    >
      <span className="shrink-0" style={{ color: "#eab308" }}>⚠️</span>
      {/* grow + basis-48: fills the row on desktop exactly like flex-1 did, but on a
          narrow phone the buttons wrap to the next line instead of colliding. */}
      <span className="min-w-0 grow basis-48" style={{ color: "var(--text-secondary)" }}>
        Renewal due for <strong style={{ color: "var(--text-primary)" }}>{names}</strong> — renew to keep it live.
      </span>
      <button
        onClick={() => router.push("/billing")}
        className="shrink-0 rounded-lg px-3 py-1.5 text-xs font-semibold text-white transition-all hover:opacity-90"
        style={{ backgroundColor: "var(--brand)" }}
      >
        Renew
      </button>
      <button
        onClick={() => setDismissed(true)}
        className="shrink-0 text-xs px-2 py-1 rounded-lg transition-colors hover:bg-[var(--bg-hover)]"
        style={{ color: "var(--text-muted)" }}
      >
        Dismiss
      </button>
    </div>
  );
}
