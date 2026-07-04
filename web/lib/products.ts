// Single source of truth (CRM side) for the channels SmartSeller can run + the
// All-Access bundle. Powers the signup multi-select, the sidebar product states,
// the dashboard channel cards, and the paywall. Outcome-led naming (sell outcomes,
// not features — MANIFESTO); SmartSeller is the doer.
//
// The price strings here are DEFAULTS for display; the live, admin-editable prices
// come from GET /api/products (product_pricing). Mirror of site/lib/products.ts
// (separate Next app — keep in sync). See MANIFESTO_ALIGNMENT.md §4, PRODUCTS_PLAN.md, TEAM.md R1.

export type ProductSku =
  | "website"
  | "whatsapp"
  | "reviews"
  | "instagram"
  | "marketing";

/** Entitlement state of a product for the current workspace. */
export type ProductState = "none" | "test" | "active" | "past_due" | "canceled";

export type Product = {
  sku: ProductSku;
  name: string;
  /** The OUTCOME this channel delivers (the headline; sell outcomes, not features). */
  outcome: string;
  tagline: string;
  icon: string; // emoji for now; swap for an icon component later
  status: "live" | "coming_soon";
  /** What "Try free" gives you (no payment). */
  test: string;
  /** What "Go live" (paid) unlocks. */
  live: string;
  features: string[];
};

// NOTE: prices are per-SKU in the product_pricing price book (served by
// GET /api/products) — never one shared number. These strings are display
// fallbacks only; keep them matching the price book (updated 2026-07-04).
export const ALL_ACCESS = {
  name: "All-Access",
  tagline: "Your full SmartSeller — every channel, one price",
  monthly: "₹1,999",
  yearly: "₹19,999",
  features: [
    "Every channel SmartSeller can run, unlocked",
    "Website + WhatsApp + Reviews + Instagram live today",
    "Marketing the moment it launches",
    "One simple renewal",
  ],
} as const;

export const PRODUCTS: Product[] = [
  {
    sku: "website",
    name: "Website + Store",
    outcome: "Sell online 24/7",
    tagline: "An AI-built online store, live in minutes",
    icon: "🛍️",
    status: "live",
    test: "Build, edit and preview your store free.",
    live: "Publish it live to your-shop.smartseller.in.",
    features: ["AI-generated storefront", "Cart & checkout", "SEO + share cards"],
  },
  {
    sku: "whatsapp",
    name: "WhatsApp AI",
    outcome: "Never miss a customer",
    tagline: "A 24/7 assistant that never sleeps",
    icon: "💬",
    status: "live",
    test: "Chat with your bot in the in-app Test Chat free.",
    live: "Connect your real WhatsApp number and go live.",
    features: ["Answers in seconds", "Takes orders & bookings", "Exact prices, no guesswork"],
  },
  {
    sku: "reviews",
    name: "Reviews",
    outcome: "Win more Google reviews",
    tagline: "Turn happy customers into Google reviews",
    icon: "⭐",
    status: "live",
    test: "Try the star-rating flow and AI suggestions free.",
    live: "Activate your QR + Google review link.",
    features: ["QR at the counter", "AI-drafted review text", "Private low-star feedback"],
  },
  {
    sku: "instagram",
    name: "Instagram",
    outcome: "Turn followers into buyers",
    tagline: "Turn followers into WhatsApp chats",
    icon: "📸",
    status: "live",
    test: "Set up your comment-to-DM funnels and auto-replies free.",
    live: "Connect your Instagram and turn followers into chats.",
    features: ["Comment-to-DM funnels", "Auto-reply to DMs", "Instagram → WhatsApp"],
  },
  {
    sku: "marketing",
    name: "Marketing",
    outcome: "Bring customers back",
    tagline: "Ads & broadcasts that bring customers",
    icon: "📣",
    status: "coming_soon",
    test: "Coming soon.",
    live: "Coming soon.",
    features: ["Google & Meta ads", "WhatsApp broadcasts", "All reporting in one place"],
  },
];

export const PRODUCT_MAP: Record<ProductSku, Product> = Object.fromEntries(
  PRODUCTS.map((p) => [p.sku, p]),
) as Record<ProductSku, Product>;

/** Parse a comma-separated ?products= value into known, live-or-coming SKUs. */
export function parseProductSkus(raw: string | null | undefined): ProductSku[] {
  if (!raw) return [];
  const known = new Set(PRODUCTS.map((p) => p.sku));
  return raw
    .split(",")
    .map((s) => s.trim())
    .filter((s): s is ProductSku => known.has(s as ProductSku));
}
