// Help categories per vertical (pet mode). Kept apart from index.ts so a client component
// (the docs rail) can read it without pulling every article body.
import type { Vertical } from "@/lib/vertical";

/** Categories that belong to one vertical: first on its hub, hidden from the standard
 *  hub, search and rail. Their URLs stay reachable for everyone. */
export const VERTICAL_CATEGORIES: Record<string, Vertical> = { "pet-shop": "pet_shop" };

/** Standard categories a vertical's hub, search and rail leave out (its menu has no such
 *  screens). The URLs stay reachable. */
const HIDDEN_IN_VERTICAL: Partial<Record<Vertical, readonly string[]>> = {
  pet_shop: ["website", "reviews", "instagram", "marketing"],
};

/** Popular articles a vertical's hub shows instead of POPULAR_SLUGS. */
export const VERTICAL_POPULAR_SLUGS: Partial<Record<Vertical, string[]>> = {
  pet_shop: ["getting-started-with-smartseller-pets", "send-a-counter-bill", "whatsapp-receipts-for-bills", "reminders-and-consent"],
};

/** Whether a category shows for this vertical (null = the standard CRM). */
export function categoryShownFor(slug: string, vertical: Vertical | null): boolean {
  const owner = VERTICAL_CATEGORIES[slug];
  if (owner) return owner === vertical;
  return !vertical || !HIDDEN_IN_VERTICAL[vertical]?.includes(slug);
}

/** The categories this vertical shows, its own first. `keep` stays even if hidden (the
 *  category of the article being read). The standard CRM keeps its order exactly. */
export function orderForVertical<T extends { slug: string }>(list: T[], vertical: Vertical | null, keep?: string): T[] {
  const shown = list.filter((c) => c.slug === keep || categoryShownFor(c.slug, vertical));
  return [...shown.filter((c) => VERTICAL_CATEGORIES[c.slug]), ...shown.filter((c) => !VERTICAL_CATEGORIES[c.slug])];
}
