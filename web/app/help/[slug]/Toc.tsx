"use client";

// "On this page" right rail (xl+) with IntersectionObserver scroll-spy.
// Active section = the last heading above the top-30% viewport line
// (DOCS_CENTER_DESIGN_SPEC.md §3.4). SSR renders the full list; the spy only
// runs client-side. Smooth scrolling comes free from globals.css
// (html { scroll-behavior: smooth }); the hash is set via replaceState so
// TOC clicks don't stack history entries.

import { useEffect, useRef, useState } from "react";

export function Toc({ sections }: { sections: { id: string; title: string }[] }) {
  const [active, setActive] = useState<string | undefined>(sections[0]?.id);
  const clickedAtRef = useRef(0);

  useEffect(() => {
    const headings = sections
      .map((s) => document.getElementById(s.id))
      .filter((el): el is HTMLElement => el !== null);
    if (headings.length === 0) return;

    const compute = () => {
      // Let a click's own smooth scroll finish before the spy takes over again.
      if (Date.now() - clickedAtRef.current < 800) return;
      const line = window.innerHeight * 0.3;
      let current = headings[0].id;
      for (const el of headings) {
        if (el.getBoundingClientRect().top <= line) current = el.id;
      }
      setActive(current);
    };
    compute();

    const observer = new IntersectionObserver(compute, {
      rootMargin: "0px 0px -70% 0px",
      threshold: [0, 1],
    });
    headings.forEach((el) => observer.observe(el));
    return () => observer.disconnect();
  }, [sections]);

  function onClick(e: React.MouseEvent<HTMLAnchorElement>, id: string) {
    e.preventDefault();
    clickedAtRef.current = Date.now();
    setActive(id);
    document.getElementById(id)?.scrollIntoView(); // smooth via CSS; respects scroll-mt
    history.replaceState(null, "", `#${id}`);
  }

  return (
    <nav aria-label="On this page">
      <div
        className="mb-3 text-[11px] font-semibold uppercase tracking-wider"
        style={{ color: "var(--text-muted)" }}
      >
        On this page
      </div>
      <ul style={{ borderLeft: "2px solid var(--border-soft)" }}>
        {sections.map((s) => {
          const isActive = active === s.id;
          return (
            <li key={s.id}>
              <a
                href={`#${s.id}`}
                onClick={(e) => onClick(e, s.id)}
                className={`block py-1 pl-3 text-[13px] leading-snug line-clamp-2 transition-colors ${
                  isActive
                    ? "font-medium"
                    : "text-[color:var(--text-muted)] hover:text-[color:var(--text-secondary)]"
                }`}
                style={
                  isActive
                    ? {
                        color: "var(--brand)",
                        borderLeft: "2px solid var(--brand)",
                        marginLeft: "-2px",
                      }
                    : undefined
                }
              >
                {s.title}
              </a>
            </li>
          );
        })}
      </ul>
    </nav>
  );
}
