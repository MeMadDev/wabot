import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { SUPPORT_EMAIL } from "@/lib/config";
import {
  ARTICLES,
  articlesInCategory,
  getArticle,
  getCategory,
} from "@/lib/help";

// Help articles are static content — pre-render every slug at build time.
export function generateStaticParams() {
  return ARTICLES.map((a) => ({ slug: a.slug }));
}

export async function generateMetadata({
  params,
}: {
  params: Promise<{ slug: string }>;
}): Promise<Metadata> {
  const { slug } = await params;
  const article = getArticle(slug);
  if (!article) return { title: "Help — not found", robots: { index: false, follow: false } };
  return { title: `${article.title} — Help`, description: article.summary };
}

export default async function HelpArticlePage({
  params,
}: {
  params: Promise<{ slug: string }>;
}) {
  const { slug } = await params;
  const article = getArticle(slug);
  if (!article) notFound();

  const category = getCategory(article.category);
  const related = articlesInCategory(article.category).filter((a) => a.slug !== slug);

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-3xl mx-auto space-y-8 animate-fade-up">
      {/* Breadcrumb */}
      <nav className="flex flex-wrap items-center gap-1.5 text-xs" style={{ color: "var(--text-muted)" }}>
        <Link href="/help" className="hover:underline">Help</Link>
        <span>/</span>
        {category && (
          <>
            <Link href={`/help#${category.slug}`} className="hover:underline">{category.title}</Link>
            <span>/</span>
          </>
        )}
        <span style={{ color: "var(--text-secondary)" }}>{article.title}</span>
      </nav>

      {/* Article */}
      <article>
        <h1 className="mb-2 text-2xl font-bold" style={{ color: "var(--text-primary)" }}>{article.title}</h1>
        <p className="mb-6 text-sm" style={{ color: "var(--text-muted)" }}>{article.summary}</p>
        <div className="text-sm" style={{ color: "var(--text-secondary)" }}>{article.body}</div>
      </article>

      {/* Related */}
      {related.length > 0 && (
        <section
          className="rounded-2xl p-5"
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
                className="group flex items-center justify-between gap-3 rounded-lg px-3 py-2 text-sm transition-colors hover:bg-white/5"
              >
                <span style={{ color: "var(--text-secondary)" }}>{a.title}</span>
                <span className="shrink-0 transition-transform group-hover:translate-x-0.5" style={{ color: "var(--text-muted)" }}>→</span>
              </Link>
            ))}
          </div>
        </section>
      )}

      {/* Contact + back */}
      <section
        className="rounded-2xl px-5 py-5 flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      >
        <p className="text-sm" style={{ color: "var(--text-muted)" }}>Didn&apos;t answer your question?</p>
        <div className="flex gap-2">
          <Link
            href="/help"
            className="rounded-xl border px-4 py-2 text-sm font-medium transition-all hover:opacity-80"
            style={{ borderColor: "var(--border)", color: "var(--text-secondary)" }}
          >
            ← All articles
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
    </div>
  );
}
