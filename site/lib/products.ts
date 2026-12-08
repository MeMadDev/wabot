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

/** Each plan's TOTAL in ₹ for its term (0 = not offered): monthly, 3 months, 12 months.
 *  Per-month prices + savings are derived (see billing helpers below). */
export type Money = { monthly: number; quarterly: number; annual: number };

export type Billing = "monthly" | "quarterly" | "yearly";
export const BILLING_MONTHS: Record<Billing, number> = { monthly: 1, quarterly: 3, yearly: 12 };

/** "₹8,999" — the one ₹ formatter for prices on the site. */
export const formatRupees = (n: number) => `₹${n.toLocaleString("en-IN")}`;

// ── Plan-term wording (one source for the main Pricing and the pets pricing) ──
/** The three plan terms as cards show them; a term with no price is not shown. */
export const PLAN_TERMS: readonly { billing: Billing; name: string; badge?: string }[] = [
  { billing: "monthly", name: "Monthly" },
  { billing: "quarterly", name: "3 Months", badge: "Popular" },
  { billing: "yearly", name: "Yearly", badge: "Best value" },
];
/** "1 month" · "3 months" · "12 months". */
export const termMonthsLabel = (b: Billing) => `${BILLING_MONTHS[b]} month${BILLING_MONTHS[b] === 1 ? "" : "s"}`;
export const BILLED_MONTHLY_LINE = "Billed every month · auto-renews";
/** "₹2,499 paid once for 3 months". */
export const paidOnceLine = (total: number, b: Billing) => `${formatRupees(total)} paid once for ${termMonthsLabel(b)}`;
/** "Save ₹2,989 (25%)". */
export const savingLabel = (amount: number, pct: number) => `Save ${formatRupees(amount)} (${pct}%)`;

/** ₹ total charged for the term (0 = not offered). */
export const termTotal = (m: Money, b: Billing) => (b === "monthly" ? m.monthly : b === "quarterly" ? m.quarterly : m.annual);
/** Effective ₹ per month on the term (rounded). */
export const perMonth = (m: Money, b: Billing) => (termTotal(m, b) > 0 ? Math.round(termTotal(m, b) / BILLING_MONTHS[b]) : 0);
/** ₹ saved vs paying monthly for the same months. */
export const saving = (m: Money, b: Billing) =>
  b === "monthly" || termTotal(m, b) <= 0 || m.monthly <= 0 ? 0 : Math.max(m.monthly * BILLING_MONTHS[b] - termTotal(m, b), 0);
export const savingPct = (m: Money, b: Billing) =>
  m.monthly > 0 && saving(m, b) > 0 ? Math.round((saving(m, b) / (m.monthly * BILLING_MONTHS[b])) * 100) : 0;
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
  allAccess: Money;
  /** The All-Access bundle live status (shown "coming soon" when not live). */
  allAccessStatus: ProductStatus;
};

/** Fallback used only until the live fetch resolves (or if the backend is down) —
 *  so the page never flashes a bare ₹0. Mirrors the code defaults (PRODUCTS below). */
export const DEFAULT_PRICES: LivePrices = {
  bySku: {
    website: { monthly: 99, quarterly: 0, annual: 948 },
    whatsapp: { monthly: 999, quarterly: 2499, annual: 8999 },
    reviews: { monthly: 99, quarterly: 0, annual: 948 },
    instagram: { monthly: 99, quarterly: 0, annual: 948 },
    marketing: { monthly: 99, quarterly: 0, annual: 948 },
  },
  statusBySku: {
    website: "coming_soon",
    whatsapp: "live",
    reviews: "coming_soon",
    instagram: "coming_soon",
    marketing: "coming_soon",
  },
  allAccess: { monthly: 299, quarterly: 0, annual: 2988 },
  allAccessStatus: "coming_soon",
};

export type PlanRow = {
  sku: string;
  monthly_paise: number;
  quarterly_paise?: number;
  annual_paise?: number;
  status: string;
};

const toRupees = (paise: number) => Math.round(paise / 100);

/** A price-book row as ₹ totals per term. */
export function moneyFromRow(r: PlanRow): Money {
  return {
    monthly: toRupees(r.monthly_paise),
    quarterly: toRupees(r.quarterly_paise ?? 0),
    annual: toRupees(r.annual_paise ?? 0),
  };
}

/** Coerce a raw backend status string into a known ProductStatus. */
function toStatus(raw: string | undefined, fallback: ProductStatus): ProductStatus {
  return raw === "live" || raw === "coming_soon" || raw === "hidden" ? raw : fallback;
}

// One request per 60 s per tab: every section shares the same in-flight/settled fetch
// (the backend rate-limits /public/plans per IP). A failed fetch is never cached.
const PLANS_TTL_MS = 60_000;
let plans: { at: number; rows: Promise<PlanRow[]> } | null = null;

/** The raw live price book (GET /public/plans). Rejects on any failure — callers that
 *  must never show a code price (the pets landing) handle the error themselves.
 *  `fresh` skips the shared result (a user-initiated retry). */
export function fetchPlanRows({ fresh = false }: { fresh?: boolean } = {}): Promise<PlanRow[]> {
  if (!fresh && plans && Date.now() - plans.at < PLANS_TTL_MS) return plans.rows;
  const rows = (async () => {
    const res = await fetch(`${API_BASE}/public/plans`, { cache: "no-store" });
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    const data = (await res.json()) as { products?: PlanRow[] };
    return data.products ?? [];
  })();
  const entry = { at: Date.now(), rows };
  plans = entry;
  rows.catch(() => {
    if (plans === entry) plans = null;
  });
  return rows;
}

/** Fetch the live, admin-editable price book (GET /public/plans) and keep EACH
 *  product's own price AND status. Falls back to DEFAULT_PRICES on any error. */
export async function fetchLivePrices(): Promise<LivePrices> {
  try {
    const rows = await fetchPlanRows();

    // Start from defaults, then overlay every SKU the backend returns.
    const bySku: Record<ProductSku, Money> = { ...DEFAULT_PRICES.bySku };
    const statusBySku: Record<ProductSku, ProductStatus> = { ...DEFAULT_PRICES.statusBySku };
    for (const r of rows) {
      if (r.sku in bySku) {
        bySku[r.sku as ProductSku] = moneyFromRow(r);
        statusBySku[r.sku as ProductSku] = toStatus(r.status, statusBySku[r.sku as ProductSku]);
      }
    }
    const bundle = rows.find((p) => p.sku === "all_access");
    return {
      bySku,
      statusBySku,
      allAccess: bundle ? moneyFromRow(bundle) : DEFAULT_PRICES.allAccess,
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
    tagline: "Turn every customer visit into a Google review",
    icon: "⭐",
    status: "live",
    features: ["Scan-to-review QR", "AI-drafted review text", "Optional private feedback"],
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
