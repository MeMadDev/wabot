import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import {
  ARTICLES,
  articlesInCategory,
  getArticle,
  getCategory,
  prevNext,
  relatedArticles,
  visibleCategories,
  type HelpArticle,
  type HelpCategory,
} from "@/lib/help";
import { ArticleRow, AvailabilityNote, IconTile, SupportFooter, gatedPillar } from "../ui";
import { DocsRail } from "./DocsRail";
import { Toc } from "./Toc";
import { FeedbackBar } from "./FeedbackBar";

// One route serves both category pages and articles (slugs are disjoint —
// enforced by lib/help/validate.ts). All pre-existing article URLs unchanged.
// Empty categories are not routable (spec §6.2).

export function generateStaticParams() {
  return [
    ...visibleCategories().map((c) => ({ slug: c.slug })),
    ...ARTICLES.map((a) => ({ slug: a.slug })),
  ];
}

export async function generateMetadata({
  params,
}: {
  params: Promise<{ slug: string }>;
}): Promise<Metadata> {
  const { slug } = await params;
  const category = getCategory(slug);
  if (category && articlesInCategory(slug).length > 0) {
    return { title: `${category.title} — Help`, description: category.description };
  }
  const article = getArticle(slug);
  if (!article) return { title: "Help — not found", robots: { index: false, follow: false } };
  return { title: `${article.title} — Help`, description: article.summary };
}

export default async function HelpSlugPage({
  params,
}: {
  params: Promise<{ slug: string }>;
}) {
  const { slug } = await params;

  const category = getCategory(slug);
  if (category) {
    if (articlesInCategory(slug).length === 0) notFound(); // hidden until it has articles
    return <CategoryPage category={category} />;
  }

  const article = getArticle(slug);
  if (!article) notFound();
  return <ArticlePage article={article} />;
}

/* ── Category page (spec §2) ──────────────────────────────────────────────── */

function CategoryPage({ category }: { category: HelpCategory }) {
  const articles = articlesInCategory(category.slug);
  const gated = gatedPillar(category.slug);

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-3xl mx-auto animate-fade-up">
      {/* Breadcrumb */}
      <nav className="flex items-center gap-1.5 text-xs" style={{ color: "var(--text-muted)" }} aria-label="Breadcrumb">
        <Link href="/help" className="-my-3.5 inline-flex min-h-11 items-center hover:underline">Help</Link>
        <span aria-hidden>/</span>
        <span style={{ color: "var(--text-secondary)" }}>{category.title}</span>
      </nav>

      {/* Header */}
      <header
        className="mt-2 flex items-start gap-4 border-b pb-6 mb-6 max-[400px]:flex-col"
        style={{ borderColor: "var(--border-soft)" }}
      >
        <IconTile slug={category.slug} emoji={category.icon} size="lg" />
        <div className="min-w-0">
          <h1 className="text-2xl sm:text-3xl font-bold" style={{ color: "var(--text-primary)" }}>
            {category.title}
          </h1>
          <p className="mt-1 text-[15px]" style={{ color: "var(--text-secondary)" }}>
            {category.description}
          </p>
          <p className="mt-2 text-xs" style={{ color: "var(--text-muted)" }}>
            {articles.length} article{articles.length === 1 ? "" : "s"}
          </p>
        </div>
      </header>

      {gated && (
        <div className="mb-6">
          <AvailabilityNote pillar={gated} />
        </div>
      )}

      {/* Article list — curated order = array order */}
      <div className="space-y-2">
        {articles.map((a) => (
          <ArticleRow key={a.slug} article={a} wrap />
        ))}
      </div>

      <div className="mt-8">
        <SupportFooter backHref="/help" backLabel="All topics" />
      </div>
    </div>
  );
}

/* ── Article page (spec §3) ───────────────────────────────────────────────── */

function formatUpdated(iso: string): string {
  return new Date(`${iso}T00:00:00Z`).toLocaleDateString("en-IN", {
    day: "numeric",
    month: "short",
    year: "numeric",
    timeZone: "UTC",
  });
}

function ArticlePage({ article }: { article: HelpArticle }) {
  const category = getCategory(article.category)!;
  const { prev, next } = prevNext(article.slug);
  const related = relatedArticles(article.slug);
  const sections = article.sections ?? [];
  const showToc = sections.length >= 3;
  const gated = gatedPillar(article.category);
  const rail = visibleCategories().map((c) => ({
    slug: c.slug,
    title: c.title,
    articles: articlesInCategory(c.slug).map((a) => ({ slug: a.slug, title: a.title })),
  }));

  return (
    <div className="mx-auto max-w-[1120px] p-4 sm:p-6 lg:p-8 animate-fade-up lg:grid lg:grid-cols-[200px_minmax(0,1fr)] lg:gap-8 xl:grid-cols-[200px_minmax(0,1fr)_176px]">
      {/* Docs rail (lg+) */}
      <aside
        aria-label="Documentation"
        className="hidden lg:block sticky top-8 self-start max-h-[calc(100vh-4rem)] overflow-y-auto overscroll-contain pr-2"
      >
        <DocsRail categories={rail} currentCategory={category.slug} currentSlug={article.slug} />
      </aside>

      {/* Article column */}
      <div className="min-w-0">
        <div className="max-w-2xl">
          {/* Breadcrumbs */}
          <nav
            className="flex min-w-0 items-center gap-1.5 text-xs"
            style={{ color: "var(--text-muted)" }}
            aria-label="Breadcrumb"
          >
            <Link href="/help" className="-my-3.5 inline-flex min-h-11 shrink-0 items-center hover:underline">Help</Link>
            <span aria-hidden>/</span>
            <Link href={`/help/${category.slug}`} className="-my-3.5 inline-flex min-h-11 shrink-0 items-center hover:underline">
              {category.title}
            </Link>
            <span aria-hidden>/</span>
            <span className="min-w-0 truncate" style={{ color: "var(--text-secondary)" }}>
              {article.title}
            </span>
          </nav>

          {/* Header */}
          <header className="mt-6 border-b pb-6 mb-6" style={{ borderColor: "var(--border-soft)" }}>
            <h1 className="text-2xl sm:text-3xl font-bold" style={{ color: "var(--text-primary)" }}>
              {article.title}
            </h1>
            <p className="mt-2 text-[15px] leading-relaxed" style={{ color: "var(--text-secondary)" }}>
              {article.summary}
            </p>
            {article.updated && (
              <p className="mt-3 text-xs" style={{ color: "var(--text-muted)" }}>
                Updated {formatUpdated(article.updated)}
              </p>
            )}
            {gated && (
              <div className="mt-4">
                <AvailabilityNote pillar={gated} />
              </div>
            )}
          </header>

          {/* TOC disclosure (below xl, only when ≥3 sections) */}
          {showToc && (
            <details
              className="group mb-6 rounded-xl xl:hidden"
              style={{ backgroundColor: "var(--bg-card-alt)", border: "1px solid var(--border)" }}
            >
              <summary
                className="flex min-h-[44px] cursor-pointer list-none items-center justify-between px-4 py-3 text-[13px] font-medium [&::-webkit-details-marker]:hidden"
                style={{ color: "var(--text-secondary)" }}
              >
                On this page
                <svg
                  className="h-3.5 w-3.5 transition-transform group-open:rotate-180"
                  fill="none"
                  viewBox="0 0 24 24"
                  stroke="currentColor"
                  strokeWidth={2}
                  aria-hidden
                >
                  <path strokeLinecap="round" strokeLinejoin="round" d="M19 9l-7 7-7-7" />
                </svg>
              </summary>
              <div className="px-4 pb-3">
                {sections.map((s, i) => (
                  <a
                    key={s.id}
                    href={`#${s.id}`}
                    className="flex min-h-[44px] items-center px-1 text-[13px] text-[color:var(--text-muted)] hover:text-[color:var(--text-secondary)] transition-colors"
                    style={i === 0 ? undefined : { borderTop: "1px solid var(--border-soft)" }}
                  >
                    {s.title}
                  </a>
                ))}
              </div>
            </details>
          )}

          {/* Body */}
          <div
            className="text-[15px] leading-relaxed [&_strong]:font-semibold [&_strong]:[color:var(--text-primary)]"
            style={{ color: "var(--text-secondary)" }}
          >
            {sections.length > 0
              ? sections.map((s, i) => (
                  <section key={s.id}>
                    <h2
                      id={s.id}
                      className={`group relative ${i === 0 ? "mt-8" : "mt-10"} mb-3 text-lg font-semibold scroll-mt-20 lg:scroll-mt-8`}
                      style={{ color: "var(--text-primary)" }}
                    >
                      <a
                        href={`#${s.id}`}
                        aria-label={`Link to ${s.title}`}
                        className="absolute -left-5 hidden opacity-0 transition-opacity group-hover:opacity-100 focus-visible:opacity-100 lg:inline text-[color:var(--text-muted)] hover:text-[color:var(--brand)]"
                      >
                        #
                      </a>
                      {s.title}
                    </h2>
                    {s.body}
                  </section>
                ))
              : article.body}
          </div>

          {/* Feedback */}
          <FeedbackBar articleTitle={article.title} />

          {/* Prev / next within the category */}
          {(prev || next) && (
            <div className="mt-10 grid grid-cols-1 gap-3 sm:grid-cols-2">
              {prev ? (
                <PrevNextCard article={prev} dir="prev" />
              ) : (
                <div aria-hidden className="hidden sm:block" />
              )}
              {next && <PrevNextCard article={next} dir="next" />}
            </div>
          )}

          {/* Related */}
          {related.length > 0 && (
            <section
              className="mt-8 rounded-2xl p-5"
              style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
            >
              <h2 className="mb-3 text-sm font-semibold" style={{ color: "var(--text-primary)" }}>
                Related articles
              </h2>
              <div className="space-y-1">
                {related.map((a) => (
                  <Link
                    key={a.slug}
                    href={`/help/${a.slug}`}
                    className="group flex items-center justify-between gap-3 rounded-lg px-3 py-2 text-sm transition-colors hover:bg-[var(--bg-hover)]"
                  >
                    <span style={{ color: "var(--text-secondary)" }}>{a.title}</span>
                    <span
                      className="shrink-0 transition-transform group-hover:translate-x-0.5"
                      style={{ color: "var(--text-muted)" }}
                    >
                      →
                    </span>
                  </Link>
                ))}
              </div>
            </section>
          )}

          {/* Support footer */}
          <div className="mt-8">
            <SupportFooter backHref={`/help/${category.slug}`} backLabel={category.title} />
          </div>
        </div>
      </div>

      {/* "On this page" rail (xl+). Column stays even without a TOC (spec §3.4). */}
      <aside
        aria-label={showToc ? "On this page" : undefined}
        className="hidden xl:block sticky top-8 self-start max-h-[calc(100vh-4rem)] overflow-y-auto"
      >
        {showToc && <Toc sections={sections.map((s) => ({ id: s.id, title: s.title }))} />}
      </aside>
    </div>
  );
}

function PrevNextCard({ article, dir }: { article: HelpArticle; dir: "prev" | "next" }) {
  return (
    <Link
      href={`/help/${article.slug}`}
      className={`block min-h-[44px] rounded-xl p-4 transition-colors hover:bg-[var(--bg-hover)] ${dir === "next" ? "text-right" : ""}`}
      style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
    >
      <div
        className="mb-1 text-[11px] font-semibold uppercase tracking-wider"
        style={{ color: "var(--text-muted)" }}
      >
        {dir === "prev" ? "← Previous" : "Next →"}
      </div>
      <div className="line-clamp-2 text-sm font-medium" style={{ color: "var(--text-primary)" }}>
        {article.title}
      </div>
    </Link>
  );
}
