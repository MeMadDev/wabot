// Single source of truth (marketing site) for the product catalogue + pricing —
// the five pillars sold à la carte plus the All-Access bundle. Mirror of
// web/lib/products.ts (separate Next app — keep in sync). Code prices are the
// public defaults; the CRM serves the live, admin-editable prices. See
// PRODUCTS_PLAN.md and TEAM.md R1.
import { API_BASE, SIGNUP_URL } from "./config";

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

// ── Live pricing (loaded from the backend price book) ─────────────────────────

/** Numeric ₹ prices. Defaults mirror the code price book and act as the fallback
 *  before the live fetch resolves (or if the backend is unreachable) — so the page
 *  never renders a bare ₹0. */
export type LivePrices = {
  perProductMonthly: number;
  perProductYearly: number;
  allAccessMonthly: number;
  allAccessYearly: number;
};

export const DEFAULT_PRICES: LivePrices = {
  perProductMonthly: 99,
  perProductYearly: 1200,
  allAccessMonthly: 299,
  allAccessYearly: 2999,
};

type PlanRow = {
  sku: string;
  monthly_paise: number;
  yearly_paise: number;
  status: string;
};

/** Fetch the live, admin-editable price book (GET /public/plans) and reduce it to
 *  the four numbers the pricing section shows. Every pillar shares one à-la-carte
 *  price, so we read it off the first live pillar; the bundle comes from all_access.
 *  Falls back to DEFAULT_PRICES on any error. */
export async function fetchLivePrices(): Promise<LivePrices> {
  try {
    const res = await fetch(`${API_BASE}/public/plans`, { cache: "no-store" });
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    const data = (await res.json()) as { products?: PlanRow[] };
    const rows = data.products ?? [];
    const toRupees = (paise: number) => Math.round(paise / 100);
    const pillar =
      rows.find((p) => p.sku === "website") ?? rows.find((p) => p.status === "live" && p.sku !== "all_access");
    const bundle = rows.find((p) => p.sku === "all_access");
    return {
      perProductMonthly: pillar ? toRupees(pillar.monthly_paise) : DEFAULT_PRICES.perProductMonthly,
      perProductYearly: pillar ? toRupees(pillar.yearly_paise) : DEFAULT_PRICES.perProductYearly,
      allAccessMonthly: bundle ? toRupees(bundle.monthly_paise) : DEFAULT_PRICES.allAccessMonthly,
      allAccessYearly: bundle ? toRupees(bundle.yearly_paise) : DEFAULT_PRICES.allAccessYearly,
    };
  } catch {
    return DEFAULT_PRICES;
  }
}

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
