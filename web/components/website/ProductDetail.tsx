"use client";

import { useRef, useState } from "react";
import { api, formatINR, type Product } from "@/lib/api";
import QtyStepper from "@/components/website/QtyStepper";
import { stockInfo } from "@/components/website/stock";

// ProductDetail is a full, page-like product view (not a tiny modal): gallery +
// info + a details section + buy/book actions — like a real e-commerce product
// page. In "editable" mode (the owner viewing their own site in Preview) every
// field is editable inline with helpful placeholders, photos can be added, and
// Save writes back to the shared catalogue — so owners can polish products right
// from the storefront. For public visitors it is read-only.

const inp = "w-full rounded-lg border border-gray-300 px-3 py-2 text-sm text-gray-900 focus:outline-none focus:ring-2 focus:ring-gray-200";

export default function ProductDetail({
  product,
  primary,
  editable,
  related = [],
  onSelect,
  onClose,
  onAdd,
  onBuyNow,
  onSave,
}: {
  product: Product;
  primary: string;
  editable: boolean;
  related?: Product[];
  onSelect?: (p: Product) => void;
  onClose: () => void;
  onAdd: (qty: number) => void;
  onBuyNow: (qty: number) => void;
  onSave: (p: Product) => Promise<void>;
}) {
  const [qty, setQty] = useState(1);
  const [editing, setEditing] = useState(false);
  const [saving, setSaving] = useState(false);
  const [draft, setDraft] = useState<Product>(product);
  const [active, setActive] = useState(0);
  const fileRef = useRef<HTMLInputElement>(null);
  const [uploading, setUploading] = useState(false);

  const onUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const f = e.target.files?.[0];
    e.target.value = "";
    if (!f) return;
    setUploading(true);
    try {
      const url = await api.uploadImage(f);
      setDraft((d) => ({ ...d, images: [...(d.images ?? []), url] }));
    } catch (err) {
      alert((err as Error).message);
    } finally {
      setUploading(false);
    }
  };

  const p = editing ? draft : product;
  const isService = p.kind === "service";
  const st = stockInfo(p);
  const gallery = p.images && p.images.length ? p.images : p.image_url ? [p.image_url] : [];

  const save = async () => {
    setSaving(true);
    try {
      const images = (draft.images ?? []).map((u) => u.trim()).filter(Boolean);
      await onSave({ ...draft, images, image_url: images[0] ?? draft.image_url ?? "" });
      setEditing(false);
    } catch (e) {
      alert((e as Error).message);
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="fixed inset-0 z-40 overflow-y-auto bg-white">
      {/* Top bar */}
      <div className="sticky top-0 z-10 flex items-center justify-between border-b border-gray-100 bg-white/90 px-5 py-3 backdrop-blur">
        <button onClick={onClose} className="text-sm font-medium text-gray-600">← Back to store</button>
        {editable && !editing && (
          <button onClick={() => { setDraft(product); setEditing(true); }} className="rounded-lg px-3 py-1.5 text-sm font-semibold text-white" style={{ backgroundColor: primary }}>
            ✎ Edit details
          </button>
        )}
        {editing && (
          <div className="flex gap-2">
            <button onClick={() => setEditing(false)} className="rounded-lg border px-3 py-1.5 text-sm font-medium text-gray-600">Cancel</button>
            <button onClick={save} disabled={saving} className="rounded-lg px-3 py-1.5 text-sm font-semibold text-white disabled:opacity-50" style={{ backgroundColor: primary }}>
              {saving ? "Saving…" : "Save changes"}
            </button>
          </div>
        )}
      </div>

      <div className="mx-auto max-w-5xl px-5 py-8">
        <div className="grid gap-8 md:grid-cols-2">
          {/* Gallery */}
          <div>
            {gallery[active] ? (
              // eslint-disable-next-line @next/next/no-img-element
              <img src={gallery[active]} alt={p.name} className="aspect-square w-full rounded-2xl object-cover" />
            ) : (
              <div className="grid aspect-square w-full place-items-center rounded-2xl bg-gray-100 text-gray-400">
                {editing ? "Add a photo URL below" : "No image"}
              </div>
            )}
            {gallery.length > 1 && (
              <div className="mt-3 flex gap-2 overflow-x-auto">
                {gallery.map((g, i) => (
                  // eslint-disable-next-line @next/next/no-img-element
                  <img key={i} src={g} alt="" onClick={() => setActive(i)} className="h-16 w-16 shrink-0 cursor-pointer rounded-lg object-cover" style={i === active ? { boxShadow: `0 0 0 2px ${primary}` } : { opacity: 0.7 }} />
                ))}
              </div>
            )}
            {/* Edit: manage photos */}
            {editing && (
              <div className="mt-4 space-y-2 rounded-xl border border-gray-200 p-3">
                <div className="flex items-center justify-between">
                  <span className="text-xs font-semibold uppercase tracking-wide text-gray-500">Photos</span>
                  <button onClick={() => fileRef.current?.click()} disabled={uploading} className="rounded-md border px-2 py-1 text-xs text-gray-600 disabled:opacity-50">
                    {uploading ? "Uploading…" : "⬆ Upload"}
                  </button>
                  <input ref={fileRef} type="file" accept="image/jpeg,image/png,image/webp" onChange={onUpload} className="hidden" />
                </div>
                {(draft.images ?? []).map((url, i) => (
                  <div key={i} className="flex items-center gap-2">
                    <input className={inp} placeholder="https://… image URL" value={url} onChange={(e) => {
                      const images = [...(draft.images ?? [])]; images[i] = e.target.value; setDraft({ ...draft, images });
                    }} />
                    <button onClick={() => setDraft({ ...draft, images: (draft.images ?? []).filter((_, idx) => idx !== i) })} className="shrink-0 text-sm text-red-400">✕</button>
                  </div>
                ))}
                <button onClick={() => setDraft({ ...draft, images: [...(draft.images ?? []), ""] })} className="text-xs font-medium" style={{ color: primary }}>+ Add photo URL</button>
              </div>
            )}
          </div>

          {/* Info */}
          <div>
            {editing ? (
              <div className="space-y-3">
                <Labeled label="Product name"><input className={inp} value={draft.name} onChange={(e) => setDraft({ ...draft, name: e.target.value })} /></Labeled>
                <div className="grid grid-cols-2 gap-3">
                  <Labeled label="Price"><input className={inp} placeholder="₹1,799" value={draft.price ?? ""} onChange={(e) => setDraft({ ...draft, price: e.target.value })} /></Labeled>
                  <Labeled label="Category"><input className={inp} placeholder="e.g. Sarees" value={draft.category ?? ""} onChange={(e) => setDraft({ ...draft, category: e.target.value })} /></Labeled>
                </div>
                <Labeled label="Type">
                  <div className="flex gap-2">
                    {(["product", "service"] as const).map((k) => (
                      <button key={k} onClick={() => setDraft({ ...draft, kind: k })} className="flex-1 rounded-lg border px-3 py-2 text-sm font-medium capitalize" style={(draft.kind ?? "product") === k ? { backgroundColor: primary, color: "#fff", borderColor: primary } : { color: "#374151" }}>
                        {k === "product" ? "Product (buy)" : "Service (book)"}
                      </button>
                    ))}
                  </div>
                </Labeled>
                <Labeled label="Short description"><textarea rows={3} className={inp} placeholder="A short line customers see first — what it is and why they'll love it." value={draft.description ?? ""} onChange={(e) => setDraft({ ...draft, description: e.target.value })} /></Labeled>
                <Labeled label="Product details"><textarea rows={5} className={inp} placeholder="The full details — what's included, sizes, materials, care, how the service works, timing, etc." value={draft.details ?? ""} onChange={(e) => setDraft({ ...draft, details: e.target.value })} /></Labeled>
              </div>
            ) : (
              <>
                {p.category && <div className="text-sm font-medium uppercase tracking-wide text-gray-400">{p.category}</div>}
                <h1 className="mt-1 text-3xl font-extrabold text-gray-900">{p.name}</h1>
                {p.price && <div className="mt-3 text-2xl font-extrabold" style={{ color: primary }}>{p.price}</div>}
                {st.soldOut ? (
                  <div className="mt-3 inline-block rounded-md bg-gray-100 px-2.5 py-1 text-sm font-bold uppercase tracking-wide text-gray-500">Sold out</div>
                ) : st.low ? (
                  <div className="mt-3 text-sm font-bold text-amber-600">Only {st.count} left — order soon</div>
                ) : null}
                <p className="mt-4 text-base leading-relaxed text-gray-600">
                  {p.description || (editable ? <span className="italic text-gray-400">Add a short description so customers know what this is — tap “Edit details”.</span> : "")}
                </p>

                {/* Actions */}
                {!isService && !st.soldOut && (
                  <div className="mt-6 flex items-center gap-3">
                    <span className="text-sm font-medium text-gray-500">Quantity</span>
                    <QtyStepper value={qty} onChange={setQty} primary={primary} min={1} max={st.tracked ? st.count : undefined} />
                  </div>
                )}
                <div className="mt-5 flex flex-wrap gap-3">
                  {st.soldOut ? (
                    <button disabled className="cursor-not-allowed rounded-xl bg-gray-200 px-8 py-3.5 text-sm font-semibold text-gray-500">Sold out</button>
                  ) : isService ? (
                    <button onClick={() => onBuyNow(1)} className="rounded-xl px-8 py-3.5 text-sm font-semibold text-white" style={{ backgroundColor: primary }}>Book now</button>
                  ) : (
                    <>
                      <button onClick={() => onAdd(qty)} className="rounded-xl border px-6 py-3.5 text-sm font-semibold" style={{ color: primary, borderColor: primary }}>Add to cart</button>
                      <button onClick={() => onBuyNow(qty)} className="rounded-xl px-8 py-3.5 text-sm font-semibold text-white" style={{ backgroundColor: primary }}>Order now</button>
                    </>
                  )}
                </div>
                {/* Trust row — reassurance under the buy action. */}
                <div className="mt-6 flex flex-wrap gap-x-5 gap-y-2 border-t border-gray-100 pt-5 text-xs text-gray-500">
                  <span>🔒 Secure checkout</span>
                  <span>💬 WhatsApp support</span>
                  <span>{isService ? "📅 Easy booking" : "🚚 Fast delivery"}</span>
                </div>
              </>
            )}
          </div>
        </div>

        {/* Details section (read mode) */}
        {!editing && (
          <div className="mt-12 border-t border-gray-100 pt-8">
            <h2 className="text-lg font-bold text-gray-900">Product details</h2>
            <p className="mt-3 whitespace-pre-line text-sm leading-relaxed text-gray-600">
              {p.details || (editable
                ? <span className="italic text-gray-400">No details yet — tap “Edit details” to add highlights, sizes, materials, or how your service works.</span>
                : "More details coming soon.")}
            </p>
          </div>
        )}

        {/* You may also like — related products (same category first). */}
        {!editing && related.length > 0 && onSelect && (
          <div className="mt-12 border-t border-gray-100 pt-8">
            <h2 className="text-lg font-bold text-gray-900">You may also like</h2>
            <div className="mt-5 grid grid-cols-2 gap-4 sm:grid-cols-4">
              {related.map((r) => (
                <RelatedCard key={r.id} p={r} primary={primary} onClick={() => onSelect(r)} />
              ))}
            </div>
          </div>
        )}
      </div>

      {/* Sticky buy bar on mobile — the CTA stays reachable on long product pages. */}
      {!editing && (
        <div className="sticky bottom-0 z-10 flex items-center justify-between gap-3 border-t border-gray-100 bg-white/95 px-5 py-3 backdrop-blur sm:hidden">
          <div className="min-w-0">
            <div className="truncate text-xs text-gray-500">{p.name}</div>
            {p.price && <div className="text-base font-bold" style={{ color: primary }}>{p.price}</div>}
          </div>
          {st.soldOut ? (
            <button disabled className="shrink-0 cursor-not-allowed rounded-xl bg-gray-200 px-6 py-3 text-sm font-semibold text-gray-500">Sold out</button>
          ) : (
            <button
              onClick={() => (isService ? onBuyNow(1) : onBuyNow(qty))}
              className="shrink-0 rounded-xl px-6 py-3 text-sm font-semibold text-white"
              style={{ backgroundColor: primary }}
            >
              {isService ? "Book now" : "Order now"}
            </button>
          )}
        </div>
      )}
    </div>
  );
}

// RelatedCard — a compact, clickable product tile for the "You may also like" row.
// Self-contained (no template style needed) so it stays consistent across templates,
// while still surfacing the sale/MRP discount like the main grid cards do.
function RelatedCard({ p, primary, onClick }: { p: Product; primary: string; onClick: () => void }) {
  const num = (s?: string) => {
    const m = (s || "").replace(/,/g, "").match(/[\d.]+/);
    return m ? parseFloat(m[0]) : 0;
  };
  const price = num(p.price);
  const mrp = num(p.mrp);
  const pct = mrp > price && price > 0 ? Math.round((1 - price / mrp) * 100) : 0;
  return (
    <div onClick={onClick} className="group cursor-pointer">
      <div className="relative overflow-hidden rounded-xl border border-gray-100">
        {p.image_url ? (
          // eslint-disable-next-line @next/next/no-img-element
          <img src={p.image_url} alt={p.name} className="aspect-square w-full object-cover transition-transform duration-300 group-hover:scale-105" />
        ) : (
          <div className="grid aspect-square w-full place-items-center bg-gray-100 text-xs text-gray-400">{p.name}</div>
        )}
        {pct > 0 && (
          <span className="absolute left-2 top-2 rounded-md bg-emerald-600 px-1.5 py-0.5 text-[10px] font-bold text-white shadow-sm">{pct}% OFF</span>
        )}
      </div>
      <h3 className="mt-2 truncate text-sm font-semibold text-gray-900">{p.name}</h3>
      {p.price && (
        <div className="text-sm">
          <span className="font-bold" style={{ color: primary }}>{p.price}</span>
          {pct > 0 && <span className="ml-1.5 text-xs text-gray-400 line-through">{p.mrp}</span>}
        </div>
      )}
    </div>
  );
}

function Labeled({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div>
      <label className="mb-1 block text-xs font-semibold uppercase tracking-wide text-gray-500">{label}</label>
      {children}
    </div>
  );
}
