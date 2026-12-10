"use client";

// Browser tab titles for the CRM (most screens are client components, so they cannot
// export `metadata`). Menu routes take their menu label from lib/nav.ts (the active
// vertical's menu first, so /billing reads "Billing" in pet mode and "Subscriptions"
// otherwise); sub-routes and pages outside the menu are listed here. Pet mode brands the
// suffix "SmartSeller Pets". Server pages with their own metadata (help articles,
// storefronts) are left alone: pageTitle returns null for them.
import { useEffect } from "react";
import { BRAND } from "./config";
import { BOT_SETTINGS_LABEL, NAV, type NavConfig } from "./nav";
import { PETS_BRAND, PET_CUSTOMERS } from "./pets";

/** Server pages with their own metadata: their title is left alone. */
const OWN_METADATA = [/^\/help\/.+/, /^\/storefront\//];

/** Sub-routes, checked before the menu (a detail page under a menu route). */
const BEFORE_MENU: [RegExp, string | ((c: NavConfig) => string)][] = [
  [new RegExp(`^${PET_CUSTOMERS}/[^/]+$`), "Customer"],
  [/^\/customers\/[^/]+$/, "Customer"],
  [/^\/setup/, "Set up your bot"],
  [/^\/bots\/[^/]+\/chats/, "Conversations"],
  [/^\/bots\/[^/]+\/orders/, "Leads"],
  [/^\/bots\/[^/]+\/teach/, "Teach your bot"],
  [/^\/bots\/[^/]+\/settings/, (c) => BOT_SETTINGS_LABEL[c]],
  [/^\/bots\/[^/]+\/test/, "Test chat"],
  [/^\/bots\/[^/]+\/products/, "Products"],
  [/^\/bots\/[^/]+$/, "WhatsApp overview"],
  [/^\/broadcasts\/templates/, "Message templates"],
  [/^\/broadcasts\/automations/, "Order updates"],
  [/^\/broadcasts/, "Broadcasts"],
];

/** Pages that are not a menu link (menu sections without a page of their own, auth). */
const AFTER_MENU: [RegExp, string][] = [
  [/^\/website/, "Website"],
  [/^\/reviews/, "Reviews"],
  [/^\/instagram/, "Instagram"],
  [/^\/marketing/, "Marketing"],
  [/^\/payments/, "Payments"],
  [/^\/login/, "Log in"],
  [/^\/signup/, "Sign up"],
  [/^\/forgot-password/, "Reset your password"],
  [/^\/reset-password/, "Choose a new password"],
];

/** The menu label for a path: this menu first, then the other menus (a route that only
 *  another vertical lists, e.g. /customers in pet mode). */
function menuLabel(pathname: string, config: NavConfig): string | undefined {
  const order = [config, ...(Object.keys(NAV) as NavConfig[]).filter((c) => c !== config)];
  for (const c of order) {
    for (const e of NAV[c]) {
      if (!("href" in e) || !e.href) continue;
      if (pathname === e.href || (!e.exact && pathname.startsWith(`${e.href}/`))) return e.label;
    }
  }
  return undefined;
}

/** "Counter bill · SmartSeller Pets" / "Billing · SmartSeller"; null = leave the page's own title. */
export function pageTitle(pathname: string, config: NavConfig): string | null {
  if (OWN_METADATA.some((re) => re.test(pathname))) return null;
  const brand = config === "standard" ? BRAND : `${BRAND} ${PETS_BRAND}`;
  const sub = BEFORE_MENU.find(([re]) => re.test(pathname))?.[1];
  const name =
    (typeof sub === "function" ? sub(config) : sub) ??
    menuLabel(pathname, config) ??
    AFTER_MENU.find(([re]) => re.test(pathname))?.[1];
  return name ? `${name} · ${brand}` : null;
}

/** Keeps document.title on the route's title. Next re-renders its metadata <title> on
 *  navigation, possibly after this effect, so an observer on <head>'s children and the
 *  <title> text re-applies ours (apply() compares first, so it never loops). */
export function usePageTitle(pathname: string | null, config: NavConfig): void {
  useEffect(() => {
    const title = pathname ? pageTitle(pathname, config) : null;
    if (!title) return;
    const mo = new MutationObserver(() => apply());
    const watchTitle = () => {
      const el = document.head.querySelector("title");
      if (el) mo.observe(el, { childList: true, characterData: true, subtree: true });
    };
    const apply = () => {
      if (document.title !== title) document.title = title;
      watchTitle();
    };
    mo.observe(document.head, { childList: true });
    apply();
    return () => mo.disconnect();
  }, [pathname, config]);
}
