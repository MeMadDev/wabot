"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import { SUPPORT_EMAIL } from "@/lib/config";
import {
  ARTICLES,
  CATEGORIES,
  POPULAR_SLUGS,
  articlesInCategory,
  getArticle,
  type HelpArticle,
} from "@/lib/help";

function matches(a: HelpArticle, q: string): boolean {
  const hay = `${a.title} ${a.summary} ${a.keywords}`.toLowerCase();
  return q
    .toLowerCase()
    .split(/\s+/)
    .filter(Boolean)
    .every((term) => hay.includes(term));
}

export default function HelpPage() {
  const [query, setQuery] = useState("");
  const q = query.trim();

  const results = useMemo(
    () => (q ? ARTICLES.filter((a) => matches(a, q)) : []),
    [q]
  );
  const popular = POPULAR_SLUGS.map(getArticle).filter(Boolean) as HelpArticle[];

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-5xl mx-auto space-y-8 animate-fade-up">
      {/* Hero + search */}
      <section
        className="rounded-2xl px-6 py-12 text-center"
        style={{
          background: "linear-gradient(135deg, rgba(84, 72, 217,0.12) 0%, rgba(37,211,102,0.08) 100%)",
          border: "1px solid rgba(84, 72, 217,0.2)",
        }}
      >
        <h1 className="text-3xl font-bold mb-2" style={{ color: "var(--text-primary)" }}>
          How can we help?
        </h1>
        <p className="mb-6" style={{ color: "var(--text-secondary)" }}>
          Search our guides or browse by topic below.
        </p>
        <div className="relative mx-auto max-w-xl">
          <svg
            className="pointer-events-none absolute left-4 top-1/2 h-5 w-5 -translate-y-1/2"
            style={{ color: "var(--text-muted)" }}
            fill="none"
            viewBox="0 0 24 24"
            stroke="currentColor"
            strokeWidth={2}
          >
            <path strokeLinecap="round" strokeLinejoin="round" d="M21 21l-4.35-4.35M11 19a8 8 0 100-16 8 8 0 000 16z" />
          </svg>
          <input
            autoFocus
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Search for answers…"
            aria-label="Search help articles"
            className="w-full rounded-xl py-3 pl-12 pr-10 text-sm outline-none transition-colors"
            style={{
              backgroundColor: "var(--input-bg)",
              border: "1px solid var(--input-border)",
              color: "var(--text-primary)",
            }}
          />
          {query && (
            <button
              type="button"
              onClick={() => setQuery("")}
              aria-label="Clear search"
              className="absolute right-3 top-1/2 -translate-y-1/2 grid h-6 w-6 place-items-center rounded-md transition-colors hover:bg-white/10"
              style={{ color: "var(--text-muted)" }}
            >
              ✕
            </button>
          )}
        </div>
      </section>

      {q ? (
        /* ── Search results ─────────────────────────────────────────────── */
        <section>
          <p className="mb-4 text-sm" style={{ color: "var(--text-muted)" }}>
            {results.length === 0
              ? "No results — try different words, or contact us below."
              : `${results.length} result${results.length === 1 ? "" : "s"} for “${q}”`}
          </p>
          <div className="space-y-2">
            {results.map((a) => (
              <ArticleRow key={a.slug} article={a} showCategory />
            ))}
          </div>
        </section>
      ) : (
        <>
          {/* Browse by category */}
          <section>
            <h2 className="mb-4 text-lg font-semibold" style={{ color: "var(--text-primary)" }}>
              Browse by topic
            </h2>
            <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
              {CATEGORIES.map((c) => {
                const count = articlesInCategory(c.slug).length;
                return (
                  <a
                    key={c.slug}
                    href={`#${c.slug}`}
                    className="rounded-xl p-4 transition-all hover:-translate-y-0.5"
                    style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
                  >
                    <div className="mb-2 text-2xl">{c.icon}</div>
                    <div className="font-semibold text-sm mb-1" style={{ color: "var(--text-primary)" }}>
                      {c.title}
                    </div>
                    <p className="text-sm mb-2" style={{ color: "var(--text-muted)" }}>{c.description}</p>
                    <span className="text-xs font-medium" style={{ color: "var(--brand)" }}>
                      {count} article{count === 1 ? "" : "s"} →
                    </span>
                  </a>
                );
              })}
            </div>
          </section>

          {/* Popular */}
          <section>
            <h2 className="mb-4 text-lg font-semibold" style={{ color: "var(--text-primary)" }}>
              Popular articles
            </h2>
            <div className="space-y-2">
              {popular.map((a) => (
                <ArticleRow key={a.slug} article={a} showCategory />
              ))}
            </div>
          </section>

          {/* Full list per category */}
          {CATEGORIES.map((c) => (
            <section key={c.slug} id={c.slug} className="scroll-mt-6">
              <h2 className="mb-4 flex items-center gap-2 text-lg font-semibold" style={{ color: "var(--text-primary)" }}>
                <span>{c.icon}</span> {c.title}
              </h2>
              <div className="space-y-2">
                {articlesInCategory(c.slug).map((a) => (
                  <ArticleRow key={a.slug} article={a} />
                ))}
              </div>
            </section>
          ))}
        </>
      )}

      {/* Contact */}
      <section
        className="rounded-2xl px-6 py-6 flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      >
        <div>
          <h3 className="font-semibold" style={{ color: "var(--text-primary)" }}>Still need help?</h3>
          <p className="text-sm" style={{ color: "var(--text-muted)" }}>
            Can&apos;t find what you&apos;re looking for? Email us and we&apos;ll get you sorted.
          </p>
        </div>
        <a
          href={`mailto:${SUPPORT_EMAIL}`}
          className="rounded-xl px-4 py-2 text-sm font-semibold text-white text-center transition-all hover:opacity-90 shrink-0"
          style={{ backgroundColor: "var(--brand)" }}
        >
          Contact support
        </a>
      </section>
    </div>
  );
}

function ArticleRow({ article, showCategory }: { article: HelpArticle; showCategory?: boolean }) {
  const category = CATEGORIES.find((c) => c.slug === article.category);
  return (
    <Link
      href={`/help/${article.slug}`}
      className="group flex items-center gap-3 rounded-xl px-4 py-3 transition-all"
      style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
    >
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-2">
          <span className="font-medium text-sm truncate" style={{ color: "var(--text-primary)" }}>
            {article.title}
          </span>
          {showCategory && category && (
            <span
              className="hidden sm:inline rounded-full px-2 py-0.5 text-[10px] font-medium shrink-0"
              style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-muted)" }}
            >
              {category.title}
            </span>
          )}
        </div>
        <p className="text-xs truncate" style={{ color: "var(--text-muted)" }}>{article.summary}</p>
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
