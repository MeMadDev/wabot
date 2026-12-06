// Host helpers for multi-tenant routing. A customer storefront is served from
// <slug>.smartseller.in; the CRM is app.smartseller.in. Used by the root layout,
// middleware, robots, and sitemap to tell them apart.
import { ROOT_DOMAIN } from "./config";

const RESERVED = new Set(["app", "www", "api", "admin", "mail", "static", "assets", "pets", "clinic"]);

// storefrontSlug returns the store slug for a <slug>.smartseller.in host, or null
// for the CRM/apex/reserved/dev hosts.
export function storefrontSlug(host: string): string | null {
  const h = (host || "").split(":")[0].toLowerCase();
  if (!h.endsWith("." + ROOT_DOMAIN)) return null;
  const sub = h.slice(0, h.length - (ROOT_DOMAIN.length + 1));
  if (!sub || sub.includes(".") || RESERVED.has(sub)) return null;
  // Strict DNS-label shape (defense-in-depth now that middleware preserves the request
  // path): reject anything a real slug can't contain — '/', '_', whitespace — so a
  // malformed Host header can never yield a slug like "evil/x".
  if (!/^[a-z0-9-]+$/.test(sub)) return null;
  return sub;
}

export function isStorefrontHost(host: string): boolean {
  return storefrontSlug(host) !== null;
}
