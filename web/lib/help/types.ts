// Shared types for the Help / Documentation Center content library.
// Content lives in one file per category (e.g. lib/help/whatsapp.tsx); the
// aggregate export surface is lib/help/index.ts. Rules (enforced at import
// time by lib/help/validate.ts — a violation fails `npm run build`):
//   - slugs are kebab-case; article and category slugs are globally disjoint
//   - an article defines EXACTLY ONE of `body` (legacy single block) or
//     `sections` (drives the "On this page" TOC when there are ≥3)
// See docs/plans/DOCS_CENTER_DESIGN_SPEC.md §7 for the content limits.

import type { ReactNode } from "react";

export type HelpCategory = {
  slug: string;
  title: string;
  icon: string; // emoji — data fallback for the SVG icon tiles (app/help/ui.tsx)
  description: string; // ≤ 90 chars
};

export type HelpSection = {
  id: string; // kebab-case anchor, unique within the article
  title: string; // ≤ 48 chars
  body: ReactNode;
};

export type HelpArticle = {
  slug: string;
  category: string; // HelpCategory.slug
  title: string; // ≤ 60 chars
  summary: string; // ≤ 140 chars — rendered as the article lede
  keywords: string; // extra search terms (title + summary are always searched); ≤ 200 chars
  /** Legacy single-block body. Exactly one of `body` / `sections`. */
  body?: ReactNode;
  /** Sectioned body — the TOC derives from it. Exactly one of `body` / `sections`. */
  sections?: HelpSection[];
  /** ISO date (YYYY-MM-DD) — renders as "Updated 4 Jul 2026". */
  updated?: string;
  /** Curated related-article slugs (≤ 4, must resolve). Defaults to same-category. */
  related?: string[];
};
