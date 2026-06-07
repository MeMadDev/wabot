"use client";

import Link from "next/link";

// Phase F.5: products are a shared, workspace-owned catalogue. The WhatsApp
// Products sub-tab no longer has its own editor — it points to the top-level
// Products page so there is one catalogue (and one editor) for every channel.
export default function BotProductsPointer() {
  return (
    <div className="space-y-4">
      <div
        className="rounded-2xl p-8 text-center"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      >
        <div
          className="mx-auto mb-5 grid h-14 w-14 place-items-center rounded-2xl"
          style={{ backgroundColor: "var(--brand-soft)" }}
        >
          <span className="text-2xl">🛍️</span>
        </div>
        <h2 className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>
          Products are shared across all your channels
        </h2>
        <p className="mx-auto mt-2 max-w-md text-sm leading-relaxed" style={{ color: "var(--text-secondary)" }}>
          Your catalogue now lives in one place and powers your WhatsApp AI, your Website, and
          Instagram. Add a product once — it shows up everywhere. The AI sends them as tappable
          cards with exact prices.
        </p>
        <Link
          href="/products"
          className="mt-6 inline-flex items-center gap-2 rounded-xl px-5 py-2.5 text-sm font-semibold text-white transition-all hover:opacity-90"
          style={{ backgroundColor: "var(--brand)" }}
        >
          Manage your catalogue →
        </Link>
      </div>
    </div>
  );
}
