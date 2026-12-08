// Business verticals: a workspace's look + nav (docs/plans/PET_MODE_PLAN.md, rulings 1 and 3).
// The server's `workspaces.vertical` is the source; GET /api/pet/status reports it. Any value
// outside this allow-list is treated as the standard CRM.

export const VERTICALS = ["pet_shop"] as const;
export type Vertical = (typeof VERTICALS)[number];

/** Verticals that render light-only in v1 (PET_MODE_PLAN ruling 4). */
export const LIGHT_ONLY_VERTICALS: readonly Vertical[] = ["pet_shop"];

/** localStorage key the anti-flash head script (app/layout.tsx) and VerticalProvider share. */
export const VERTICAL_CACHE_KEY = "ss-vertical";
/** `<html>` attribute the vertical's token block in globals.css hangs off. */
export const VERTICAL_ATTR = "data-vertical";
/** The saved light/dark choice (owned by the Sidebar toggle). A vertical never overwrites it. */
export const THEME_KEY = "od-theme";

// ── Pages rendered without the CRM shell (Chrome decides by these) ─────────────
/** Public pages: no chrome, no auth. */
export const PUBLIC_PREFIXES = ["/chat/", "/storefront/", "/review/"] as const;
/** The platform admin panel (its own shell). */
export const ADMIN_PREFIX = "/admin";
/** Auth pages: full-screen, no sidebar, no auth guard. */
export const AUTH_PATHS = ["/login", "/signup", "/forgot-password", "/reset-password"] as const;
/** Website builder: full-screen immersive flow (auth-guarded, no sidebar). */
export const FULLSCREEN_PATHS = ["/website/new", "/website/editor", "/website/preview"] as const;

/** Path prefixes where VerticalProvider is NOT mounted, so <html> must never carry a
 *  vertical there (head script + Chrome). The auth prefixes are wider than AUTH_PATHS
 *  on purpose: an expired session must not leak the pet look onto any auth screen. */
export const NO_VERTICAL_PREFIXES: readonly string[] = [
  ...PUBLIC_PREFIXES,
  ADMIN_PREFIX,
  "/login",
  "/signup",
  "/forgot",
  "/reset",
  "/auth",
  ...FULLSCREEN_PATHS,
];

export function isNoVerticalPath(pathname: string | null | undefined): boolean {
  const p = pathname ?? "";
  return NO_VERTICAL_PREFIXES.some((x) => p.startsWith(x));
}

export function isVertical(v: unknown): v is Vertical {
  return typeof v === "string" && (VERTICALS as readonly string[]).includes(v);
}

export function isLightOnly(v: Vertical | null): boolean {
  return v !== null && LIGHT_ONLY_VERTICALS.includes(v);
}

export function readCachedVertical(): Vertical | null {
  try {
    const v = localStorage.getItem(VERTICAL_CACHE_KEY);
    return isVertical(v) ? v : null;
  } catch {
    return null;
  }
}

/** The saved theme preference, untouched by any vertical. */
export function savedTheme(): "light" | "dark" {
  try {
    return localStorage.getItem(THEME_KEY) === "dark" ? "dark" : "light";
  } catch {
    return "light";
  }
}

/** Stamps (or clears) the vertical on <html> and in the cache, and applies the theme it implies. */
export function applyVertical(v: Vertical | null): void {
  try {
    if (v) localStorage.setItem(VERTICAL_CACHE_KEY, v);
    else localStorage.removeItem(VERTICAL_CACHE_KEY);
  } catch {
    /* storage blocked: the attribute still applies for this page */
  }
  stamp(v);
}

/** Client-side move to a shell-less page: drop the look from <html> but keep the cache
 *  (VerticalProvider re-stamps it on the way back). A no-op for the standard CRM. */
export function unstampVertical(): void {
  if (document.documentElement.hasAttribute(VERTICAL_ATTR)) stamp(null);
}

/** Sign-out: forget the vertical so the next account on this device starts from the standard CRM. */
export function clearVerticalCache(): void {
  applyVertical(null);
}

function stamp(v: Vertical | null): void {
  const root = document.documentElement;
  if (v) root.setAttribute(VERTICAL_ATTR, v);
  else root.removeAttribute(VERTICAL_ATTR);
  root.setAttribute("data-theme", isLightOnly(v) ? "light" : savedTheme());
}
