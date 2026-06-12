import type { CSSProperties } from "react";
import { formatINR, type Product, type WebsiteConfig, type WebsiteSection } from "@/lib/api";

// SiteRenderer renders a WebsiteConfig into a themed e-commerce storefront. It is
// PURELY presentational — the SAME code renders the editor's live preview AND the
// public storefront, so the preview is pixel-true. Interactivity (open product,
// cart) is injected via optional handlers: the storefront passes them; the editor
// preview omits them (cards are inert). Nothing is generated at render time
// (0 tokens per view).

export interface StoreHandlers {
  onProductClick?: (p: Product) => void;
  onCartClick?: () => void;
  cartCount?: number;
  interactive?: boolean; // true on the live storefront; false in the editor preview
}

function waLink(number?: string, text?: string): string | null {
  if (!number) return null;
  const digits = number.replace(/[^\d]/g, "");
  if (digits.length < 8) return null;
  const q = text ? `?text=${encodeURIComponent(text)}` : "";
  return `https://wa.me/${digits}${q}`;
}

function productsFor(section: WebsiteSection, products: Product[]): Product[] {
  if (!section.product_ids || section.product_ids.length === 0) return [];
  const byId = new Map(products.map((p) => [p.id, p]));
  return section.product_ids.map((id) => byId.get(id)).filter(Boolean) as Product[];
}

// sectionAnchor maps a section type to the header-nav anchor id.
function sectionAnchor(type: string): string | undefined {
  if (type === "services") return "shop";
  if (type === "about") return "about";
  if (type === "contact") return "contact";
  if (type === "gallery") return "gallery";
  return undefined;
}

export default function SiteRenderer({
  config,
  products,
  onProductClick,
  onCartClick,
  cartCount = 0,
  interactive = false,
}: { config: WebsiteConfig; products: Product[] } & StoreHandlers) {
  const primary = config.theme?.primary || "#b45309";
  const accent = config.theme?.accent || "#f59e0b";
  const font = config.theme?.font || "Inter";
  const biz = config.business;
  const wa = waLink(biz.whatsapp || biz.phone, `Hi ${biz.name}, I found you on your website!`);
  const visible = (config.sections || []).filter((s) => s.visible !== false);

  // Which nav links to show (only for sections that exist).
  const navLinks: { label: string; href: string }[] = [];
  if (visible.some((s) => s.type === "services")) navLinks.push({ label: "Shop", href: "#shop" });
  if (visible.some((s) => s.type === "gallery")) navLinks.push({ label: "Gallery", href: "#gallery" });
  if (visible.some((s) => s.type === "about")) navLinks.push({ label: "About", href: "#about" });
  if (visible.some((s) => s.type === "contact")) navLinks.push({ label: "Contact", href: "#contact" });

  const rootStyle = {
    ["--sp" as string]: primary,
    ["--sa" as string]: accent,
    fontFamily: `${font}, ui-sans-serif, system-ui, -apple-system, sans-serif`,
    color: "#1f2937",
    backgroundColor: "#ffffff",
  } as CSSProperties;

  return (
    <div style={rootStyle} className="min-h-full w-full">
      {/* Header with nav + cart */}
      <header
        className="sticky top-0 z-20 flex items-center justify-between gap-4 px-5 py-3.5 backdrop-blur"
        style={{ backgroundColor: "rgba(255,255,255,0.9)", borderBottom: "1px solid #eee" }}
      >
        <a href="#top" className="text-lg font-extrabold tracking-tight" style={{ color: primary }}>
          {biz.name}
        </a>
        <nav className="hidden items-center gap-6 text-sm font-medium sm:flex" style={{ color: "#374151" }}>
          {navLinks.map((l) => (
            <a key={l.href} href={l.href} className="transition-opacity hover:opacity-60">{l.label}</a>
          ))}
        </nav>
        <div className="flex items-center gap-2">
          {wa && (
            <a href={wa} target="_blank" rel="noreferrer" className="hidden rounded-full px-3.5 py-2 text-sm font-semibold sm:inline-block" style={{ color: primary, border: `1px solid ${primary}` }}>
              WhatsApp
            </a>
          )}
          {interactive && (
            <button
              onClick={onCartClick}
              className="relative flex items-center gap-1.5 rounded-full px-4 py-2 text-sm font-semibold text-white"
              style={{ backgroundColor: primary }}
            >
              🛒 Cart
              {cartCount > 0 && (
                <span className="ml-0.5 grid h-5 min-w-5 place-items-center rounded-full bg-white px-1 text-xs font-bold" style={{ color: primary }}>
                  {cartCount}
                </span>
              )}
            </button>
          )}
        </div>
      </header>

      <div id="top" />
      {visible.map((s, i) => (
        <SectionView
          key={i}
          section={s}
          products={productsFor(s, products)}
          biz={biz}
          primary={primary}
          accent={accent}
          wa={wa}
          onProductClick={onProductClick}
          interactive={interactive}
        />
      ))}

      {/* Footer */}
      <footer className="px-5 py-10 text-center text-sm" style={{ backgroundColor: "#0b1020", color: "#94a3b8" }}>
        <div className="font-semibold text-white">{biz.name}</div>
        {biz.address && <div className="mt-1">{biz.address}</div>}
        {biz.phone && <div className="mt-1">{biz.phone}</div>}
        <div className="mt-4 text-xs opacity-70">Powered by SmartSeller</div>
      </footer>
    </div>
  );
}

function SectionView({
  section,
  products,
  biz,
  primary,
  accent,
  wa,
  onProductClick,
  interactive,
}: {
  section: WebsiteSection;
  products: Product[];
  biz: WebsiteConfig["business"];
  primary: string;
  accent: string;
  wa: string | null;
  onProductClick?: (p: Product) => void;
  interactive: boolean;
}) {
  const anchor = sectionAnchor(section.type);
  switch (section.type) {
    case "hero":
      return (
        <section className="px-6 py-20 text-center" style={{ background: `linear-gradient(135deg, ${primary}14, ${accent}22)` }}>
          <h1 className="mx-auto max-w-3xl text-4xl font-extrabold leading-tight sm:text-5xl" style={{ color: "#111827" }}>
            {section.heading || biz.name}
          </h1>
          {section.subheading && <p className="mx-auto mt-4 max-w-xl text-lg" style={{ color: "#4b5563" }}>{section.subheading}</p>}
          <a href="#shop" className="mt-8 inline-block rounded-full px-7 py-3.5 text-base font-semibold text-white shadow-lg transition-transform hover:scale-105" style={{ backgroundColor: primary }}>
            {section.cta || "Shop now"}
          </a>
        </section>
      );

    case "services":
      return (
        <section id={anchor} className="px-6 py-16">
          <SectionHeading heading={section.heading} subheading={section.subheading} accent={accent} />
          <div className="mx-auto mt-10 grid max-w-5xl gap-5 sm:grid-cols-2 lg:grid-cols-3">
            {products.length === 0 && (
              <p className="col-span-full text-center text-sm" style={{ color: "#9ca3af" }}>Add products to your catalogue to feature them here.</p>
            )}
            {products.map((p) => (
              <ProductCard key={p.id} p={p} primary={primary} onClick={() => onProductClick?.(p)} interactive={interactive} />
            ))}
          </div>
        </section>
      );

    case "gallery":
      return (
        <section id={anchor} className="px-6 py-16" style={{ backgroundColor: "#f9fafb" }}>
          <SectionHeading heading={section.heading} subheading={section.subheading} accent={accent} />
          <div className="mx-auto mt-10 grid max-w-5xl grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4">
            {products.filter((p) => p.image_url).map((p) => (
              // eslint-disable-next-line @next/next/no-img-element
              <img
                key={p.id}
                src={p.image_url}
                alt={p.name}
                onClick={() => interactive && onProductClick?.(p)}
                className={`aspect-square w-full rounded-2xl object-cover ${interactive ? "cursor-pointer transition-transform hover:scale-[1.02]" : ""}`}
              />
            ))}
          </div>
        </section>
      );

    case "about":
      return (
        <section id={anchor} className="px-6 py-16">
          <div className="mx-auto max-w-3xl text-center">
            <SectionHeading heading={section.heading || "About us"} accent={accent} />
            <p className="mt-6 whitespace-pre-line text-base leading-relaxed" style={{ color: "#4b5563" }}>{section.body || biz.about}</p>
          </div>
        </section>
      );

    case "testimonials":
      return (
        <section className="px-6 py-16" style={{ backgroundColor: "#f9fafb" }}>
          <SectionHeading heading={section.heading || "What our customers say"} accent={accent} />
          <div className="mx-auto mt-10 grid max-w-5xl gap-5 sm:grid-cols-2 lg:grid-cols-3">
            {(section.items || []).map((it, i) => (
              <div key={i} className="rounded-2xl bg-white p-6 shadow-sm" style={{ border: "1px solid #eee" }}>
                <p className="text-sm italic leading-relaxed" style={{ color: "#374151" }}>“{it.body}”</p>
                {it.author && <p className="mt-3 text-sm font-semibold" style={{ color: primary }}>— {it.author}</p>}
              </div>
            ))}
          </div>
        </section>
      );

    case "contact":
      return (
        <section id={anchor} className="px-6 py-16">
          <div className="mx-auto max-w-xl text-center">
            <SectionHeading heading={section.heading || "Get in touch"} subheading={section.subheading} accent={accent} />
            <div className="mt-8 space-y-2 text-base" style={{ color: "#4b5563" }}>
              {biz.phone && <div>📞 {biz.phone}</div>}
              {biz.email && <div>✉️ {biz.email}</div>}
              {biz.address && <div>📍 {biz.address}</div>}
              {biz.hours && <div>🕒 {biz.hours}</div>}
            </div>
            {wa && (
              <a href={wa} target="_blank" rel="noreferrer" className="mt-8 inline-block rounded-full px-7 py-3.5 text-base font-semibold text-white" style={{ backgroundColor: primary }}>
                Message us on WhatsApp
              </a>
            )}
          </div>
        </section>
      );

    case "cta":
      return (
        <section className="px-6 py-16 text-center text-white" style={{ background: `linear-gradient(135deg, ${primary}, ${accent})` }}>
          <h2 className="mx-auto max-w-2xl text-3xl font-bold">{section.heading}</h2>
          <a href="#shop" className="mt-6 inline-block rounded-full bg-white px-7 py-3.5 text-base font-semibold" style={{ color: primary }}>
            {section.cta || "Shop now"}
          </a>
        </section>
      );

    default:
      return null;
  }
}

function SectionHeading({ heading, subheading, accent }: { heading?: string; subheading?: string; accent: string }) {
  if (!heading && !subheading) return null;
  return (
    <div className="text-center">
      {heading && <h2 className="text-3xl font-bold" style={{ color: "#111827" }}>{heading}</h2>}
      <div className="mx-auto mt-3 h-1 w-16 rounded-full" style={{ backgroundColor: accent }} />
      {subheading && <p className="mx-auto mt-4 max-w-xl text-base" style={{ color: "#6b7280" }}>{subheading}</p>}
    </div>
  );
}

function ProductCard({ p, primary, onClick, interactive }: { p: Product; primary: string; onClick: () => void; interactive: boolean }) {
  const isService = p.kind === "service";
  return (
    <div
      onClick={() => interactive && onClick()}
      className={`group overflow-hidden rounded-2xl bg-white shadow-sm transition-all ${interactive ? "cursor-pointer hover:-translate-y-0.5 hover:shadow-md" : ""}`}
      style={{ border: "1px solid #eee" }}
    >
      {p.image_url ? (
        // eslint-disable-next-line @next/next/no-img-element
        <img src={p.image_url} alt={p.name} className="aspect-[4/3] w-full object-cover" />
      ) : (
        <div className="grid aspect-[4/3] w-full place-items-center text-sm" style={{ backgroundColor: "#f3f4f6", color: "#9ca3af" }}>{p.name}</div>
      )}
      <div className="p-4">
        <div className="flex items-start justify-between gap-2">
          <h3 className="text-sm font-semibold" style={{ color: "#111827" }}>{p.name}</h3>
          {p.price && <span className="shrink-0 text-sm font-bold" style={{ color: primary }}>{p.price}</span>}
        </div>
        {p.description && <p className="mt-1 line-clamp-2 text-xs" style={{ color: "#6b7280" }}>{p.description}</p>}
        <div className="mt-3 rounded-lg py-2 text-center text-xs font-semibold text-white" style={{ backgroundColor: primary }}>
          {isService ? "Book now" : "View & buy"}
        </div>
      </div>
    </div>
  );
}
