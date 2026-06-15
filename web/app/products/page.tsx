"use client";

import { useEffect, useState } from "react";
import { api, type Product } from "@/lib/api";

const inputCls = "w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none transition-all";
const inputStyle = {
  backgroundColor: "var(--bg-app)",
  color: "var(--text-primary)",
  border: "1px solid var(--border)",
};

function blank(): Product {
  return { name: "", price: "", image_url: "", buy_url: "", category: "", description: "", active: true, kind: "product", images: [] };
}

export default function Products() {
  const [products, setProducts] = useState<Product[] | null>(null);
  const [editing, setEditing] = useState<Product | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = () =>
    api.listCatalogue().then(setProducts).catch((e) => setError(e.message));

  useEffect(() => {
    load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const save = async () => {
    if (!editing || !editing.name.trim()) return;
    // The first gallery image is the primary thumbnail (used by WhatsApp cards).
    const images = (editing.images ?? []).map((u) => u.trim()).filter(Boolean);
    const payload: Product = { ...editing, images, image_url: images[0] ?? editing.image_url ?? "" };
    try {
      await api.saveCatalogueProduct(payload);
      setEditing(null);
      load();
    } catch (e) {
      alert((e as Error).message);
    }
  };

  // Seed the gallery from the legacy single image_url when opening an older item.
  const openEdit = (p: Product) => {
    const images = p.images && p.images.length ? p.images : p.image_url ? [p.image_url] : [];
    setEditing({ ...p, kind: p.kind ?? "product", images });
  };

  const remove = async (pid?: number) => {
    if (!pid || !confirm("Delete this product?")) return;
    try {
      await api.deleteCatalogueProduct(pid);
      load();
    } catch (e) {
      alert((e as Error).message);
    }
  };

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-5xl mx-auto animate-fade-up space-y-6">
      {/* Header */}
      <div className="flex items-start justify-between gap-4">
        <div>
          <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>
            Catalogue
          </p>
          <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Products</h1>
        </div>
        <button
          onClick={() => setEditing(blank())}
          className="shrink-0 rounded-xl px-4 py-2.5 text-sm font-semibold text-white transition-all hover:opacity-90"
          style={{ backgroundColor: "var(--brand)" }}
        >
          + Add product
        </button>
      </div>

      {/* "Add once, sell everywhere" callout */}
      <div
        className="flex items-start gap-3 rounded-2xl px-4 py-3.5"
        style={{ backgroundColor: "var(--brand-soft)", border: "1px solid var(--border)" }}
      >
        <span className="text-lg shrink-0">🛍️</span>
        <p className="text-sm leading-relaxed" style={{ color: "var(--text-secondary)" }}>
          <span className="font-semibold" style={{ color: "var(--text-primary)" }}>Add once, sell everywhere.</span>{" "}
          This is your shared catalogue. Every product here powers your{" "}
          <span style={{ color: "var(--brand)" }}>WhatsApp AI</span> (as tappable cards with exact
          prices), your Website, and Instagram — no retyping. The AI never invents prices.
        </p>
      </div>

      {error && (
        <div
          className="rounded-xl px-4 py-3 text-sm text-red-300"
          style={{ backgroundColor: "rgba(248,113,113,0.1)", border: "1px solid rgba(248,113,113,0.2)" }}
        >
          {error}
        </div>
      )}

      {products && products.length === 0 && !editing && (
        <div
          className="rounded-2xl p-10 text-center"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
          <p className="text-sm" style={{ color: "var(--text-muted)" }}>
            No products yet. Add one, or generate a bot from a URL to auto-fill your catalogue.
          </p>
        </div>
      )}

      <div className="grid gap-3 sm:grid-cols-2">
        {products?.map((p) => (
          <div
            key={p.id}
            className="flex gap-3 rounded-2xl p-3 transition-all"
            style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
          >
            {p.image_url ? (
              // eslint-disable-next-line @next/next/no-img-element
              <img src={p.image_url} alt={p.name} className="h-16 w-16 rounded-xl object-cover shrink-0" />
            ) : (
              <div
                className="grid h-16 w-16 place-items-center rounded-xl text-xs shrink-0"
                style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-muted)" }}
              >
                no img
              </div>
            )}
            <div className="min-w-0 flex-1">
              <div className="flex items-center justify-between gap-2">
                <span className="truncate text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{p.name}</span>
                <span className="text-sm font-medium shrink-0" style={{ color: "var(--emerald)" }}>{p.price}</span>
              </div>
              <div className="mt-0.5 flex items-center gap-2 text-xs" style={{ color: "var(--text-muted)" }}>
                <span
                  className="rounded-full px-1.5 py-0.5 text-[10px] font-semibold"
                  style={{
                    backgroundColor: p.kind === "service" ? "rgba(139,92,246,0.15)" : "var(--bg-hover)",
                    color: p.kind === "service" ? "#a78bfa" : "var(--text-muted)",
                  }}
                >
                  {p.kind === "service" ? "Service" : "Product"}
                </span>
                {p.category && <span>{p.category}</span>}
              </div>
              {p.description && (
                <div className="text-xs mt-1 line-clamp-2" style={{ color: "var(--text-secondary)" }}>{p.description}</div>
              )}
              <div className="mt-2 flex gap-3 text-xs">
                <button
                  onClick={() => openEdit(p)}
                  className="font-medium transition-colors hover:underline"
                  style={{ color: "var(--brand)" }}
                >
                  Edit
                </button>
                <button
                  onClick={() => remove(p.id)}
                  className="font-medium transition-colors hover:underline text-red-400"
                >
                  Delete
                </button>
              </div>
            </div>
          </div>
        ))}
      </div>

      {/* Modal */}
      {editing && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center p-4"
          style={{ backgroundColor: "rgba(0,0,0,0.7)" }}
          onClick={() => setEditing(null)}
        >
          <div
            className="w-full max-w-lg max-h-[88vh] overflow-y-auto space-y-4 rounded-2xl p-6"
            style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
            onClick={(e) => e.stopPropagation()}
          >
            <h2 className="text-base font-semibold" style={{ color: "var(--text-primary)" }}>
              {editing.id ? "Edit item" : "Add item"}
            </h2>

            {/* Type toggle — product (buy) vs service (book) */}
            <div className="flex gap-2">
              {(["product", "service"] as const).map((k) => (
                <button
                  key={k}
                  onClick={() => setEditing({ ...editing, kind: k })}
                  className="flex-1 rounded-xl px-3 py-2 text-sm font-medium capitalize transition-all"
                  style={
                    (editing.kind ?? "product") === k
                      ? { backgroundColor: "var(--brand)", color: "#fff" }
                      : { backgroundColor: "var(--bg-app)", color: "var(--text-secondary)", border: "1px solid var(--border)" }
                  }
                >
                  {k === "product" ? "🛍️ Product (buy)" : "📅 Service (book)"}
                </button>
              ))}
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <input className={`${inputCls} col-span-2`} style={inputStyle} placeholder="Name *" value={editing.name} onChange={(e) => setEditing({ ...editing, name: e.target.value })} />
              <input className={inputCls} style={inputStyle} placeholder="Price / sale price (e.g. ₹799)" value={editing.price ?? ""} onChange={(e) => setEditing({ ...editing, price: e.target.value })} />
              <input className={inputCls} style={inputStyle} placeholder="Original price / MRP (optional)" value={editing.mrp ?? ""} onChange={(e) => setEditing({ ...editing, mrp: e.target.value })} />
              <input className={inputCls} style={inputStyle} placeholder="Category" value={editing.category ?? ""} onChange={(e) => setEditing({ ...editing, category: e.target.value })} />
              <input className={inputCls} style={inputStyle} inputMode="numeric" placeholder="Stock left (blank = don't track)" value={editing.stock ?? ""} onChange={(e) => setEditing({ ...editing, stock: e.target.value.replace(/[^\d]/g, "") })} />
              <input className={`${inputCls} col-span-2`} style={inputStyle} placeholder="Buy / product URL (optional)" value={editing.buy_url ?? ""} onChange={(e) => setEditing({ ...editing, buy_url: e.target.value })} />
              <textarea
                className={`${inputCls} col-span-2`}
                style={inputStyle}
                rows={2}
                placeholder="Short description (AI uses this to recommend the best-fit item)"
                value={editing.description ?? ""}
                onChange={(e) => setEditing({ ...editing, description: e.target.value })}
              />
              <textarea
                className={`${inputCls} col-span-2`}
                style={inputStyle}
                rows={3}
                placeholder="Product details (shown on the product page — what's included, sizes, materials, how the service works…)"
                value={editing.details ?? ""}
                onChange={(e) => setEditing({ ...editing, details: e.target.value })}
              />
            </div>

            {/* Photos — multiple URLs (the storefront shows them as a gallery). */}
            <div>
              <div className="mb-1.5 flex items-center justify-between">
                <label className="text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Photos</label>
                <button
                  type="button"
                  disabled
                  title="Photo upload is coming soon — paste image URLs for now"
                  className="cursor-not-allowed rounded-lg px-2.5 py-1 text-xs font-medium opacity-50"
                  style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-muted)", border: "1px solid var(--border)" }}
                >
                  ⬆ Upload (soon)
                </button>
              </div>
              <div className="space-y-2">
                {(editing.images ?? []).map((url, i) => (
                  <div key={i} className="flex items-center gap-2">
                    <input
                      className={inputCls}
                      style={inputStyle}
                      placeholder="https://… image URL"
                      value={url}
                      onChange={(e) => {
                        const images = [...(editing.images ?? [])];
                        images[i] = e.target.value;
                        setEditing({ ...editing, images });
                      }}
                    />
                    <button
                      type="button"
                      onClick={() => setEditing({ ...editing, images: (editing.images ?? []).filter((_, idx) => idx !== i) })}
                      className="shrink-0 text-sm text-red-400"
                    >
                      ✕
                    </button>
                  </div>
                ))}
                <button
                  type="button"
                  onClick={() => setEditing({ ...editing, images: [...(editing.images ?? []), ""] })}
                  className="text-xs font-medium"
                  style={{ color: "var(--brand)" }}
                >
                  + Add photo URL
                </button>
                <p className="text-xs" style={{ color: "var(--text-muted)" }}>The first photo is the main thumbnail.</p>
              </div>
            </div>

            {/* Options / variants — e.g. Size or Colour. Each option can override price + stock. */}
            <div>
              <div className="mb-1.5 flex items-center justify-between">
                <label className="text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Options (size, colour…)</label>
              </div>
              {(editing.variants?.options?.length ?? 0) > 0 && (
                <input
                  className={`${inputCls} mb-2`}
                  style={inputStyle}
                  placeholder="Option group name (e.g. Size)"
                  value={editing.variants?.name ?? ""}
                  onChange={(e) => setEditing({ ...editing, variants: { ...(editing.variants ?? {}), name: e.target.value } })}
                />
              )}
              <div className="space-y-2">
                {(editing.variants?.options ?? []).map((o, i) => {
                  const opts = editing.variants?.options ?? [];
                  const set = (patch: Partial<typeof o>) => setEditing({ ...editing, variants: { ...(editing.variants ?? {}), options: opts.map((x, idx) => (idx === i ? { ...x, ...patch } : x)) } });
                  return (
                    <div key={i} className="flex items-center gap-2">
                      <input className={inputCls} style={inputStyle} placeholder="Label (e.g. Large)" value={o.label} onChange={(e) => set({ label: e.target.value })} />
                      <input className={`${inputCls} w-28 shrink-0`} style={inputStyle} placeholder="Price (opt)" value={o.price ?? ""} onChange={(e) => set({ price: e.target.value })} />
                      <input className={`${inputCls} w-20 shrink-0`} style={inputStyle} inputMode="numeric" placeholder="Stock" value={o.stock ?? ""} onChange={(e) => set({ stock: e.target.value.replace(/[^\d]/g, "") })} />
                      <button type="button" onClick={() => setEditing({ ...editing, variants: { ...(editing.variants ?? {}), options: (editing.variants?.options ?? []).filter((_, idx) => idx !== i) } })} className="shrink-0 text-sm text-red-400">✕</button>
                    </div>
                  );
                })}
                <button
                  type="button"
                  onClick={() => setEditing({ ...editing, variants: { name: editing.variants?.name || "Size", options: [...(editing.variants?.options ?? []), { label: "" }] } })}
                  className="text-xs font-medium"
                  style={{ color: "var(--brand)" }}
                >
                  + Add option
                </button>
                <p className="text-xs" style={{ color: "var(--text-muted)" }}>Leave empty for a simple product. Price/stock per option are optional — blank inherits the product&apos;s. The product price shows on cards as the “from” price.</p>
              </div>
            </div>

            <div className="flex justify-end gap-3">
              <button
                onClick={() => setEditing(null)}
                className="rounded-xl px-4 py-2 text-sm font-medium transition-all"
                style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
              >
                Cancel
              </button>
              <button
                onClick={save}
                disabled={!editing.name.trim()}
                className="rounded-xl px-4 py-2 text-sm font-semibold text-white transition-all disabled:opacity-40"
                style={{ backgroundColor: "var(--brand)" }}
              >
                Save
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
