// Single source of truth for app-wide constants (domain, URLs, brand, support).
// Do NOT hardcode these values anywhere else — import from here. See TEAM.md R1
// ("single source of truth") and RESTRUCTURE_PLAN.md §3.5 (centralisation).

/** The apex domain. Storefronts are <slug>.${ROOT_DOMAIN}; the CRM is app.${ROOT_DOMAIN}. */
export const ROOT_DOMAIN = "smartseller.in";

/** Product brand name (wordmark text). */
export const BRAND = "SmartSeller";

/** Customer-facing support email (dedicated product inbox). */
export const SUPPORT_EMAIL = "smartseller.service@gmail.com";

/** Base URL of the Go management API. NEXT_PUBLIC_* bakes in at build time. */
export const API_BASE =
  process.env.NEXT_PUBLIC_API_BASE ?? "http://localhost:8080";

/** Host (no scheme) of a published storefront, e.g. "myshop.smartseller.in". */
export function storefrontHost(slug: string): string {
  return `${slug}.${ROOT_DOMAIN}`;
}

/** Full https URL of a published storefront. */
export function storefrontUrl(slug: string): string {
  return `https://${storefrontHost(slug)}`;
}
