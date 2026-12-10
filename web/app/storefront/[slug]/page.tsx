import type { Metadata } from "next";
import { notFound } from "next/navigation";
import type { Product, PublicSite } from "@/lib/api";
import StorefrontApp from "@/components/website/StorefrontApp";
import { heroPreloadImage, loadSite, notFoundMeta, priceNumber, safeJsonLd, storeBasePath, storeURL } from "@/lib/storefront";

// Public storefront — server-rendered (SSR), SEO-rich, and 0 tokens per view.
// We emit full metadata (canonical, Open Graph, Twitter, robots) + JSON-LD
// structured data (Store + Products) so Google can index and show rich results.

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
  if (!site) return notFoundMeta();

  const seo = site.config.seo || {};
  const biz = site.config.business || { name: "" };
  const url = storeURL(slug);
  const title = seo.title || biz.name;
  const description = seo.description || biz.about || biz.tagline || `${biz.name} — shop online.`;

  return {
    metadataBase: new URL(url),
    title: { absolute: title },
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

// jsonLd builds structured data for Google rich results: a Store + its Products for a
// store, or a single LocalBusiness for a landing page (WEBSITE_DOMAINS_LANDING_PLAN §5.1
// — a landing site sells nothing, so Store+Product would be misleading; LocalBusiness is
// the honest, rank-appropriate type for a coach/salon/clinic page).
function jsonLd(site: PublicSite, slug: string): object[] {
  const biz = site.config.business || { name: "" };
  const url = storeURL(slug);
  const img = firstImage(site.products || []);

  if (site.config.kind === "landing") {
    const lb: Record<string, unknown> = {
      "@context": "https://schema.org",
      "@type": "LocalBusiness",
      name: biz.name,
      url,
      description: biz.about || biz.tagline || site.config.seo?.description,
    };
    if (biz.phone) lb.telephone = biz.phone;
    if (biz.email) lb.email = biz.email;
    if (img) lb.image = img;
    if (biz.address) lb.address = { "@type": "PostalAddress", streetAddress: biz.address };
    if (biz.hours) lb.openingHours = biz.hours;
    return [lb];
  }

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

export default async function Storefront({
  params,
}: {
  params: Promise<{ slug: string }>;
}) {
  const { slug } = await params;
  const site = await loadSite(slug);
  if (!site) notFound();
  const basePath = await storeBasePath(site.slug);
  // Preload the home hero image (the LCP) so 4G fetches it first. Only when the hero
  // actually renders a full-bleed image on mobile (heroPreloadImage guards null). React
  // hoists this <link> into <head>. Pairs with the hero <img>'s fetchPriority="high".
  const heroImg = heroPreloadImage(site.config);

  return (
    <>
      {heroImg && <link rel="preload" as="image" href={heroImg} fetchPriority="high" />}
      <script
        type="application/ld+json"
        dangerouslySetInnerHTML={{ __html: safeJsonLd(jsonLd(site, slug)) }}
      />
      <StorefrontApp slug={site.slug} config={site.config} products={site.products || []} ratings={site.ratings} categoryOrder={site.categories} testimonials={site.testimonials} reviewsSummary={site.reviewsSummary} razorpaySecure={site.razorpaySecure} basePath={basePath} productTemplate={site.productTemplate} />
    </>
  );
}
