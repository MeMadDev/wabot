import type { NextConfig } from "next";

// origin returns the scheme://host[:port] of a URL, or "" when unparseable.
function origin(u: string): string {
  try {
    return new URL(u).origin;
  } catch {
    return "";
  }
}

// The SmartSeller API origin the storefront's client calls (quote/order/pay/account/
// reviews). Mirrors lib/config API_BASE + BACKEND_URL (kept in sync deliberately —
// importing app modules into the config loader is avoided so a bad import can never
// break the whole app). NEXT_PUBLIC_API_BASE bakes in at build.
const API_ORIGINS = Array.from(
  new Set(
    [
      origin(process.env.NEXT_PUBLIC_API_BASE ?? ""),
      "https://wabot-2v0w.onrender.com", // BACKEND_URL (lib/config.ts) — Render backend
      process.env.NODE_ENV !== "production" ? "http://localhost:8080" : "",
    ].filter(Boolean),
  ),
).join(" ");

// Storefront Content-Security-Policy (WEBSITE_V4 security hardening — MEDIUM-1;
// defense-in-depth for the S4 iframe/colour HIGHs). SCOPED to the public storefront
// route ONLY (source: /storefront/:path*), so it NEVER touches the CRM (/, /bots,
// /help, /website/editor, …) — those live on app.smartseller.in and are never served
// under /storefront. A <slug>.smartseller.in request is internally rewritten by
// middleware to /storefront/<slug>, so live storefront subdomains resolve under this
// source too (QA should confirm the header on a real subdomain).
//
// Every directive enumerates exactly what a live storefront needs at runtime so the
// policy HARDENS without breaking commerce:
//   connect-src — SmartSeller API (orders/pay), Razorpay, India-Post PIN lookup
//   script-src  — Razorpay Checkout.js (+ 'unsafe-inline' for Next/JSON-LD; eval dev-only)
//   style-src   — inline styles (scheme CSS vars) + the Google Fonts stylesheet
//   font-src    — Google Fonts files
//   frame-src   — Google-Maps + YouTube (nocookie) + Instagram embeds (allow-listed) + Razorpay Checkout iframe
//   img-src     — product photos from any https host + data: URIs
//   frame-ancestors 'self' — anti-clickjacking
const isDev = process.env.NODE_ENV !== "production";
const storefrontCSP = [
  "default-src 'self'",
  "base-uri 'self'",
  "object-src 'none'",
  "img-src 'self' https: data:",
  "style-src 'self' 'unsafe-inline' https://fonts.googleapis.com",
  "font-src 'self' https://fonts.gstatic.com data:",
  `script-src 'self' 'unsafe-inline' https://*.razorpay.com${isDev ? " 'unsafe-eval'" : ""}`,
  `connect-src 'self' ${API_ORIGINS} https://*.razorpay.com https://api.postalpincode.in`,
  "frame-src https://www.google.com https://maps.google.com https://google.com https://www.youtube-nocookie.com https://www.instagram.com https://*.razorpay.com",
  "frame-ancestors 'self'",
]
  .join("; ")
  .replace(/\s+/g, " ")
  .trim();

const nextConfig: NextConfig = {
  // IA move (2026-07): WhatsApp broadcasts split out to /broadcasts; the old Marketing
  // sub-pages retired. Safety net for bookmarks/notification deep-links — all internal
  // links already point at the new routes. Temporary (307) to stay reversible; query
  // params (e.g. the Daily Brief's ?prefill=) pass through automatically.
  async redirects() {
    return [
      { source: "/marketing/campaigns", destination: "/broadcasts/campaigns", permanent: false },
      { source: "/marketing/templates", destination: "/broadcasts/templates", permanent: false },
      { source: "/marketing/contacts", destination: "/customers", permanent: false },
      { source: "/marketing/automations", destination: "/broadcasts", permanent: false },
    ];
  },
  async headers() {
    return [
      {
        // Every response: no MIME sniffing, no full-URL referrer leak to third
        // parties, HTTPS pinned, and no camera/location access (the microphone
        // stays available to our own pages for voice input).
        source: "/:path*",
        headers: [
          { key: "X-Content-Type-Options", value: "nosniff" },
          { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
          { key: "Strict-Transport-Security", value: "max-age=63072000; includeSubDomains" },
          { key: "Permissions-Policy", value: "camera=(), geolocation=(), microphone=(self)" },
        ],
      },
      {
        // Anti-clickjacking for the CRM (login, inbox, billing, admin). Excludes
        // /chat/* — the embeddable chat widget merchants iframe on their own sites —
        // and /storefront/*, which carries its own CSP below.
        source: "/((?!chat/|storefront/).*)",
        headers: [
          { key: "X-Frame-Options", value: "SAMEORIGIN" },
          { key: "Content-Security-Policy", value: "frame-ancestors 'self'" },
        ],
      },
      {
        // The push service worker: always re-checked, so a fix reaches every phone at once.
        source: "/sw.js",
        headers: [{ key: "Cache-Control", value: "no-cache, no-store, must-revalidate" }],
      },
      {
        // Storefront pages only — the CRM is never under /storefront (CRM stays uncapped).
        source: "/storefront/:path*",
        headers: [{ key: "Content-Security-Policy", value: storefrontCSP }],
      },
    ];
  },
};

export default nextConfig;
