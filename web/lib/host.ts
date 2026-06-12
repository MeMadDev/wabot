// Host helpers for multi-tenant routing. A customer storefront is served from
// <slug>.smartseller.in; the CRM is app.smartseller.in. Used by the root layout,
// middleware, robots, and sitemap to tell them apart.

const RESERVED = new Set(["app", "www", "api", "admin", "mail", "static", "assets"]);
const ROOT = "smartseller.in";

// storefrontSlug returns the store slug for a <slug>.smartseller.in host, or null
// for the CRM/apex/reserved/dev hosts.
export function storefrontSlug(host: string): string | null {
  const h = (host || "").split(":")[0].toLowerCase();
  if (!h.endsWith("." + ROOT)) return null;
  const sub = h.slice(0, h.length - (ROOT.length + 1));
  if (!sub || sub.includes(".") || RESERVED.has(sub)) return null;
  return sub;
}

export function isStorefrontHost(host: string): boolean {
  return storefrontSlug(host) !== null;
}
