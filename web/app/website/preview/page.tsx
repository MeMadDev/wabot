"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { api, type Product, type WebsiteConfig } from "@/lib/api";
import SiteRenderer from "@/components/website/SiteRenderer";

// Full-tab preview of the saved draft — the site as it will publish, rendered
// with the same SiteRenderer, in a clean full-width tab. Read-only (inert cart).
export default function WebsitePreview() {
  const router = useRouter();
  const [config, setConfig] = useState<WebsiteConfig | null>(null);
  const [products, setProducts] = useState<Product[]>([]);
  const [missing, setMissing] = useState(false);

  useEffect(() => {
    api.getWebsite().then((s) => {
      if (s.exists) setConfig(s.config);
      else setMissing(true);
    }).catch(() => setMissing(true));
    api.listCatalogue().then(setProducts).catch(() => {});
  }, []);

  if (missing) {
    return (
      <div className="grid min-h-screen place-items-center p-8 text-center" style={{ backgroundColor: "var(--bg-app)" }}>
        <div>
          <p className="text-sm" style={{ color: "var(--text-muted)" }}>No website to preview yet.</p>
          <button onClick={() => router.push("/website/new")} className="mt-4 rounded-xl px-5 py-2.5 text-sm font-semibold text-white" style={{ backgroundColor: "var(--brand)" }}>
            Create your website
          </button>
        </div>
      </div>
    );
  }
  if (!config) {
    return <div className="grid min-h-screen place-items-center text-sm" style={{ color: "var(--text-muted)" }}>Loading preview…</div>;
  }

  return (
    <div className="min-h-screen bg-white">
      {/* Floating preview bar */}
      <div className="fixed bottom-4 left-1/2 z-50 flex -translate-x-1/2 items-center gap-3 rounded-full px-4 py-2 text-sm text-white shadow-lg" style={{ backgroundColor: "#111827" }}>
        <span className="font-medium">👁 Preview</span>
        <button onClick={() => window.close()} className="rounded-full bg-white/15 px-3 py-1 text-xs font-semibold hover:bg-white/25">Close</button>
      </div>
      <SiteRenderer config={config} products={products} />
    </div>
  );
}
