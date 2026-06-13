import { type Product } from "@/lib/api";
import { type TemplateStyle } from "@/components/website/templateStyles";

// ProductCard renders one of the template card variants. `interactive` makes the
// whole card clickable (storefront); the editor preview leaves it inert. Shared by
// SiteRenderer (server/editor) and ProductGrid (client load-more).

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

// PriceText — sale price with the MRP struck through when discounted.
function PriceText({ p, primary, className }: { p: Product; primary: string; className?: string }) {
  if (!p.price) return null;
  const discounted = offPct(p) > 0;
  return (
    <span className={className}>
      <span className="font-bold" style={{ color: primary }}>{p.price}</span>
      {discounted && <span className="ml-1.5 text-xs font-normal text-gray-400 line-through">{p.mrp}</span>}
    </span>
  );
}

export default function ProductCard({
  p,
  primary,
  style,
  onClick,
  interactive,
}: {
  p: Product;
  primary: string;
  style: TemplateStyle;
  onClick: () => void;
  interactive: boolean;
}) {
  const isService = p.kind === "service";
  const clickable = interactive ? "cursor-pointer" : "";
  const pct = offPct(p);

  // Overlay: image-led tile with a floating price badge, name beneath (retail look).
  if (style.card === "overlay") {
    return (
      <div onClick={() => interactive && onClick()} className={`group ${clickable}`}>
        <div className={`relative overflow-hidden ${style.radius}`} style={{ border: "1px solid #eee" }}>
          {p.image_url ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img src={p.image_url} alt={p.name} className="aspect-square w-full object-cover transition-transform duration-300 group-hover:scale-105" />
          ) : (
            <div className="grid aspect-square w-full place-items-center text-sm" style={{ backgroundColor: "#f3f4f6", color: "#9ca3af" }}>{p.name}</div>
          )}
          <OffBadge pct={pct} />
          {p.price && (
            <span className="absolute right-2 top-2 rounded-md bg-white/95 px-2 py-1 text-xs shadow-sm">
              <PriceText p={p} primary={primary} />
            </span>
          )}
        </div>
        <div className="mt-2 flex items-center justify-between gap-2">
          <h3 className="truncate text-sm font-semibold" style={{ color: "#111827" }}>{p.name}</h3>
          <span className="shrink-0 text-xs font-semibold opacity-70 transition-opacity group-hover:opacity-100" style={{ color: primary }}>
            {isService ? "Book →" : "Buy →"}
          </span>
        </div>
      </div>
    );
  }

  // Flat: borderless / fine-border, no shadow (editorial + minimal looks).
  if (style.card === "flat") {
    return (
      <div
        onClick={() => interactive && onClick()}
        className={`group relative overflow-hidden bg-white ${style.radius} ${clickable} ${interactive ? "transition-colors" : ""}`}
        style={{ border: "1px solid #ececec" }}
      >
        {p.image_url ? (
          // eslint-disable-next-line @next/next/no-img-element
          <img src={p.image_url} alt={p.name} className="aspect-[4/3] w-full object-cover" />
        ) : (
          <div className="grid aspect-[4/3] w-full place-items-center text-sm" style={{ backgroundColor: "#f7f7f7", color: "#9ca3af" }}>{p.name}</div>
        )}
        <OffBadge pct={pct} />
        <div className="p-5 text-center">
          <h3 className="text-sm font-semibold" style={{ color: "#111827" }}>{p.name}</h3>
          {p.price && <div className="mt-1 text-sm"><PriceText p={p} primary={primary} /></div>}
          {p.description && <p className="mt-2 line-clamp-2 text-xs" style={{ color: "#6b7280" }}>{p.description}</p>}
          <div className="mt-4 inline-block text-xs font-semibold uppercase tracking-wider" style={{ color: primary }}>
            {isService ? "Book now" : "View & buy"}
          </div>
        </div>
      </div>
    );
  }

  // Elevated: white card with shadow + CTA bar (classic default).
  return (
    <div
      onClick={() => interactive && onClick()}
      className={`group relative overflow-hidden bg-white shadow-sm transition-all ${style.radius} ${interactive ? "cursor-pointer hover:-translate-y-0.5 hover:shadow-md" : ""}`}
      style={{ border: "1px solid #eee" }}
    >
      {p.image_url ? (
        // eslint-disable-next-line @next/next/no-img-element
        <img src={p.image_url} alt={p.name} className="aspect-[4/3] w-full object-cover" />
      ) : (
        <div className="grid aspect-[4/3] w-full place-items-center text-sm" style={{ backgroundColor: "#f3f4f6", color: "#9ca3af" }}>{p.name}</div>
      )}
      <OffBadge pct={pct} />
      <div className="p-4">
        <div className="flex items-start justify-between gap-2">
          <h3 className="text-sm font-semibold" style={{ color: "#111827" }}>{p.name}</h3>
          <PriceText p={p} primary={primary} className="shrink-0 text-sm" />
        </div>
        {p.description && <p className="mt-1 line-clamp-2 text-xs" style={{ color: "#6b7280" }}>{p.description}</p>}
        <div className="mt-3 rounded-lg py-2 text-center text-xs font-semibold text-white" style={{ backgroundColor: primary }}>
          {isService ? "Book now" : "View & buy"}
        </div>
      </div>
    </div>
  );
}
