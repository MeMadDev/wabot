import type { Metadata } from "next";
import { notFound } from "next/navigation";
import type { PublicSite } from "@/lib/api";
import StorefrontApp from "@/components/website/StorefrontApp";
import { findPage, loadSite, notFoundMeta, pageMetadata, safeJsonLd, storeBasePath, storeURL } from "@/lib/storefront";

// S9 About page — a standalone, section-composed page served at /about. Only exists when
// the owner added an "about" page (else 404 + noindex). JSON-LD: Organization + AboutPage.

const HANDLE = "about";

export async function generateMetadata({ params }: { params: Promise<{ slug: string }> }): Promise<Metadata> {
  const { slug } = await params;
  const site = await loadSite(slug);
  const page = site && findPage(site, HANDLE);
  if (!site || !page) return notFoundMeta();
  return pageMetadata(site, page, slug, `/${HANDLE}`);
}

function jsonLd(site: PublicSite, slug: string): object[] {
  const biz = site.config.business || { name: "" };
  const base = storeURL(slug);
  const org: Record<string, unknown> = { "@context": "https://schema.org", "@type": "Organization", name: biz.name, url: base };
  if (biz.phone) org.telephone = biz.phone;
  if (biz.email) org.email = biz.email;
  if (biz.address) org.address = { "@type": "PostalAddress", streetAddress: biz.address };
  const about = { "@context": "https://schema.org", "@type": "AboutPage", name: `About ${biz.name}`, url: `${base}/${HANDLE}`, description: biz.about || biz.tagline };
  return [org, about];
}

export default async function AboutRoute({ params }: { params: Promise<{ slug: string }> }) {
  const { slug } = await params;
  const site = await loadSite(slug);
  const page = site && findPage(site, HANDLE);
  if (!site || !page) notFound();
  const basePath = await storeBasePath(site.slug);
  return (
    <>
      <script type="application/ld+json" dangerouslySetInnerHTML={{ __html: safeJsonLd(jsonLd(site, slug)) }} />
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
        route={{ kind: "page", handle: HANDLE, page }}
      />
    </>
  );
}
