import type { CSSProperties } from "react";
import { type Product, type WebsiteConfig, type WebsiteSection } from "@/lib/api";
import { templateStyle, type TemplateStyle } from "@/components/website/templateStyles";

// SiteRenderer renders a WebsiteConfig into a themed e-commerce storefront. It is
// PURELY presentational — the SAME code renders the editor's live preview AND the
// public storefront, so the preview is pixel-true. Interactivity (open product,
// cart) is injected via optional handlers: the storefront passes them; the editor
// preview omits them (cards are inert). Nothing is generated at render time
// (0 tokens per view).
//
// Templates LOOK different via a style descriptor (see templateStyles.ts): the
// template id selects hero/card/layout/typography variants while COLOUR comes from
// the theme. An unknown/empty template falls back to the classic look, so legacy
// sites never break.

export interface StoreHandlers {
  onProductClick?: (p: Product) => void;
  onCartClick?: () => void;
  cartCount?: number;
  interactive?: boolean; // true on the live storefront; false in the editor preview
  onAccountClick?: () => void; // storefront only (not the editor preview) — opens the account panel
  accountName?: string; // first name when logged in, else empty (shows "Log in")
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

// gridCols maps the style's max columns to responsive grid classes.
function gridCols(cols: 2 | 3 | 4): string {
  if (cols === 2) return "sm:grid-cols-2";
  if (cols === 4) return "grid-cols-2 sm:grid-cols-3 lg:grid-cols-4";
  return "sm:grid-cols-2 lg:grid-cols-3";
}

// bandBg gives "banded" sections (gallery, testimonials) a background that matches
// the template's personality: warm tint for food/handmade, all-white for editorial
// templates, light grey otherwise. A simple, visible differentiator across templates.
function bandBg(style: TemplateStyle): string {
  if (style.tint === "warm") return "#fff7ed";
  if (style.tint === "none") return "#ffffff";
  return "#f9fafb";
}

export default function SiteRenderer({
  config,
  products,
  onProductClick,
  onCartClick,
  cartCount = 0,
  interactive = false,
  onAccountClick,
  accountName,
}: { config: WebsiteConfig; products: Product[] } & StoreHandlers) {
  const primary = config.theme?.primary || "#b45309";
  const accent = config.theme?.accent || "#f59e0b";
  const font = config.theme?.font || "Inter";
  const style = templateStyle(config.template);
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

  const navClass = style.uppercaseNav
    ? "text-xs font-semibold uppercase tracking-wider"
    : "text-sm font-medium";

  return (
    <div style={rootStyle} className="min-h-full w-full">
      {/* Header with nav + cart */}
      <header
        className="sticky top-0 z-20 flex items-center justify-between gap-4 px-5 py-3.5 backdrop-blur"
        style={{ backgroundColor: "rgba(255,255,255,0.9)", borderBottom: "1px solid #eee" }}
      >
        <a
          href="#top"
          className={`text-lg font-extrabold tracking-tight ${style.uppercaseNav ? "uppercase tracking-[0.15em]" : ""}`}
          style={{ color: primary }}
        >
          {biz.name}
        </a>
        <nav className={`hidden items-center gap-6 sm:flex ${navClass}`} style={{ color: "#374151" }}>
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
          {onAccountClick && (
            <button
              onClick={onAccountClick}
              className="rounded-full px-3.5 py-2 text-sm font-semibold"
              style={{ color: primary, border: `1px solid ${primary}` }}
            >
              {accountName ? `👤 ${accountName}` : "Log in"}
            </button>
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
          style={style}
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
  style,
  onProductClick,
  interactive,
}: {
  section: WebsiteSection;
  products: Product[];
  biz: WebsiteConfig["business"];
  primary: string;
  accent: string;
  wa: string | null;
  style: TemplateStyle;
  onProductClick?: (p: Product) => void;
  interactive: boolean;
}) {
  const anchor = sectionAnchor(section.type);
  switch (section.type) {
    case "hero":
      return <Hero section={section} biz={biz} primary={primary} accent={accent} style={style} />;

    case "services":
      return (
        <section id={anchor} className="px-6 py-16">
          <SectionHeading heading={section.heading} subheading={section.subheading} accent={accent} style={style} />
          <div className={`mx-auto mt-10 grid max-w-6xl gap-5 ${gridCols(style.cols)}`}>
            {products.length === 0 && (
              <p className="col-span-full text-center text-sm" style={{ color: "#9ca3af" }}>Add products to your catalogue to feature them here.</p>
            )}
            {products.map((p) => (
              <ProductCard key={p.id} p={p} primary={primary} style={style} onClick={() => onProductClick?.(p)} interactive={interactive} />
            ))}
          </div>
        </section>
      );

    case "gallery":
      return (
        <section id={anchor} className="px-6 py-16" style={{ backgroundColor: bandBg(style) }}>
          <SectionHeading heading={section.heading} subheading={section.subheading} accent={accent} style={style} />
          <div className="mx-auto mt-10 grid max-w-5xl grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4">
            {products.filter((p) => p.image_url).map((p) => (
              // eslint-disable-next-line @next/next/no-img-element
              <img
                key={p.id}
                src={p.image_url}
                alt={p.name}
                onClick={() => interactive && onProductClick?.(p)}
                className={`aspect-square w-full object-cover ${style.radius} ${interactive ? "cursor-pointer transition-transform hover:scale-[1.02]" : ""}`}
              />
            ))}
          </div>
        </section>
      );

    case "about":
      if (section.image) {
        return (
          <section id={anchor} className="px-6 py-16">
            <div className="mx-auto grid max-w-5xl items-center gap-8 md:grid-cols-2">
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img src={section.image} alt={section.heading || "About"} className={`aspect-[4/3] w-full object-cover ${style.radius}`} />
              <div>
                <h2 className={style.heading} style={{ color: "#111827" }}>{section.heading || "About us"}</h2>
                {style.rule && <div className="mt-3 h-1 w-16 rounded-full" style={{ backgroundColor: accent }} />}
                <p className="mt-5 whitespace-pre-line text-base leading-relaxed" style={{ color: "#4b5563" }}>{section.body || biz.about}</p>
              </div>
            </div>
          </section>
        );
      }
      return (
        <section id={anchor} className="px-6 py-16">
          <div className="mx-auto max-w-3xl text-center">
            <SectionHeading heading={section.heading || "About us"} accent={accent} style={style} />
            <p className="mt-6 whitespace-pre-line text-base leading-relaxed" style={{ color: "#4b5563" }}>{section.body || biz.about}</p>
          </div>
        </section>
      );

    case "testimonials":
      return (
        <section className="px-6 py-16" style={{ backgroundColor: bandBg(style) }}>
          <SectionHeading heading={section.heading || "What our customers say"} accent={accent} style={style} />
          <div className="mx-auto mt-10 grid max-w-5xl gap-5 sm:grid-cols-2 lg:grid-cols-3">
            {(section.items || []).map((it, i) => (
              <div key={i} className={`bg-white p-6 shadow-sm ${style.radius}`} style={{ border: "1px solid #eee" }}>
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
            <SectionHeading heading={section.heading || "Get in touch"} subheading={section.subheading} accent={accent} style={style} />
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

// Hero renders one of the template hero variants (centered / split / editorial /
// compact). Colour comes from the theme; only layout/typography differ.
function Hero({
  section,
  biz,
  primary,
  accent,
  style,
}: {
  section: WebsiteSection;
  biz: WebsiteConfig["business"];
  primary: string;
  accent: string;
  style: TemplateStyle;
}) {
  const heading = section.heading || biz.name;
  const cta = section.cta || "Shop now";

  if (style.hero === "split") {
    return (
      <section className="grid items-center gap-8 px-6 py-16 md:grid-cols-2 md:py-24" style={{ background: `linear-gradient(135deg, ${primary}0a, ${accent}14)` }}>
        <div className="text-left">
          <h1 className={style.heroTitle} style={{ color: "#0b1020" }}>{heading}</h1>
          {section.subheading && <p className="mt-4 max-w-md text-lg" style={{ color: "#4b5563" }}>{section.subheading}</p>}
          <a href="#shop" className="mt-7 inline-block rounded-lg px-7 py-3.5 text-base font-bold text-white shadow-lg transition-transform hover:scale-105" style={{ backgroundColor: primary }}>{cta}</a>
        </div>
        <div className="hidden md:block">
          {section.image ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img src={section.image} alt="" className="aspect-[4/3] w-full rounded-2xl object-cover shadow-xl" />
          ) : (
            <div className="aspect-[4/3] w-full rounded-2xl shadow-xl" style={{ background: `linear-gradient(135deg, ${primary}, ${accent})` }} />
          )}
        </div>
      </section>
    );
  }

  if (style.hero === "banner") {
    return (
      <section className="relative px-6 py-28 text-center text-white sm:py-36" style={section.image ? {} : { background: `linear-gradient(135deg, ${primary}, ${accent})` }}>
        {section.image ? (
          <>
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img src={section.image} alt="" className="absolute inset-0 h-full w-full object-cover" />
            <div className="absolute inset-0" style={{ backgroundColor: "rgba(0,0,0,0.5)" }} />
          </>
        ) : (
          <div className="absolute inset-0 opacity-20" style={{ backgroundImage: "radial-gradient(circle at 20% 30%, #fff 0, transparent 35%), radial-gradient(circle at 80% 70%, #fff 0, transparent 30%)" }} />
        )}
        <div className="relative">
          <h1 className={`mx-auto max-w-4xl ${style.heroTitle}`}>{heading}</h1>
          {section.subheading && <p className="mx-auto mt-4 max-w-xl text-lg text-white/90">{section.subheading}</p>}
          <a href="#shop" className="mt-8 inline-block rounded-xl bg-white px-8 py-3.5 text-base font-bold shadow-lg transition-transform hover:scale-105" style={{ color: primary }}>{cta}</a>
        </div>
      </section>
    );
  }

  if (style.hero === "editorial") {
    return (
      <section className="px-6 py-28 text-center" style={{ backgroundColor: "#ffffff" }}>
        {biz.tagline && <div className="text-xs uppercase tracking-[0.3em]" style={{ color: accent }}>{biz.tagline}</div>}
        <h1 className={`mx-auto mt-5 max-w-3xl ${style.heroTitle}`} style={{ color: "#111827" }}>{heading}</h1>
        <div className="mx-auto mt-6 h-px w-20" style={{ backgroundColor: accent }} />
        {section.subheading && <p className="mx-auto mt-6 max-w-xl text-lg" style={{ color: "#6b7280" }}>{section.subheading}</p>}
        <a href="#shop" className="mt-9 inline-block px-9 py-3.5 text-sm font-medium uppercase tracking-widest text-white transition-transform hover:scale-105" style={{ backgroundColor: primary }}>{cta}</a>
      </section>
    );
  }

  if (style.hero === "compact") {
    return (
      <section className="px-6 py-16 text-center">
        <h1 className={`mx-auto max-w-2xl ${style.heroTitle}`} style={{ color: "#111827" }}>{heading}</h1>
        {section.subheading && <p className="mx-auto mt-3 max-w-lg text-base" style={{ color: "#6b7280" }}>{section.subheading}</p>}
        <a href="#shop" className="mt-6 inline-block rounded-full px-6 py-3 text-sm font-semibold text-white transition-transform hover:scale-105" style={{ backgroundColor: primary }}>{cta}</a>
      </section>
    );
  }

  // centered (classic default)
  if (section.image) {
    return (
      <section className="relative px-6 py-24 text-center sm:py-28" style={{ overflow: "hidden" }}>
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img src={section.image} alt="" className="absolute inset-0 h-full w-full object-cover" />
        <div className="absolute inset-0" style={{ backgroundColor: "rgba(0,0,0,0.45)" }} />
        <div className="relative">
          <h1 className={`mx-auto max-w-3xl ${style.heroTitle}`} style={{ color: "#fff" }}>{heading}</h1>
          {section.subheading && <p className="mx-auto mt-4 max-w-xl text-lg" style={{ color: "rgba(255,255,255,0.9)" }}>{section.subheading}</p>}
          <a href="#shop" className="mt-8 inline-block rounded-full px-7 py-3.5 text-base font-semibold text-white shadow-lg transition-transform hover:scale-105" style={{ backgroundColor: primary }}>{cta}</a>
        </div>
      </section>
    );
  }
  return (
    <section className="px-6 py-20 text-center" style={{ background: `linear-gradient(135deg, ${primary}14, ${accent}22)` }}>
      <h1 className={`mx-auto max-w-3xl ${style.heroTitle}`} style={{ color: "#111827" }}>{heading}</h1>
      {section.subheading && <p className="mx-auto mt-4 max-w-xl text-lg" style={{ color: "#4b5563" }}>{section.subheading}</p>}
      <a href="#shop" className="mt-8 inline-block rounded-full px-7 py-3.5 text-base font-semibold text-white shadow-lg transition-transform hover:scale-105" style={{ backgroundColor: primary }}>{cta}</a>
    </section>
  );
}

function SectionHeading({ heading, subheading, accent, style }: { heading?: string; subheading?: string; accent: string; style: TemplateStyle }) {
  if (!heading && !subheading) return null;
  return (
    <div className="text-center">
      {heading && <h2 className={style.heading} style={{ color: "#111827" }}>{heading}</h2>}
      {style.rule && <div className="mx-auto mt-3 h-1 w-16 rounded-full" style={{ backgroundColor: accent }} />}
      {subheading && <p className="mx-auto mt-4 max-w-xl text-base" style={{ color: "#6b7280" }}>{subheading}</p>}
    </div>
  );
}

// ProductCard renders one of the template card variants. `interactive` makes the
// whole card clickable (storefront); the editor preview leaves it inert.
function ProductCard({ p, primary, style, onClick, interactive }: { p: Product; primary: string; style: TemplateStyle; onClick: () => void; interactive: boolean }) {
  const isService = p.kind === "service";
  const clickable = interactive ? "cursor-pointer" : "";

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
          {p.price && (
            <span className="absolute right-2 top-2 rounded-md bg-white/95 px-2 py-1 text-xs font-bold shadow-sm" style={{ color: primary }}>{p.price}</span>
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
        className={`group overflow-hidden bg-white ${style.radius} ${clickable} ${interactive ? "transition-colors" : ""}`}
        style={{ border: "1px solid #ececec" }}
      >
        {p.image_url ? (
          // eslint-disable-next-line @next/next/no-img-element
          <img src={p.image_url} alt={p.name} className="aspect-[4/3] w-full object-cover" />
        ) : (
          <div className="grid aspect-[4/3] w-full place-items-center text-sm" style={{ backgroundColor: "#f7f7f7", color: "#9ca3af" }}>{p.name}</div>
        )}
        <div className="p-5 text-center">
          <h3 className="text-sm font-semibold" style={{ color: "#111827" }}>{p.name}</h3>
          {p.price && <div className="mt-1 text-sm font-bold" style={{ color: primary }}>{p.price}</div>}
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
      className={`group overflow-hidden bg-white shadow-sm transition-all ${style.radius} ${interactive ? "cursor-pointer hover:-translate-y-0.5 hover:shadow-md" : ""}`}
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
