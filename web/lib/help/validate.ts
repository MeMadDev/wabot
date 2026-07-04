// Build-time content validation for the help library (spec §7 limits + the
// structural rules from DOCS_CENTER_PLAN.md). lib/help/index.ts runs this at
// import time and THROWS on violations — because every /help page is
// statically generated, `npm run build` cannot pass with invalid content.
// `npm run check:help` (scripts/check-help.mjs) runs the same checks standalone.

import type { HelpArticle, HelpCategory } from "./types";

const KEBAB = /^[a-z0-9]+(-[a-z0-9]+)*$/;
const ISO_DATE = /^\d{4}-\d{2}-\d{2}$/;

/** Content limits per DOCS_CENTER_DESIGN_SPEC.md §7 (data-level ones; the
 *  render-level limits — Steps ≤9, Table ≤5 cols, Figure caption ≤120 — are
 *  asserted inside lib/help/primitives.tsx when articles render). */
export const LIMITS = {
  articleTitle: 60,
  summary: 140,
  sectionTitle: 48,
  categoryDescription: 90,
  keywords: 200,
  related: 4,
} as const;

/** Returns a list of human-readable violations (empty = valid). Pure — no I/O. */
export function validateHelpContent(
  categories: HelpCategory[],
  articles: HelpArticle[],
  popularSlugs: string[] = [],
): string[] {
  const errors: string[] = [];

  // Categories: kebab-case, unique, description limit.
  const categorySlugs = new Set<string>();
  for (const c of categories) {
    if (!KEBAB.test(c.slug)) errors.push(`category "${c.slug}": slug must be kebab-case`);
    if (categorySlugs.has(c.slug)) errors.push(`category "${c.slug}": duplicate slug`);
    categorySlugs.add(c.slug);
    if (!c.title.trim()) errors.push(`category "${c.slug}": title must not be empty`);
    if (c.description.length > LIMITS.categoryDescription) {
      errors.push(`category "${c.slug}": description must be ≤ ${LIMITS.categoryDescription} chars (got ${c.description.length})`);
    }
  }

  // Articles: kebab-case, unique, disjoint from category slugs, valid category,
  // body XOR sections, section ids kebab-case + unique per article, field limits.
  const articleSlugs = new Set<string>();
  for (const a of articles) {
    const at = `article "${a.slug}"`;
    if (!KEBAB.test(a.slug)) errors.push(`${at}: slug must be kebab-case`);
    if (articleSlugs.has(a.slug)) errors.push(`${at}: duplicate slug`);
    articleSlugs.add(a.slug);
    if (categorySlugs.has(a.slug)) errors.push(`${at}: slug collides with a category slug`);
    if (!categorySlugs.has(a.category)) errors.push(`${at}: category "${a.category}" does not exist`);

    if (a.title.length > LIMITS.articleTitle) {
      errors.push(`${at}: title must be ≤ ${LIMITS.articleTitle} chars (got ${a.title.length})`);
    }
    if (a.summary.length > LIMITS.summary) {
      errors.push(`${at}: summary must be ≤ ${LIMITS.summary} chars (got ${a.summary.length})`);
    }
    if (a.keywords.length > LIMITS.keywords) {
      errors.push(`${at}: keywords must be ≤ ${LIMITS.keywords} chars (got ${a.keywords.length})`);
    }
    if (a.updated !== undefined && (!ISO_DATE.test(a.updated) || Number.isNaN(Date.parse(a.updated)))) {
      errors.push(`${at}: updated must be a valid ISO date (YYYY-MM-DD), got "${a.updated}"`);
    }

    const hasBody = a.body !== undefined && a.body !== null;
    const hasSections = Array.isArray(a.sections) && a.sections.length > 0;
    if (a.sections !== undefined && a.sections.length === 0) {
      errors.push(`${at}: sections must not be an empty array (omit it or use body)`);
    }
    if (hasBody === hasSections) {
      errors.push(`${at}: must define exactly one of body or sections`);
    }
    if (a.sections) {
      const sectionIds = new Set<string>();
      for (const s of a.sections) {
        if (!KEBAB.test(s.id)) errors.push(`${at}: section id "${s.id}" must be kebab-case`);
        if (sectionIds.has(s.id)) errors.push(`${at}: duplicate section id "${s.id}"`);
        sectionIds.add(s.id);
        if (s.title.length > LIMITS.sectionTitle) {
          errors.push(`${at}: section title "${s.title}" must be ≤ ${LIMITS.sectionTitle} chars`);
        }
      }
    }
  }

  // Related slugs: second pass (needs the full article slug set).
  for (const a of articles) {
    if (!a.related) continue;
    const at = `article "${a.slug}"`;
    if (a.related.length > LIMITS.related) {
      errors.push(`${at}: related must list ≤ ${LIMITS.related} slugs (got ${a.related.length})`);
    }
    const seen = new Set<string>();
    for (const r of a.related) {
      if (r === a.slug) errors.push(`${at}: related must not reference itself`);
      if (seen.has(r)) errors.push(`${at}: duplicate related slug "${r}"`);
      seen.add(r);
      if (!articleSlugs.has(r)) errors.push(`${at}: related slug "${r}" does not resolve to an article`);
    }
  }

  // Popular slugs must resolve.
  for (const s of popularSlugs) {
    if (!articleSlugs.has(s)) errors.push(`popular slug "${s}" does not resolve to an article`);
  }

  return errors;
}
