// Single source of truth (marketing site) for the product catalogue + pricing —
// the five pillars sold à la carte plus the All-Access bundle. Mirror of
// web/lib/products.ts (separate Next app — keep in sync). Code prices are the
// public defaults; the CRM serves the live, admin-editable prices. See
// PRODUCTS_PLAN.md and TEAM.md R1.
import { SIGNUP_URL } from "./config";

export type ProductSku =
  | "website"
  | "whatsapp"
  | "reviews"
  | "instagram"
  | "marketing";

export type SiteProduct = {
  sku: ProductSku;
  name: string;
  tagline: string;
  icon: string;
  status: "live" | "coming_soon";
  features: string[];
};

/** Per-product price (every pillar is the same à la carte price). */
export const PER_PRODUCT = { monthly: "₹99", yearly: "₹1,200" } as const;

/** The discounted bundle. */
export const ALL_ACCESS = {
  name: "All-Access",
  tagline: "Every product, one price — best value",
  monthly: "₹299",
  yearly: "₹2,999",
  features: [
    "All five pillars unlocked",
    "Website + WhatsApp + Reviews live",
    "Instagram + Marketing the moment they launch",
    "One simple renewal",
  ],
} as const;

/** Numeric range for SEO structured data (AggregateOffer), kept in one place. */
export const PRICE_RANGE = { low: "99", high: "299" } as const;

export const PRODUCTS: SiteProduct[] = [
  {
    sku: "website",
    name: "Website Builder",
    tagline: "An AI-built online store, live in minutes",
    icon: "🛍️",
    status: "live",
    features: ["AI-generated storefront", "Cart, checkout & orders", "SEO + branded share cards"],
  },
  {
    sku: "whatsapp",
    name: "WhatsApp AI",
    tagline: "A 24/7 AI assistant that never sleeps",
    icon: "💬",
    status: "live",
    features: ["Answers in seconds, in Hindi/Hinglish", "Takes orders & bookings", "Exact prices — never guessed"],
  },
  {
    sku: "reviews",
    name: "Reviews",
    tagline: "Turn happy customers into Google reviews",
    icon: "⭐",
    status: "live",
    features: ["Scan-to-review QR", "AI-drafted review text", "Private low-star feedback"],
  },
  {
    sku: "instagram",
    name: "Instagram Automation",
    tagline: "Turn followers into WhatsApp chats",
    icon: "📸",
    status: "coming_soon",
    features: ["Comment-to-DM funnels", "Auto-reply to DMs", "Instagram → WhatsApp"],
  },
  {
    sku: "marketing",
    name: "Digital Marketing",
    tagline: "Ads & broadcasts that bring customers",
    icon: "📣",
    status: "coming_soon",
    features: ["Google & Meta ads", "WhatsApp broadcasts", "All reporting in one place"],
  },
];

/** Deep-link to signup with products preselected (multi-select on the signup page). */
export function tryHref(...skus: ProductSku[]): string {
  const q = skus.length ? `?products=${skus.join(",")}` : "";
  return `${SIGNUP_URL}${q}`;
}
