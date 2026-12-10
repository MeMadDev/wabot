"use client";

// Docs left rail (article pages, lg+): accordion of non-empty categories with
// their articles; the current article's category opens by default. Local state
// only — no persistence (DOCS_CENTER_DESIGN_SPEC.md §3.1). No icons (quiet).

import Link from "next/link";
import { useState } from "react";
import { useVertical } from "@/components/VerticalProvider";
import { orderForVertical } from "@/lib/help/verticals";

export type RailCategory = {
  slug: string;
  title: string;
  articles: { slug: string; title: string }[];
};

export function DocsRail({
  categories,
  currentCategory,
  currentSlug,
}: {
  categories: RailCategory[];
  currentCategory: string;
  currentSlug: string;
}) {
  const [open, setOpen] = useState<Record<string, boolean>>({ [currentCategory]: true });
  // Another vertical's category stays out of the rail (unless you're reading it); your own comes first.
  const { vertical } = useVertical();
  const ordered = orderForVertical(categories, vertical, currentCategory);

  return (
    <nav>
      <div
        className="mb-3 px-2.5 text-[11px] font-semibold uppercase tracking-wider"
        style={{ color: "var(--text-muted)" }}
      >
        Documentation
      </div>
      {ordered.map((c) => {
        const isOpen = !!open[c.slug];
        const isCurrent = c.slug === currentCategory;
        return (
          <div key={c.slug}>
            <button
              type="button"
              onClick={() => setOpen((o) => ({ ...o, [c.slug]: !o[c.slug] }))}
              aria-expanded={isOpen}
              className={`flex w-full items-center justify-between gap-2 rounded-lg px-2.5 py-2 text-left text-[13px] font-medium transition-colors hover:bg-[var(--bg-hover)] ${
                isCurrent
                  ? "text-[color:var(--text-primary)]"
                  : "text-[color:var(--text-secondary)] hover:text-[color:var(--text-primary)]"
              }`}
            >
              <span className="min-w-0 truncate">{c.title}</span>
              <svg
                className={`h-3 w-3 shrink-0 transition-transform ${isOpen ? "rotate-90" : ""}`}
                fill="none"
                viewBox="0 0 24 24"
                stroke="currentColor"
                strokeWidth={2.5}
                aria-hidden
              >
                <path strokeLinecap="round" strokeLinejoin="round" d="M9 5l7 7-7 7" />
              </svg>
            </button>
            {isOpen && (
              <div className="ml-2.5 mb-1" style={{ borderLeft: "1px solid var(--border-soft)" }}>
                {c.articles.map((a) => {
                  const active = a.slug === currentSlug;
                  return (
                    <Link
                      key={a.slug}
                      href={`/help/${a.slug}`}
                      aria-current={active ? "page" : undefined}
                      className={`block py-1.5 pl-3 text-[13px] leading-snug line-clamp-2 transition-colors ${
                        active
                          ? "font-medium"
                          : "text-[color:var(--text-muted)] hover:text-[color:var(--text-secondary)]"
                      }`}
                      style={
                        active
                          ? {
                              color: "var(--brand)",
                              borderLeft: "2px solid var(--brand)",
                              marginLeft: "-1px",
                            }
                          : undefined
                      }
                    >
                      {a.title}
                    </Link>
                  );
                })}
              </div>
            )}
          </div>
        );
      })}
    </nav>
  );
}
