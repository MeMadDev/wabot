import { ImageResponse } from "next/og";
import type { PublicSite } from "@/lib/api";

// Per-store share card — the image shown when a store link is pasted on WhatsApp,
// Instagram, Facebook, X, etc. Rendered on the fly in the store's own theme
// colours, with its hero product photo when available. Robust: if the API or an
// image fails, it still renders a clean branded card (a broken preview is worse
// than a plain one).

export const runtime = "nodejs";
export const size = { width: 1200, height: 630 };
export const contentType = "image/png";
export const alt = "Online store";

const API_BASE = process.env.NEXT_PUBLIC_API_BASE ?? "http://localhost:8080";

async function loadSite(slug: string): Promise<PublicSite | null> {
  try {
    const res = await fetch(`${API_BASE}/public/site/${encodeURIComponent(slug)}`, {
      next: { revalidate: 300 },
      signal: AbortSignal.timeout(4000),
    });
    return res.ok ? ((await res.json()) as PublicSite) : null;
  } catch {
    return null;
  }
}

// dataUrl fetches an image and inlines it (satori can't always load remote URLs
// reliably); returns null on any failure so we just skip the photo.
async function dataUrl(url?: string): Promise<string | null> {
  if (!url || !url.startsWith("http")) return null;
  try {
    const r = await fetch(url, { signal: AbortSignal.timeout(3000) });
    if (!r.ok) return null;
    const ct = r.headers.get("content-type") || "image/jpeg";
    if (!ct.startsWith("image/")) return null;
    const buf = Buffer.from(await r.arrayBuffer());
    if (buf.byteLength > 4_000_000) return null; // skip very large images
    return `data:${ct};base64,${buf.toString("base64")}`;
  } catch {
    return null;
  }
}

export default async function Image({ params }: { params: Promise<{ slug: string }> }) {
  const { slug } = await params;
  const site = await loadSite(slug);

  const biz = site?.config?.business ?? { name: slug, tagline: "" };
  const theme = site?.config?.theme ?? {};
  const primary = (theme.primary as string) || "#b45309";
  const accent = (theme.accent as string) || "#f59e0b";
  const name = biz.name || slug;
  const tagline =
    biz.tagline || site?.config?.seo?.description || biz.about?.slice(0, 110) || "Shop online";
  const heroSrc = (site?.products ?? []).find((p) => p.image_url)?.image_url;
  const hero = await dataUrl(heroSrc);
  const initial = (name.trim()[0] || "S").toUpperCase();

  return new ImageResponse(
    (
      <div
        style={{
          display: "flex",
          width: "100%",
          height: "100%",
          padding: 56,
          background: `linear-gradient(135deg, ${primary}, ${accent})`,
          fontFamily: "sans-serif",
        }}
      >
        <div
          style={{
            display: "flex",
            flex: 1,
            background: "#ffffff",
            borderRadius: 36,
            padding: 56,
            alignItems: "center",
            gap: 48,
          }}
        >
          {/* Left: text */}
          <div style={{ display: "flex", flexDirection: "column", flex: 1, justifyContent: "center" }}>
            <div
              style={{
                display: "flex",
                fontSize: 22,
                fontWeight: 700,
                letterSpacing: 3,
                textTransform: "uppercase",
                color: primary,
              }}
            >
              Online Store
            </div>
            <div style={{ display: "flex", fontSize: 68, fontWeight: 800, color: "#111827", lineHeight: 1.05, marginTop: 14 }}>
              {name.length > 42 ? name.slice(0, 42) + "…" : name}
            </div>
            <div style={{ display: "flex", fontSize: 30, color: "#4b5563", marginTop: 18, lineHeight: 1.25 }}>
              {tagline.length > 110 ? tagline.slice(0, 110) + "…" : tagline}
            </div>
            <div
              style={{
                display: "flex",
                alignSelf: "flex-start",
                marginTop: 34,
                padding: "12px 22px",
                borderRadius: 999,
                fontSize: 24,
                fontWeight: 600,
                color: "#fff",
                background: primary,
              }}
            >
              🛍  {slug}.smartseller.in
            </div>
          </div>

          {/* Right: hero photo or themed initial */}
          {hero ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img
              src={hero}
              alt=""
              width={380}
              height={420}
              style={{ width: 380, height: 420, objectFit: "cover", borderRadius: 28 }}
            />
          ) : (
            <div
              style={{
                display: "flex",
                width: 380,
                height: 420,
                borderRadius: 28,
                alignItems: "center",
                justifyContent: "center",
                fontSize: 200,
                fontWeight: 800,
                color: "#fff",
                background: `linear-gradient(135deg, ${primary}, ${accent})`,
              }}
            >
              {initial}
            </div>
          )}
        </div>

        {/* Footer brand mark */}
        <div
          style={{
            display: "flex",
            position: "absolute",
            bottom: 22,
            right: 40,
            fontSize: 20,
            fontWeight: 600,
            color: "rgba(255,255,255,0.9)",
          }}
        >
          Powered by SmartSeller
        </div>
      </div>
    ),
    { ...size },
  );
}
