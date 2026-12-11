// Single source of truth for app-wide constants (domain, URLs, brand, support).
// Do NOT hardcode these values anywhere else — import from here. See TEAM.md R1
// ("single source of truth") and RESTRUCTURE_PLAN.md §3.5 (centralisation).

/** The apex domain. Storefronts are <slug>.${ROOT_DOMAIN}; the CRM is app.${ROOT_DOMAIN}. */
export const ROOT_DOMAIN = "smartseller.in";

/** The CRM's host (no scheme), e.g. for "open app.smartseller.in in Chrome". */
export const APP_HOST = `app.${ROOT_DOMAIN}`;

/** Product brand name (wordmark text). */
export const BRAND = "SmartSeller";

/** Minimum account password length (signup + password reset). Supabase Auth must
 *  be configured with the same or a lower minimum. */
export const MIN_PASSWORD_LENGTH = 8;

/** Customer-facing support email (dedicated product inbox). */
export const SUPPORT_EMAIL = "smartseller.service@gmail.com";

/** Meera, SmartSeller's own assistant bot (Go `bot.MeeraBotID`): the admin can't pause it (409). */
export const MEERA_BOT_ID = "smartseller-assistant";

/** The bot setup wizard: where "Connect WhatsApp" goes before the shop has a bot. */
export const SETUP_HREF = "/setup";

/** Base URL of the Go management API. NEXT_PUBLIC_* bakes in at build time. */
export const API_BASE =
  process.env.NEXT_PUBLIC_API_BASE ?? "http://localhost:8080";

/** Public base URL of the Go backend on Render (webhook + public APIs). The
 *  backend has no custom domain — this is its internal Render hostname. */
export const BACKEND_URL = "https://wabot-2v0w.onrender.com";

/** The WhatsApp webhook URL a business pastes into Meta when connecting a number. */
export const WEBHOOK_URL = `${BACKEND_URL}/webhook`;

/** Host (no scheme) of a published storefront, e.g. "myshop.smartseller.in". */
export function storefrontHost(slug: string): string {
  return `${slug}.${ROOT_DOMAIN}`;
}

/** Full https URL of a published storefront. */
export function storefrontUrl(slug: string): string {
  return `https://${storefrontHost(slug)}`;
}

/** Public review page input caps — mirror internal/reputation (maxReviewText,
 *  maxFeedback, maxContact); the server trims anything longer. */
export const REVIEW_TEXT_MAX = 1000;
export const REVIEW_FEEDBACK_MAX = 2000;
export const REVIEW_CONTACT_MAX = 120;
