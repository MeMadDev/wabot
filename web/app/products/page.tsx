"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { api, type Category, type Product } from "@/lib/api";
import { formatPrice } from "@/lib/money";
import ModalSheet from "@/components/ModalSheet";
import Alert from "@/components/Alert";
import ImportModal from "@/components/import/ImportModal";
import ScanModal from "@/components/scan/ScanModal";
import { CategoryField, inputCls, inputStyle } from "@/components/products/CategoryField";
import WatchHowChip from "@/components/onboarding/WatchHowChip";
import OverflowMenu from "@/components/OverflowMenu";
import { useVertical } from "@/components/VerticalProvider";
import PageHeader from "@/components/PageHeader";
import { PET_PAGE_WIDTH } from "@/lib/pets";

const UNCATEGORIZED = "Uncategorized";

// Mirrors the server rule (httpapi.validImageURL): an absolute http(s) link.
function isImageURL(s: string): boolean {
  try {
    const u = new URL(s);
    return (u.protocol === "https:" || u.protocol === "http:") && !!u.host;
  } catch {
    return false;
  }
}

function blank(): Product {
  return { name: "", price: "", image_url: "", buy_url: "", category: "", description: "", ai_notes: "", active: true, kind: "product", images: [] };
}

/** Price units a pet shop picks from (the bot quotes them after the price). */
const PET_UNITS = ["per kg", "per bag", "per pack", "per piece", "per visit", "per session"];
/** Pet mode pages share one width (Today, Customers & pets, Reminders). */

export default function Products() {
  const { isPet } = useVertical();
  const [products, setProducts] = useState<Product[] | null>(null);
  const [cats, setCats] = useState<Category[]>([]);
  const [editing, setEditing] = useState<Product | null>(null);
  const [managing, setManaging] = useState(false);
  const [importing, setImporting] = useState(false);
  const [scanning, setScanning] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [uploading, setUploading] = useState(false);
  const [photoError, setPhotoError] = useState<string | null>(null);
  const fileRef = useRef<HTMLInputElement>(null);

  // Phone photo → /api/uploads (JPEG/PNG ≤5 MB, type-sniffed + re-encoded server-side,
  // stored in Supabase Storage) → appended to the gallery as a public URL.
  const onUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const f = e.target.files?.[0];
    e.target.value = "";
    if (!f) return;
    setUploading(true);
    setPhotoError(null);
    try {
      const url = await api.uploadImage(f);
      setEditing((ed) => (ed ? { ...ed, images: [...(ed.images ?? []).filter((u) => u.trim()), url] } : ed));
    } catch (err) {
      setPhotoError((err as Error).message);
    } finally {
      setUploading(false);
    }
  };

  const load = () =>
    api.listCatalogue()
      .then((ps) => { setProducts(ps); setError(null); })
      .catch(() => setError("Couldn't load your products."));
  const loadCats = () => api.listCategories().then(setCats).catch(() => {});

  useEffect(() => {
    load();
    loadCats();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const save = async () => {
    if (!editing || !editing.name.trim()) return;
    // The first gallery image is the primary thumbnail (used by WhatsApp cards).
    const images = (editing.images ?? []).map((u) => u.trim()).filter(Boolean);
    const bad = images.find((u) => !isImageURL(u));
    if (bad) {
      setPhotoError(`"${bad}" isn't a photo link — it must start with https://`);
      return;
    }
    // image_url always follows the gallery: removing every photo clears it too.
    const payload: Product = { ...editing, images, image_url: images[0] ?? "" };
    try {
      await api.saveCatalogueProduct(payload);
      setEditing(null);
      load();
    } catch (e) {
      const err = e as Error & { code?: string };
      if (err.code === "invalid_image_url") setPhotoError(err.message);
      else alert(err.message);
    }
  };

  // Seed the gallery from the legacy single image_url when opening an older item.
  const openEdit = (p: Product) => {
    const images = p.images && p.images.length ? p.images : p.image_url ? [p.image_url] : [];
    setEditing({ ...p, kind: p.kind ?? "product", images });
    setPhotoError(null);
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

  // Categories are the top organizing layer. The picker offers the managed list
  // (table order) plus any names still only present on products (legacy), so
  // nothing is lost. Order = managed categories first, then extras alphabetical.
  const categories = useMemo(() => {
    const ordered = cats.map((c) => c.name);
    const known = new Set(ordered.map((n) => n.toLowerCase()));
    const extras = new Set<string>();
    (products ?? []).forEach((p) => {
      const c = (p.category || "").trim();
      if (c && !known.has(c.toLowerCase())) extras.add(c);
    });
    return [...ordered, ...Array.from(extras).sort((a, b) => a.localeCompare(b))];
  }, [cats, products]);

  // Group products under categories in the owner's order; show managed categories
  // even when empty (count 0) so the owner can see them; Uncategorized last.
  const grouped = useMemo(() => {
    const map = new Map<string, Product[]>();
    categories.forEach((c) => map.set(c, [])); // seed (keeps order + empties)
    const uncategorized: Product[] = [];
    (products ?? []).forEach((p) => {
      const c = (p.category || "").trim();
      if (!c) { uncategorized.push(p); return; }
      const key = categories.find((k) => k.toLowerCase() === c.toLowerCase()) ?? c;
      if (!map.has(key)) map.set(key, []);
      map.get(key)!.push(p);
    });
    const out = Array.from(map.entries()).map(([category, items]) => ({ category, items }));
    if (uncategorized.length) out.push({ category: UNCATEGORIZED, items: uncategorized });
    return out;
  }, [categories, products]);

  return (
    <div className={`p-4 sm:p-6 lg:p-8 ${isPet ? PET_PAGE_WIDTH : "max-w-5xl"} mx-auto animate-fade-up space-y-6`}>
      {/* Header */}
      <PageHeader
        eyebrow={isPet ? "Shop" : "Catalogue"}
        title="Products"
        actions={
        <>
          <WatchHowChip step="products" className="self-center" />
          <button
            onClick={() => setImporting(true)}
            className="hidden min-h-11 rounded-xl px-4 py-2.5 text-sm font-semibold transition-all sm:inline-block"
            style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
          >
            Import products
          </button>
          <button
            onClick={() => setScanning(true)}
            className="hidden min-h-11 rounded-xl px-4 py-2.5 text-sm font-semibold transition-all sm:inline-block"
            style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
          >
            Scan a price list
          </button>
          <button
            onClick={() => setManaging(true)}
            className="hidden min-h-11 rounded-xl px-4 py-2.5 text-sm font-semibold transition-all sm:inline-block"
            style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
          >
            Categories
          </button>
          {/* Phone: one "More" menu instead of three wrapping buttons. */}
          <OverflowMenu
            className="sm:hidden"
            align="left"
            label="More product actions"
            trigger={<span className="text-sm font-semibold">More ▾</span>}
            triggerClassName="min-h-11 rounded-xl px-4 transition-all"
            triggerStyle={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
            items={[
              { label: "Import products", onClick: () => setImporting(true) },
              { label: "Scan a price list", onClick: () => setScanning(true) },
              { label: "Categories", onClick: () => setManaging(true) },
            ]}
          />
          <button
            onClick={() => setEditing(blank())}
            className="min-h-11 rounded-xl px-4 py-2.5 text-sm font-semibold text-white transition-all hover:opacity-90"
            style={{ backgroundColor: "var(--brand)" }}
          >
            + Add product
          </button>
        </>
        }
      />

      {/* "Add once, sell everywhere" callout */}
      <div
        className="flex items-start gap-3 rounded-2xl px-4 py-3.5"
        style={{ backgroundColor: "var(--brand-soft)", border: "1px solid var(--border)" }}
      >
        <span className="text-lg shrink-0">🛍️</span>
        <p className="text-sm leading-relaxed" style={{ color: "var(--text-secondary)" }}>
          <span className="font-semibold" style={{ color: "var(--text-primary)" }}>Add once, sell everywhere.</span>{" "}
          {isPet ? (
            <>
              Every product here is on your counter bill and in your{" "}
              <span style={{ color: "var(--brand)" }}>WhatsApp replies</span>, with its exact price. The AI never
              invents prices.
            </>
          ) : (
            <>
              This is your catalogue. Every product here powers your{" "}
              <span style={{ color: "var(--brand)" }}>WhatsApp AI</span> (as tappable cards with exact
              prices) — no retyping. The AI never invents prices.
            </>
          )}
        </p>
      </div>

      {error && <Alert variant="error" title={error} action={{ label: "Try again", onClick: () => { setError(null); load(); loadCats(); } }}>Check your internet and try again.</Alert>}

      {products && products.length === 0 && !editing && (
        <div
          className="rounded-2xl p-5 sm:p-8"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
          <div className="text-center">
            <h2 className="text-base font-bold" style={{ color: "var(--text-primary)" }}>Add your first products</h2>
            <p className="mt-1 text-sm" style={{ color: "var(--text-muted)" }}>
              Pick whichever is easiest — everything lands in this one catalogue.
            </p>
          </div>
          <div className={`mt-5 grid grid-cols-1 gap-3 ${isPet ? "sm:grid-cols-2" : "sm:grid-cols-3"}`}>
            <EmptyOptionCard
              icon="📷"
              title="Scan a price list"
              desc={isPet ? "Snap a photo of your price list or a supplier bill; we read the items and prices." : "Snap a photo of your menu or rate card; we read the items and prices."}
              onClick={() => setScanning(true)}
            />
            <EmptyOptionCard
              icon="📄"
              title="Upload a spreadsheet"
              desc={isPet ? "A CSV of your items and prices, e.g. exported from your billing software." : "A Shopify or any product export works."}
              onClick={() => setImporting(true)}
            />
            {!isPet && (
              <EmptyOptionCard
                icon="🔗"
                title="Import from a link"
                desc="Paste your store URL; we read your public catalogue."
                onClick={() => setImporting(true)}
              />
            )}
          </div>
          <p className="mt-4 text-center">
            <button
              onClick={() => setEditing(blank())}
              className="min-h-11 text-sm font-medium transition-colors hover:underline"
              style={{ color: "var(--brand)" }}
            >
              …or add your first product by hand
            </button>
          </p>
        </div>
      )}

      {products !== null && (
        <div className="space-y-8">
          {grouped.map((g) => (
            <div key={g.category}>
              {/* Category = the top organizing layer; products map under it. */}
              <div className="mb-3 flex items-center gap-2">
                <h2 className="text-sm font-bold uppercase tracking-wider" style={{ color: g.category === UNCATEGORIZED ? "var(--text-muted)" : "var(--text-primary)" }}>
                  {g.category}
                </h2>
                <span className="rounded-full px-2 py-0.5 text-[11px] font-semibold" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-muted)" }}>
                  {g.items.length}
                </span>
              </div>
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                {g.items.map((p) => (
            <div
              key={p.id}
              className="flex min-w-0 gap-3 rounded-2xl p-3 transition-all"
              style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
            >
              <ProductThumb src={p.image_url} alt={p.name} />
              <div className="min-w-0 flex-1">
                <div className="flex min-w-0 items-center justify-between gap-2">
                  <span className="min-w-0 truncate text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{p.name}</span>
                  <span className="text-sm font-medium shrink-0 whitespace-nowrap" style={{ color: isPet ? "var(--text-primary)" : "var(--emerald)" }}>{formatPrice(p.price)}</span>
                </div>
                <div className="mt-0.5 flex items-center gap-2 text-xs" style={{ color: "var(--text-muted)" }}>
                  <span
                    className="rounded-full px-1.5 py-0.5 text-[10px] font-semibold"
                    style={
                      p.kind === "service"
                        ? isPet
                          ? { backgroundColor: "var(--brand-soft)", color: "var(--brand)" }
                          : { backgroundColor: "rgba(139,92,246,0.15)", color: "#a78bfa" }
                        : { backgroundColor: "var(--bg-hover)", color: "var(--text-muted)" }
                    }
                  >
                    {p.kind === "service" ? "Service" : "Product"}
                  </span>
                </div>
                {p.description && (
                  <div className="text-xs mt-1 line-clamp-2" style={{ color: "var(--text-secondary)" }}>{p.description}</div>
                )}
                {/* 44px tap targets at every width (the text keeps its compact look). */}
                <div className="-ml-3 mt-1 flex text-xs sm:text-sm">
                  <button
                    onClick={() => openEdit(p)}
                    aria-label={`Edit ${p.name}`}
                    className="inline-flex min-h-11 min-w-11 items-center justify-center rounded-lg px-3 font-medium transition-colors hover:bg-(--bg-hover)"
                    style={{ color: "var(--brand)" }}
                  >
                    Edit
                  </button>
                  <button
                    onClick={() => remove(p.id)}
                    aria-label={`Delete ${p.name}`}
                    className="inline-flex min-h-11 min-w-11 items-center justify-center rounded-lg px-3 font-medium transition-colors hover:bg-(--bg-hover)"
                    style={{ color: "var(--danger)" }}
                  >
                    Delete
                  </button>
                </div>
              </div>
            </div>
                ))}
              </div>
            </div>
          ))}
        </div>
      )}

      {/* Modal */}
      {editing && (
        <ModalSheet
          title={editing.id ? "Edit item" : "Add item"}
          onClose={() => setEditing(null)}
          size="lg"
          bodyClassName="space-y-4 px-5 py-4"
          footer={
            <>
              <button onClick={() => setEditing(null)} className="btn btn-secondary">Cancel</button>
              <button onClick={save} disabled={!editing.name.trim()} className="btn btn-primary">Save</button>
            </>
          }
        >

            {/* Type toggle — product (buy) vs service (book) */}
            <div className="flex gap-2">
              {(["product", "service"] as const).map((k) => (
                <button
                  key={k}
                  onClick={() => setEditing({ ...editing, kind: k })}
                  className="min-h-11 flex-1 rounded-xl px-3 py-2 text-sm font-medium capitalize transition-all"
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
              <FormField label="Name *" htmlFor="p-name" className="sm:col-span-2">
                <input id="p-name" className={inputCls} style={inputStyle} value={editing.name} onChange={(e) => setEditing({ ...editing, name: e.target.value })} />
              </FormField>
              <FormField label="Price / sale price" htmlFor="p-price">
                <input id="p-price" className={inputCls} style={inputStyle} placeholder="e.g. ₹799" value={editing.price ?? ""} onChange={(e) => setEditing({ ...editing, price: e.target.value })} />
              </FormField>
              <FormField label="Original price / MRP (optional)" htmlFor="p-mrp">
                <input id="p-mrp" className={inputCls} style={inputStyle} value={editing.mrp ?? ""} onChange={(e) => setEditing({ ...editing, mrp: e.target.value })} />
              </FormField>
              {/* Optional pricing unit the bot quotes after the price ("₹3,499 per night"). */}
              <FormField label="Price unit (optional)" htmlFor="p-unit" className="sm:col-span-2">
                <input id="p-unit" className={inputCls} style={inputStyle} list="product-units" maxLength={30} placeholder={isPet ? "e.g. per kg, per bag, per visit" : "e.g. per night, per kg, per hour"} value={editing.unit ?? ""} onChange={(e) => setEditing({ ...editing, unit: e.target.value })} />
              </FormField>
              <datalist id="product-units">{(isPet ? PET_UNITS : ["per night", "per person", "per hour", "per session", "per kg", "per piece", "per month", "per plate"]).map((u) => <option key={u} value={u} />)}</datalist>
              <FormField label="Category">
                <CategoryField value={editing.category ?? ""} categories={categories} onChange={(v) => setEditing({ ...editing, category: v })} />
              </FormField>
              <FormField label="Stock" htmlFor="p-stock">
                <input id="p-stock" className={inputCls} style={inputStyle} inputMode="numeric" placeholder="Blank = don't track" value={editing.stock ?? ""} onChange={(e) => setEditing({ ...editing, stock: e.target.value.replace(/[^\d]/g, "") })} />
              </FormField>
              {!isPet && (
                <FormField label="Buy / product URL (optional)" htmlFor="p-url" className="sm:col-span-2">
                  <input id="p-url" className={inputCls} style={inputStyle} placeholder="https://…" value={editing.buy_url ?? ""} onChange={(e) => setEditing({ ...editing, buy_url: e.target.value })} />
                </FormField>
              )}
              <FormField label="Short description" hint="Shown on the WhatsApp card & your website" htmlFor="p-desc" className="sm:col-span-2">
                <textarea
                  id="p-desc"
                  className={inputCls}
                  style={inputStyle}
                  rows={2}
                  value={editing.description ?? ""}
                  onChange={(e) => setEditing({ ...editing, description: e.target.value })}
                />
              </FormField>
              <FormField label="Product details" hint="Shown on the product page — what's included, sizes, materials, how the service works" htmlFor="p-details" className="sm:col-span-2">
                <textarea
                  id="p-details"
                  className={inputCls}
                  style={inputStyle}
                  rows={3}
                  value={editing.details ?? ""}
                  onChange={(e) => setEditing({ ...editing, details: e.target.value })}
                />
              </FormField>

              {/* Private AI-only knowledge — feeds the assistant's prompt, never sent to
                  customers or shown on the website (WhatsApp pillar A2). Fenced off below a
                  divider; INFO/blue family reads in both themes. */}
              <div className="sm:col-span-2 border-t pt-4" style={{ borderColor: "var(--border)" }}>
                <p className="mb-2 text-[11px] font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>
                  Private — for your assistant only
                </p>
                <div className="rounded-2xl p-3.5" style={{ background: "var(--info-soft)", border: "1px solid var(--info-border)" }}>
                  <label className="block text-sm font-semibold" style={{ color: "var(--text-primary)" }}>
                    🔒 AI knowledge
                  </label>
                  <p className="mt-1 text-xs leading-relaxed" style={{ color: "var(--text-secondary)" }}>
                    Only your assistant reads this to answer customer questions.{" "}
                    <span className="font-semibold" style={{ color: "var(--text-primary)" }}>{isPet ? "Never shown to customers." : "Never shown to customers or on your website."}</span>
                  </p>
                  <textarea
                    className={`${inputCls} mt-2.5`}
                    style={inputStyle}
                    rows={4}
                    placeholder="e.g. Handloom cotton, hand-block printed in Jaipur. Runs small — suggest sizing up. Hand-wash only. Restocks every 2 weeks. Owner's summer bestseller."
                    value={editing.ai_notes ?? ""}
                    onChange={(e) => setEditing({ ...editing, ai_notes: e.target.value })}
                  />
                  {(editing.ai_notes ?? "").length >= 400 && (
                    <div className="mt-1 text-right text-[11px]" style={{ color: "var(--text-muted)" }}>
                      {(editing.ai_notes ?? "").length} / 600
                    </div>
                  )}
                </div>
              </div>
            </div>

            {/* Photos — multiple URLs (the storefront shows them as a gallery). */}
            <div>
              <div className="mb-1.5 flex items-center justify-between">
                <label className="text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Photos</label>
                <input ref={fileRef} type="file" accept="image/jpeg,image/png" className="hidden" onChange={onUpload} />
                <button
                  type="button"
                  onClick={() => fileRef.current?.click()}
                  disabled={uploading}
                  title="Upload a JPEG or PNG photo (up to 5 MB)"
                  className="min-h-11 rounded-lg px-3 py-1 text-xs font-medium disabled:opacity-50 sm:min-h-9"
                  style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
                >
                  {uploading ? "Uploading…" : "⬆ Upload photo"}
                </button>
              </div>
              <div className="space-y-2">
                {(editing.images ?? []).map((url, i) => {
                  const invalid = url.trim() !== "" && !isImageURL(url.trim());
                  return (
                  <div key={i} className="flex items-center gap-2">
                    {url.trim() && !invalid && (
                      // eslint-disable-next-line @next/next/no-img-element
                      <img src={url.trim()} alt="" className="h-10 w-10 shrink-0 rounded-lg object-cover" />
                    )}
                    <input
                      className={inputCls}
                      style={{ ...inputStyle, ...(invalid ? { borderColor: "var(--danger)" } : {}) }}
                      placeholder="https://… image URL"
                      aria-invalid={invalid}
                      value={url}
                      onChange={(e) => {
                        const images = [...(editing.images ?? [])];
                        images[i] = e.target.value;
                        setEditing({ ...editing, images });
                        setPhotoError(null);
                      }}
                    />
                    <button
                      type="button"
                      onClick={() => setEditing({ ...editing, images: (editing.images ?? []).filter((_, idx) => idx !== i) })}
                      aria-label="Remove photo"
                      className="-mx-2 grid h-11 w-11 shrink-0 place-items-center text-sm"
                      style={{ color: "var(--danger)" }}
                    >
                      ✕
                    </button>
                  </div>
                  );
                })}
                {photoError && (
                  <p role="alert" className="text-xs text-red-400">{photoError}</p>
                )}
                {!photoError && (editing.images ?? []).some((u) => u.trim() && !isImageURL(u.trim())) && (
                  <p className="text-xs text-red-400">A photo link must start with https://</p>
                )}
                <button
                  type="button"
                  onClick={() => setEditing({ ...editing, images: [...(editing.images ?? []), ""] })}
                  className="min-h-11 text-xs font-medium"
                  style={{ color: "var(--brand)" }}
                >
                  + Add photo URL
                </button>
                <p className="text-xs" style={{ color: "var(--text-muted)" }}>The first photo is the main thumbnail.</p>
              </div>
            </div>
        </ModalSheet>
      )}

      {/* Manage categories */}
      {managing && (
        <ModalSheet title="Categories" onClose={() => setManaging(false)}>
          <CategoryManager cats={cats} onChanged={() => { loadCats(); load(); }} />
        </ModalSheet>
      )}

      {/* Import — "bring your store with you" (reused from the website wizard) */}
      {importing && (
        <ImportModal
          context="products"
          onClose={() => setImporting(false)}
          onImported={() => { load(); loadCats(); }}
        />
      )}

      {/* Scan a price list — photo/PDF → extracted products (wa-launch #4) */}
      {scanning && (
        <ScanModal
          onClose={() => setScanning(false)}
          onAdded={() => { load(); loadCats(); }}
        />
      )}
    </div>
  );
}

// The product's photo, or the "No photo" tile when it has none or the image fails to
// load (a broken URL never shows its alt text spilling out of the tile).
function ProductThumb({ src, alt }: { src?: string; alt: string }) {
  const [broken, setBroken] = useState(false);
  useEffect(() => setBroken(false), [src]);
  if (src && !broken) {
    // eslint-disable-next-line @next/next/no-img-element
    return <img src={src} alt={alt} onError={() => setBroken(true)} className="h-16 w-16 shrink-0 overflow-hidden rounded-xl object-cover" />;
  }
  return (
    <div
      className="grid h-16 w-16 place-items-center rounded-xl shrink-0"
      style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-muted)" }}
      aria-label="No photo"
      role="img"
    >
      <svg className="h-6 w-6" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={1.6} aria-hidden>
        <rect x="3" y="4" width="18" height="16" rx="2.5" />
        <circle cx="9" cy="10" r="1.75" />
        <path strokeLinecap="round" strokeLinejoin="round" d="m4 18 5-5 3.5 3.5L15 14l5 5" />
      </svg>
    </div>
  );
}

// FormField — a visible label above its control (placeholders stay examples only).
function FormField({ label, hint, htmlFor, className = "", children }: { label: string; hint?: string; htmlFor?: string; className?: string; children: React.ReactNode }) {
  return (
    <div className={className}>
      <label htmlFor={htmlFor} className="mb-1 block text-[11px] font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>{label}</label>
      {children}
      {hint && <p className="mt-1 text-[11px]" style={{ color: "var(--text-muted)" }}>{hint}</p>}
    </div>
  );
}

// EmptyOptionCard — one of the three "add your first products" paths. Whole card
// clickable; reuses the .action-card hover (accent border + lift via --card-accent).
function EmptyOptionCard({
  icon,
  title,
  desc,
  onClick,
}: {
  icon: string;
  title: string;
  desc: string;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className="action-card flex flex-col items-start gap-3 rounded-2xl p-4 text-left transition-all hover:-translate-y-0.5"
      style={{
        backgroundColor: "var(--bg-app)",
        border: "1px solid var(--border)",
        ["--card-accent" as string]: "var(--brand)",
      }}
    >
      <span
        aria-hidden
        className="grid h-11 w-11 place-items-center rounded-xl text-lg"
        style={{ backgroundColor: "var(--brand-soft)" }}
      >
        {icon}
      </span>
      <span className="min-w-0">
        <span className="block text-sm font-bold" style={{ color: "var(--text-primary)" }}>{title}</span>
        <span className="mt-1 block text-xs leading-relaxed" style={{ color: "var(--text-muted)" }}>{desc}</span>
      </span>
    </button>
  );
}

// CategoryManager — create empty categories, rename (propagates to products),
// reorder (controls storefront order) and delete. Categories are always optional.
function CategoryManager({ cats, onChanged }: { cats: Category[]; onChanged: () => void }) {
  const [list, setList] = useState<Category[]>(cats);
  const [newName, setNewName] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => { setList(cats); }, [cats]);

  const run = async (fn: () => Promise<unknown>) => {
    setBusy(true);
    try { await fn(); onChanged(); }
    catch (e) { alert((e as Error).message); }
    finally { setBusy(false); }
  };
  const add = () => { const n = newName.trim(); if (!n) return; setNewName(""); run(() => api.createCategory(n)); };
  const rename = (id: string, name: string) => run(() => api.renameCategory(id, name));
  const del = (id: string, name: string) => { if (confirm(`Delete category "${name}"? Products in it become uncategorized.`)) run(() => api.deleteCategory(id)); };
  const move = (i: number, dir: -1 | 1) => {
    const j = i + dir;
    if (j < 0 || j >= list.length) return;
    const next = [...list];
    [next[i], next[j]] = [next[j], next[i]];
    setList(next);
    run(() => api.reorderCategories(next.map((c) => c.id)));
  };

  return (
    <div className="space-y-4">
      <p className="text-xs" style={{ color: "var(--text-muted)" }}>
        Optional. Group your products (e.g. Men&apos;s / Women&apos;s, Books / Pens). The order here is the order they are listed in. If you only sell one kind of thing, just skip this — no categories are shown.
      </p>

      <div className="flex gap-2">
        <input className={inputCls} style={inputStyle} placeholder="New category name" value={newName} onChange={(e) => setNewName(e.target.value)} onKeyDown={(e) => { if (e.key === "Enter") add(); }} />
        <button onClick={add} disabled={busy || !newName.trim()} className="btn btn-primary shrink-0">Add</button>
      </div>

      {list.length === 0 ? (
        <p className="py-4 text-center text-sm" style={{ color: "var(--text-muted)" }}>No categories yet.</p>
      ) : (
        <div className="space-y-2">
          {list.map((c, i) => (
            <div key={c.id} className="flex items-center gap-2 rounded-xl p-2" style={{ border: "1px solid var(--border)" }}>
              <div className="flex flex-col shrink-0">
                <button onClick={() => move(i, -1)} disabled={i === 0 || busy} className="grid h-9 w-11 place-items-center text-xs leading-none disabled:opacity-30" style={{ color: "var(--text-muted)" }} aria-label="Move up">▲</button>
                <button onClick={() => move(i, 1)} disabled={i === list.length - 1 || busy} className="grid h-9 w-11 place-items-center text-xs leading-none disabled:opacity-30" style={{ color: "var(--text-muted)" }} aria-label="Move down">▼</button>
              </div>
              <input
                className={`${inputCls} flex-1`}
                style={inputStyle}
                defaultValue={c.name}
                onBlur={(e) => { const v = e.target.value.trim(); if (v && v !== c.name) rename(c.id, v); }}
              />
              <button onClick={() => del(c.id, c.name)} disabled={busy} className="grid h-11 w-11 shrink-0 place-items-center text-sm" style={{ color: "var(--danger)" }} aria-label={`Delete ${c.name}`}>✕</button>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
