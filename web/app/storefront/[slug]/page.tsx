import type { Metadata } from "next";
import { notFound } from "next/navigation";
import type { Product, PublicSite } from "@/lib/api";
import StorefrontApp from "@/components/website/StorefrontApp";
import { API_BASE, storefrontUrl } from "@/lib/config";

// Public storefront — server-rendered (SSR), SEO-rich, and 0 tokens per view.
// We emit full metadata (canonical, Open Graph, Twitter, robots) + JSON-LD
// structured data (Store + Products) so Google can index and show rich results.

async function loadSite(slug: string): Promise<PublicSite | null> {
  try {
    const res = await fetch(`${API_BASE}/public/site/${encodeURIComponent(slug)}`, {
      next: { revalidate: 60 }, // cache 60s — viral pages don't hammer the API
    });
    if (!res.ok) return null;
    return (await res.json()) as PublicSite;
  } catch {
    return null;
  }
}

function storeURL(slug: string): string {
  return storefrontUrl(slug);
}

// priceNumber pulls a numeric value out of a display price ("Rs. 1,799.00" → 1799).
function priceNumber(p?: string): number | null {
  if (!p) return null;
  const m = p.replace(/,/g, "").match(/[0-9]+(\.[0-9]{1,2})?/);
  return m ? parseFloat(m[0]) : null;
}

function firstImage(products: Product[]): string | undefined {
  return products.find((p) => p.image_url)?.image_url;
}

export async function generateMetadata({
  params,
}: {
  params: Promise<{ slug: string }>;
}): Promise<Metadata> {
  const { slug } = await params;
  const site = await loadSite(slug);
  if (!site) return { title: "Not found", robots: { index: false, follow: false } };

  const seo = site.config.seo || {};
  const biz = site.config.business || { name: "" };
  const url = storeURL(slug);
  const title = seo.title || biz.name;
  const description = seo.description || biz.about || biz.tagline || `${biz.name} — shop online.`;

  return {
    metadataBase: new URL(url),
    title,
    description,
    keywords: seo.keywords,
    alternates: { canonical: url },
    robots: { index: true, follow: true },
    openGraph: {
      type: "website",
      url,
      siteName: biz.name,
      title,
      description,
      locale: "en_IN",
      // og:image is provided by the generated opengraph-image.tsx (branded card).
    },
    twitter: {
      card: "summary_large_image",
      title,
      description,
    },
  };
}

// jsonLd builds Store + Product structured data for Google rich results.
function jsonLd(site: PublicSite, slug: string): object[] {
  const biz = site.config.business || { name: "" };
  const url = storeURL(slug);
  const img = firstImage(site.products || []);

  const store: Record<string, unknown> = {
    "@context": "https://schema.org",
    "@type": "Store",
    name: biz.name,
    url,
    description: biz.about || biz.tagline || site.config.seo?.description,
  };
  if (biz.phone) store.telephone = biz.phone;
  if (img) store.image = img;
  if (biz.address) store.address = { "@type": "PostalAddress", streetAddress: biz.address };

  const products = (site.products || []).slice(0, 50).map((p) => {
    const price = priceNumber(p.price);
    const prod: Record<string, unknown> = {
      "@context": "https://schema.org",
      "@type": "Product",
      name: p.name,
    };
    if (p.image_url) prod.image = p.image_url;
    if (p.description) prod.description = p.description;
    if (price != null) {
      prod.offers = {
        "@type": "Offer",
        price,
        priceCurrency: "INR",
        availability: "https://schema.org/InStock",
        url,
      };
    }
    return prod;
  });

  return [store, ...products];
}

// safeJsonLd serializes structured data for embedding in a <script> tag. JSON.stringify
// does not escape "<", ">", "&", or the JS line separators, so a value containing
// "</script>" (e.g. a merchant/product name imported from an external store) would break
// out of the tag. Escaping these to their \uXXXX forms keeps the JSON identical to parsers
// while making tag/attribute breakout impossible.
function safeJsonLd(data: object[]): string {
  return JSON.stringify(data)
    .replace(/</g, "\\u003c")
    .replace(/>/g, "\\u003e")
    .replace(/&/g, "\\u0026")
    .replace(/\u2028/g, "\\u2028")
    .replace(/\u2029/g, "\\u2029");
}

export default async function Storefront({
  params,
}: {
  params: Promise<{ slug: string }>;
}) {
  const { slug } = await params;
  const site = await loadSite(slug);
  if (!site) notFound();

  return (
    <>
      <script
        type="application/ld+json"
        dangerouslySetInnerHTML={{ __html: safeJsonLd(jsonLd(site, slug)) }}
      />
      <StorefrontApp slug={site.slug} config={site.config} products={site.products || []} ratings={site.ratings} categoryOrder={site.categories} testimonials={site.testimonials} reviewsSummary={site.reviewsSummary} razorpaySecure={site.razorpaySecure} />
    </>
  );
}
