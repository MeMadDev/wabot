import type { MetadataRoute } from "next";
import { headers } from "next/headers";
import { PETS_URL, SITE_URL } from "@/lib/config";
import { isPetsHost } from "@/lib/host";

export default async function robots(): Promise<MetadataRoute.Robots> {
  const base = isPetsHost((await headers()).get("host")) ? PETS_URL : SITE_URL;
  return {
    rules: { userAgent: "*", allow: "/" },
    sitemap: `${base}/sitemap.xml`,
    host: base,
  };
}
