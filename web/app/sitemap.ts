import type { MetadataRoute } from "next";
import { headers } from "next/headers";
import { storefrontSlug } from "@/lib/host";

// Per-store sitemap. Storefronts are single-page (SPA), so the sitemap is the
// store home; the CRM returns an empty sitemap (nothing to index).
export default async function sitemap(): Promise<MetadataRoute.Sitemap> {
  const host = (await headers()).get("host") ?? "";
  const slug = storefrontSlug(host);
  if (!slug) return [];
  const base = `https://${slug}.smartseller.in`;
  return [{ url: base, changeFrequency: "weekly", priority: 1 }];
}
