import type { MetadataRoute } from "next";
import { headers } from "next/headers";
import { storefrontSlug } from "@/lib/host";
import { storefrontUrl } from "@/lib/config";
import { loadSite } from "@/lib/storefront";

// Per-store sitemap. Home + every S9 standalone page (About/Contact/policies) + every
// active product's /p/<handle> page — so Google discovers the whole storefront. The CRM
// host returns an empty sitemap (nothing to index).
export default async function sitemap(): Promise<MetadataRoute.Sitemap> {
  const host = (await headers()).get("host") ?? "";
  const slug = storefrontSlug(host);
  if (!slug) return [];
  const base = storefrontUrl(slug);
  const out: MetadataRoute.Sitemap = [{ url: base, changeFrequency: "weekly", priority: 1 }];

  const site = await loadSite(slug);
  if (!site) return out;

  // Standalone pages (policy pages live under /policies/<handle>).
  for (const p of site.config.pages || []) {
    const path = p.kind === "policy" ? `/policies/${p.handle}` : `/${p.handle}`;
    out.push({ url: `${base}${path}`, changeFrequency: "monthly", priority: 0.5 });
  }
  // Every active product page.
  for (const handle of site.productHandles || []) {
    out.push({ url: `${base}/p/${handle}`, changeFrequency: "weekly", priority: 0.7 });
  }
  return out;
}
