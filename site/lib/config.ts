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

/** Backend API base — serves the live, admin-editable price book at /public/plans.
 *  Override per-environment with NEXT_PUBLIC_API_BASE (baked in at build time). */
export const API_BASE =
  process.env.NEXT_PUBLIC_API_BASE ?? "https://wabot-2v0w.onrender.com";

/** Customer-facing support email + ready-to-use mailto link (dedicated product inbox). */
export const SUPPORT_EMAIL = "smartseller.service@gmail.com";
export const SUPPORT_MAILTO = `mailto:${SUPPORT_EMAIL}`;

/** The public-chat bot that powers the on-site "Ask Meera" widget. Lives in the
 *  smartseller.service account's CRM (WhatsApp section), public-enabled there.
 *  Override per-environment with NEXT_PUBLIC_ASSISTANT_BOT_ID. */
export const ASSISTANT_BOT_ID =
  process.env.NEXT_PUBLIC_ASSISTANT_BOT_ID ?? "smartseller-assistant";

/** SmartSeller Pets — the pet clinic / pet shop landing, served from its own subdomain
 *  by this same app (site/proxy.ts rewrites the host to the app/(pets) route group). */
export const PETS_HOST = `pets.${ROOT_DOMAIN}`;
export const PETS_URL = `https://${PETS_HOST}`;
