// Single source of truth for the Help / Documentation Center content
// (categories + articles). Both /help and /help/[slug] read from here. Keep
// article bodies server-safe (no client hooks) so pages render on the server.
// See TEAM.md R1 (single source) + R3 (reuse before rebuild).
//
// Structure: one file per category (getting-started.tsx, whatsapp.tsx, …),
// each exporting { category, articles }. Adding an article = append one
// object to the right category file. Content rules are enforced at import
// time by validate.ts — a violation throws here, which fails `npm run build`
// (all /help pages are statically generated from this module).

import type { HelpArticle, HelpCategory } from "./types";
import { validateHelpContent } from "./validate";
import type { Vertical } from "@/lib/vertical";
import { VERTICAL_POPULAR_SLUGS, orderForVertical } from "./verticals";

import * as gettingStarted from "./getting-started";
import * as website from "./website";
import * as whatsapp from "./whatsapp";
import * as productsOrders from "./products-orders";
import * as reviews from "./reviews";
import * as customers from "./customers";
import * as instagram from "./instagram";
import * as marketing from "./marketing";
import * as billing from "./billing";
import * as troubleshooting from "./troubleshooting";
import * as petShop from "./pet-shop";

export type { HelpArticle, HelpCategory, HelpSection } from "./types";
export { VERTICAL_CATEGORIES, VERTICAL_POPULAR_SLUGS, categoryShownFor, orderForVertical } from "./verticals";

/** Category modules in display order (hub grid, docs rail, search groups). */
// Launched products first; Website, Reviews, Instagram and Marketing are "Coming soon"
// in Phase 1, so they come after everything an owner can use today.
const MODULES = [
  gettingStarted,
  whatsapp,
  productsOrders,
  customers,
  billing,
  troubleshooting,
  website,
  reviews,
  instagram,
  marketing,
  petShop,
];

export const CATEGORIES: HelpCategory[] = MODULES.map((m) => m.category);
export const ARTICLES: HelpArticle[] = MODULES.flatMap((m) => m.articles);

/** A few high-value starting points shown on the landing page. */
export const POPULAR_SLUGS = [
  "create-your-whatsapp-bot",
  "connect-whatsapp",
  "manage-your-catalogue",
  "the-smart-inbox",
  "bot-not-replying",
];

// Import-time content validation (see validate.ts). Static content ⇒ if the
// build passes once, runtime always passes; a bad edit fails `npm run build`.
const contentErrors = validateHelpContent(CATEGORIES, ARTICLES, [
  ...POPULAR_SLUGS,
  ...Object.values(VERTICAL_POPULAR_SLUGS).flat(),
]);
if (contentErrors.length > 0) {
  throw new Error(
    `Help content validation failed (${contentErrors.length} error${contentErrors.length === 1 ? "" : "s"}):\n- ${contentErrors.join("\n- ")}`,
  );
}

/* ── Lookup helpers ───────────────────────────────────────────────────────── */

export function getCategory(slug: string): HelpCategory | undefined {
  return CATEGORIES.find((c) => c.slug === slug);
}

export function getArticle(slug: string): HelpArticle | undefined {
  return ARTICLES.find((a) => a.slug === slug);
}

export function articlesInCategory(slug: string): HelpArticle[] {
  return ARTICLES.filter((a) => a.category === slug);
}

/** Categories with ≥1 article — the only ones shown (hub, rail, search) or
 *  routable; an empty category's direct URL is a 404 (spec §6.2). */
export function visibleCategories(): HelpCategory[] {
  return CATEGORIES.filter((c) => articlesInCategory(c.slug).length > 0);
}

/* ── Vertical categories (pet mode) ───────────────────────────────────────── */

/** visibleCategories() for a vertical: its own categories first, other verticals' hidden. */
export function categoriesFor(vertical: Vertical | null): HelpCategory[] {
  return orderForVertical(visibleCategories(), vertical);
}

/** Previous/next article within the category's curated order (spec §3.6). */
export function prevNext(slug: string): { prev?: HelpArticle; next?: HelpArticle } {
  const article = getArticle(slug);
  if (!article) return {};
  const list = articlesInCategory(article.category);
  const i = list.findIndex((a) => a.slug === slug);
  if (i === -1) return {};
  return {
    prev: i > 0 ? list[i - 1] : undefined,
    next: i < list.length - 1 ? list[i + 1] : undefined,
  };
}

/** Related articles (spec §3.8): curated `related` slugs when set, else
 *  same-category minus self minus the prev/next pair; capped at 4. */
export function relatedArticles(slug: string): HelpArticle[] {
  const article = getArticle(slug);
  if (!article) return [];
  if (article.related && article.related.length > 0) {
    return article.related
      .map(getArticle)
      .filter((a): a is HelpArticle => a !== undefined)
      .slice(0, 4);
  }
  const { prev, next } = prevNext(slug);
  const exclude = new Set([slug, prev?.slug, next?.slug]);
  return articlesInCategory(article.category)
    .filter((a) => !exclude.has(a.slug))
    .slice(0, 4);
}
