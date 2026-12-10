import type { Metadata } from "next";
import { notFound, permanentRedirect } from "next/navigation";
import type { PublicProductPage, PublicSite } from "@/lib/api";
import StorefrontApp from "@/components/website/StorefrontApp";
import { loadProductPage, loadSite, notFoundMeta, priceNumber, safeJsonLd, storeBasePath, storeURL } from "@/lib/storefront";

// S9 product detail PAGE — server-rendered, crawlable, 0 tokens. The handle's trailing
// id resolves the product (rename-safe); a drifted slug prefix 301s to the canonical.
// Emits Product + BreadcrumbList JSON-LD so Google can show rich results.

// productTitle expands the store's SEOTitlePattern (only {product}/{store}); else a
// sensible "{product} — {store}" default.
function productTitle(site: PublicSite, name: string): string {
  const pattern = (site.productTemplate?.seo_title_pattern || "").trim();
  const store = site.config.business?.name || "";
  if (pattern) return pattern.replace(/\{product\}/g, name).replace(/\{store\}/g, store);
  return store ? `${name} — ${store}` : name;
}

export async function generateMetadata({ params }: { params: Promise<{ slug: string; handle: string }> }): Promise<Metadata> {
  const { slug, handle } = await params;
  const [site, page] = await Promise.all([loadSite(slug), loadProductPage(slug, handle)]);
  if (!site || !page) return notFoundMeta();
  const p = page.product;
  const canonical = `${storeURL(slug)}/p/${page.canonicalHandle}`;
  const title = productTitle(site, p.name);
  const description = (p.description || p.details || site.config.business?.about || `${p.name} — ${site.config.business?.name || ""}`).slice(0, 160);
  const image = p.image_url || (p.images && p.images[0]);
  return {
    metadataBase: new URL(storeURL(slug)),
    title: { absolute: title },
    description,
    alternates: { canonical },
    robots: { index: true, follow: true },
    openGraph: {
      type: "website",
      url: canonical,
      siteName: site.config.business?.name,
      title,
      description,
      locale: "en_IN",
      ...(image ? { images: [{ url: image }] } : {}),
    },
    twitter: { card: "summary_large_image", title, description, ...(image ? { images: [image] } : {}) },
  };
}

// jsonLd → Product (offers + aggregateRating) + BreadcrumbList (Home / Shop / [Category] / Product).
function jsonLd(site: PublicSite, page: PublicProductPage, slug: string): object[] {
  const p = page.product;
  const base = storeURL(slug);
  const canonical = `${base}/p/${page.canonicalHandle}`;
  const price = priceNumber(p.price);
  const soldOut = (p.stock ?? "").trim() === "0";
  const product: Record<string, unknown> = { "@context": "https://schema.org", "@type": "Product", name: p.name };
  const img = p.image_url || (p.images && p.images[0]);
  if (img) product.image = img;
  if (p.description) product.description = p.description;
  if (p.category) product.category = p.category;
  if (price != null) {
    product.offers = {
      "@type": "Offer",
      price,
      priceCurrency: "INR",
      availability: soldOut ? "https://schema.org/OutOfStock" : "https://schema.org/InStock",
      url: canonical,
    };
  }
  if (page.rating && page.rating.count > 0) {
    product.aggregateRating = { "@type": "AggregateRating", ratingValue: page.rating.avg.toFixed(1), reviewCount: page.rating.count };
  }
  const crumbs: Record<string, unknown>[] = [
    { "@type": "ListItem", position: 1, name: "Home", item: base },
    { "@type": "ListItem", position: 2, name: "Shop", item: `${base}/#shop` },
  ];
  if (p.category) crumbs.push({ "@type": "ListItem", position: crumbs.length + 1, name: p.category });
  crumbs.push({ "@type": "ListItem", position: crumbs.length + 1, name: p.name, item: canonical });
  const breadcrumb = { "@context": "https://schema.org", "@type": "BreadcrumbList", itemListElement: crumbs };
  return [product, breadcrumb];
}

export default async function ProductRoute({ params }: { params: Promise<{ slug: string; handle: string }> }) {
  const { slug, handle } = await params;
  const [site, page] = await Promise.all([loadSite(slug), loadProductPage(slug, handle)]);
  if (!site || !page) notFound();
  const basePath = await storeBasePath(site.slug);
  // Rename-safe canonical: the id resolved the product; if the slug prefix drifted, 301
  // to the canonical handle (id-suffixed → never loops).
  if (handle !== page.canonicalHandle) permanentRedirect(`${basePath}/p/${page.canonicalHandle}`);
  return (
    <>
      <script type="application/ld+json" dangerouslySetInnerHTML={{ __html: safeJsonLd(jsonLd(site, page, slug)) }} />
      <StorefrontApp
        slug={site.slug}
        config={site.config}
        products={site.products || []}
        ratings={site.ratings}
        categoryOrder={site.categories}
        testimonials={site.testimonials}
        reviewsSummary={site.reviewsSummary}
        razorpaySecure={site.razorpaySecure}
        basePath={basePath}
        productTemplate={site.productTemplate}
        route={{ kind: "product", handle: page.canonicalHandle, data: page }}
      />
    </>
  );
}
