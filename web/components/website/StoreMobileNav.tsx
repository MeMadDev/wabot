"use client";

import { useEffect, useState } from "react";

// StoreMobileNav — the storefront's mobile navigation sheet (WEBSITE_V4 S9). It is
// rendered ONLY when the site has standalone pages, so a legacy/single-page store's
// mobile header stays byte-identical (it had no mobile nav). A hamburger button
// (visible < sm, where the desktop <nav> is hidden) opens a right-side sheet listing the
// same links the header shows. Links are plain <a> (anchors jump to home sections;
// page links are real hrefs the middleware maps) — reliable + crawlable. Tap targets ≥
// 44px; the backdrop + Esc close it; body scroll is locked while open.
export default function StoreMobileNav({ links, primary, storeName }: { links: { label: string; href: string }[]; primary: string; storeName: string }) {
  const [open, setOpen] = useState(false);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => { if (e.key === "Escape") setOpen(false); };
    document.addEventListener("keydown", onKey);
    const prev = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => { document.removeEventListener("keydown", onKey); document.body.style.overflow = prev; };
  }, [open]);

  return (
    <div className="sm:hidden">
      <button
        onClick={() => setOpen(true)}
        aria-label="Open menu"
        aria-expanded={open}
        className="grid place-items-center rounded-full"
        style={{ width: 44, height: 44, color: primary, border: `1px solid ${primary}` }}
      >
        <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" aria-hidden>
          <path d="M4 7h16M4 12h16M4 17h16" />
        </svg>
      </button>

      {open && (
        <div className="fixed inset-0 z-40" role="dialog" aria-modal="true" aria-label="Menu">
          <div className="absolute inset-0 bg-black/40 motion-safe:transition-opacity" onClick={() => setOpen(false)} />
          <div className="absolute right-0 top-0 flex h-full w-72 max-w-[85vw] flex-col bg-white shadow-2xl">
            <div className="flex items-center justify-between border-b px-5 py-4" style={{ borderColor: "#eee" }}>
              <span className="truncate text-base font-extrabold" style={{ color: primary }}>{storeName}</span>
              <button onClick={() => setOpen(false)} aria-label="Close menu" className="grid place-items-center rounded-full text-gray-500" style={{ width: 44, height: 44 }}>
                <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" aria-hidden>
                  <path d="M6 6l12 12M18 6L6 18" />
                </svg>
              </button>
            </div>
            <nav className="flex flex-col overflow-y-auto py-2">
              {links.map((l) => (
                <a
                  key={l.href}
                  href={l.href}
                  onClick={() => setOpen(false)}
                  className="flex items-center px-5 text-[15px] font-medium text-gray-800 transition-colors hover:bg-gray-50"
                  style={{ minHeight: 48 }}
                >
                  {l.label}
                </a>
              ))}
            </nav>
          </div>
        </div>
      )}
    </div>
  );
}
