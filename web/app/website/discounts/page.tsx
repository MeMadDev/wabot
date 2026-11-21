"use client";

import { useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { api, type Product } from "@/lib/api";

// Discounts — a focused "offers manager": set each product's sale price + original
// price (MRP) in one place. When MRP > price, the storefront shows the MRP struck
// through with an "X% OFF" badge. Reads/writes the shared workspace catalogue (the
// same products the Products page + storefront use), so no new data model.

function num(s?: string): number {
  const m = (s || "").replace(/,/g, "").match(/[\d.]+/);
  return m ? parseFloat(m[0]) : 0;
}
function offPct(price?: string, mrp?: string): number {
  const p = num(price);
  const m = num(mrp);
  return m > p && p > 0 ? Math.round((1 - p / m) * 100) : 0;
}

const inputCls = "w-full rounded-lg px-3 py-2 text-sm focus:outline-none";
const inputStyle = { backgroundColor: "var(--bg-app)", color: "var(--text-primary)", border: "1px solid var(--border)" } as const;

export default function DiscountsPage() {
  const [products, setProducts] = useState<Product[]>([]);
  const [loading, setLoading] = useState(true);
  const [savingId, setSavingId] = useState<number | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api.listCatalogue().then(setProducts).catch((e) => setError(e.message)).finally(() => setLoading(false));
  }, []);

  const onSale = useMemo(() => products.filter((p) => offPct(p.price, p.mrp) > 0).length, [products]);

  const update = (id: number | undefined, patch: Partial<Product>) =>
    setProducts((list) => list.map((p) => (p.id === id ? { ...p, ...patch } : p)));

  const save = async (p: Product) => {
    setSavingId(p.id ?? null);
    setError(null);
    try {
      const saved = await api.saveCatalogueProduct(p);
      update(p.id, saved);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setSavingId(null);
    }
  };

  return (
    <div className="p-4 sm:p-6 lg:p-8 animate-fade-up">
      <div className="mx-auto max-w-3xl">
        <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Discounts & offers</h1>
        <p className="mt-1 text-sm leading-relaxed" style={{ color: "var(--text-muted)" }}>
          Put a product on offer: set its <strong>sale price</strong> and a higher <strong>original price (MRP)</strong>.
          Your store then shows the MRP struck through with an <span className="font-semibold" style={{ color: "var(--brand)" }}>X% OFF</span>{" "}badge.
          For a store-wide banner (e.g. &quot;Festive sale&quot;), use the <Link href="/website/editor" className="font-medium" style={{ color: "var(--brand)" }}>announcement bar</Link>.
        </p>

        {error && (
          <div className="mt-4 rounded-xl px-4 py-3 text-sm text-red-300" style={{ backgroundColor: "rgba(248,113,113,0.1)", border: "1px solid rgba(248,113,113,0.2)" }}>
            {error}
          </div>
        )}

        {loading ? (
          <p className="mt-8 text-sm" style={{ color: "var(--text-muted)" }}>Loading your products…</p>
        ) : products.length === 0 ? (
          <div className="mt-8 rounded-2xl p-6 text-sm" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)", color: "var(--text-muted)" }}>
            No products yet. Add some in <Link href="/products" className="font-medium" style={{ color: "var(--brand)" }}>Products</Link> first, then set their offers here.
          </div>
        ) : (
          <>
            <p className="mt-4 text-xs font-medium" style={{ color: "var(--text-muted)" }}>
              {onSale} of {products.length} product{products.length === 1 ? "" : "s"} on offer
            </p>
            <div className="mt-3 space-y-2">
              {products.map((p) => {
                const pct = offPct(p.price, p.mrp);
                const dirtySaving = savingId === p.id;
                return (
                  <div key={p.id} className="flex flex-col gap-3 rounded-2xl p-4 sm:flex-row sm:items-center" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
                    <div className="flex min-w-0 flex-1 items-center gap-3">
                      {p.image_url ? (
                        // eslint-disable-next-line @next/next/no-img-element
                        <img src={p.image_url} alt={p.name} className="h-12 w-12 shrink-0 rounded-lg object-cover" />
                      ) : (
                        <div className="h-12 w-12 shrink-0 rounded-lg" style={{ backgroundColor: "var(--bg-app)" }} />
                      )}
                      <div className="min-w-0">
                        <div className="truncate text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{p.name}</div>
                        {pct > 0 ? (
                          <span className="inline-block rounded-full bg-emerald-500/15 px-2 py-0.5 text-[11px] font-bold text-emerald-400">{pct}% OFF</span>
                        ) : (
                          <span className="text-[11px]" style={{ color: "var(--text-muted)" }}>No offer</span>
                        )}
                      </div>
                    </div>
                    <div className="flex flex-wrap items-center gap-2">
                      <label className="flex min-w-0 flex-1 flex-col text-[10px] font-semibold uppercase tracking-wider sm:flex-none" style={{ color: "var(--text-muted)" }}>
                        Sale price
                        <input className={`${inputCls} mt-1 w-full sm:w-28`} style={inputStyle} placeholder="₹799" value={p.price ?? ""} onChange={(e) => update(p.id, { price: e.target.value })} />
                      </label>
                      <label className="flex min-w-0 flex-1 flex-col text-[10px] font-semibold uppercase tracking-wider sm:flex-none" style={{ color: "var(--text-muted)" }}>
                        MRP
                        <input className={`${inputCls} mt-1 w-full sm:w-28`} style={inputStyle} placeholder="₹999" value={p.mrp ?? ""} onChange={(e) => update(p.id, { mrp: e.target.value })} />
                      </label>
                      <button
                        onClick={() => save(p)}
                        disabled={dirtySaving}
                        className="min-h-11 w-full shrink-0 rounded-lg px-4 py-2 text-sm font-semibold text-white transition-all disabled:opacity-40 sm:mt-4 sm:min-h-0 sm:w-auto"
                        style={{ backgroundColor: "var(--brand)" }}
                      >
                        {dirtySaving ? "Saving…" : "Save"}
                      </button>
                    </div>
                  </div>
                );
              })}
            </div>
          </>
        )}
      </div>
    </div>
  );
}
