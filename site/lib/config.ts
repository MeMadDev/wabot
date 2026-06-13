// Single source of truth for the marketing site's constants (domain, URLs, support).
// Do NOT hardcode these values anywhere else — import from here. This is a separate
// Next app from web/, so keep ROOT_DOMAIN / SUPPORT_EMAIL in sync with web/lib/config.ts.
// See TEAM.md R1 (single source of truth) and RESTRUCTURE_PLAN.md §3.5.

/** The apex domain. */
export const ROOT_DOMAIN = "smartseller.in";

/** The marketing site itself (apex). */
export const SITE_URL = `https://${ROOT_DOMAIN}`;

/** The CRM app. */
export const APP_URL = `https://app.${ROOT_DOMAIN}`;

/** Sign-up and login entry points (CTAs across the marketing site). */
export const SIGNUP_URL = `${APP_URL}/signup`;
export const LOGIN_URL = `${APP_URL}/login`;

/** Customer-facing support email + ready-to-use mailto link (dedicated product inbox). */
export const SUPPORT_EMAIL = "smartseller.service@gmail.com";
export const SUPPORT_MAILTO = `mailto:${SUPPORT_EMAIL}`;
