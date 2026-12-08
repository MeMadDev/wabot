import type { MetadataRoute } from "next";
import { headers } from "next/headers";
import { PETS_URL, SITE_URL } from "@/lib/config";
import { isPetsHost } from "@/lib/host";

export default async function sitemap(): Promise<MetadataRoute.Sitemap> {
  if (isPetsHost((await headers()).get("host"))) {
    return [{ url: `${PETS_URL}/`, changeFrequency: "weekly", priority: 1 }];
  }
  return [
    { url: SITE_URL, changeFrequency: "weekly", priority: 1 },
    { url: `${SITE_URL}/privacy`, changeFrequency: "yearly", priority: 0.3 },
    { url: `${SITE_URL}/terms`, changeFrequency: "yearly", priority: 0.3 },
    { url: `${SITE_URL}/refund`, changeFrequency: "yearly", priority: 0.3 },
  ];
}
