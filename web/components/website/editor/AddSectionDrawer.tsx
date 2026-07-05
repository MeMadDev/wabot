"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import type { Product, WebsiteConfig, WebsiteRegistry, WebsiteSection, WebsiteSectionDef } from "@/lib/api";
import { SectionPreview } from "@/components/website/SiteRenderer";
import { SAMPLE_PRODUCTS, SECTION_BLURBS, buildSectionFromPreset, orderSections } from "@/components/website/editor/sectionMeta";

// AddSectionDrawer — the "add a section" gallery (WEBSITE_V4_S5 Part 2). Each card is a
// LIVE, scaled mini-render of the section's preset, themed with the merchant's CURRENT
// theme (same 0-token data→DOM path as the storefront, via SectionPreview) — so every
// store sees ITS brand and there's zero drift vs hand-made thumbnails. Cards are inert +
// lazy-mounted + content-visibility'd so the gallery stays cheap on mid-range Android.
// Left drawer ≥1024px, bottom sheet below. Search + India-P0 order (ADD_ORDER).

export default function AddSectionDrawer({
  registry,
  config,
  products,
  onAdd,
  onClose,
}: {
  registry: WebsiteRegistry | null;
  config: WebsiteConfig;
  products: Product[];
  onAdd: (type: string) => void;
  onClose: () => void;
}) {
  const [q, setQ] = useState("");
  const [desktop, setDesktop] = useState(true);
  const searchRef = useRef<HTMLInputElement>(null);
  const panelRef = useRef<HTMLDivElement>(null);
  const returnFocus = useRef<Element | null>(null);

  useEffect(() => {
    const mq = window.matchMedia("(min-width: 1024px)");
    const on = () => setDesktop(mq.matches);
    on();
    mq.addEventListener?.("change", on);
    return () => mq.removeEventListener?.("change", on);
  }, []);

  // Focus: remember the trigger, focus the search, Esc closes, restore focus on unmount.
  useEffect(() => {
    returnFocus.current = document.activeElement;
    searchRef.current?.focus();
    const onKey = (e: KeyboardEvent) => { if (e.key === "Escape") { e.preventDefault(); onClose(); } };
    window.addEventListener("keydown", onKey);
    return () => {
      window.removeEventListener("keydown", onKey);
      (returnFocus.current as HTMLElement | null)?.focus?.();
    };
  }, [onClose]);

  // Lightweight focus trap: keep Tab inside the dialog.
  const onPanelKey = (e: React.KeyboardEvent) => {
    if (e.key !== "Tab") return;
    const nodes = panelRef.current?.querySelectorAll<HTMLElement>('a[href],button:not([disabled]),input,[tabindex]:not([tabindex="-1"])');
    if (!nodes || nodes.length === 0) return;
    const first = nodes[0];
    const last = nodes[nodes.length - 1];
    if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus(); }
    else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus(); }
  };

  // Seed each section once from its preset (stable across renders → previews don't remount).
  const seeded = useMemo(() => {
    const m = new Map<string, WebsiteSection>();
    for (const d of registry?.sections ?? []) m.set(d.type, buildSectionFromPreset(d));
    return m;
  }, [registry]);

  const cardProducts = products.length ? products : SAMPLE_PRODUCTS;

  const filtered = useMemo(() => {
    const defs = orderSections(registry?.sections ?? []);
    const query = q.trim().toLowerCase();
    if (!query) return defs;
    return defs.filter((d) => {
      const meta = SECTION_BLURBS[d.type];
      const hay = [d.label, d.type, meta?.description ?? "", ...(meta?.keywords ?? [])].join(" ").toLowerCase();
      return hay.includes(query);
    });
  }, [registry, q]);

  const frameH = desktop ? 160 : 140;

  return (
    <div className="fixed inset-0 z-50" style={{ backgroundColor: "rgba(0,0,0,0.5)" }} onClick={onClose}>
      <div
        ref={panelRef}
        role="dialog"
        aria-modal="true"
        aria-label="Add a section"
        onKeyDown={onPanelKey}
        onClick={(e) => e.stopPropagation()}
        className="absolute inset-x-0 bottom-0 top-[8vh] flex flex-col rounded-t-2xl shadow-2xl lg:inset-y-0 lg:left-0 lg:right-auto lg:top-0 lg:w-[400px] lg:rounded-none"
        style={{ backgroundColor: "var(--bg-app)", borderRight: "1px solid var(--border)" }}
      >
        <div className="mx-auto mt-2 h-1 w-10 shrink-0 rounded-full lg:hidden" style={{ backgroundColor: "var(--border)" }} />

        <div className="shrink-0 px-4 pb-3 pt-3" style={{ borderBottom: "1px solid var(--border)" }}>
          <div className="flex items-center justify-between">
            <h3 className="text-sm font-bold" style={{ color: "var(--text-primary)" }}>Add a section</h3>
            <button onClick={onClose} aria-label="Close" className="grid place-items-center rounded" style={{ color: "var(--text-muted)", minWidth: 40, minHeight: 40 }}>✕</button>
          </div>
          <input
            ref={searchRef}
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder="Search sections…"
            aria-label="Search sections"
            className="mt-2 w-full rounded-lg px-3 py-2 text-sm focus:outline-none"
            style={{ backgroundColor: "var(--bg-card)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
          />
        </div>

        <div className="min-h-0 flex-1 overflow-y-auto px-4 py-4">
          {filtered.length === 0 ? (
            <p className="mt-8 text-center text-sm" style={{ color: "var(--text-muted)" }}>No sections match “{q.trim()}”.</p>
          ) : (
            <div className="space-y-3">
              {filtered.map((def) => (
                <Card
                  key={def.type}
                  def={def}
                  config={config}
                  section={seeded.get(def.type)}
                  products={cardProducts}
                  h={frameH}
                  onAdd={onAdd}
                />
              ))}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

// Card — one section option: a scaled, inert, lazy-mounted live preview + label + blurb.
function Card({
  def,
  config,
  section,
  products,
  h,
  onAdd,
}: {
  def: WebsiteSectionDef;
  config: WebsiteConfig;
  section?: WebsiteSection;
  products: Product[];
  h: number;
  onAdd: (type: string) => void;
}) {
  const frameRef = useRef<HTMLDivElement>(null);
  const [scale, setScale] = useState(0.35);
  const [seen, setSeen] = useState(false);

  useEffect(() => {
    const el = frameRef.current;
    if (!el) return;
    const measure = () => { const w = el.clientWidth; if (w) setScale(w / 1024); };
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    let io: IntersectionObserver | null = null;
    if (typeof IntersectionObserver !== "undefined") {
      io = new IntersectionObserver(
        (entries) => { if (entries.some((e) => e.isIntersecting)) { setSeen(true); io?.disconnect(); } },
        { rootMargin: "250px" },
      );
      io.observe(el);
    } else {
      setSeen(true);
    }
    return () => { ro.disconnect(); io?.disconnect(); };
  }, []);

  return (
    <button
      onClick={() => onAdd(def.type)}
      className="group block w-full overflow-hidden rounded-xl text-left transition-shadow"
      style={{ border: "1px solid var(--border)", backgroundColor: "var(--bg-card)" }}
      onMouseEnter={(e) => (e.currentTarget.style.borderColor = "var(--brand)")}
      onMouseLeave={(e) => (e.currentTarget.style.borderColor = "var(--border)")}
    >
      <div
        ref={frameRef}
        aria-hidden
        {...({ inert: "" } as Record<string, unknown>)}
        className="pointer-events-none relative w-full overflow-hidden"
        style={{ height: h, backgroundColor: "#ffffff", borderBottom: "1px solid var(--border)", contentVisibility: "auto", containIntrinsicSize: `0px ${h}px` } as React.CSSProperties}
      >
        {seen && section && (
          <div style={{ position: "absolute", top: 0, left: 0, width: 1024, transform: `scale(${scale})`, transformOrigin: "top left" }}>
            <SectionPreview config={config} section={section} products={products} />
          </div>
        )}
      </div>
      <div className="px-3 py-2.5">
        <div className="flex items-center justify-between gap-2">
          <span className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{def.label}</span>
          <span className="shrink-0 text-xs font-semibold opacity-0 transition-opacity group-hover:opacity-100" style={{ color: "var(--brand)" }}>Add +</span>
        </div>
        <p className="mt-0.5 line-clamp-1 text-xs" style={{ color: "var(--text-muted)" }}>{SECTION_BLURBS[def.type]?.description ?? ""}</p>
      </div>
    </button>
  );
}
