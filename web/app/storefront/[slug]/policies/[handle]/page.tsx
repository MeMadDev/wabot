import type { Metadata } from "next";
import { notFound } from "next/navigation";
import type { PublicSite, WebsitePage } from "@/lib/api";
import StorefrontApp from "@/components/website/StorefrontApp";
import { findPage, loadSite, notFoundMeta, pageMetadata, safeJsonLd, storeBasePath, storeURL } from "@/lib/storefront";

// S9 policy pages — Returns/Shipping/Privacy/Terms, served under /policies/<handle>
// (Shopify convention, footer-linked). Only a page whose kind is "policy" resolves here.
// JSON-LD: WebPage.

// resolvePolicy returns the policy page for a handle, or null (404) if it isn't a policy.
function resolvePolicy(site: PublicSite, handle: string): WebsitePage | null {
  const page = findPage(site, handle);
  return page && page.kind === "policy" ? page : null;
}

export async function generateMetadata({ params }: { params: Promise<{ slug: string; handle: string }> }): Promise<Metadata> {
  const { slug, handle } = await params;
  const site = await loadSite(slug);
  const page = site && resolvePolicy(site, handle);
  if (!site || !page) return notFoundMeta();
  return pageMetadata(site, page, slug, `/policies/${handle}`);
}

function jsonLd(site: PublicSite, page: WebsitePage, slug: string): object[] {
  const base = storeURL(slug);
  return [{
    "@context": "https://schema.org",
    "@type": "WebPage",
    name: page.title,
    url: `${base}/policies/${page.handle}`,
    isPartOf: { "@type": "WebSite", name: site.config.business?.name, url: base },
  }];
}

export default async function PolicyRoute({ params }: { params: Promise<{ slug: string; handle: string }> }) {
  const { slug, handle } = await params;
  const site = await loadSite(slug);
  const page = site && resolvePolicy(site, handle);
  if (!site || !page) notFound();
  const basePath = await storeBasePath(site.slug);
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
        route={{ kind: "page", handle, page }}
      />
    </>
  );
}
