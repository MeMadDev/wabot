"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { SUPPORT_EMAIL } from "@/lib/config";
import {
  ARTICLES,
  POPULAR_SLUGS,
  getArticle,
  getCategory,
  articlesInCategory,
  categoriesFor,
  categoryShownFor,
  VERTICAL_POPULAR_SLUGS,
  type HelpArticle,
} from "@/lib/help";
import { useVertical } from "@/components/VerticalProvider";
import { PET_PAGE_WIDTH } from "@/lib/pets";
import { ArticleRow, IconTile } from "./ui";

function MagnifierIcon({ className }: { className: string }) {
  return (
    <svg
      className={className}
      style={{ color: "var(--text-muted)" }}
      fill="none"
      viewBox="0 0 24 24"
      stroke="currentColor"
      strokeWidth={2}
      aria-hidden
    >
      <path strokeLinecap="round" strokeLinejoin="round" d="M21 21l-4.35-4.35M11 19a8 8 0 100-16 8 8 0 000 16z" />
    </svg>
  );
}

function matches(a: HelpArticle, q: string): boolean {
  // Category titles are part of the haystack (spec §1.4).
  const hay = `${a.title} ${a.summary} ${a.keywords} ${getCategory(a.category)?.title ?? ""}`.toLowerCase();
  return q
    .toLowerCase()
    .split(/\s+/)
    .filter(Boolean)
    .every((term) => hay.includes(term));
}

export default function HelpPage() {
  const [query, setQuery] = useState("");
  const q = query.trim();
  const inputRef = useRef<HTMLInputElement>(null);
  // Pet mode: the Pet shop category first; the standard hub never lists it.
  const { vertical } = useVertical();

  // "/" focuses search from anywhere on the page (never steals from a field).
  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (e.key !== "/" || e.ctrlKey || e.metaKey || e.altKey) return;
      const t = e.target as HTMLElement | null;
      if (t && (t.tagName === "INPUT" || t.tagName === "TEXTAREA" || t.isContentEditable)) return;
      e.preventDefault();
      inputRef.current?.focus();
    }
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, []);

  const results = useMemo(
    () => (q ? ARTICLES.filter((a) => categoryShownFor(a.category, vertical) && matches(a, q)) : []),
    [q, vertical]
  );
  // Group results by category, in CATEGORIES order (spec §1.4).
  const grouped = useMemo(
    () =>
      categoriesFor(vertical)
        .map((c) => ({ category: c, items: results.filter((a) => a.category === c.slug) }))
        .filter((g) => g.items.length > 0),
    [results, vertical]
  );
  const popular = ((vertical && VERTICAL_POPULAR_SLUGS[vertical]) || POPULAR_SLUGS).map(getArticle).filter(Boolean) as HelpArticle[];
  const categories = categoriesFor(vertical);

  return (
    <div className={`p-4 sm:p-6 lg:p-8 ${vertical ? PET_PAGE_WIDTH : "max-w-5xl"} mx-auto space-y-8 animate-fade-up`}>
      {/* Hero + search */}
      <section
        className="rounded-2xl px-6 py-10 sm:py-12 text-center"
        style={{
          background: "linear-gradient(135deg, var(--brand-soft) 0%, transparent 70%)",
          backgroundColor: "var(--bg-card-alt)",
          border: "1px solid var(--border)",
        }}
      >
        <h1 className="text-2xl sm:text-3xl font-bold mb-2" style={{ color: "var(--text-primary)" }}>
          How can we help?
        </h1>
        <p className="mb-6 text-[15px]" style={{ color: "var(--text-secondary)" }}>
          Search our guides or browse by topic below.
        </p>
        <div className="relative mx-auto max-w-xl">
          <MagnifierIcon className="pointer-events-none absolute left-4 top-1/2 h-5 w-5 -translate-y-1/2" />
          <input
            ref={inputRef}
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
          {query ? (
            <button
              type="button"
              onClick={() => setQuery("")}
              aria-label="Clear search"
              className="absolute right-3 top-1/2 -translate-y-1/2 grid h-6 w-6 place-items-center rounded-md transition-colors hover:bg-[var(--bg-hover)]"
              style={{ color: "var(--text-muted)" }}
            >
              ✕
            </button>
          ) : (
            <span
              aria-hidden
              className="pointer-events-none absolute right-3 top-1/2 hidden h-5 w-5 -translate-y-1/2 place-items-center rounded-md text-[11px] lg:grid"
              style={{
                color: "var(--text-muted)",
                border: "1px solid var(--border)",
                backgroundColor: "var(--bg-card)",
              }}
            >
              /
            </span>
          )}
        </div>
      </section>

      {q ? (
        /* ── Search results (grouped by category) ───────────────────────── */
        <section>
          {results.length === 0 ? (
            <div className="py-10 text-center">
              <MagnifierIcon className="mx-auto h-6 w-6" />
              <p className="mt-3 text-sm font-medium" style={{ color: "var(--text-primary)" }}>
                No results for &ldquo;{q}&rdquo;
              </p>
              <p className="mt-1 text-[13px]" style={{ color: "var(--text-muted)" }}>
                Check the spelling or try more general words.
              </p>
              <div className="mt-4 flex justify-center gap-2">
                <button
                  type="button"
                  onClick={() => setQuery("")}
                  className="h-11 sm:h-9 rounded-lg border px-4 text-sm font-medium transition-colors hover:bg-[var(--bg-hover)]"
                  style={{ borderColor: "var(--border)", color: "var(--text-secondary)" }}
                >
                  Browse all topics
                </button>
                <a
                  href={`mailto:${SUPPORT_EMAIL}`}
                  className="inline-flex h-11 sm:h-9 items-center px-2 text-sm font-medium"
                  style={{ color: "var(--brand)" }}
                >
                  Contact support
                </a>
              </div>
            </div>
          ) : (
            <>
              <p className="mb-4 text-sm" style={{ color: "var(--text-muted)" }}>
                {results.length} result{results.length === 1 ? "" : "s"} for &ldquo;{q}&rdquo;
              </p>
              {grouped.map((g) => (
                <div key={g.category.slug} className="mt-6 first:mt-0">
                  <div
                    className="mb-2 text-[11px] font-semibold uppercase tracking-wider"
                    style={{ color: "var(--text-muted)" }}
                  >
                    {g.category.title}
                  </div>
                  <div className="space-y-2">
                    {g.items.map((a) => (
                      <ArticleRow key={a.slug} article={a} />
                    ))}
                  </div>
                </div>
              ))}
            </>
          )}
        </section>
      ) : (
        <>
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

          {/* Browse by topic */}
          <section>
            <h2 className="mb-4 text-lg font-semibold" style={{ color: "var(--text-primary)" }}>
              Browse by topic
            </h2>
            <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
              {categories.map((c) => {
                const count = articlesInCategory(c.slug).length;
                return (
                  <Link
                    key={c.slug}
                    href={`/help/${c.slug}`}
                    className="group block rounded-xl p-4 transition-all hover:-translate-y-0.5 hover:bg-[var(--bg-hover)]"
                    style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
                  >
                    <IconTile slug={c.slug} emoji={c.icon} size="sm" />
                    <div className="mt-3 truncate text-sm font-semibold" style={{ color: "var(--text-primary)" }}>
                      {c.title}
                    </div>
                    <p className="mt-1 text-[13px] line-clamp-2" style={{ color: "var(--text-muted)" }}>
                      {c.description}
                    </p>
                    <div className="mt-3 text-xs font-medium" style={{ color: "var(--brand)" }}>
                      {count} article{count === 1 ? "" : "s"}{" "}
                      <span className="inline-block transition-transform group-hover:translate-x-0.5">→</span>
                    </div>
                  </Link>
                );
              })}
            </div>
          </section>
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
