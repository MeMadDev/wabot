import { headers } from "next/headers";
import type { Metadata } from "next";
import type { PublicProductPage, PublicSite, WebsiteConfig, WebsitePage } from "@/lib/api";
import { API_BASE, storefrontUrl } from "@/lib/config";
import { storefrontSlug } from "@/lib/host";
import { resolveImageValue } from "@/components/website/scheme";
import { templateStyle } from "@/components/website/templateStyles";

// Shared server helpers for the storefront SSR routes (home + S9 product/About/Contact/
// Policy). One place for the public-API fetches, canonical URL, base path, and JSON-LD
// escaping — so every route stays consistent (R1 single source) and 0-token.

// loadSite fetches a published store's config/products/chrome. Cached 60s (viral pages
// don't hammer the API). null on any failure → the route renders notFound.
export async function loadSite(slug: string): Promise<PublicSite | null> {
  try {
    const res = await fetch(`${API_BASE}/public/site/${encodeURIComponent(slug)}`, { next: { revalidate: 60 } });
    if (!res.ok) return null;
    return (await res.json()) as PublicSite;
  } catch {
    return null;
  }
}

// loadProductPage fetches ONE product's detail (product + related + rating + reviews).
// null on 404 (inactive/missing) → the product route renders notFound + noindex.
export async function loadProductPage(slug: string, handle: string): Promise<PublicProductPage | null> {
  try {
    const res = await fetch(`${API_BASE}/public/site/${encodeURIComponent(slug)}/product/${encodeURIComponent(handle)}`, { next: { revalidate: 60 } });
    if (!res.ok) return null;
    return (await res.json()) as PublicProductPage;
  } catch {
    return null;
  }
}

// storeURL is a store's canonical origin (always the production subdomain, for
// canonical/OG tags — independent of how the page is served).
export function storeURL(slug: string): string {
  return storefrontUrl(slug);
}

// heroPreloadImage resolves the home hero's LCP image URL for an SSR <link rel="preload">,
// mirroring SiteRenderer's Hero resolution EXACTLY: the first visible `hero` section →
// resolveImageValue(settings.image, section.image). Returns null unless the effective hero
// layout renders that image FULL-BLEED on mobile — i.e. banner/centered (and the centered
// fallthrough for any non-split/editorial/compact id), which is the actual mobile LCP. A
// `split` hero HIDES its image on mobile (hidden md:block) and editorial/compact carry no
// image, so preloading those would waste 4G bandwidth (and warn "preloaded but not used").
// null ⇒ the route emits no preload (empty/no-image/text heroes unaffected).
export function heroPreloadImage(config: WebsiteConfig): string | null {
  const hero = (config.sections || []).find((s) => s.visible !== false && s.type === "hero");
  if (!hero) return null;
  const hs = (hero.settings ?? {}) as Record<string, unknown>;
  const { url } = resolveImageValue(hs.image, hero.image);
  if (!url) return null;
  const layoutSetting = typeof hs.layout === "string" ? hs.layout : "";
  const eff = layoutSetting && layoutSetting !== "auto" ? layoutSetting : templateStyle(config.template, config.theme?.template_version).hero;
  if (eff === "split" || eff === "editorial" || eff === "compact") return null; // no mobile full-bleed image
  return url;
}

// storeBasePath is "" when the page is served on the store subdomain (production), else
// "/storefront/<slug>" (path-based dev/preview) — so in-store <Link>s resolve either way.
export async function storeBasePath(slug: string): Promise<string> {
  const host = (await headers()).get("host") ?? "";
  return storefrontSlug(host) ? "" : `/storefront/${slug}`;
}

// safeJsonLd serializes structured data for a <script> tag. JSON.stringify does not
// escape "<", ">", "&" or the JS line separators, so a value containing "</script>"
// (e.g. an imported product name) would break out of the tag. Escaping to \uXXXX keeps
// the JSON identical to parsers while making tag/attribute breakout impossible.
export function safeJsonLd(data: object[]): string {
  return JSON.stringify(data)
    .replace(/</g, "\\u003c")
    .replace(/>/g, "\\u003e")
    .replace(/&/g, "\\u0026")
    .replace(new RegExp("\u2028", "g"), "\\u2028")
    .replace(new RegExp("\u2029", "g"), "\\u2029");
}

// priceNumber pulls a numeric value out of a display price ("Rs. 1,799.00" → 1799).
export function priceNumber(p?: string): number | null {
  if (!p) return null;
  const m = p.replace(/,/g, "").match(/[0-9]+(\.[0-9]{1,2})?/);
  return m ? parseFloat(m[0]) : null;
}

// notFoundMeta is the shared noindex metadata for a store page that can't resolve.
// Store titles are `absolute`: the CRM's "%s · SmartSeller" template (app/layout.tsx) must
// never brand a merchant's store.
export function notFoundMeta(): Metadata {
  return { title: { absolute: "Not found" }, robots: { index: false, follow: false } };
}

// findPage returns a published standalone page by handle (About/Contact/policies), or
// null (→ the route renders notFound). A page only exists if the owner added it.
export function findPage(site: PublicSite, handle: string): WebsitePage | null {
  return (site.config.pages || []).find((p) => p.handle === handle) || null;
}

// pageMetadata builds a standalone page's SEO metadata from its per-page SEO (with honest
// fallbacks to the page title + store). canonicalPath is the store-relative path
// ("/about", "/policies/refund-policy") — resolved against the production origin.
export function pageMetadata(site: PublicSite, page: WebsitePage, slug: string, canonicalPath: string): Metadata {
  const store = site.config.business?.name || "";
  const title = (page.seo?.title || (store ? `${page.title} — ${store}` : page.title)).trim();
  const description = (page.seo?.description || site.config.business?.about || site.config.business?.tagline || `${page.title}${store ? ` · ${store}` : ""}`).slice(0, 160);
  const canonical = `${storeURL(slug)}${canonicalPath}`;
  return {
    metadataBase: new URL(storeURL(slug)),
    title: { absolute: title },
    description,
    keywords: page.seo?.keywords,
    alternates: { canonical },
    robots: { index: true, follow: true },
    openGraph: { type: "website", url: canonical, siteName: store, title, description, locale: "en_IN" },
    twitter: { card: "summary_large_image", title, description },
  };
}
