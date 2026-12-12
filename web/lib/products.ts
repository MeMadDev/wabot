// Single source of truth (CRM side) for the channels SmartSeller can run + the
// All-Access bundle. Powers the signup multi-select, the sidebar product states,
// the dashboard channel cards, and the paywall. Outcome-led naming (sell outcomes,
// not features — MANIFESTO); SmartSeller is the doer.
//
// The price strings here are DEFAULTS for display; the live, admin-editable prices
// come from GET /api/products (product_pricing). Mirror of site/lib/products.ts
// (separate Next app — keep in sync). See MANIFESTO_ALIGNMENT.md §4, PRODUCTS_PLAN.md, TEAM.md R1.

import type { ProductPrice } from "./api";
import { API_BASE, BRAND } from "./config";
import { saleStatus } from "./pricing";
import { PETS_BRAND } from "./pets";
import type { Vertical } from "./vertical";

export type ProductSku =
  | "website"
  | "whatsapp"
  | "reviews"
  | "instagram"
  | "marketing";

/** Entitlement state of a product for the current workspace. */
export type ProductState = "none" | "test" | "active" | "past_due" | "canceled";

/** Buyability of a product — mirror of the backend price-book status. */
export type ProductStatus = "live" | "coming_soon" | "hidden";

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
  /** Concrete "What you get" deliverables — rendered by the Subscriptions cards.
   *  Mirror of site/lib/products.ts `included` (keep in sync). Honest by rule:
   *  every line must match the LIVE product (or the announced coming-soon scope). */
  included: string[];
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
    "Each channel included the day it launches",
    "One simple renewal",
  ],
  /** "What you get" checklist for the Subscriptions cards (mirror of site/lib/products.ts). */
  included: [
    "Every channel, unlocked — each one included the day it launches",
    "The Daily Business Brief in your dashboard every morning",
    "One customer view — every chat, order and review in one place",
    "One renewal for every channel — cancel monthly autopay anytime",
  ],
} as const;

export const PRODUCTS: Product[] = [
  {
    sku: "website",
    name: "Website + Store",
    outcome: "Sell online 24/7",
    tagline: "An AI-built online store, live in minutes",
    icon: "🛍️",
    status: "coming_soon", // Phase 1: the live price book decides; keep defaults in step
    test: "Build, edit and preview your store free.",
    live: "Publish it live to your-shop.smartseller.in.",
    features: ["AI-generated storefront", "Cart & checkout", "SEO + share cards"],
    included: [
      "A professional storefront built for you — home, product pages, cart & checkout",
      "Your own store link on smartseller.in",
      "Online payments at checkout",
      "Every order lands in your dashboard — and on WhatsApp",
      "One shared catalogue — your website and WhatsApp AI always quote the same prices",
      "Design themes + an editor to change anything yourself",
      "SEO + branded share cards so customers find you on Google",
    ],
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
    included: [
      "24/7 automatic replies in Hindi, Hinglish & English",
      "10,000 messages a month included — then just ₹100 per 1,000",
      "Answers price & product questions from your exact catalogue — never makes up a price",
      "Takes orders & bookings right inside the chat",
      "Customisable message templates — you approve the exact wording",
      "Every enquiry captured as a lead in your dashboard",
      "Order status updates sent to customers automatically",
      "Step into any conversation yourself, anytime",
      "Broadcasts to your customer list — Meta bills template messages to your own WhatsApp account",
    ],
  },
  {
    sku: "reviews",
    name: "Reviews",
    outcome: "Win more Google reviews",
    tagline: "Turn every customer visit into a Google review",
    icon: "⭐",
    status: "coming_soon", // Phase 1: the live price book decides; keep defaults in step
    test: "Try the star-rating flow and AI suggestions free.",
    live: "Activate your QR + Google review link.",
    features: ["QR at the counter", "AI-drafted review text", "Optional private feedback"],
    included: [
      "A scan-to-review QR stand for your counter, bills or deliveries",
      "Customers scan and tap stars — no app, no typing",
      "A review page branded to your business — your name, your look",
      "Every customer is invited to post on Google, with a ready-drafted review that matches their rating",
      "Anyone can choose to send you private feedback instead",
      "You choose which reviews appear on your website",
      "Every rating tracked in your dashboard, next to your chats and orders",
    ],
  },
  {
    sku: "instagram",
    name: "Instagram",
    outcome: "Turn followers into buyers",
    tagline: "Turn followers into WhatsApp chats",
    icon: "📸",
    status: "coming_soon",
    test: "Coming soon.",
    live: "Coming soon.",
    features: ["Comment-to-DM funnels", "Auto-reply to DMs", "Instagram → WhatsApp"],
    included: [
      "Auto-replies to DMs, powered by the same AI as your WhatsApp",
      "Comment-to-DM funnels that turn comments into conversations",
      "Every Instagram chat in the same inbox as WhatsApp",
      "Instagram contacts saved to the same customer list as WhatsApp",
    ],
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
    included: [
      "WhatsApp broadcasts & campaigns to your customer list",
      "Google & Meta ads run from one place",
      "All reporting in one place",
    ],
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

const KNOWN_STATUS = new Set<ProductStatus>(["live", "coming_soon", "hidden"]);

/** Fetch the live per-product sale status from the PUBLIC price book, through the same
 *  rule as Billing (`saleStatus`: no row or no positive price = coming soon). Pre-auth
 *  safe (signup calls it), so it hits /public/plans, not /api/plans. On success every
 *  catalogue SKU plus "all_access" is in the map; a failed fetch returns {} and callers
 *  fall back to the code default. */
export async function fetchLiveStatuses(): Promise<Record<string, ProductStatus>> {
  try {
    const res = await fetch(`${API_BASE}/public/plans`, { cache: "no-store" });
    if (!res.ok) return {};
    const data = (await res.json()) as { products?: ProductPrice[] };
    const rows: Record<string, ProductPrice> = {};
    for (const r of data.products ?? []) {
      if (r?.sku && KNOWN_STATUS.has(r.status)) rows[r.sku] = r;
    }
    const out: Record<string, ProductStatus> = {};
    for (const sku of [...PRODUCTS.map((p) => p.sku as string), "all_access"]) out[sku] = saleStatus(rows[sku]);
    return out;
  } catch {
    return {};
  }
}

// ── Plans in a vertical (display only: the SKU, prices and checkout don't change) ──
/** A line under a plan's name in a vertical, e.g. what the plan does NOT include there. */
const VERTICAL_PLAN_NOTES: Partial<Record<Vertical, Partial<Record<string, string>>>> = {
  pet_shop: { whatsapp: "WhatsApp replies only, without the pet-shop tools." },
};

export function verticalPlanNote(sku: string, vertical: Vertical | null): string | undefined {
  return vertical ? VERTICAL_PLAN_NOTES[vertical]?.[sku] : undefined;
}

/** The pet shop vertical's SKU — its own product, never in PRODUCTS (not sold self-serve). */
export const PET_SHOP_SKU = "pet_shop";
/** The SmartSeller Pets row on Billing (PetToolsPlanRow's id) and the link to it: where a
 *  pet-mode paywall leads, since Pets starts with a free trial the owner asks for. */
export const PET_PLAN_ID = "pet-plan";
export const PET_PLAN_HREF = `/billing#${PET_PLAN_ID}`;

/** A plan's display name (All-Access, SmartSeller Pets or the catalogue name) — never the raw sku. */
export function planDisplayName(sku: string): string {
  if (sku === "all_access") return ALL_ACCESS.name;
  if (sku === PET_SHOP_SKU) return `${BRAND} ${PETS_BRAND}`;
  return PRODUCT_MAP[sku as ProductSku]?.name ?? sku;
}

/** SKUs a vertical's Billing page shows (null = every plan, the standard page). */
export const VERTICAL_PLAN_SKUS: Partial<Record<Vertical, readonly ProductSku[]>> = {
  pet_shop: ["whatsapp"],
};
