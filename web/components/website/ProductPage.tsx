"use client";

import { useEffect, useRef, useState, type ReactNode } from "react";
import Link from "next/link";
import { api, type Product, type ProductRating, type Review, type WebsiteProductTemplate } from "@/lib/api";
import QtyStepper from "@/components/website/QtyStepper";
import Stars from "@/components/website/Stars";
import { stockInfo } from "@/components/website/stock";
import { hasVariants, effectiveProduct } from "@/components/website/variants";
import { waLink } from "@/components/website/sections";

// ProductPage — the S9 in-flow product DETAIL page (WEBSITE_V4_S9_MULTIPAGE_SPEC §2). It
// is NOT an overlay: the store header/footer (StorePageContent) wrap it. Mobile-first —
// a full-bleed swipe gallery + a sticky bottom buy bar; at ≥1280 a 2-col sticky gallery +
// sticky buy box. 0-token (data→DOM). The editor quick-view MODAL (ProductDetail
// variant="modal") is a SEPARATE, unchanged render — this is the public replacement.

const num = (s?: string) => { const m = (s || "").replace(/,/g, "").match(/[\d.]+/); return m ? parseFloat(m[0]) : 0; };
function offPct(p: Product): number {
  const price = num(p.price), mrp = num(p.mrp);
  return mrp > price && price > 0 ? Math.round((1 - price / mrp) * 100) : 0;
}

function usePrefersReducedMotion(): boolean {
  const [reduced, setReduced] = useState(false);
  useEffect(() => {
    if (typeof window === "undefined" || !window.matchMedia) return;
    const mq = window.matchMedia("(prefers-reduced-motion: reduce)");
    setReduced(mq.matches);
    const on = () => setReduced(mq.matches);
    mq.addEventListener?.("change", on);
    return () => mq.removeEventListener?.("change", on);
  }, []);
  return reduced;
}

// TRUST_BADGES maps a product-template trust id → its label + glyph (the closed
// vocabulary the backend validates: secure/whatsapp/delivery/returns/cod).
const TRUST_BADGES: Record<string, { icon: string; label: string }> = {
  secure: { icon: "🔒", label: "Secure checkout" },
  whatsapp: { icon: "💬", label: "WhatsApp support" },
  delivery: { icon: "🚚", label: "Ships across India" },
  returns: { icon: "↩️", label: "Easy returns" },
  cod: { icon: "💵", label: "Cash on Delivery" },
};

// Placeholder — a scheme-tinted box with the product name (never a bare grey box).
function Placeholder({ name, primary, className }: { name: string; primary: string; className?: string }) {
  return (
    <div className={`grid place-items-center px-4 text-center text-sm font-medium ${className ?? ""}`} style={{ backgroundColor: `color-mix(in srgb, ${primary} 8%, #f3f4f6)`, color: "#6b7280" }}>
      {name}
    </div>
  );
}

export default function ProductPage({
  product, related, rating: initialRating, reviews: initialReviews, primary, slug, basePath, productHref,
  waNumber, businessName, template, appendedSections, canReview = true, onAdd, onBuyNow, previewInline = false,
}: {
  product: Product;
  related: Product[];
  rating: ProductRating;
  reviews: Review[];
  primary: string;
  slug: string;
  basePath: string;
  productHref: (p: Product) => string;
  waNumber?: string;
  businessName?: string;
  template: WebsiteProductTemplate;
  appendedSections?: ReactNode;
  canReview?: boolean;
  onAdd: (qty: number, variant?: string) => void;
  onBuyNow: (qty: number, variant?: string) => void;
  // previewInline (editor's inline preview box): drop the position:fixed sticky buy bar +
  // its --ss-bottombar-h side effect, which would escape the small preview into the viewport.
  previewInline?: boolean;
}) {
  const reduced = usePrefersReducedMotion();
  const isService = product.kind === "service";
  const withVariants = hasVariants(product);
  const [qty, setQty] = useState(1);
  // Variant starts UNSELECTED (so the buy guard is meaningful — never silently add a
  // variant the shopper didn't choose). A no-variant product just buys.
  const [variant, setVariant] = useState("");
  const eff = withVariants && variant ? effectiveProduct(product, variant) : product;
  const st = stockInfo(eff);
  const pct = offPct(product);
  const gallery = product.images && product.images.length ? product.images : product.image_url ? [product.image_url] : [];

  // Reviews — seeded from the SSR payload (no client refetch/flash); the form posts live.
  const [reviews, setReviews] = useState<Review[]>(initialReviews);
  const [rating, setRating] = useState<ProductRating>(initialRating);
  const [showForm, setShowForm] = useState(false);
  const [rv, setRv] = useState({ author: "", rating: 5, body: "" });
  const [rvBusy, setRvBusy] = useState(false);
  const [rvErr, setRvErr] = useState<string | null>(null);

  // Variant guard — scroll to + pulse the selector when a variant is required but unset.
  const selectorRef = useRef<HTMLDivElement>(null);
  const [pulse, setPulse] = useState(false);
  const requireVariant = (): boolean => {
    if (withVariants && !variant) {
      selectorRef.current?.scrollIntoView({ behavior: reduced ? "auto" : "smooth", block: "center" });
      setPulse(true);
      setTimeout(() => setPulse(false), 1200);
      return false;
    }
    return true;
  };

  // Sticky bottom buy bar publishes its height to --ss-bottombar-h so the floating
  // WhatsApp FAB lifts above it (z-scale §2). 0 at ≥1280 (display:none → offsetHeight 0).
  const barRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const el = barRef.current;
    if (!el || previewInline) return;
    const setVar = () => document.documentElement.style.setProperty("--ss-bottombar-h", `${el.offsetHeight}px`);
    setVar();
    const ro = typeof ResizeObserver !== "undefined" ? new ResizeObserver(setVar) : null;
    ro?.observe(el);
    window.addEventListener("resize", setVar);
    return () => { ro?.disconnect(); window.removeEventListener("resize", setVar); document.documentElement.style.removeProperty("--ss-bottombar-h"); };
  }, [previewInline]);

  const submitReview = async () => {
    if (!slug || !product.id) return;
    setRvBusy(true); setRvErr(null);
    try {
      const saved = await api.createReview(slug, { product_id: product.id, author: rv.author, rating: rv.rating, body: rv.body });
      const next = [saved, ...reviews];
      setReviews(next);
      setRating({ count: next.length, avg: next.reduce((s, r) => s + r.rating, 0) / next.length });
      setRv({ author: "", rating: 5, body: "" });
      setShowForm(false);
    } catch (e) { setRvErr((e as Error).message); } finally { setRvBusy(false); }
  };

  // add = keep shopping (cart drawer); buy = straight to checkout. Both honour the guard.
  const doAdd = () => { if (requireVariant()) onAdd(qty, variant || undefined); };
  const doBuy = () => { if (requireVariant()) onBuyNow(isService ? 1 : qty, variant || undefined); };

  const waHref = (text: string) => waLink(waNumber, text);
  const orderMsg = `Hi ${businessName || ""}, I'd like to order "${product.name}"${eff.price ? ` (${eff.price})` : ""}.`.replace(/\s+/g, " ").trim();
  const notifyMsg = `Hi ${businessName || ""}, please notify me when "${product.name}" is back in stock.`.replace(/\s+/g, " ").trim();
  const orderWa = waHref(orderMsg);
  const notifyWa = waHref(notifyMsg);

  const share = async () => {
    const url = typeof window !== "undefined" ? window.location.href : "";
    try {
      if (navigator.share) await navigator.share({ title: product.name, url });
      else { await navigator.clipboard.writeText(url); alert("Link copied"); }
    } catch { /* dismissed */ }
  };

  // Trust ids (fallback to the built-in default set when the template carries none).
  const trustIds = (template.trust && template.trust.length ? template.trust : ["secure", "whatsapp", "delivery"]).filter((t) => TRUST_BADGES[t]);

  const cat = (product.category || "").trim();
  const priceRow = (
    <div className="mt-4 flex flex-wrap items-baseline gap-x-3 gap-y-1">
      {eff.price ? (
        <span className="text-3xl font-extrabold tracking-tight" style={{ color: primary }}>{eff.price}</span>
      ) : (
        <span className="text-lg font-semibold text-gray-600">Price on request</span>
      )}
      {pct > 0 && <span className="text-base text-gray-400 line-through">{product.mrp}</span>}
      {pct > 0 && <span className="rounded-md bg-emerald-600 px-1.5 py-0.5 text-xs font-bold text-white">{pct}% OFF</span>}
    </div>
  );

  const variantSelector = withVariants && (
    <div ref={selectorRef} className="mt-5 rounded-xl transition-shadow" style={pulse ? { outline: `2px solid ${primary}`, outlineOffset: 6 } : undefined}>
      <div className="text-sm font-medium text-gray-600">{product.variants?.name || "Options"}{!variant && <span className="ml-1 text-xs font-normal" style={{ color: primary }}>· please select</span>}</div>
      <div className={`mt-2 flex flex-wrap gap-2 ${pulse && !reduced ? "motion-safe:animate-pulse" : ""}`}>
        {product.variants!.options!.map((o) => {
          const oSt = stockInfo(effectiveProduct(product, o.label));
          const on = variant.toLowerCase() === o.label.toLowerCase();
          return (
            <button
              key={o.label}
              onClick={() => setVariant(o.label)}
              disabled={oSt.soldOut}
              className="rounded-lg border px-4 text-sm font-medium transition-colors disabled:cursor-not-allowed disabled:opacity-40"
              style={on ? { minHeight: 44, backgroundColor: primary, borderColor: primary, color: "#fff" } : { minHeight: 44, borderColor: "#d1d5db", color: "#374151" }}
            >
              {o.label}{oSt.soldOut ? " — sold out" : ""}
            </button>
          );
        })}
      </div>
    </div>
  );

  // The buy-box CTA cluster (desktop + tablet in-flow). Sold out → disabled + Notify.
  const ctas = (
    <div className="mt-5 space-y-3">
      {st.soldOut ? (
        <>
          <button disabled className="w-full cursor-not-allowed rounded-xl bg-gray-200 py-3.5 text-sm font-semibold text-gray-500" style={{ minHeight: 48 }}>Sold out</button>
          {notifyWa && <a href={notifyWa} target="_blank" rel="noreferrer" className="flex w-full items-center justify-center rounded-xl border py-3 text-sm font-semibold" style={{ minHeight: 48, borderColor: primary, color: primary }}>🔔 Notify me on WhatsApp</a>}
        </>
      ) : isService ? (
        <>
          <button onClick={doBuy} className="w-full rounded-xl py-3.5 text-sm font-semibold text-white" style={{ minHeight: 48, backgroundColor: primary }}>Book now</button>
          {orderWa && <a href={orderWa} target="_blank" rel="noreferrer" className="flex w-full items-center justify-center rounded-xl border py-3 text-sm font-semibold" style={{ minHeight: 48, borderColor: "#25D366", color: "#128C4B" }}>💬 Enquire on WhatsApp</a>}
        </>
      ) : !eff.price ? (
        orderWa && <a href={orderWa} target="_blank" rel="noreferrer" className="flex w-full items-center justify-center rounded-xl py-3.5 text-sm font-semibold text-white" style={{ minHeight: 48, backgroundColor: "#25D366" }}>💬 Enquire on WhatsApp</a>
      ) : (
        <>
          <div className="flex gap-3">
            <button onClick={doAdd} className="flex-1 rounded-xl border py-3.5 text-sm font-semibold" style={{ minHeight: 48, color: primary, borderColor: primary }}>Add to cart</button>
            <button onClick={doBuy} className="flex-1 rounded-xl py-3.5 text-sm font-semibold text-white" style={{ minHeight: 48, backgroundColor: primary }}>Order now</button>
          </div>
          {orderWa && <a href={orderWa} target="_blank" rel="noreferrer" className="flex w-full items-center justify-center rounded-xl border py-3 text-sm font-semibold" style={{ minHeight: 48, borderColor: "#25D366", color: "#128C4B" }}>💬 Order on WhatsApp</a>}
        </>
      )}
    </div>
  );

  const buyBox = (
    <div>
      {cat && <div className="text-sm font-medium uppercase tracking-wide text-gray-400">{cat}</div>}
      <h1 className="mt-1 text-2xl font-extrabold leading-tight text-gray-900 sm:text-3xl">{product.name}</h1>
      {template.show_reviews !== false && rating.count > 0 && (
        <a href="#reviews" className="mt-2 inline-flex items-center gap-1.5">
          <Stars value={rating.avg} size={16} />
          <span className="text-sm text-gray-500">{rating.avg.toFixed(1)} ({rating.count})</span>
        </a>
      )}
      {priceRow}
      {st.soldOut ? (
        <div className="mt-3 inline-block rounded-md bg-gray-100 px-2.5 py-1 text-sm font-bold uppercase tracking-wide text-gray-500">Sold out</div>
      ) : st.low ? (
        <div className="mt-3 text-sm font-bold text-amber-600">Only {st.count} left — order soon</div>
      ) : null}
      {product.description && <p className="mt-4 text-base leading-relaxed text-gray-600">{product.description}</p>}
      {variantSelector}
      {!isService && !st.soldOut && (
        <div className="mt-6 flex items-center gap-3">
          <span className="text-sm font-medium text-gray-500">Quantity</span>
          <QtyStepper value={qty} onChange={setQty} primary={primary} min={1} max={st.tracked ? st.count : undefined} />
        </div>
      )}
      {ctas}
      <div className="mt-6 flex flex-wrap gap-x-5 gap-y-2 border-t border-gray-100 pt-5 text-xs text-gray-500">
        {trustIds.map((t) => <span key={t}>{TRUST_BADGES[t].icon} {TRUST_BADGES[t].label}</span>)}
        <button onClick={share} className="font-semibold" style={{ color: primary }}>↗ Share</button>
      </div>
    </div>
  );

  return (
    <div>
      {/* Breadcrumb */}
      <nav aria-label="Breadcrumb" className="mx-auto max-w-6xl px-5 pt-5 text-xs text-gray-500">
        <ol className="flex flex-wrap items-center gap-1.5">
          <li><Link href={basePath || "/"} className="hover:underline">Home</Link></li>
          <li aria-hidden>/</li>
          <li><Link href={`${basePath}/#shop`} className="hover:underline">Shop</Link></li>
          {cat && (<><li aria-hidden>/</li><li>{cat}</li></>)}
          <li aria-hidden>/</li>
          <li className="max-w-[50vw] truncate font-medium text-gray-700" aria-current="page">{product.name}</li>
        </ol>
      </nav>

      <div className="mx-auto max-w-6xl px-5 pb-16 pt-4">
        <div className="grid gap-8 xl:grid-cols-[minmax(0,1.15fr)_minmax(0,1fr)] xl:gap-12">
          {/* Gallery */}
          <div>
            {/* Mobile / tablet: full-bleed swipe carousel */}
            <div className="xl:hidden">
              <GalleryCarousel images={gallery} name={product.name} primary={primary} />
            </div>
            {/* Desktop: sticky focal image + thumbnail rail */}
            <div className="hidden xl:block">
              <StickyGallery images={gallery} name={product.name} primary={primary} />
            </div>
          </div>

          {/* Buy box (sticky on desktop) */}
          <div className="xl:sticky xl:top-24 xl:self-start">{buyBox}</div>
        </div>

        {/* Details prose */}
        {product.details && (
          <div className="mt-12 border-t border-gray-100 pt-8">
            <h2 className="text-lg font-bold text-gray-900">Product details</h2>
            <p className="mt-3 whitespace-pre-line text-sm leading-relaxed text-gray-600">{product.details}</p>
          </div>
        )}

        {/* Reviews */}
        {template.show_reviews !== false && (
          <div id="reviews" className="mt-12 border-t border-gray-100 pt-8">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div>
                <h2 className="text-lg font-bold text-gray-900">Reviews</h2>
                {rating.count > 0 ? (
                  <div className="mt-1 flex items-center gap-2">
                    <Stars value={rating.avg} size={16} />
                    <span className="text-sm text-gray-500">{rating.avg.toFixed(1)} out of 5 · {rating.count} review{rating.count > 1 ? "s" : ""}</span>
                  </div>
                ) : (
                  <p className="mt-1 text-sm text-gray-500">No reviews yet{canReview ? " — be the first." : "."}</p>
                )}
              </div>
              {canReview && !showForm && (
                <button onClick={() => setShowForm(true)} className="rounded-xl border px-4 py-2 text-sm font-semibold" style={{ minHeight: 44, color: primary, borderColor: primary }}>Write a review</button>
              )}
            </div>

            {canReview && showForm && (
              <div className="mt-5 space-y-3 rounded-2xl border border-gray-200 p-4">
                <div className="flex items-center gap-3">
                  <span className="text-sm font-medium text-gray-600">Your rating</span>
                  <Stars value={rv.rating} size={22} onSelect={(n) => setRv({ ...rv, rating: n })} />
                </div>
                <input className={rvInput} placeholder="Your name" value={rv.author} onChange={(e) => setRv({ ...rv, author: e.target.value })} />
                <textarea rows={3} className={rvInput} placeholder="Share what you liked (optional)" value={rv.body} onChange={(e) => setRv({ ...rv, body: e.target.value })} />
                {rvErr && <p className="text-sm text-red-500">{rvErr}</p>}
                <div className="flex gap-2">
                  <button onClick={() => setShowForm(false)} className="rounded-xl border px-4 py-2 text-sm font-medium text-gray-600">Cancel</button>
                  <button onClick={submitReview} disabled={rvBusy} className="rounded-xl px-5 py-2 text-sm font-semibold text-white disabled:opacity-50" style={{ backgroundColor: primary }}>{rvBusy ? "Posting…" : "Post review"}</button>
                </div>
              </div>
            )}

            {reviews.length > 0 && (
              <div className="mt-6 space-y-5">
                {reviews.map((r) => (
                  <div key={r.id} className="border-b border-gray-100 pb-4 last:border-0">
                    <div className="flex items-center gap-2">
                      <Stars value={r.rating} size={13} />
                      <span className="text-sm font-semibold text-gray-900">{r.author || "Anonymous"}</span>
                    </div>
                    {r.body && <p className="mt-1.5 text-sm leading-relaxed text-gray-600">{r.body}</p>}
                  </div>
                ))}
              </div>
            )}
          </div>
        )}
      </div>

      {/* Appended product-template sections (rendered through the shared SectionView) */}
      {appendedSections}

      {/* Related — same-category-first (4-up desktop / 3-up tablet / 2-up mobile) */}
      {template.show_related !== false && related.length > 0 && (
        <div className="mx-auto max-w-6xl px-5 pb-16">
          <div className="border-t border-gray-100 pt-8">
            <h2 className="text-lg font-bold text-gray-900">{template.related_heading || "You may also like"}</h2>
            <div className="mt-5 grid grid-cols-2 gap-4 md:grid-cols-3 xl:grid-cols-4">
              {related.map((r) => <RelatedLink key={r.id} p={r} primary={primary} href={productHref(r)} />)}
            </div>
          </div>
        </div>
      )}

      {/* Sticky bottom buy bar (mobile + tablet; hidden ≥1280 where the buy box is sticky).
          Suppressed in the editor's inline preview box (position:fixed would escape it). */}
      {!previewInline && (
      <div
        ref={barRef}
        className="fixed inset-x-0 bottom-0 z-30 flex items-center gap-3 border-t bg-white/95 px-4 py-3 backdrop-blur xl:hidden"
        style={{ paddingBottom: "max(12px, env(safe-area-inset-bottom))", borderColor: "#eee" }}
      >
        {gallery[0] ? (
          // eslint-disable-next-line @next/next/no-img-element
          <img src={gallery[0]} alt="" className="h-11 w-11 shrink-0 rounded-lg object-cover" />
        ) : (
          <div className="h-11 w-11 shrink-0 rounded-lg" style={{ backgroundColor: `color-mix(in srgb, ${primary} 10%, #f3f4f6)` }} />
        )}
        <div className="min-w-0 flex-1">
          <div className="truncate text-xs text-gray-500">{product.name}</div>
          {eff.price ? <div className="text-base font-bold" style={{ color: primary }}>{eff.price}</div> : <div className="text-sm font-semibold text-gray-500">Price on request</div>}
        </div>
        {st.soldOut ? (
          <button disabled className="shrink-0 cursor-not-allowed rounded-xl bg-gray-200 px-5 text-sm font-semibold text-gray-500" style={{ minHeight: 48 }}>Sold out</button>
        ) : (
          <>
            {!isService && eff.price && (
              <button onClick={doAdd} aria-label="Add to cart" className="grid shrink-0 place-items-center rounded-xl border" style={{ minHeight: 48, minWidth: 48, color: primary, borderColor: primary }}>🛒</button>
            )}
            <button onClick={doBuy} className="shrink-0 rounded-xl px-5 text-sm font-semibold text-white" style={{ minHeight: 48, backgroundColor: primary }}>
              {isService ? "Book now" : eff.price ? "Order now" : "Enquire"}
            </button>
          </>
        )}
      </div>
      )}
    </div>
  );
}

// text-base (16px): keeps iOS Safari from auto-zooming on focus of the review fields.
const rvInput = "w-full rounded-lg border border-gray-300 px-3 py-2 text-base text-gray-900 focus:outline-none focus:ring-2 focus:ring-gray-200";

// GalleryCarousel — full-bleed, scroll-snap swipe gallery (mobile-first). Dots + "n/N".
// First image eager + high fetch-priority (LCP); the rest lazy. Each slide is aspect-boxed
// (zero CLS).
function GalleryCarousel({ images, name, primary }: { images: string[]; name: string; primary: string }) {
  const ref = useRef<HTMLDivElement>(null);
  const [active, setActive] = useState(0);
  const onScroll = () => { const el = ref.current; if (!el) return; setActive(Math.round(el.scrollLeft / Math.max(1, el.clientWidth))); };
  if (images.length === 0) return <Placeholder name={name} primary={primary} className="aspect-square w-full rounded-2xl" />;
  return (
    <div className="relative -mx-5 sm:mx-0">
      <div ref={ref} onScroll={onScroll} className="flex snap-x snap-mandatory overflow-x-auto [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
        {images.map((src, i) => (
          <div key={i} className="w-full shrink-0 snap-center">
            <div className="aspect-square w-full overflow-hidden bg-gray-100 sm:rounded-2xl">
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img src={src} alt={`${name} — image ${i + 1}`} loading={i === 0 ? "eager" : "lazy"} fetchPriority={i === 0 ? "high" : undefined} className="h-full w-full object-cover" />
            </div>
          </div>
        ))}
      </div>
      {images.length > 1 && (
        <>
          <div className="pointer-events-none absolute right-3 top-3 rounded-full bg-black/55 px-2 py-0.5 text-xs font-semibold text-white">{active + 1}/{images.length}</div>
          <div className="mt-3 flex justify-center gap-1.5">
            {images.map((_, i) => <span key={i} className="h-1.5 rounded-full transition-all" style={{ width: i === active ? 18 : 6, backgroundColor: i === active ? primary : "#d1d5db" }} />)}
          </div>
        </>
      )}
    </div>
  );
}

// StickyGallery — desktop focal image + thumbnail rail. First image eager + high priority.
function StickyGallery({ images, name, primary }: { images: string[]; name: string; primary: string }) {
  const [active, setActive] = useState(0);
  if (images.length === 0) return <div className="sticky top-24"><Placeholder name={name} primary={primary} className="aspect-square w-full rounded-2xl" /></div>;
  return (
    <div className="sticky top-24">
      <div className="aspect-square w-full overflow-hidden rounded-2xl bg-gray-100">
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img src={images[active]} alt={name} loading={active === 0 ? "eager" : "lazy"} fetchPriority={active === 0 ? "high" : undefined} className="h-full w-full object-cover" />
      </div>
      {images.length > 1 && (
        <div className="mt-3 flex gap-2 overflow-x-auto pb-1">
          {images.map((src, i) => (
            <button key={i} onClick={() => setActive(i)} aria-label={`View image ${i + 1}`} className="aspect-square w-16 shrink-0 overflow-hidden rounded-lg" style={i === active ? { boxShadow: `0 0 0 2px ${primary}` } : { opacity: 0.65 }}>
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img src={src} alt="" loading="lazy" className="h-full w-full object-cover" />
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

// RelatedLink — a compact, crawlable related-product tile (a real <Link> to /p/<handle>).
function RelatedLink({ p, primary, href }: { p: Product; primary: string; href: string }) {
  const pct = offPct(p);
  return (
    <Link href={href} className="group block">
      <div className="relative overflow-hidden rounded-xl border border-gray-100">
        {p.image_url ? (
          // eslint-disable-next-line @next/next/no-img-element
          <img src={p.image_url} alt={p.name} loading="lazy" className="aspect-square w-full object-cover transition-transform duration-300 group-hover:scale-105" />
        ) : (
          <div className="grid aspect-square w-full place-items-center bg-gray-100 px-2 text-center text-xs text-gray-400">{p.name}</div>
        )}
        {pct > 0 && <span className="absolute left-2 top-2 rounded-md bg-emerald-600 px-1.5 py-0.5 text-[10px] font-bold text-white shadow-sm">{pct}% OFF</span>}
      </div>
      <h3 className="mt-2 truncate text-sm font-semibold text-gray-900">{p.name}</h3>
      {p.price && (
        <div className="text-sm">
          <span className="font-bold" style={{ color: primary }}>{p.price}</span>
          {pct > 0 && <span className="ml-1.5 text-xs text-gray-400 line-through">{p.mrp}</span>}
        </div>
      )}
    </Link>
  );
}
