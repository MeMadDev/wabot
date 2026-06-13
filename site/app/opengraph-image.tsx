import { ImageResponse } from "next/og";

// Branded social-share card (Next auto-attaches it as og:image + twitter:image).
// Generated at build — no binary asset to maintain.
export const alt = "SmartSeller — Grow your business. Automatically.";
export const size = { width: 1200, height: 630 };
export const contentType = "image/png";

export default function OpengraphImage() {
  return new ImageResponse(
    (
      <div
        style={{
          width: "100%",
          height: "100%",
          display: "flex",
          flexDirection: "column",
          justifyContent: "center",
          padding: 90,
          background: "#080E1C",
          color: "#ffffff",
          fontFamily: "sans-serif",
        }}
      >
        <div style={{ display: "flex", alignItems: "center", gap: 18 }}>
          <div
            style={{
              width: 60,
              height: 60,
              borderRadius: 16,
              background: "#f97316",
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
              fontSize: 38,
              fontWeight: 800,
            }}
          >
            S
          </div>
          <div style={{ fontSize: 36, fontWeight: 700 }}>SmartSeller</div>
        </div>
        <div style={{ marginTop: 44, fontSize: 72, fontWeight: 800, lineHeight: 1.05 }}>Grow your business.</div>
        <div style={{ fontSize: 72, fontWeight: 800, color: "#fb923c", lineHeight: 1.05 }}>Automatically.</div>
        <div style={{ marginTop: 30, fontSize: 30, color: "#94a3b8", maxWidth: 940 }}>
          AI website builder · WhatsApp AI · Instagram — one dashboard for India&apos;s small businesses.
        </div>
      </div>
    ),
    { ...size },
  );
}
