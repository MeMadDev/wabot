import type { CSSProperties } from "react";
import type { Product, WebsiteConfig, WebsiteSection } from "@/lib/api";

// SiteRenderer renders a WebsiteConfig into a themed storefront. It is a PURE
// presentational component (no client hooks) so the SAME code renders the
// editor's live preview AND the public SSR storefront — the preview is pixel-true
// to what publishes. All content comes from the config (LLM-written copy) and the
// products array (exact catalogue data); nothing is generated at render time
// (0 tokens per view).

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

export default function SiteRenderer({
  config,
  products,
}: {
  config: WebsiteConfig;
  products: Product[];
}) {
  const primary = config.theme?.primary || "#b45309";
  const accent = config.theme?.accent || "#f59e0b";
  const font = config.theme?.font || "Inter";
  const biz = config.business;
  const wa = waLink(biz.whatsapp || biz.phone, `Hi ${biz.name}, I found you on your website!`);

  const rootStyle = {
    // expose theme to children via custom properties
    ["--sp" as string]: primary,
    ["--sa" as string]: accent,
    fontFamily: `${font}, ui-sans-serif, system-ui, -apple-system, sans-serif`,
    color: "#1f2937",
    backgroundColor: "#ffffff",
  } as CSSProperties;

  const visible = (config.sections || []).filter((s) => s.visible !== false);

  return (
    <div style={rootStyle} className="min-h-full w-full">
      {/* Top bar */}
      <header
        className="sticky top-0 z-10 flex items-center justify-between px-5 py-3.5 backdrop-blur"
        style={{ backgroundColor: "rgba(255,255,255,0.85)", borderBottom: "1px solid #eee" }}
      >
        <span className="text-lg font-extrabold tracking-tight" style={{ color: primary }}>
          {biz.name}
        </span>
        {wa && (
          <a
            href={wa}
            target="_blank"
            rel="noreferrer"
            className="rounded-full px-4 py-2 text-sm font-semibold text-white"
            style={{ backgroundColor: primary }}
          >
            WhatsApp
          </a>
        )}
      </header>

      {visible.map((s, i) => (
        <SectionView key={i} section={s} products={productsFor(s, products)} biz={biz} primary={primary} accent={accent} wa={wa} />
      ))}

      {/* Footer */}
      <footer className="px-5 py-10 text-center text-sm" style={{ backgroundColor: "#0b1020", color: "#94a3b8" }}>
        <div className="font-semibold text-white">{biz.name}</div>
        {biz.address && <div className="mt-1">{biz.address}</div>}
        {biz.phone && <div className="mt-1">{biz.phone}</div>}
        <div className="mt-4 text-xs opacity-70">Powered by OnlineDukan</div>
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
}: {
  section: WebsiteSection;
  products: Product[];
  biz: WebsiteConfig["business"];
  primary: string;
  accent: string;
  wa: string | null;
}) {
  switch (section.type) {
    case "hero":
      return (
        <section
          className="px-6 py-20 text-center"
          style={{ background: `linear-gradient(135deg, ${primary}14, ${accent}22)` }}
        >
          <h1 className="mx-auto max-w-3xl text-4xl font-extrabold leading-tight sm:text-5xl" style={{ color: "#111827" }}>
            {section.heading || biz.name}
          </h1>
          {section.subheading && (
            <p className="mx-auto mt-4 max-w-xl text-lg" style={{ color: "#4b5563" }}>
              {section.subheading}
            </p>
          )}
          {(section.cta || wa) && wa && (
            <a
              href={wa}
              target="_blank"
              rel="noreferrer"
              className="mt-8 inline-block rounded-full px-7 py-3.5 text-base font-semibold text-white shadow-lg transition-transform hover:scale-105"
              style={{ backgroundColor: primary }}
            >
              {section.cta || "Chat on WhatsApp"}
            </a>
          )}
        </section>
      );

    case "services":
      return (
        <section className="px-6 py-16">
          <SectionHeading heading={section.heading} subheading={section.subheading} accent={accent} />
          <div className="mx-auto mt-10 grid max-w-5xl gap-5 sm:grid-cols-2 lg:grid-cols-3">
            {products.length === 0 && (
              <p className="col-span-full text-center text-sm" style={{ color: "#9ca3af" }}>
                Add products to your catalogue to feature them here.
              </p>
            )}
            {products.map((p) => (
              <ProductCard key={p.id} p={p} primary={primary} wa={wa} />
            ))}
          </div>
        </section>
      );

    case "gallery":
      return (
        <section className="px-6 py-16" style={{ backgroundColor: "#f9fafb" }}>
          <SectionHeading heading={section.heading} subheading={section.subheading} accent={accent} />
          <div className="mx-auto mt-10 grid max-w-5xl grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4">
            {products
              .filter((p) => p.image_url)
              .map((p) => (
                // eslint-disable-next-line @next/next/no-img-element
                <img
                  key={p.id}
                  src={p.image_url}
                  alt={p.name}
                  className="aspect-square w-full rounded-2xl object-cover"
                />
              ))}
          </div>
        </section>
      );

    case "about":
      return (
        <section className="px-6 py-16">
          <div className="mx-auto max-w-3xl text-center">
            <SectionHeading heading={section.heading || "About us"} accent={accent} />
            <p className="mt-6 whitespace-pre-line text-base leading-relaxed" style={{ color: "#4b5563" }}>
              {section.body || biz.about}
            </p>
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
                <p className="text-sm italic leading-relaxed" style={{ color: "#374151" }}>
                  “{it.body}”
                </p>
                {it.author && (
                  <p className="mt-3 text-sm font-semibold" style={{ color: primary }}>
                    — {it.author}
                  </p>
                )}
              </div>
            ))}
          </div>
        </section>
      );

    case "contact":
      return (
        <section className="px-6 py-16">
          <div className="mx-auto max-w-xl text-center">
            <SectionHeading heading={section.heading || "Get in touch"} subheading={section.subheading} accent={accent} />
            <div className="mt-8 space-y-2 text-base" style={{ color: "#4b5563" }}>
              {biz.phone && <div>📞 {biz.phone}</div>}
              {biz.email && <div>✉️ {biz.email}</div>}
              {biz.address && <div>📍 {biz.address}</div>}
              {biz.hours && <div>🕒 {biz.hours}</div>}
            </div>
            {wa && (
              <a
                href={wa}
                target="_blank"
                rel="noreferrer"
                className="mt-8 inline-block rounded-full px-7 py-3.5 text-base font-semibold text-white"
                style={{ backgroundColor: primary }}
              >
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
          {wa && (
            <a
              href={wa}
              target="_blank"
              rel="noreferrer"
              className="mt-6 inline-block rounded-full bg-white px-7 py-3.5 text-base font-semibold"
              style={{ color: primary }}
            >
              {section.cta || "Get started"}
            </a>
          )}
        </section>
      );

    default:
      return null;
  }
}

function SectionHeading({
  heading,
  subheading,
  accent,
}: {
  heading?: string;
  subheading?: string;
  accent: string;
}) {
  if (!heading && !subheading) return null;
  return (
    <div className="text-center">
      {heading && (
        <h2 className="text-3xl font-bold" style={{ color: "#111827" }}>
          {heading}
        </h2>
      )}
      <div className="mx-auto mt-3 h-1 w-16 rounded-full" style={{ backgroundColor: accent }} />
      {subheading && (
        <p className="mx-auto mt-4 max-w-xl text-base" style={{ color: "#6b7280" }}>
          {subheading}
        </p>
      )}
    </div>
  );
}

function ProductCard({ p, primary, wa }: { p: Product; primary: string; wa: string | null }) {
  const link =
    p.buy_url ||
    (wa ? wa.split("?")[0] + `?text=${encodeURIComponent(`Hi, I'm interested in ${p.name}`)}` : undefined);
  return (
    <div className="overflow-hidden rounded-2xl bg-white shadow-sm transition-shadow hover:shadow-md" style={{ border: "1px solid #eee" }}>
      {p.image_url ? (
        // eslint-disable-next-line @next/next/no-img-element
        <img src={p.image_url} alt={p.name} className="aspect-[4/3] w-full object-cover" />
      ) : (
        <div className="grid aspect-[4/3] w-full place-items-center text-sm" style={{ backgroundColor: "#f3f4f6", color: "#9ca3af" }}>
          {p.name}
        </div>
      )}
      <div className="p-4">
        <div className="flex items-start justify-between gap-2">
          <h3 className="text-sm font-semibold" style={{ color: "#111827" }}>
            {p.name}
          </h3>
          {p.price && (
            <span className="shrink-0 text-sm font-bold" style={{ color: primary }}>
              {p.price}
            </span>
          )}
        </div>
        {p.description && (
          <p className="mt-1 line-clamp-2 text-xs" style={{ color: "#6b7280" }}>
            {p.description}
          </p>
        )}
        {link && (
          <a
            href={link}
            target="_blank"
            rel="noreferrer"
            className="mt-3 block rounded-lg py-2 text-center text-xs font-semibold text-white"
            style={{ backgroundColor: primary }}
          >
            Order on WhatsApp
          </a>
        )}
      </div>
    </div>
  );
}
