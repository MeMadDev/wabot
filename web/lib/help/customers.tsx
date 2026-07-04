// Customers — help category. Articles land in DC-S5 (Wave 2). While
// `articles` is empty this category is hidden everywhere (hub, rail, search)
// and its URL returns 404. Types + rules: lib/help/types.ts.

import type { HelpArticle, HelpCategory } from "./types";

export const category: HelpCategory = {
  slug: "customers",
  title: "Customers",
  icon: "👥",
  description: "Every customer across your channels, in one place.",
};

export const articles: HelpArticle[] = [];
