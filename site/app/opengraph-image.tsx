import { ImageResponse } from "next/og";

// Branded social-share card (Next auto-attaches it as og:image + twitter:image).
// Generated at build — no binary asset to maintain.
export const alt = "SmartSeller — Grow your business. We'll handle the rest.";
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
          background: "#0C0A16",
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
              background: "linear-gradient(135deg, #5448D9 0%, #7B42E5 100%)",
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
        <div style={{ fontSize: 72, fontWeight: 800, color: "#b9a6f5", lineHeight: 1.05 }}>We&apos;ll handle the rest.</div>
        <div style={{ marginTop: 30, fontSize: 30, color: "#a39fb8", maxWidth: 940 }}>
          The Business Growth OS for India&apos;s small businesses — website, WhatsApp, orders &amp; more, handled.
        </div>
      </div>
    ),
    { ...size },
  );
}
