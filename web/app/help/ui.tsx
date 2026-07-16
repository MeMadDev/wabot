// Shared presentational pieces for the Help Center pages (hub, category,
// article). Server-safe (no hooks) so both the client hub and the server
// [slug] page can import them. Tokens only — no raw hex
// (DOCS_CENTER_DESIGN_SPEC.md §0.2). See TEAM.md R3 (reuse before rebuild).

import Link from "next/link";
import { BRAND, SUPPORT_EMAIL } from "@/lib/config";
import { getCategory, type HelpArticle } from "@/lib/help";

/* ── Category icons ───────────────────────────────────────────────────────────
   Stroke/fill path data reused from components/Sidebar.tsx (read-only source —
   Website globe, WhatsApp, Instagram, Marketing megaphone, Billing card,
   Products cube, Reviews star, Customers) plus two tiny new paths: rocket
   (Getting started) and wrench (Troubleshooting). The emoji in
   HelpCategory.icon stays as the data fallback for unknown slugs. */

const ICON_PATHS: Record<string, { d: string; fill?: boolean }> = {
  "getting-started": {
    // rocket-launch
    d: "M15.59 14.37a6 6 0 01-5.84 7.38v-4.8m5.84-2.58a14.98 14.98 0 006.16-12.12A14.98 14.98 0 009.631 8.41m5.96 5.96a14.926 14.926 0 01-5.841 2.58m-.119-8.54a6 6 0 00-7.381 5.84h4.8m2.581-5.84a14.927 14.927 0 00-2.58 5.84m2.699 2.7c-.103.021-.207.041-.311.06a15.09 15.09 0 01-2.448-2.448 14.9 14.9 0 01.06-.312m-2.24 2.39a4.493 4.493 0 00-1.757 4.306 4.493 4.493 0 004.306-1.758M16.5 9a1.5 1.5 0 11-3 0 1.5 1.5 0 013 0z",
  },
  website: {
    // globe (Sidebar IconWebsite)
    d: "M21 12a9 9 0 01-9 9m9-9a9 9 0 00-9-9m9 9H3m9 9a9 9 0 01-9-9m9 9c1.657 0 3-4.03 3-9s-1.343-9-3-9m0 18c-1.657 0-3-4.03-3-9s1.343-9 3-9m-9 9a9 9 0 019-9",
  },
  whatsapp: {
    // WhatsApp glyph (Sidebar IconWhatsApp — solid)
    d: "M17.472 14.382c-.297-.149-1.758-.867-2.03-.967-.273-.099-.471-.148-.67.15-.197.297-.767.966-.94 1.164-.173.199-.347.223-.644.075-.297-.15-1.255-.463-2.39-1.475-.883-.788-1.48-1.761-1.653-2.059-.173-.297-.018-.458.13-.606.134-.133.298-.347.446-.52.149-.174.198-.298.298-.497.099-.198.05-.371-.025-.52-.075-.149-.669-1.612-.916-2.207-.242-.579-.487-.5-.669-.51-.173-.008-.371-.01-.57-.01-.198 0-.52.074-.792.372-.272.297-1.04 1.016-1.04 2.479 0 1.462 1.065 2.875 1.213 3.074.149.198 2.096 3.2 5.077 4.487.709.306 1.262.489 1.694.625.712.227 1.36.195 1.871.118.571-.085 1.758-.719 2.006-1.413.248-.694.248-1.289.173-1.413-.074-.124-.272-.198-.57-.347m-5.421 7.403h-.004a9.87 9.87 0 01-5.031-1.378l-.361-.214-3.741.982.998-3.648-.235-.374a9.86 9.86 0 01-1.51-5.26c.001-5.45 4.436-9.884 9.888-9.884 2.64 0 5.122 1.03 6.988 2.898a9.825 9.825 0 012.893 6.994c-.003 5.45-4.437 9.884-9.885 9.884m8.413-18.297A11.815 11.815 0 0012.05 0C5.495 0 .16 5.335.157 11.892c0 2.096.547 4.142 1.588 5.945L.057 24l6.305-1.654a11.882 11.882 0 005.683 1.448h.005c6.554 0 11.89-5.335 11.893-11.893a11.821 11.821 0 00-3.48-8.413z",
    fill: true,
  },
  "products-orders": {
    // cube (Sidebar IconProducts)
    d: "M20 7l-8-4-8 4m16 0l-8 4m8-4v10l-8 4m0-10L4 7m8 4v10M4 7v10l8 4",
  },
  reviews: {
    // star (Sidebar IconReviews)
    d: "M11.48 3.5l2.07 4.2 4.63.67-3.35 3.27.79 4.61-4.14-2.18-4.14 2.18.79-4.61L4.8 8.37l4.63-.67 2.05-4.2z",
  },
  customers: {
    // people (Sidebar IconCustomers)
    d: "M17 20h5v-2a4 4 0 00-3-3.87M9 20H4v-2a4 4 0 013-3.87m6-1.13a4 4 0 10-4-4 4 4 0 004 4zm6 0a3 3 0 10-2.5-4.5",
  },
  instagram: {
    // Instagram glyph (Sidebar IconInstagram — solid)
    d: "M12 2.163c3.204 0 3.584.012 4.85.07 3.252.148 4.771 1.691 4.919 4.919.058 1.265.069 1.645.069 4.849 0 3.205-.012 3.584-.069 4.849-.149 3.225-1.664 4.771-4.919 4.919-1.266.058-1.644.07-4.85.07-3.204 0-3.584-.012-4.849-.07-3.26-.149-4.771-1.699-4.919-4.92-.058-1.265-.07-1.644-.07-4.849 0-3.204.013-3.583.07-4.849.149-3.227 1.664-4.771 4.919-4.919 1.266-.057 1.645-.069 4.849-.069zM12 0C8.741 0 8.333.014 7.053.072 2.695.272.273 2.69.073 7.052.014 8.333 0 8.741 0 12c0 3.259.014 3.668.072 4.948.2 4.358 2.618 6.78 6.98 6.98C8.333 23.986 8.741 24 12 24c3.259 0 3.668-.014 4.948-.072 4.354-.2 6.782-2.618 6.979-6.98.059-1.28.073-1.689.073-4.948 0-3.259-.014-3.667-.072-4.947-.196-4.354-2.617-6.78-6.979-6.98C15.668.014 15.259 0 12 0zm0 5.838a6.162 6.162 0 100 12.324 6.162 6.162 0 000-12.324zM12 16a4 4 0 110-8 4 4 0 010 8zm6.406-11.845a1.44 1.44 0 100 2.881 1.44 1.44 0 000-2.881z",
    fill: true,
  },
  marketing: {
    // megaphone (Sidebar IconMarketing)
    d: "M11 5.882V19.24a1.76 1.76 0 01-3.417.592l-2.147-6.15M18 13a3 3 0 100-6M5.436 13.683A4.001 4.001 0 017 6h1.832c4.1 0 7.625-1.234 9.168-3v14c-1.543-1.766-5.067-3-9.168-3H7a3.988 3.988 0 01-1.564-.317z",
  },
  billing: {
    // card (Sidebar IconBilling)
    d: "M3 10h18M7 15h1m4 0h1m-7 4h12a3 3 0 003-3V8a3 3 0 00-3-3H6a3 3 0 00-3 3v8a3 3 0 003 3z",
  },
  troubleshooting: {
    // wrench
    d: "M21.75 6.75a4.5 4.5 0 01-4.884 4.484c-1.076-.091-2.264.071-2.95.904l-7.152 8.684a2.548 2.548 0 11-3.586-3.586l8.684-7.152c.833-.686.995-1.874.904-2.95a4.5 4.5 0 016.336-4.486l-3.276 3.276a3.004 3.004 0 002.25 2.25l3.276-3.276c.256.565.398 1.192.398 1.852z",
  },
};

function CategoryGlyph({ slug, emoji, className }: { slug: string; emoji: string; className: string }) {
  const icon = ICON_PATHS[slug];
  if (!icon) return <span aria-hidden>{emoji}</span>; // data fallback
  if (icon.fill) {
    return (
      <svg className={className} fill="currentColor" viewBox="0 0 24 24" aria-hidden>
        <path d={icon.d} />
      </svg>
    );
  }
  return (
    <svg className={className} fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2} aria-hidden>
      <path strokeLinecap="round" strokeLinejoin="round" d={icon.d} />
    </svg>
  );
}

/** Brand-soft icon tile — 40px on hub cards, 48px on category headers. */
export function IconTile({ slug, emoji, size }: { slug: string; emoji: string; size: "sm" | "lg" }) {
  return (
    <div
      className={`grid shrink-0 place-items-center ${size === "sm" ? "h-10 w-10 rounded-lg" : "h-12 w-12 rounded-xl"}`}
      style={{ backgroundColor: "var(--brand-soft)", color: "var(--brand)" }}
    >
      <CategoryGlyph slug={slug} emoji={emoji} className={size === "sm" ? "h-5 w-5" : "h-6 w-6"} />
    </div>
  );
}

/* ── Article row (hub popular/search + category-page lists) ───────────────── */

export function ArticleRow({
  article,
  showCategory,
  wrap,
}: {
  article: HelpArticle;
  showCategory?: boolean;
  /** Category pages let titles wrap (browse surface); hub/search truncate. */
  wrap?: boolean;
}) {
  const category = getCategory(article.category);
  return (
    <Link
      href={`/help/${article.slug}`}
      className={`group flex min-h-[44px] items-center gap-3 rounded-xl px-4 ${wrap ? "py-3.5" : "py-3"} transition-all hover:bg-[var(--bg-hover)]`}
      style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
    >
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-2">
          <span
            className={`text-sm font-medium ${wrap ? "" : "truncate"}`}
            style={{ color: "var(--text-primary)" }}
          >
            {article.title}
          </span>
          {showCategory && category && (
            <span
              className="hidden shrink-0 rounded-full px-2 py-0.5 text-[10px] font-medium sm:inline"
              style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-muted)" }}
            >
              {category.title}
            </span>
          )}
        </div>
        <p
          className={`text-[13px] ${wrap ? "mt-0.5 line-clamp-2" : "truncate"}`}
          style={{ color: "var(--text-muted)" }}
        >
          {article.summary}
        </p>
      </div>
      <span
        className="shrink-0 transition-transform group-hover:translate-x-0.5"
        style={{ color: "var(--text-muted)" }}
      >
        →
      </span>
    </Link>
  );
}

/* ── Support footer (category + article pages) ────────────────────────────── */

export function SupportFooter({ backHref, backLabel }: { backHref: string; backLabel: string }) {
  return (
    <section
      className="flex flex-col gap-3 rounded-2xl px-5 py-5 sm:flex-row sm:items-center sm:justify-between"
      style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
    >
      <p className="text-sm" style={{ color: "var(--text-muted)" }}>
        Didn&apos;t answer your question?
      </p>
      <div className="flex gap-2">
        <Link
          href={backHref}
          className="rounded-xl border px-4 py-2 text-sm font-medium transition-all hover:bg-[var(--bg-hover)]"
          style={{ borderColor: "var(--border)", color: "var(--text-secondary)" }}
        >
          ← {backLabel}
        </Link>
        <a
          href={`mailto:${SUPPORT_EMAIL}`}
          className="rounded-xl px-4 py-2 text-sm font-semibold text-white transition-all hover:opacity-90"
          style={{ backgroundColor: "var(--brand)" }}
        >
          Contact support
        </a>
      </div>
    </section>
  );
}

/* ── Gated-pillar availability note (spec §5) ─────────────────────────────── */

/** Category slugs whose docs describe a pillar that isn't switched on for
 *  everyone yet. The category + article pages render <AvailabilityNote>
 *  automatically for these. */
export const GATED_PILLARS = ["instagram", "marketing"] as const;
export type GatedPillar = (typeof GATED_PILLARS)[number];

export function gatedPillar(categorySlug: string): GatedPillar | undefined {
  return GATED_PILLARS.find((p) => p === categorySlug);
}

// Availability notes for pillars that aren't switched on for everyone yet. Only
// Instagram links to Subscriptions (it's a buyable product); Marketing has no link
// because it isn't purchasable on its own yet — it rolls out with WhatsApp AI — so a
// "See your plan" link there would dead-end on an un-buyable row.
const AVAILABILITY_COPY: Record<
  GatedPillar,
  { title: string; body: string; link?: { href: string; label: string } }
> = {
  instagram: {
    title: "Instagram is rolling out",
    body: `These guides show how Instagram works in ${BRAND} once it's switched on for your workspace. You can read ahead now — everything here will match what you see when it goes live for you.`,
    link: { href: "/billing", label: "See your plan →" },
  },
  marketing: {
    title: "Marketing is rolling out",
    body: `Marketing — paid ads on Meta and Google — is coming soon. These guides preview what it does; when it's switched on for your workspace you'll find it under Marketing in the sidebar. (To message customers on WhatsApp now, use WhatsApp → Broadcasts.)`,
  },
};

export function AvailabilityNote({ pillar }: { pillar: GatedPillar }) {
  const copy = AVAILABILITY_COPY[pillar];
  return (
    <div
      className="flex items-start gap-3 rounded-xl p-4"
      style={{ backgroundColor: "var(--bg-card-alt)", border: "1px solid var(--border)" }}
    >
      <svg
        className="mt-0.5 h-[18px] w-[18px] shrink-0"
        style={{ color: "var(--brand)" }}
        fill="none"
        viewBox="0 0 24 24"
        stroke="currentColor"
        strokeWidth={2}
        aria-hidden
      >
        <path strokeLinecap="round" strokeLinejoin="round" d="M12 8v4l3 3m6-3a9 9 0 11-18 0 9 9 0 0118 0z" />
      </svg>
      <div>
        <div className="text-sm font-medium" style={{ color: "var(--text-primary)" }}>
          {copy.title}
        </div>
        <p className="mt-1 text-[13px]" style={{ color: "var(--text-secondary)" }}>
          {copy.body}
        </p>
        {copy.link && (
          <Link
            href={copy.link.href}
            className="mt-2 inline-block text-[13px] font-medium"
            style={{ color: "var(--brand)" }}
          >
            {copy.link.label}
          </Link>
        )}
      </div>
    </div>
  );
}
