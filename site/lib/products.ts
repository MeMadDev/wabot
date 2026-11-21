// Single source of truth (marketing site) for the channels + pricing — "one SmartSeller;
// choose the channels it runs" (outcome-named) plus the All-Access bundle. Mirror of
// web/lib/products.ts (separate Next app — keep in sync). Code prices are the
// public defaults; the CRM serves the live, admin-editable prices. See
// MANIFESTO_ALIGNMENT.md §4, PRODUCTS_PLAN.md and TEAM.md R1.
import { API_BASE, SIGNUP_URL } from "./config";

export type ProductSku =
  | "website"
  | "whatsapp"
  | "reviews"
  | "instagram"
  | "marketing";

/** The channel the site leads with at launch — a positioning choice (WhatsApp-first
 *  go-live), not inferable from any product's status. Consumed by Showcase (opens on
 *  this scenario) and Pricing (features this card in the mobile deck). */
export const LAUNCH_FLAGSHIP: ProductSku = "whatsapp";

export type SiteProduct = {
  sku: ProductSku;
  name: string;
  /** The OUTCOME this channel delivers (sell outcomes, not features — MANIFESTO). */
  outcome: string;
  tagline: string;
  icon: string;
  status: "live" | "coming_soon";
  /** Short 3-row summary — rendered by Deliverables cards. Keep terse. */
  features: string[];
  /** Concrete "What you get" deliverables — rendered by the Pricing cards so a
   *  first-time buyer knows exactly what they're paying for. Honest by rule:
   *  every line must match the LIVE product (or the announced coming-soon scope). */
  included: string[];
};

/** All-Access — your full SmartSeller, every channel at one price. Its PRICE comes from the
 *  backend price book (sku "all_access"), the single source of truth shared with admin.
 *  Consumed only by Pricing.tsx. */
export const ALL_ACCESS = {
  name: "All-Access",
  tagline: "Your full SmartSeller — every channel, one plan, one renewal",
  included: [
    "Every channel, unlocked — Website, WhatsApp and Reviews live today",
    "Instagram and Marketing included the moment they launch",
    "The Daily Business Brief in your dashboard every morning",
    "One customer view — every chat, order and review in one place",
    "One simple renewal — nothing charged automatically",
  ],
} as const;

/** Numeric range for SEO structured data (AggregateOffer). Static fallback; the
 *  live figures come from the backend at runtime (see LivePrices). Spans the
 *  cheapest product (Reviews, monthly) to the All-Access bundle (monthly). */
export const PRICE_RANGE = { low: "399", high: "1999" } as const;

// ── Live pricing — single source of truth: the backend price book ─────────────
// The admin sets prices per product in product_pricing (admin/pricing page); the
// backend serves them at GET /public/plans; this site reads the SAME data so the
// website and the admin can never disagree. Prices are stored per product (each
// pillar has its own ₹ price), so we keep a per-SKU map — never one shared number.

/** Both figures are PER-MONTH ₹. `monthly` = the monthly-plan (autopay) rate;
 *  `yearly` = the discounted monthly rate on the ANNUAL plan (charged once as ×12). */
export type Money = { monthly: number; yearly: number; quarterly?: number /* ₹ TOTAL for 3 months */ };

/** Whether a product is buyable today. Mirror of the backend price-book status
 *  (products.Status) — "hidden" means don't show it at all. */
export type ProductStatus = "live" | "coming_soon" | "hidden";

export type LivePrices = {
  /** Per-pillar ₹ price, keyed by SKU. */
  bySku: Record<ProductSku, Money>;
  /** Per-pillar live status, keyed by SKU — the admin price book wins over the
   *  hard-coded SiteProduct.status so the site never disagrees with the CRM. */
  statusBySku: Record<ProductSku, ProductStatus>;
  /** The All-Access bundle ₹ price. */
  allAccessMonthly: number;
  allAccessYearly: number;
  /** The All-Access bundle live status (shown "coming soon" when not live). */
  allAccessStatus: ProductStatus;
};

/** Fallback used only until the live fetch resolves (or if the backend is down) —
 *  so the page never flashes a bare ₹0. Mirrors the code defaults (PRODUCTS below). */
export const DEFAULT_PRICES: LivePrices = {
  bySku: {
    website: { monthly: 499, yearly: 399 },
    whatsapp: { monthly: 999, yearly: 0, quarterly: 2499 },
    reviews: { monthly: 399, yearly: 333 },
    instagram: { monthly: 699, yearly: 583 },
    marketing: { monthly: 699, yearly: 583 },
  },
  statusBySku: {
    website: "coming_soon",
    whatsapp: "live",
    reviews: "coming_soon",
    instagram: "coming_soon",
    marketing: "coming_soon",
  },
  allAccessMonthly: 1999,
  allAccessYearly: 1499,
  allAccessStatus: "coming_soon",
};

type PlanRow = {
  sku: string;
  monthly_paise: number;
  yearly_paise: number;
  quarterly_paise?: number;
  status: string;
};

const toRupees = (paise: number) => Math.round(paise / 100);

/** Coerce a raw backend status string into a known ProductStatus. */
function toStatus(raw: string | undefined, fallback: ProductStatus): ProductStatus {
  return raw === "live" || raw === "coming_soon" || raw === "hidden" ? raw : fallback;
}

/** Fetch the live, admin-editable price book (GET /public/plans) and keep EACH
 *  product's own price AND status. Falls back to DEFAULT_PRICES on any error. */
export async function fetchLivePrices(): Promise<LivePrices> {
  try {
    const res = await fetch(`${API_BASE}/public/plans`, { cache: "no-store" });
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    const data = (await res.json()) as { products?: PlanRow[] };
    const rows = data.products ?? [];

    // Start from defaults, then overlay every SKU the backend returns.
    const bySku: Record<ProductSku, Money> = { ...DEFAULT_PRICES.bySku };
    const statusBySku: Record<ProductSku, ProductStatus> = { ...DEFAULT_PRICES.statusBySku };
    for (const r of rows) {
      if (r.sku in bySku) {
        bySku[r.sku as ProductSku] = {
          monthly: toRupees(r.monthly_paise),
          yearly: toRupees(r.yearly_paise),
          quarterly: toRupees(r.quarterly_paise ?? 0),
        };
        statusBySku[r.sku as ProductSku] = toStatus(r.status, statusBySku[r.sku as ProductSku]);
      }
    }
    const bundle = rows.find((p) => p.sku === "all_access");
    return {
      bySku,
      statusBySku,
      allAccessMonthly: bundle ? toRupees(bundle.monthly_paise) : DEFAULT_PRICES.allAccessMonthly,
      allAccessYearly: bundle ? toRupees(bundle.yearly_paise) : DEFAULT_PRICES.allAccessYearly,
      allAccessStatus: toStatus(bundle?.status, DEFAULT_PRICES.allAccessStatus),
    };
  } catch {
    return DEFAULT_PRICES;
  }
}

export const PRODUCTS: SiteProduct[] = [
  {
    sku: "website",
    name: "Website + Store",
    outcome: "Sell online 24/7",
    tagline: "Your own online store, built for you and live in minutes",
    icon: "🛍️",
    status: "live",
    features: ["AI-generated storefront", "Cart, checkout & orders", "SEO + branded share cards"],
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
    outcome: "Never miss another customer",
    tagline: "Every message answered in seconds, day and night",
    icon: "💬",
    status: "live",
    features: ["Answers in seconds, in Hindi/Hinglish", "Takes orders & bookings", "Exact prices — never guessed"],
    included: [
      "24/7 automatic replies in Hindi, Hinglish & English",
      "10,000 messages a month included — then just ₹100 per 1,000",
      "Answers price & product questions from your exact catalogue — never makes up a price",
      "Takes orders & bookings right inside the chat",
      "Customisable message templates — you approve the exact wording",
      "Every enquiry captured as a lead in your dashboard",
      "Order status updates sent to customers automatically",
      "Step into any conversation yourself, anytime",
      "Marketing broadcasts to your customer list at ₹1 per template message",
    ],
  },
  {
    sku: "reviews",
    name: "Reviews",
    outcome: "Win more Google reviews",
    tagline: "Turn happy customers into Google reviews",
    icon: "⭐",
    status: "live",
    features: ["Scan-to-review QR", "AI-drafted review text", "Private low-star feedback"],
    included: [
      "A scan-to-review QR stand for your counter, bills or deliveries",
      "Customers scan and tap stars — no app, no typing",
      "A review page branded to your business — your name, your look",
      "Happy customers (4–5★) get a ready-drafted review and land on your Google page",
      "Low ratings (1–3★) come to you as private feedback only you see",
      "You choose which reviews appear on your website",
      "Every rating tracked in your dashboard, next to your chats and orders",
    ],
  },
  {
    sku: "instagram",
    name: "Instagram",
    outcome: "Turn followers into buyers",
    tagline: "DMs and comments answered, then carried into WhatsApp",
    icon: "📸",
    status: "coming_soon",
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
    tagline: "Ads and broadcasts that keep customers returning",
    icon: "📣",
    status: "coming_soon",
    features: ["Google & Meta ads", "WhatsApp broadcasts", "All reporting in one place"],
    included: [
      "WhatsApp broadcasts & campaigns to your customer list",
      "Google & Meta ads run from one place",
      "All reporting in one place",
    ],
  },
];

/** Deep-link to signup with products preselected (multi-select on the signup page). */
export function tryHref(...skus: ProductSku[]): string {
  const q = skus.length ? `?products=${skus.join(",")}` : "";
  return `${SIGNUP_URL}${q}`;
}
