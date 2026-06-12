import type { MetadataRoute } from "next";
import { headers } from "next/headers";
import { storefrontSlug } from "@/lib/host";
import { storefrontUrl } from "@/lib/config";

// Per-host robots.txt. A storefront subdomain is fully indexable and points to
// its own sitemap; the CRM (app.smartseller.in) is kept out of search results.
export default async function robots(): Promise<MetadataRoute.Robots> {
  const host = (await headers()).get("host") ?? "";
  const slug = storefrontSlug(host);
  if (slug) {
    const base = storefrontUrl(slug);
    return {
      rules: { userAgent: "*", allow: "/" },
      sitemap: `${base}/sitemap.xml`,
      host: base,
    };
  }
  // CRM dashboard / anything else — do not index.
  return { rules: { userAgent: "*", disallow: "/" } };
}
