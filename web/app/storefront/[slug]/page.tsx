import type { Metadata } from "next";
import { notFound } from "next/navigation";
import type { PublicSite } from "@/lib/api";
import SiteRenderer from "@/components/website/SiteRenderer";

// Public storefront — server-rendered (SSR), SEO-correct, and 0 tokens per view:
// it fetches the published WebsiteConfig + resolved product cards and renders the
// SAME SiteRenderer the editor preview uses. No LLM anywhere on this path.

const API_BASE = process.env.NEXT_PUBLIC_API_BASE ?? "http://localhost:8080";

async function loadSite(slug: string): Promise<PublicSite | null> {
  try {
    const res = await fetch(`${API_BASE}/public/site/${encodeURIComponent(slug)}`, {
      next: { revalidate: 60 }, // cache 60s — viral pages don't hammer the API
    });
    if (!res.ok) return null;
    return (await res.json()) as PublicSite;
  } catch {
    return null;
  }
}

export async function generateMetadata({
  params,
}: {
  params: Promise<{ slug: string }>;
}): Promise<Metadata> {
  const { slug } = await params;
  const site = await loadSite(slug);
  if (!site) return { title: "Not found" };
  const seo = site.config.seo || {};
  const name = site.config.business?.name || "";
  return {
    title: seo.title || name,
    description: seo.description || site.config.business?.tagline,
    keywords: seo.keywords,
    openGraph: {
      title: seo.title || name,
      description: seo.description || site.config.business?.tagline,
      type: "website",
    },
  };
}

export default async function Storefront({
  params,
}: {
  params: Promise<{ slug: string }>;
}) {
  const { slug } = await params;
  const site = await loadSite(slug);
  if (!site) notFound();

  return (
    <div className="min-h-screen bg-white">
      <SiteRenderer config={site.config} products={site.products || []} />
    </div>
  );
}
