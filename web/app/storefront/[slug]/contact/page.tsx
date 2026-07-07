import type { Metadata } from "next";
import { notFound } from "next/navigation";
import type { PublicSite } from "@/lib/api";
import StorefrontApp from "@/components/website/StorefrontApp";
import { findPage, loadSite, notFoundMeta, pageMetadata, safeJsonLd, storeBasePath, storeURL } from "@/lib/storefront";

// S9 Contact page — served at /contact (click-to-contact: WhatsApp/call/email, no dead
// form). Only exists when the owner added a "contact" page. JSON-LD: ContactPage +
// LocalBusiness (name/phone/email/address so Google can surface the business).

const HANDLE = "contact";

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
  const local: Record<string, unknown> = { "@context": "https://schema.org", "@type": "LocalBusiness", name: biz.name, url: base };
  if (biz.phone) local.telephone = biz.phone;
  if (biz.email) local.email = biz.email;
  // Honest: publish the business address the store actually set (structured opening-hours
  // are intentionally omitted — a wrong schema is worse than none). The Contact page's
  // hours-location section still renders the real hours to visitors.
  if (biz.address) local.address = { "@type": "PostalAddress", streetAddress: biz.address };
  const image = (site.products || []).find((p) => p.image_url)?.image_url;
  if (image) local.image = image;
  const contact = { "@context": "https://schema.org", "@type": "ContactPage", name: `Contact ${biz.name}`, url: `${base}/${HANDLE}` };
  return [local, contact];
}

export default async function ContactRoute({ params }: { params: Promise<{ slug: string }> }) {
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
