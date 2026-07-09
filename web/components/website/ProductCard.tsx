import type { CSSProperties, ReactNode } from "react";
import Link from "next/link";
import { type Product, type ProductRating, type WebsiteScheme } from "@/lib/api";
import { type TemplateStyle } from "@/components/website/templateStyles";
import { stockInfo, type StockInfo } from "@/components/website/stock";
import { colorFns, type DesignSystem } from "@/components/website/scheme";
import Stars from "@/components/website/Stars";

// CardRoot is the card's outer element: a real <Link href> on the LIVE store (crawlable,
// middle-clickable → the product PAGE) or the today's clickable <div> in the editor/preview
// (modal quick-view). Both take the SAME className + style, so the card is pixel-identical —
// a Link just renders an <a> where a <div> was.
function CardRoot({ href, onClick, interactive, className, style, children }: { href?: string; onClick: () => void; interactive: boolean; className: string; style?: CSSProperties; children: ReactNode }) {
  // Link → an <a> (inline by default) so add `block` to match the <div>'s box; the <div>
  // path keeps the EXACT legacy className (byte-identical editor/preview render).
  if (href) return <Link href={href} className={`${className} block`} style={style}>{children}</Link>;
  return <div onClick={() => interactive && onClick()} className={className} style={style}>{children}</div>;
}

// ProductCard renders one of the template card variants. `interactive` makes the
// whole card clickable (storefront); the editor preview leaves it inert. Shared by
// SiteRenderer (server/editor) and ProductGrid (client load-more).
//
// COLOUR: when the parent section has a colour scheme (`sc`), each themeable element
// maps to its scheme role (name→heading, price→button, card→background/border, Buy→
// hint→accent); when `sc` is null the ORIGINAL literal is emitted (byte-identical
// legacy path). SHAPE tokens (`ds`: radius/border/shadow) override the template
// defaults only when set. Semantic status colours (sold-out grey, discount emerald,
// low-stock amber, stars) stay literal on BOTH paths.

function num(s?: string): number {
  const m = (s || "").replace(/,/g, "").match(/[\d.]+/);
  return m ? parseFloat(m[0]) : 0;
}

// offPct returns the discount % when a higher MRP is set (sale price = p.price).
function offPct(p: Product): number {
  const price = num(p.price);
  const mrp = num(p.mrp);
  if (mrp > price && price > 0) return Math.round((1 - price / mrp) * 100);
  return 0;
}

// OffBadge — the "X% OFF" ribbon shown on a discounted product's image.
function OffBadge({ pct }: { pct: number }) {
  if (pct <= 0) return null;
  return (
    <span className="absolute left-2 top-2 rounded-md bg-emerald-600 px-2 py-0.5 text-[11px] font-bold text-white shadow-sm">
      {pct}% OFF
    </span>
  );
}

// SoldOutOverlay — a centred "Sold out" pill shown over an out-of-stock image.
function SoldOutOverlay({ st }: { st: StockInfo }) {
  if (!st.soldOut) return null;
  return (
    <div className="absolute inset-0 grid place-items-center bg-white/45">
      <span className="rounded-full bg-gray-900/85 px-3 py-1 text-xs font-bold uppercase tracking-wide text-white">Sold out</span>
    </div>
  );
}

// SoldOutBadge — a top-left "Sold out" pill for card variants whose relative
// container is the whole card (flat/elevated), where a full overlay would cover
// the text. Takes the top-left slot in place of the discount badge.
function SoldOutBadge({ st }: { st: StockInfo }) {
  if (!st.soldOut) return null;
  return (
    <span className="absolute left-2 top-2 z-10 rounded-md bg-gray-900/85 px-2 py-0.5 text-[11px] font-bold uppercase tracking-wide text-white shadow-sm">
      Sold out
    </span>
  );
}

// LowStockNote — an inline "Only N left" urgency line for low (but in-stock)
// items. Inline (not an image overlay) so it renders correctly in every card
// variant regardless of which element is the positioning container.
function LowStockNote({ st, className }: { st: StockInfo; className?: string }) {
  if (!st.low) return null;
  return <span className={`text-[11px] font-bold text-amber-600 ${className ?? ""}`}>Only {st.count} left</span>;
}

// PriceText — sale price with the MRP struck through when discounted. `color` is the
// resolved price colour (button role under a scheme, primary on the legacy path).
function PriceText({ p, color, className }: { p: Product; color: string; className?: string }) {
  if (!p.price) return null;
  const discounted = offPct(p) > 0;
  return (
    <span className={className}>
      <span className="font-bold" style={{ color }}>{p.price}</span>
      {discounted && <span className="ml-1.5 text-xs font-normal text-gray-400 line-through">{p.mrp}</span>}
    </span>
  );
}

// MonogramFallback — the v2 empty-image placeholder: a soft gradient tile with the
// product's initial (never a bare grey box). Colour-neutral (light neutral gradient +
// muted ink), so it introduces no raw brand colour. Used only by the v2 card variants.
function MonogramFallback({ name, className }: { name: string; className?: string }) {
  const initial = (name || "").trim().charAt(0).toUpperCase() || "•";
  return (
    <div className={`grid w-full place-items-center ${className ?? ""}`} style={{ background: "linear-gradient(135deg, #f8fafc, #eef2f7)" }}>
      <span className="text-3xl font-bold" style={{ color: "#cbd5e1" }}>{initial}</span>
    </div>
  );
}

// RatingRow — a compact stars + count line for cards (hidden when no reviews).
function RatingRow({ rating, className }: { rating?: ProductRating; className?: string }) {
  if (!rating || rating.count === 0) return null;
  return (
    <span className={`inline-flex items-center gap-1 ${className ?? ""}`}>
      <Stars value={rating.avg} size={12} />
      <span className="text-[11px] text-gray-400">({rating.count})</span>
    </span>
  );
}

export default function ProductCard({
  p,
  primary,
  style,
  onClick,
  href,
  interactive,
  rating,
  sc = null,
  ds,
  imageAspect,
}: {
  p: Product;
  primary: string;
  style: TemplateStyle;
  onClick: () => void;
  href?: string; // live store: /p/<handle> → the card becomes a real <Link> (else the modal onClick)
  interactive: boolean;
  rating?: ProductRating;
  sc?: WebsiteScheme | null; // parent section's scheme, null = legacy literal path
  ds?: DesignSystem; // shape tokens (radius/border/shadow); undefined = template defaults
  // imageAspect (WEBSITE_SECTION_OPTIONS_SPEC §4.1) — an explicit tailwind aspect class
  // (e.g. "aspect-square"/"aspect-[3/4]"/"aspect-[4/3]") that overrides the variant's
  // BAKED aspect on the image AND its no-image fallback. Undefined ⇒ the variant's own
  // aspect (byte-identical to today), so an unset services section is unchanged.
  imageAspect?: string;
}) {
  const isService = p.kind === "service";
  const clickable = interactive ? "cursor-pointer" : "";
  const pct = offPct(p);
  const st = stockInfo(p);

  // v2 cardHover — one consistent hover language for the NEW card variants (bordered/
  // editorial). Only a v2 descriptor sets cardHover, and only the v2 variants read these,
  // so the three frozen variants (which carry their own inline hover) are byte-identical.
  const hoverCls = interactive && style.cardHover === "lift" ? "transition-all hover:-translate-y-0.5 hover:shadow-md" : "";
  const zoomImg = interactive && style.cardHover === "zoom" ? "transition-transform duration-300 group-hover:scale-105" : "";
  // v2Card — the freeze-safe signal that this is a REFRESHED descriptor (only v2 sets a
  // cardHover; the 3 frozen v1 variants never do). It gates two polish fixes on the FROZEN
  // overlay/elevated cards (§3 card pass) — a 2-line name clamp (no truncation at cols=4)
  // and a shared price baseline — so a legacy store (cardHover unset) is byte-identical.
  const v2Card = style.cardHover !== undefined;

  // Colour + shape resolvers. C.x(lit) → the scheme var when `sc` is set, else `lit`
  // (the exact legacy literal). ds tokens override template shape only when present.
  const C = colorFns(sc, primary, primary);
  const mediaRadius = ds?.radius ? { borderRadius: ds.radius } : undefined;
  const cardBorder = (lit: string) => `${ds?.border ?? "1px"} solid ${C.border(lit)}`;
  const priceColor = C.btn(primary);
  const buyHint = C.accent(primary); // "Buy →" / "Book →" hint → accent under a scheme

  // Overlay: image-led tile with a floating price badge, name beneath (retail look).
  if (style.card === "overlay") {
    return (
      <CardRoot href={href} onClick={onClick} interactive={interactive} className={`group ${clickable}`}>
        <div className={`relative overflow-hidden ${style.radius}`} style={{ border: cardBorder("#eee"), ...mediaRadius }}>
          {p.image_url ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img src={p.image_url} alt={p.name} loading="lazy" className={`${imageAspect ?? "aspect-square"} w-full object-cover transition-transform duration-300 group-hover:scale-105`} />
          ) : (
            <div className={`grid ${imageAspect ?? "aspect-square"} w-full place-items-center text-sm`} style={{ backgroundColor: "#f3f4f6", color: "#9ca3af" }}>{p.name}</div>
          )}
          {!st.soldOut && <OffBadge pct={pct} />}
          <SoldOutOverlay st={st} />
          {p.price && (
            <span className="absolute right-2 top-2 rounded-md bg-white/95 px-2 py-1 text-xs shadow-sm">
              <PriceText p={p} color={priceColor} />
            </span>
          )}
        </div>
        <div className="mt-2 flex items-center justify-between gap-2">
          <h3 className={`${v2Card ? "line-clamp-2 leading-snug" : "truncate"} text-sm font-semibold`} style={{ color: C.heading("#111827") }}>{p.name}</h3>
          <span className="shrink-0 text-xs font-semibold opacity-70 transition-opacity group-hover:opacity-100" style={{ color: st.soldOut ? "#9ca3af" : buyHint }}>
            {st.soldOut ? "Sold out" : isService ? "Book →" : "Buy →"}
          </span>
        </div>
        <div className="mt-1 flex items-center gap-2">
          <LowStockNote st={st} />
          <RatingRow rating={rating} />
        </div>
      </CardRoot>
    );
  }

  // Flat: borderless / fine-border, no shadow (editorial + minimal looks).
  if (style.card === "flat") {
    return (
      <CardRoot
        href={href}
        onClick={onClick}
        interactive={interactive}
        className={`group relative overflow-hidden bg-white ${style.radius} ${clickable} ${interactive ? "transition-colors" : ""}`}
        style={{ backgroundColor: C.bg(), border: cardBorder("#ececec"), ...mediaRadius }}
      >
        {p.image_url ? (
          // eslint-disable-next-line @next/next/no-img-element
          <img src={p.image_url} alt={p.name} loading="lazy" className={`${imageAspect ?? "aspect-[4/3]"} w-full object-cover`} />
        ) : (
          <div className={`grid ${imageAspect ?? "aspect-[4/3]"} w-full place-items-center text-sm`} style={{ backgroundColor: "#f7f7f7", color: "#9ca3af" }}>{p.name}</div>
        )}
        {st.soldOut ? <SoldOutBadge st={st} /> : <OffBadge pct={pct} />}
        <div className="p-5 text-center">
          <h3 className="text-sm font-semibold" style={{ color: C.heading("#111827") }}>{p.name}</h3>
          {p.price && <div className="mt-1 text-sm"><PriceText p={p} color={priceColor} /></div>}
          <LowStockNote st={st} className="mt-1 block" />
          <div className="mt-1.5 flex justify-center"><RatingRow rating={rating} /></div>
          {p.description && <p className="mt-2 line-clamp-2 text-xs" style={{ color: C.text("#6b7280") }}>{p.description}</p>}
          <div className="mt-4 inline-block text-xs font-semibold uppercase tracking-wider" style={{ color: st.soldOut ? "#9ca3af" : priceColor }}>
            {st.soldOut ? "Sold out" : isService ? "Book now" : "View & buy"}
          </div>
        </div>
      </CardRoot>
    );
  }

  // Bordered (v2 — the classic-store refresh card): a hairline card, NO shadow. 2-line
  // name clamp (not truncate), price stacked below, hover follows cardHover. A NEW branch
  // only a v2 descriptor reaches, so the frozen variants are untouched.
  if (style.card === "bordered") {
    return (
      <CardRoot
        href={href}
        onClick={onClick}
        interactive={interactive}
        className={`group relative overflow-hidden bg-white ${style.radius} ${clickable} ${hoverCls}`}
        style={{ backgroundColor: C.bg(), border: cardBorder("#e5e7eb"), ...mediaRadius }}
      >
        {p.image_url ? (
          // eslint-disable-next-line @next/next/no-img-element
          <img src={p.image_url} alt={p.name} loading="lazy" className={`${imageAspect ?? "aspect-[4/3]"} w-full object-cover ${zoomImg}`} />
        ) : (
          <MonogramFallback name={p.name} className={imageAspect ?? "aspect-[4/3]"} />
        )}
        {st.soldOut ? <SoldOutBadge st={st} /> : <OffBadge pct={pct} />}
        <div className="p-4">
          <h3 className="line-clamp-2 text-sm font-semibold leading-snug" style={{ color: C.heading("#111827") }}>{p.name}</h3>
          {p.price && <div className="mt-1.5"><PriceText p={p} color={priceColor} className="text-sm" /></div>}
          {st.low && <LowStockNote st={st} className="mt-1 block" />}
          <RatingRow rating={rating} className="mt-1.5" />
          {p.description && <p className="mt-2 line-clamp-2 text-xs" style={{ color: C.text("#6b7280") }}>{p.description}</p>}
          <div className="mt-3 inline-flex items-center gap-1 text-xs font-semibold" style={{ color: st.soldOut ? "#9ca3af" : buyHint }}>
            {st.soldOut ? "Sold out" : isService ? "Book now →" : "View & buy →"}
          </div>
        </div>
      </CardRoot>
    );
  }

  // Editorial (v2): NO card chrome — a tall image with caption-style text below and a
  // generous gap (magazine/lookbook feel). Used by the editorial templates, not classic-
  // store; a NEW branch reached only at v2.
  if (style.card === "editorial") {
    return (
      <CardRoot href={href} onClick={onClick} interactive={interactive} className={`group ${clickable}`}>
        <div className={`relative overflow-hidden ${style.radius}`} style={mediaRadius}>
          {p.image_url ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img src={p.image_url} alt={p.name} loading="lazy" className={`${imageAspect ?? "aspect-[4/5]"} w-full object-cover ${zoomImg}`} />
          ) : (
            <MonogramFallback name={p.name} className={imageAspect ?? "aspect-[4/5]"} />
          )}
          {!st.soldOut && <OffBadge pct={pct} />}
          <SoldOutOverlay st={st} />
        </div>
        <div className="mt-3">
          <h3 className="line-clamp-2 text-sm font-medium leading-snug" style={{ color: C.heading("#111827") }}>{p.name}</h3>
          <div className="mt-1.5 flex items-center gap-2">
            <PriceText p={p} color={priceColor} className="text-sm" />
            <RatingRow rating={rating} />
          </div>
          <LowStockNote st={st} className="mt-1 block" />
          <span className="mt-2 inline-block text-xs font-semibold opacity-70 transition-opacity group-hover:opacity-100" style={{ color: st.soldOut ? "#9ca3af" : buyHint }}>
            {st.soldOut ? "Sold out" : isService ? "Book →" : "View →"}
          </span>
        </div>
      </CardRoot>
    );
  }

  // Elevated: white card with shadow + CTA bar (classic default).
  return (
    <CardRoot
      href={href}
      onClick={onClick}
      interactive={interactive}
      className={`group relative overflow-hidden bg-white shadow-sm transition-all ${style.radius} ${interactive ? "cursor-pointer hover:-translate-y-0.5 hover:shadow-md" : ""}`}
      style={{ backgroundColor: C.bg(), border: cardBorder("#eee"), boxShadow: ds?.shadow, ...mediaRadius }}
    >
      {p.image_url ? (
        // eslint-disable-next-line @next/next/no-img-element
        <img src={p.image_url} alt={p.name} loading="lazy" className={`${imageAspect ?? "aspect-[4/3]"} w-full object-cover ${zoomImg}`} />
      ) : (
        <div className={`grid ${imageAspect ?? "aspect-[4/3]"} w-full place-items-center text-sm`} style={{ backgroundColor: "#f3f4f6", color: "#9ca3af" }}>{p.name}</div>
      )}
      {st.soldOut ? <SoldOutBadge st={st} /> : <OffBadge pct={pct} />}
      <div className="p-4">
        <div className={`flex ${v2Card ? "items-baseline" : "items-start"} justify-between gap-2`}>
          <h3 className="text-sm font-semibold" style={{ color: C.heading("#111827") }}>{p.name}</h3>
          <PriceText p={p} color={priceColor} className="shrink-0 text-sm" />
        </div>
        {st.low && <LowStockNote st={st} className="mt-1 block" />}
        <RatingRow rating={rating} className="mt-1" />
        {p.description && <p className="mt-1 line-clamp-2 text-xs" style={{ color: C.text("#6b7280") }}>{p.description}</p>}
        <div className="mt-3 rounded-lg py-2 text-center text-xs font-semibold" style={st.soldOut ? { backgroundColor: "#e5e7eb", color: "#6b7280" } : { backgroundColor: priceColor, color: C.on("#fff") }}>
          {st.soldOut ? "Sold out" : isService ? "Book now" : "View & buy"}
        </div>
      </div>
    </CardRoot>
  );
}
