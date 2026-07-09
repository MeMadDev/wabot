"use client";

// sections.tsx — the storefront renderers for the S4 India-P0 section library
// (WEBSITE_V4_S4_SECTIONS_SPEC §1-7) + the floating WhatsApp button (§5b). Each
// section is DATA-ONLY (0 tokens at render): it reads section.settings (the flat
// registry-keyed map) and section.blocks (typed repeating rows) — never an LLM.
//
// SCHEME-NATIVE: every themeable element maps to a scheme role via colorFns (C.role),
// so a section with a color_scheme inherits the site's palette through the same
// CSS-var contract as SiteRenderer/ProductCard; with no scheme it renders the light
// literal handed to C.role. New section types never existed on legacy sites, so
// nothing here changes a legacy render (SiteRenderer only reaches these for the new
// types). Interactive leaves (countdown, open-now, chips, carousel, copy) live here
// because they need hooks; the core content still server-renders (SEO + zero CLS).

import { useEffect, useRef, useState, type CSSProperties, type ReactNode, type SVGProps } from "react";
import type { ReputationResponse, WebsiteBlock, WebsiteBusiness, WebsiteScheme, WebsiteSection, WebsiteTheme } from "@/lib/api";
import { colorFns, schemeVars, scaleHeading, resolveImageValue, type ColorFns, type DesignSystem } from "@/components/website/scheme";
import { headingClass, type TemplateStyle } from "@/components/website/templateStyles";
import Stars from "@/components/website/Stars";

// ── shared value accessors (a section's settings map is untyped JSON) ────────────
function settingsOf(s: WebsiteSection): Record<string, unknown> {
  return (s.settings ?? {}) as Record<string, unknown>;
}
function blocksOf(s: WebsiteSection, type: string): Record<string, unknown>[] {
  return (s.blocks ?? []).filter((b) => b.type === type).map((b) => (b.settings ?? {}) as Record<string, unknown>);
}
function str(v: unknown, d = ""): string {
  return typeof v === "string" ? v : d;
}
function bool(v: unknown, d = false): boolean {
  return typeof v === "boolean" ? v : d;
}
function numOr(v: unknown, d: number): number {
  return typeof v === "number" && Number.isFinite(v) ? v : d;
}

// waLink builds a wa.me deep link from a (loose) phone number + optional prefill, or
// null when there's no usable number (shared rule with SiteRenderer: ≥8 digits).
export function waLink(number?: string, text?: string): string | null {
  if (!number) return null;
  const digits = number.replace(/[^\d]/g, "");
  if (digits.length < 8) return null;
  const q = text ? `?text=${encodeURIComponent(text)}` : "";
  return `https://wa.me/${digits}${q}`;
}

// The base props every S4 section renderer receives from SiteRenderer.
export interface SectionRenderProps {
  section: WebsiteSection;
  sc: WebsiteScheme | null; // null = legacy literal colour path
  ds: DesignSystem;
  primary: string;
  accent: string;
  style: TemplateStyle;
  biz: WebsiteBusiness;
  editorPreview: boolean; // true only in the editor's inline side-panel preview
  googleReviews?: ReputationResponse[];
  reviewsSummary?: { avg: number; count: number } | null;
  razorpaySecure?: boolean;
  // anchorPrefix prefixes in-section nav anchors, mirroring the hero/cta S9 pattern:
  // "" on Home (→ "#shop", byte-identical) or "<basePath>/" off-home so a shop/contact
  // button scrolls to the HOME section instead of a dead in-page anchor. Optional —
  // only the flex section's button blocks read it today.
  anchorPrefix?: string;
}

// sectionStyle mirrors SiteRenderer.wrapStyle for the new sections: scheme CSS vars +
// bg/text when a scheme is active, an optional band background otherwise, plus the
// section-spacing token. Returns undefined when nothing applies.
function sectionStyle(sc: WebsiteScheme | null, ds: DesignSystem, bandBg?: string): CSSProperties | undefined {
  const s: CSSProperties = {};
  if (sc) {
    Object.assign(s, schemeVars(sc));
    s.backgroundColor = "var(--bg)";
    s.color = "var(--text)";
  } else if (bandBg) {
    s.backgroundColor = bandBg;
  }
  if (ds.space) {
    s.paddingTop = ds.space;
    s.paddingBottom = ds.space;
  }
  return Object.keys(s).length ? s : undefined;
}

// SectionTitle — a compact heading/subheading pair for the S4 sections (reuses the
// template's heading class + scheme roles; matches SiteRenderer's SectionHeading).
function SectionTitle({ heading, subheading, C, ds, accent, style, align = "center" }: { heading?: string; subheading?: string; C: ColorFns; ds: DesignSystem; accent: string; style: TemplateStyle; align?: "center" | "left" }) {
  if (!heading && !subheading) return null;
  return (
    <div className={align === "center" ? "text-center" : "text-left"}>
      {heading && <h2 className={headingClass(style)} style={{ color: C.heading("#111827"), fontFamily: ds.headingFont, ...scaleHeading(headingClass(style), ds.headingScale) }}>{heading}</h2>}
      {style.rule && <div className={`mt-3 h-1 w-16 rounded-full ${align === "center" ? "mx-auto" : ""}`} style={{ backgroundColor: C.accent(accent) }} />}
      {subheading && <p className={`mt-4 max-w-xl text-base ${align === "center" ? "mx-auto" : ""}`} style={{ color: C.text("#6b7280") }}>{subheading}</p>}
    </div>
  );
}

// WaGlyph — the WhatsApp mark (single path, currentColor) so buttons/FAB carry it
// without an external fetch.
function WaGlyph({ size = 20, className }: { size?: number; className?: string }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="currentColor" aria-hidden="true" className={className}>
      <path d="M17.5 14.4c-.3-.15-1.7-.84-2-.94-.26-.1-.45-.15-.64.15-.19.29-.74.94-.9 1.13-.17.19-.33.21-.62.07-.3-.15-1.25-.46-2.38-1.47-.88-.78-1.47-1.75-1.64-2.04-.17-.29-.02-.45.13-.6.13-.13.29-.33.44-.5.15-.17.19-.29.29-.48.1-.19.05-.36-.02-.5-.08-.15-.64-1.55-.88-2.12-.23-.55-.47-.48-.64-.49-.17-.01-.36-.01-.55-.01-.19 0-.5.07-.76.36-.26.29-1 .98-1 2.38 0 1.4 1.02 2.76 1.17 2.95.15.19 2.01 3.07 4.87 4.3.68.29 1.21.47 1.62.6.68.22 1.3.19 1.79.11.55-.08 1.7-.69 1.94-1.36.24-.67.24-1.24.17-1.36-.07-.12-.26-.19-.55-.34zM12.05 21.5h-.01a9.4 9.4 0 0 1-4.8-1.32l-.34-.2-3.57.94.95-3.48-.22-.36a9.4 9.4 0 0 1-1.44-5.02c0-5.2 4.23-9.42 9.44-9.42 2.52 0 4.89.98 6.67 2.76a9.36 9.36 0 0 1 2.76 6.67c0 5.2-4.24 9.43-9.44 9.43zm8.03-17.46A11.32 11.32 0 0 0 12.05.7C5.8.7.72 5.78.72 12.02c0 2 .52 3.95 1.52 5.67L.63 23.5l5.95-1.56a11.3 11.3 0 0 0 5.46 1.39h.01c6.25 0 11.33-5.08 11.33-11.32 0-3.03-1.18-5.87-3.3-8.01z" />
    </svg>
  );
}

// usePrefersReducedMotion reports the OS "reduce motion" setting (client-only). Used
// to swap the offer countdown to a static line and to gate the FAB pulse.
function usePrefersReducedMotion(): boolean {
  const [reduced, setReduced] = useState(false);
  useEffect(() => {
    if (typeof window === "undefined" || !window.matchMedia) return;
    const mq = window.matchMedia("(prefers-reduced-motion: reduce)");
    setReduced(mq.matches);
    const on = () => setReduced(mq.matches);
    mq.addEventListener?.("change", on);
    return () => mq.removeEventListener?.("change", on);
  }, []);
  return reduced;
}

// ═══════════════════════════════════════════════════════════════════════════════
// 1 · price-list — service menu / price rows (§1)
// ═══════════════════════════════════════════════════════════════════════════════
export function PriceListSection({ section, sc, ds, primary, accent, style }: SectionRenderProps) {
  const C = colorFns(sc, primary, accent);
  const set = settingsOf(section);
  const heading = str(set.heading, section.heading || "");
  const subheading = str(set.subheading, section.subheading || "");
  const twoCol = str(set.layout, "list") === "two-col";
  // Slice-C density option (WEBSITE_SECTION_OPTIONS_SPEC §3 row 8): default "comfortable" =
  // py-3 rows + always-visible desc (today, byte-identical); "compact" tightens to py-2 and
  // hides the description on 360 (shown from sm up) for a denser menu.
  const compact = str(set.density, "comfortable") === "compact";

  const cats = blocksOf(section, "category");
  const rows = blocksOf(section, "row");
  if (rows.length === 0) return null; // nothing priced yet → render nothing (live)

  // Group flat rows under their category by matching row.category_id to a category
  // title (case-insensitive); rows with no/unknown category collect in a leading
  // untitled group so nothing is ever dropped.
  type Group = { title?: string; rows: Record<string, unknown>[] };
  const byTitle = new Map<string, Group>();
  const groups: Group[] = [];
  for (const c of cats) {
    const t = str(c.title).trim();
    const g: Group = { title: t || undefined, rows: [] };
    groups.push(g);
    if (t) byTitle.set(t.toLowerCase(), g);
  }
  const ungrouped: Group = { rows: [] };
  for (const r of rows) {
    const cid = str(r.category_id).trim().toLowerCase();
    (byTitle.get(cid) ?? ungrouped).rows.push(r);
  }
  const finalGroups = [...(ungrouped.rows.length ? [ungrouped] : []), ...groups.filter((g) => g.rows.length)];

  const Row = ({ r }: { r: Record<string, unknown> }) => {
    const name = str(r.name);
    const desc = str(r.desc);
    const price = str(r.price);
    const showFrom = bool(r.from) && !/from/i.test(price);
    return (
      <div className={`flex items-baseline justify-between gap-4 ${compact ? "py-2" : "py-3"}`} style={{ minHeight: 44, borderBottom: `1px solid ${C.border("#ececec")}` }}>
        <div className="min-w-0">
          <div className="text-[15px] font-semibold" style={{ color: C.heading("#111827") }}>{name}</div>
          {desc && <div className={`mt-0.5 text-[13px] leading-snug${compact ? " hidden sm:block" : ""}`} style={{ color: C.text("#6b7280") }}>{desc}</div>}
        </div>
        {price && (
          <div className="shrink-0 whitespace-nowrap text-[15px] font-semibold" style={{ color: C.heading("#111827") }}>
            {showFrom && <span className="mr-1 text-[11px] font-normal uppercase tracking-wide" style={{ color: C.text("#9ca3af") }}>from</span>}
            {price}
          </div>
        )}
      </div>
    );
  };

  return (
    <section className="px-6 py-16" style={sectionStyle(sc, ds)}>
      <SectionTitle heading={heading} subheading={subheading} C={C} ds={ds} accent={accent} style={style} />
      <div className={`mx-auto mt-10 ${twoCol ? "max-w-5xl gap-x-12 md:columns-2" : "max-w-3xl"}`}>
        {finalGroups.map((g, gi) => (
          <div key={gi} className={`break-inside-avoid ${gi > 0 ? "mt-8" : ""}`}>
            {g.title && (
              <div className="mb-2 flex items-center gap-3">
                <h3 className="text-[15px] font-bold uppercase tracking-wider" style={{ color: C.heading("#111827") }}>{g.title}</h3>
                <span className="h-px flex-1" style={{ backgroundColor: C.accent(accent) }} />
              </div>
            )}
            {g.rows.map((r, ri) => <Row key={ri} r={r} />)}
          </div>
        ))}
      </div>
    </section>
  );
}

// ═══════════════════════════════════════════════════════════════════════════════
// 2 · google-reviews — live Google reputation, HONEST (stars + quote + date, no names)
// ═══════════════════════════════════════════════════════════════════════════════
// relativeDate renders a coarse "N days/weeks ago" (day-granular, so SSR≈client);
// wrapped in <time suppressHydrationWarning> at the callsite for the rare boundary.
function relativeDate(iso: string): string {
  const then = new Date(iso).getTime();
  if (!Number.isFinite(then)) return "";
  const days = Math.floor((Date.now() - then) / 86_400_000);
  if (days <= 0) return "Today";
  if (days === 1) return "Yesterday";
  if (days < 7) return `${days} days ago`;
  if (days < 30) { const w = Math.floor(days / 7); return `${w} week${w > 1 ? "s" : ""} ago`; }
  if (days < 365) { const m = Math.floor(days / 30); return `${m} month${m > 1 ? "s" : ""} ago`; }
  const y = Math.floor(days / 365);
  return `${y} year${y > 1 ? "s" : ""} ago`;
}

function ReviewCard({ r, C }: { r: ReputationResponse; C: ColorFns }) {
  const text = (r.review_text || "").trim();
  return (
    <figure className="flex h-full flex-col rounded-2xl p-5" style={{ backgroundColor: C.bg("#ffffff"), border: `1px solid ${C.border("#eef2f7")}` }}>
      {/* Stars use the shared storefront primitive (fixed brand colour), consistent
          with product ratings + the legacy reviews band. NEVER a reviewer name — the
          Reviews QR captures no identity, so inventing one would be dishonest. */}
      <Stars value={r.rating} size={16} />
      {text && <blockquote className="mt-3 flex-1 text-sm leading-relaxed" style={{ color: C.text("#475569"), display: "-webkit-box", WebkitLineClamp: 5, WebkitBoxOrient: "vertical", overflow: "hidden" }}>&ldquo;{text}&rdquo;</blockquote>}
      <time suppressHydrationWarning className="mt-3 text-xs" style={{ color: C.text("#94a3b8") }}>{relativeDate(r.created_at)}</time>
    </figure>
  );
}

export function GoogleReviewsSection({ section, sc, ds, primary, accent, style, googleReviews, reviewsSummary, editorPreview }: SectionRenderProps) {
  const C = colorFns(sc, primary, accent);
  const set = settingsOf(section);
  const heading = str(set.heading, "Loved by our customers");
  const carousel = str(set.layout, "grid") === "carousel";
  const count = Math.min(12, Math.max(3, numOr(set.count, 6)));
  const showSummary = bool(set.show_summary, true);

  const all = (googleReviews ?? []).filter((r) => (r.review_text || "").trim());
  const shown = all.slice(0, count);

  // Empty: live → render nothing; editor → a guiding placeholder (never a grey box).
  if (shown.length === 0) {
    if (!editorPreview) return null;
    return (
      <section className="px-6 py-16" style={sectionStyle(sc, ds)}>
        <SectionTitle heading={heading} C={C} ds={ds} accent={accent} style={style} />
        <div className="mx-auto mt-8 max-w-md rounded-2xl p-6 text-center" style={{ border: `1px dashed ${C.border("#d1d5db")}` }}>
          <div className="opacity-40"><Stars value={5} size={18} className="justify-center" /></div>
          <p className="mt-3 text-sm" style={{ color: C.text("#6b7280") }}>Your approved Google reviews will show here. Collect them with your Reviews QR, then approve the 5&#9733; ones.</p>
          <a href="/reviews" className="mt-3 inline-block text-xs font-semibold" style={{ color: C.btn(primary) }}>Set up Reviews &rarr;</a>
        </div>
      </section>
    );
  }

  // Honest summary: prefer the backend's reviewsSummary (over the approved reviews
  // actually shown), else compute from what's here. Count = reviews available.
  const summary = reviewsSummary ?? { avg: all.reduce((s, r) => s + r.rating, 0) / all.length, count: all.length };

  return (
    <section className="px-6 py-16" style={sectionStyle(sc, ds)}>
      <SectionTitle heading={heading} C={C} ds={ds} accent={accent} style={style} />
      {showSummary && (
        <div className="mt-6 flex flex-col items-center gap-1">
          <div className="flex items-center gap-2">
            <span className="text-3xl font-extrabold" style={{ color: C.heading("#111827") }}>{summary.avg.toFixed(1)}</span>
            <Stars value={summary.avg} size={18} />
          </div>
          <span className="text-xs" style={{ color: C.text("#6b7280") }}>Based on {summary.count} review{summary.count === 1 ? "" : "s"}</span>
        </div>
      )}
      {carousel ? (
        <ReviewsCarousel reviews={shown} C={C} />
      ) : (
        <div className="mx-auto mt-8 grid max-w-5xl gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {shown.map((r) => <ReviewCard key={r.id} r={r} C={C} />)}
        </div>
      )}
    </section>
  );
}

// ReviewsCarousel — 85vw scroll-snap cards with active dots (no arrows), mobile-first.
function ReviewsCarousel({ reviews, C }: { reviews: ReputationResponse[]; C: ColorFns }) {
  const ref = useRef<HTMLDivElement>(null);
  const [active, setActive] = useState(0);
  const onScroll = () => {
    const el = ref.current;
    if (!el) return;
    const i = Math.round(el.scrollLeft / (el.clientWidth * 0.85));
    setActive(Math.max(0, Math.min(reviews.length - 1, i)));
  };
  return (
    <div className="mt-8">
      <div ref={ref} onScroll={onScroll} className="flex snap-x snap-mandatory gap-4 overflow-x-auto px-[7.5vw] pb-2 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden sm:px-0">
        {reviews.map((r) => (
          <div key={r.id} className="w-[85vw] shrink-0 snap-center sm:w-80">
            <ReviewCard r={r} C={C} />
          </div>
        ))}
      </div>
      {reviews.length > 1 && (
        <div className="mt-4 flex justify-center gap-1.5">
          {reviews.map((_, i) => (
            <span key={i} className="h-1.5 rounded-full transition-all" style={{ width: i === active ? 18 : 6, backgroundColor: i === active ? C.btn("#111827") : C.border("#d1d5db") }} />
          ))}
        </div>
      )}
    </div>
  );
}

// ═══════════════════════════════════════════════════════════════════════════════
// SnapCarousel — the shared scroll-snap slider (WEBSITE_SECTION_OPTIONS_SPEC §2b)
// ═══════════════════════════════════════════════════════════════════════════════
// Generalises the shipped ReviewsCarousel (~236–313) pattern into a reusable leaf so
// the new services / flex `layout: carousel` options reuse ONE swipe implementation.
// ReviewsCarousel is deliberately NOT refactored onto this (freeze; folded in later).
//
// SSR: the scroller + slides server-render (content crawlable, zero CLS); dots/arrows
// hydrate at index 0. No autoplay, ever — reduced-motion only swaps the arrow scroll
// from smooth to instant (the swipe itself always works). Colours stay in the scheme
// cage: dots/arrows use C.* roles only. A caller with <2 slides should render its grid
// path instead (a one-item carousel is dishonest UI); we still render safely if it does.
export function SnapCarousel({
  slides,
  C,
  ariaLabel,
  slideClass = "w-[85vw] sm:w-[45%] lg:w-[31%]",
}: {
  slides: ReactNode[];
  C: ColorFns;
  ariaLabel: string;
  slideClass?: string;
}) {
  const reduced = usePrefersReducedMotion();
  const ref = useRef<HTMLDivElement>(null);
  const [active, setActive] = useState(0);
  const [atStart, setAtStart] = useState(true);
  const [atEnd, setAtEnd] = useState(false);
  const [overflow, setOverflow] = useState(false);

  // measure derives the active slide (nearest to the scroller centre), the end flags
  // (arrow enablement) and whether the content overflows at all (honest dots/arrows).
  const measure = () => {
    const el = ref.current;
    if (!el) return;
    setOverflow(el.scrollWidth > el.clientWidth + 1);
    setAtStart(el.scrollLeft <= 1);
    setAtEnd(el.scrollLeft >= el.scrollWidth - el.clientWidth - 1);
    const center = el.scrollLeft + el.clientWidth / 2;
    let best = 0;
    let bestDist = Infinity;
    Array.from(el.children).forEach((c, i) => {
      const k = c as HTMLElement;
      const d = Math.abs(k.offsetLeft + k.offsetWidth / 2 - center);
      if (d < bestDist) { bestDist = d; best = i; }
    });
    setActive(best);
  };

  useEffect(() => {
    measure();
    const el = ref.current;
    if (!el || typeof ResizeObserver === "undefined") return;
    const ro = new ResizeObserver(() => measure());
    ro.observe(el);
    return () => ro.disconnect();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [slides.length]);

  const nudge = (dir: -1 | 1) => {
    const el = ref.current;
    if (!el) return;
    el.scrollBy({ left: dir * el.clientWidth * 0.9, behavior: reduced ? "auto" : "smooth" });
  };

  return (
    <div className="mt-8">
      <div className="flex items-center gap-2 lg:gap-3">
        <CarouselArrow dir={-1} disabled={atStart} onClick={() => nudge(-1)} C={C} />
        <div
          ref={ref}
          onScroll={measure}
          tabIndex={0}
          role="region"
          aria-roledescription="carousel"
          aria-label={ariaLabel}
          className="flex min-w-0 grow snap-x snap-mandatory gap-4 overflow-x-auto px-[7.5vw] pb-2 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden sm:px-0"
        >
          {slides.map((s, i) => (
            <div key={i} className={`${slideClass} shrink-0 snap-center`}>{s}</div>
          ))}
        </div>
        <CarouselArrow dir={1} disabled={atEnd} onClick={() => nudge(1)} C={C} />
      </div>
      {overflow && slides.length > 1 && (
        <div className="mt-4 flex justify-center gap-1.5">
          {slides.map((_, i) => (
            <span key={i} className="h-1.5 rounded-full transition-all" style={{ width: i === active ? 18 : 6, backgroundColor: i === active ? C.btn("#111827") : C.border("#d1d5db") }} />
          ))}
        </div>
      )}
    </div>
  );
}

// CarouselArrow — a 44×44 desktop-only scroll button for SnapCarousel (module-level so it
// never remounts on the carousel's scroll re-renders → keyboard focus survives repeats).
// Scheme-caged colours; disabled (dimmed, aria-disabled) at the corresponding end.
function CarouselArrow({ dir, disabled, onClick, C }: { dir: -1 | 1; disabled: boolean; onClick: () => void; C: ColorFns }) {
  return (
    <button
      type="button"
      onClick={onClick}
      disabled={disabled}
      aria-disabled={disabled}
      aria-label={dir === -1 ? "Previous" : "Next"}
      className="hidden h-11 w-11 shrink-0 items-center justify-center rounded-full transition-opacity focus-visible:outline-none focus-visible:ring-2 lg:flex"
      style={{ backgroundColor: C.bg("#ffffff"), border: `1px solid ${C.border("#e5e7eb")}`, color: C.heading("#111827"), opacity: disabled ? 0.4 : 1, ["--tw-ring-color" as string]: C.accent("#6b7280") } as CSSProperties}
    >
      <svg width={18} height={18} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2.2} strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        {dir === -1 ? <path d="M15 6l-6 6 6 6" /> : <path d="M9 6l6 6-6 6" />}
      </svg>
    </button>
  );
}

// ═══════════════════════════════════════════════════════════════════════════════
// 3 · hours-location — hours + address + optional Maps iframe (§3)
// ═══════════════════════════════════════════════════════════════════════════════
const DAY_ORDER = ["mon", "tue", "wed", "thu", "fri", "sat", "sun"];
const DAY_LABEL: Record<string, string> = { mon: "Mon", tue: "Tue", wed: "Wed", thu: "Thu", fri: "Fri", sat: "Sat", sun: "Sun" };
const JS_DAY = ["sun", "mon", "tue", "wed", "thu", "fri", "sat"]; // Date.getDay() index → key

// parseTimeRanges best-effort-parses "10:00 AM – 8:00 PM" / "10 AM–2 PM, 4–8 PM" into
// [startMin,endMin] pairs, or null on ANY ambiguity (a wrong "Open now" is a trust hit).
function parseTimeRanges(s: string): [number, number][] | null {
  if (!s.trim()) return null;
  const out: [number, number][] = [];
  for (const part of s.split(/,|&|\|/)) {
    const m = part.match(/(\d{1,2})(?::(\d{2}))?\s*(am|pm)?\s*(?:–|—|-|to)\s*(\d{1,2})(?::(\d{2}))?\s*(am|pm)?/i);
    if (!m) return null;
    const sMer = m[3]?.toLowerCase();
    const eMer = m[6]?.toLowerCase();
    const mer = sMer || eMer;
    const to24 = (h: number, own?: string) => {
      const u = own || mer;
      if (!u) return h; // no meridiem anywhere → ambiguous, but allow 24h-style values
      if (u === "pm" && h < 12) return h + 12;
      if (u === "am" && h === 12) return 0;
      return h;
    };
    const sh = to24(+m[1], sMer);
    const sm = m[2] ? +m[2] : 0;
    const eh = to24(+m[4], eMer);
    const em = m[5] ? +m[5] : 0;
    if (sh > 23 || eh > 24 || sm > 59 || em > 59) return null;
    const start = sh * 60 + sm;
    const end = eh * 60 + em;
    if (end <= start) return null;
    out.push([start, end]);
  }
  return out.length ? out : null;
}

// OpenNowPill — client-computed, hydration-guarded. Renders nothing until mounted
// (time-dependent) and nothing at all if today's hours can't be parsed (honest).
function OpenNowPill({ hours, C }: { hours: Record<string, unknown>[]; C: ColorFns }) {
  const [state, setState] = useState<"open" | "closed" | null>(null);
  useEffect(() => {
    const now = new Date();
    const key = JS_DAY[now.getDay()];
    const today = hours.find((h) => str(h.day) === key);
    if (!today) { setState(null); return; }
    if (bool(today.closed)) { setState("closed"); return; }
    const ranges = parseTimeRanges(str(today.hours));
    if (!ranges) { setState(null); return; }
    const mins = now.getHours() * 60 + now.getMinutes();
    setState(ranges.some(([a, b]) => mins >= a && mins < b) ? "open" : "closed");
  }, [hours]);
  if (state === null) return null;
  const open = state === "open";
  return (
    <span className="inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-xs font-semibold" style={open ? { backgroundColor: C.btn("#059669"), color: C.on("#ffffff") } : { backgroundColor: "#fee2e2", color: "#b91c1c" }}>
      <span className="inline-block h-1.5 w-1.5 rounded-full" style={{ backgroundColor: "currentColor" }} />
      {open ? "Open now" : "Closed now"}
    </span>
  );
}

export function HoursLocationSection({ section, sc, ds, primary, accent, style, biz }: SectionRenderProps) {
  const C = colorFns(sc, primary, accent);
  const set = settingsOf(section);
  const heading = str(set.heading, "Visit us");
  const address = str(set.address).trim() || (biz.address || "").trim();
  const showMap = bool(set.show_map, true);
  const mapEmbed = str(set.map_embed).trim(); // backend-sanitised Google-Maps embed URL, else ""
  const showOpenNow = bool(set.show_open_now, true);

  const hoursBlocks = blocksOf(section, "hours");
  const ordered = DAY_ORDER.map((d) => hoursBlocks.find((h) => str(h.day) === d)).filter(Boolean) as Record<string, unknown>[];
  const hasHours = ordered.length > 0;
  const fallbackHours = (biz.hours || "").trim();
  const showMapFrame = showMap && !!mapEmbed;
  // Slice-C map_side option (WEBSITE_SECTION_OPTIONS_SPEC §3 row 10): default "right" =
  // hours-then-map DOM order (today; map lands on the right at md+, byte-identical). "left"
  // reorders to map-left/hours-right at md+ ONLY; 360 always stacks hours→map (DOM order).
  const mapLeft = showMapFrame && str(set.map_side, "right") === "left";

  // "Today" is time-dependent → resolve only after mount (empty on SSR + first client
  // render) so the bolded row never causes a hydration mismatch.
  const [todayKey, setTodayKey] = useState("");
  useEffect(() => setTodayKey(JS_DAY[new Date().getDay()]), []);

  // Truly empty (no hours, no fallback, no address, no map) → nothing to show.
  if (!hasHours && !fallbackHours && !address && !showMapFrame) return null;

  const directions = address ? `https://www.google.com/maps/search/?api=1&query=${encodeURIComponent(address)}` : null;

  const left = (
    <div className={mapLeft ? "md:order-2" : undefined}>
      {showOpenNow && hasHours && (
        <div className="mb-4 min-h-[28px]"><OpenNowPill hours={ordered} C={C} /></div>
      )}
      {hasHours ? (
        <table className="w-full text-sm">
          <tbody>
            {ordered.map((h, i) => {
              const key = str(h.day);
              const isToday = key === todayKey;
              const closed = bool(h.closed);
              return (
                <tr key={i} style={{ borderBottom: i < ordered.length - 1 ? `1px solid ${C.border("#f0f0f0")}` : undefined }}>
                  <td className="py-2 pr-4">
                    <span className="inline-flex items-center gap-1.5">
                      {isToday && <span className="inline-block h-1.5 w-1.5 rounded-full" style={{ backgroundColor: C.accent(accent) }} />}
                      <span className={isToday ? "font-bold" : "font-medium"} style={{ color: C.heading("#111827") }}>{DAY_LABEL[key] ?? key}</span>
                    </span>
                  </td>
                  <td className="py-2 text-right tabular-nums" style={{ color: closed ? "#b91c1c" : C.text("#4b5563") }}>{closed ? "Closed" : str(h.hours) || "—"}</td>
                </tr>
              );
            })}
          </tbody>
        </table>
      ) : fallbackHours ? (
        <p className="text-sm" style={{ color: C.text("#4b5563") }}>{fallbackHours}</p>
      ) : null}

      {address && <p className="mt-5 whitespace-pre-line text-sm leading-relaxed" style={{ color: C.text("#4b5563") }}>{address}</p>}
      {directions && (
        <a href={directions} target="_blank" rel="noreferrer" className="mt-4 flex w-full items-center justify-center gap-2 rounded-xl px-5 text-sm font-semibold" style={{ minHeight: 48, backgroundColor: C.btn(primary), color: C.on("#ffffff") }}>
          <span aria-hidden>📍</span> Get directions
        </a>
      )}
    </div>
  );

  return (
    <section className="px-6 py-16" style={sectionStyle(sc, ds)}>
      <SectionTitle heading={heading} C={C} ds={ds} accent={accent} style={style} />
      <div className={`mx-auto mt-8 max-w-5xl ${showMapFrame ? "grid items-start gap-8 md:grid-cols-2" : "max-w-xl"}`}>
        {left}
        {showMapFrame && (
          <div className={`overflow-hidden rounded-xl${mapLeft ? " md:order-1" : ""}`} style={{ border: `1px solid ${C.border("#e5e7eb")}` }}>
            {/* The ONLY iframe in S4 — src is the backend host-allow-listed embed URL.
                Lazy + aspect-boxed = zero CLS. SANDBOXED (defense-in-depth): the
                minimal grant a Google-Maps embed needs — scripts + same-origin (it
                runs as its OWN cross-origin, so it can't reach into our page) + popups
                for the "View larger map"/directions new-tab link. NO allow-top-navigation. */}
            <div style={{ position: "relative", width: "100%", paddingTop: "56.25%" }}>
              <iframe
                src={mapEmbed}
                title={`Map — ${biz.name}`}
                loading="lazy"
                referrerPolicy="no-referrer-when-downgrade"
                sandbox="allow-scripts allow-same-origin allow-popups allow-popups-to-escape-sandbox"
                allowFullScreen
                style={{ position: "absolute", inset: 0, width: "100%", height: "100%", border: 0 }}
              />
            </div>
          </div>
        )}
      </div>
    </section>
  );
}

// ═══════════════════════════════════════════════════════════════════════════════
// 4 · trust-strip — UPI/COD/secure badges + terms (CONTENT ONLY) (§4)
// ═══════════════════════════════════════════════════════════════════════════════
// Bundled inline icons (currentColor) — no external fetch. One per known badge kind.
function BadgeIcon({ kind, size = 20 }: { kind: string; size?: number }) {
  const p: SVGProps<SVGSVGElement> = { width: size, height: size, viewBox: "0 0 24 24", fill: "none", stroke: "currentColor", strokeWidth: 1.7, strokeLinecap: "round", strokeLinejoin: "round", "aria-hidden": true };
  switch (kind) {
    case "upi":
      return (<svg {...p}><path d="M4 7h13l3 5-3 5H4l3-5-3-5z" /><path d="M11 9.5 9 14.5" /></svg>);
    case "cod":
      return (<svg {...p}><rect x="2.5" y="6" width="19" height="12" rx="2" /><circle cx="12" cy="12" r="2.5" /></svg>);
    case "razorpay_secure":
    case "secure_checkout":
      return (<svg {...p}><rect x="5" y="10.5" width="14" height="9" rx="2" /><path d="M8 10.5V8a4 4 0 0 1 8 0v2.5" /></svg>);
    case "easy_returns":
      return (<svg {...p}><path d="M4 8h11a5 5 0 0 1 0 10H7" /><path d="M7 5 4 8l3 3" /></svg>);
    case "free_delivery":
      return (<svg {...p}><path d="M3 7h11v8H3z" /><path d="M14 10h4l3 3v2h-7z" /><circle cx="7" cy="17.5" r="1.6" /><circle cx="17.5" cy="17.5" r="1.6" /></svg>);
    // ── S6 multicolumn icon set (same inline-SVG contract; currentColor stroke) ──
    case "none":
      return null;
    case "star":
      return (<svg {...p}><path d="M12 3.5l2.6 5.3 5.9.85-4.25 4.15 1 5.85L12 16.9l-5.25 2.75 1-5.85L3.5 9.65l5.9-.85L12 3.5z" /></svg>);
    case "truck":
      return (<svg {...p}><path d="M3 7h11v8H3z" /><path d="M14 10h3.5l2.5 3v2H14z" /><circle cx="7" cy="17.5" r="1.6" /><circle cx="17.5" cy="17.5" r="1.6" /></svg>);
    case "shield":
      return (<svg {...p}><path d="M12 3l7 3v5c0 4.4-3 7.8-7 9-4-1.2-7-4.6-7-9V6l7-3z" /></svg>);
    case "heart":
      return (<svg {...p}><path d="M12 20.5C6.5 16.5 4 13 4 9.8 4 7.4 5.9 5.5 8.3 5.5c1.5 0 2.9.8 3.7 2 .8-1.2 2.2-2 3.7-2 2.4 0 4.3 1.9 4.3 4.3 0 3.2-2.5 6.7-8 10.7z" /></svg>);
    case "leaf":
      return (<svg {...p}><path d="M4.5 19.5C3.5 12 8 5.5 19.5 5.5c.5 10.5-6 15.5-15 14z" /><path d="M8.5 15.5c2.5-3.5 5.5-5.5 9-6.5" /></svg>);
    case "clock":
      return (<svg {...p}><circle cx="12" cy="12" r="8.5" /><path d="M12 7.5v5l3.2 2" /></svg>);
    case "sparkle":
      return (<svg {...p}><path d="M12 3.5l1.9 5.6 5.6 1.9-5.6 1.9L12 18.5l-1.9-5.6L4.5 11l5.6-1.9L12 3.5z" /></svg>);
    case "gift":
      return (<svg {...p}><rect x="4" y="9.5" width="16" height="10.5" rx="1.2" /><path d="M4 13.5h16M12 9.5V20" /><path d="M12 9.5C10 9.5 8 8.7 8 6.9 8 5.6 9.2 5 12 9.5c2.8-4.5 4-3.9 4-2.6 0 1.8-2 2.6-4 2.6z" /></svg>);
    case "check":
      return (<svg {...p}><circle cx="12" cy="12" r="8.5" /><path d="m8.4 12.2 2.4 2.4 4.8-5.2" /></svg>);
    case "phone":
      return (<svg {...p}><path d="M6.6 10.9a12 12 0 0 0 5.5 5.5l1.9-1.9c.3-.3.7-.4 1-.2 1.1.4 2.3.6 3.5.6.6 0 1 .5 1 1V19c0 .6-.4 1-1 1A16 16 0 0 1 4 5c0-.6.5-1 1-1h2.8c.6 0 1 .5 1 1 0 1.2.2 2.4.6 3.5.1.4 0 .8-.3 1z" /></svg>);
    case "pin":
      return (<svg {...p}><path d="M12 21s7-5.6 7-11a7 7 0 0 0-14 0c0 5.4 7 11 7 11z" /><circle cx="12" cy="10" r="2.5" /></svg>);
    default:
      return (<svg {...p}><path d="M12 3l7 3v5c0 4.4-3 7.8-7 9-4-1.2-7-4.6-7-9V6l7-3z" /><path d="m9 12 2 2 4-4" /></svg>);
  }
}

// ratioPad maps a 4-3|1-1|16-9|3-4 ratio enum to a CSS paddingTop (height/width %) so
// a media box is aspect-locked with zero CLS. Falls back to `dflt` for unknown values.
const RATIO_PAD: Record<string, string> = { "4-3": "75%", "1-1": "100%", "16-9": "56.25%", "3-4": "133.333%" };
function ratioPad(v: unknown, dflt = "75%"): string {
  return RATIO_PAD[typeof v === "string" ? v : ""] ?? dflt;
}

// safeHttpUrl accepts only an https:// absolute URL (defense-in-depth: the backend
// already drops non-https schemes on KindURL), else "". Keeps a data:/javascript:
// button_link from ever reaching an <a href>.
function safeHttpUrl(v: string): string {
  const s = v.trim();
  if (!s) return "";
  try { return new URL(s).protocol === "https:" ? s : ""; } catch { return ""; }
}

const BADGE_LABEL: Record<string, string> = {
  upi: "UPI accepted",
  cod: "Cash on Delivery",
  razorpay_secure: "Razorpay secure",
  easy_returns: "Easy returns",
  free_delivery: "Free delivery",
  secure_checkout: "Secure checkout",
};

export function TrustStripSection({ section, sc, ds, primary, accent, razorpaySecure }: SectionRenderProps) {
  const C = colorFns(sc, primary, accent);
  const set = settingsOf(section);
  const heading = str(set.heading).trim();
  const terms = str(set.terms).trim();
  const spread = str(set.align, "center") === "spread";

  const badges = blocksOf(section, "badge")
    .map((b) => ({ kind: str(b.kind), label: str(b.label) }))
    .filter((b) => b.kind)
    // Never claim a security we can't prove: drop razorpay_secure unless connected.
    .filter((b) => b.kind !== "razorpay_secure" || razorpaySecure === true);

  if (badges.length === 0 && !terms && !heading) return null;

  return (
    <section className="px-6 py-4" style={sectionStyle(sc, ds)}>
      <div className="mx-auto max-w-5xl" style={{ borderTop: `1px solid ${C.border("#eee")}`, borderBottom: `1px solid ${C.border("#eee")}`, paddingTop: 16, paddingBottom: 16 }}>
        {heading && <h3 className="mb-3 text-center text-sm font-bold" style={{ color: C.heading("#111827") }}>{heading}</h3>}
        {badges.length > 0 && (
          <div className={`flex flex-wrap items-center gap-x-6 gap-y-3 ${spread ? "sm:justify-between" : "justify-center"}`}>
            {badges.map((b, i) => (
              <span key={i} className="inline-flex items-center gap-2" style={{ minHeight: 44 }}>
                <span style={{ color: C.accent(accent) }}><BadgeIcon kind={b.kind} /></span>
                <span className="text-xs font-medium" style={{ color: C.text("#374151") }}>{b.kind === "custom" ? b.label || "Trusted" : BADGE_LABEL[b.kind] ?? b.label}</span>
              </span>
            ))}
          </div>
        )}
        {terms && <p className="mt-3 text-center text-xs leading-relaxed" style={{ color: C.text("#6b7280"), display: "-webkit-box", WebkitLineClamp: 2, WebkitBoxOrient: "vertical", overflow: "hidden" }}>{terms}</p>}
      </div>
    </section>
  );
}

// ═══════════════════════════════════════════════════════════════════════════════
// 5 · whatsapp-banner (section) (§5a)
// ═══════════════════════════════════════════════════════════════════════════════
export function WhatsAppBannerSection({ section, sc, ds, primary, accent, biz, editorPreview }: SectionRenderProps) {
  const C = colorFns(sc, primary, accent);
  const set = settingsOf(section);
  const heading = str(set.heading, "Message us on WhatsApp");
  const subtext = str(set.subtext).trim();
  const label = str(set.button_label, "Chat on WhatsApp");
  const prefill = str(set.prefill, "Hi! I have a question.");
  const number = str(set.number).trim() || biz.whatsapp || biz.phone || "";
  const boxed = str(set.style, "band") === "boxed";
  const href = waLink(number, prefill);

  // No number: live → hide (a dead button is worse than none); editor → warn.
  if (!href) {
    if (!editorPreview) return null;
    return (
      <section className="px-6 py-8" style={sectionStyle(sc, ds)}>
        <div className="mx-auto max-w-md rounded-xl p-4 text-center text-sm" style={{ border: "1px dashed #f59e0b", color: "#b45309", backgroundColor: "#fffbeb" }}>
          Add your WhatsApp number in <strong>Business settings</strong> to show this banner.
        </div>
      </section>
    );
  }

  const inner = (
    <div className="text-center">
      <span className="mx-auto grid h-12 w-12 place-items-center rounded-full" style={{ backgroundColor: C.btn("#25D366"), color: C.on("#ffffff") }}><WaGlyph size={24} /></span>
      <h2 className="mt-4 text-[22px] font-bold" style={{ color: C.heading("#111827"), fontFamily: ds.headingFont }}>{heading}</h2>
      {subtext && <p className="mx-auto mt-2 max-w-md text-sm" style={{ color: C.text("#4b5563") }}>{subtext}</p>}
      <a href={href} target="_blank" rel="noreferrer" className="mt-6 inline-flex w-full max-w-xs items-center justify-center gap-2 rounded-xl px-6 text-sm font-semibold" style={{ minHeight: 48, backgroundColor: C.btn(primary), color: C.on("#ffffff") }}>
        <WaGlyph size={18} /> {label}
      </a>
    </div>
  );

  return (
    <section className="px-6 py-10" style={sectionStyle(sc, ds)}>
      <div className="mx-auto max-w-3xl">
        {boxed ? <div className="rounded-2xl p-8" style={{ backgroundColor: C.bg("#ffffff"), border: `1px solid ${C.border("#e5e7eb")}` }}>{inner}</div> : inner}
      </div>
    </section>
  );
}

// ═══════════════════════════════════════════════════════════════════════════════
// 6 · booking-cta — "Book on WhatsApp" + optional service chips (§6)
// ═══════════════════════════════════════════════════════════════════════════════
export function BookingCTASection({ section, sc, ds, primary, accent, style, biz, editorPreview }: SectionRenderProps) {
  const C = colorFns(sc, primary, accent);
  const set = settingsOf(section);
  const heading = str(set.heading, "Book your appointment");
  const subtext = str(set.subtext).trim();
  const label = str(set.button_label, "Book on WhatsApp");
  const prefill = str(set.prefill, "Hi! I'd like to book an appointment.");
  const number = str(set.number).trim() || biz.whatsapp || biz.phone || "";
  const services = blocksOf(section, "service").map((s) => str(s.name).trim()).filter(Boolean);
  const [picked, setPicked] = useState<string>("");

  const message = picked ? `${prefill} for ${picked}.` : prefill;
  const href = waLink(number, message);
  const noNumber = !href;

  return (
    <section className="px-6 py-16" style={sectionStyle(sc, ds)}>
      <div className="mx-auto max-w-2xl text-center">
        <SectionTitle heading={heading} C={C} ds={ds} accent={accent} style={style} />
        {subtext && <p className="mx-auto mt-4 max-w-md text-base" style={{ color: C.text("#4b5563") }}>{subtext}</p>}

        {services.length > 0 && (
          <div className="mt-6 flex flex-wrap justify-center gap-2">
            {services.map((svc) => {
              const on = picked === svc;
              return (
                <button
                  key={svc}
                  type="button"
                  onClick={() => setPicked(on ? "" : svc)}
                  aria-pressed={on}
                  className="rounded-full px-4 text-sm font-medium transition-colors"
                  style={on
                    ? { minHeight: 44, backgroundColor: C.btn(primary), color: C.on("#ffffff"), border: `1px solid ${C.btn(primary)}` }
                    : { minHeight: 44, backgroundColor: "transparent", color: C.text("#374151"), border: `1px solid ${C.border("#d1d5db")}` }}
                >
                  {svc}
                </button>
              );
            })}
          </div>
        )}

        {noNumber ? (
          editorPreview ? (
            <p className="mt-6 text-sm" style={{ color: "#b45309" }}>Add your WhatsApp number in <strong>Business settings</strong> to enable booking.</p>
          ) : null
        ) : (
          <>
            <a href={href} target="_blank" rel="noreferrer" className="mt-6 inline-flex w-full max-w-xs items-center justify-center gap-2 rounded-xl px-6 text-sm font-semibold" style={{ minHeight: 48, backgroundColor: C.btn(primary), color: C.on("#ffffff") }}>
              <WaGlyph size={18} /> {label}
            </a>
            <p className="mt-2 text-xs" style={{ color: C.accent(accent) }}>Opens WhatsApp{picked ? ` — ${picked}` : ""}</p>
          </>
        )}
      </div>
    </section>
  );
}

// ═══════════════════════════════════════════════════════════════════════════════
// 7 · offer-festival — festival cards + HONEST, CCPA-safe countdown (§7)
// ═══════════════════════════════════════════════════════════════════════════════
type OfferState = { d: number; h: number; m: number; s: number; expired: boolean } | null;

// endOfDayMs turns a yyyy-mm-dd into the store-local end-of-day instant, or null if
// the date is empty/unparseable (→ no countdown; a standing offer just shows).
function endOfDayMs(date: string): number | null {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(date.trim())) return null;
  const t = new Date(`${date.trim()}T23:59:59`).getTime();
  return Number.isFinite(t) ? t : null;
}

// useCountdown ticks once a second toward `targetMs` and STOPS at zero (no loop, no
// reset — CCPA-safe). Returns null until mounted (avoids an SSR/client time mismatch).
function useCountdown(targetMs: number | null, enabled: boolean): OfferState {
  const [now, setNow] = useState<number | null>(null);
  useEffect(() => {
    if (!enabled || targetMs == null) { setNow(null); return; }
    setNow(Date.now());
    const id = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(id);
  }, [targetMs, enabled]);
  if (!enabled || targetMs == null || now == null) return null;
  const diff = targetMs - now;
  if (diff <= 0) return { d: 0, h: 0, m: 0, s: 0, expired: true };
  const s = Math.floor(diff / 1000);
  return { d: Math.floor(s / 86400), h: Math.floor((s % 86400) / 3600), m: Math.floor((s % 3600) / 60), s: s % 60, expired: false };
}

function OfferCard({ block, sc, C, primary, accent, biz, showCountdown, expiredMode, editorPreview }: {
  block: Record<string, unknown>; sc: WebsiteScheme | null; C: ColorFns; primary: string; accent: string; biz: WebsiteBusiness; showCountdown: boolean; expiredMode: "hide" | "show_ended"; editorPreview: boolean;
}) {
  const reduced = usePrefersReducedMotion();
  const title = str(block.title).trim();
  const description = str(block.description).trim();
  const code = str(block.code).trim();
  const ctaLabel = str(block.cta_label).trim() || "Claim on WhatsApp";
  const img = resolveImageValue(block.image);
  const endDate = str(block.end_date).trim();
  const targetMs = endOfDayMs(endDate);
  const wantCountdown = showCountdown && targetMs != null && !reduced;
  const cd = useCountdown(targetMs, wantCountdown);
  const [copied, setCopied] = useState(false);
  const [mounted, setMounted] = useState(false);
  useEffect(() => setMounted(true), []);

  // Expiry (only meaningful with a real date): past end-of-day → expired. Computed
  // only AFTER mount (never Date.now() during render) so SSR and the first client
  // render agree — an already-expired "hide" offer removes itself post-hydration.
  const expired = (cd?.expired ?? false) || (mounted && targetMs != null && targetMs <= Date.now());
  if (expired && expiredMode === "hide" && !editorPreview) return null;

  const number = biz.whatsapp || biz.phone || "";
  const href = expired ? null : waLink(number, `Hi! I'd like to claim the offer "${title}"${code ? ` (code ${code})` : ""}.`);

  const copy = async () => {
    try { await navigator.clipboard.writeText(code); setCopied(true); setTimeout(() => setCopied(false), 1500); } catch { /* clipboard blocked */ }
  };

  // Injection-safe colours: the btn/accent values ride inherited custom props on the
  // card (--og1/--og2) — raw values only ever reach a CSS var (setProperty rejects
  // breakout), never a `background`/`color-mix` shorthand string. var() chains under a
  // scheme (--og1: var(--btn)); legacy uses the backend-validated primary/accent, so
  // the rendered gradient/tint is byte-identical.
  const box = (n: number, lbl: string) => (
    <div className="flex flex-col items-center">
      <span className="grid min-w-[42px] rounded-lg px-2 py-1.5 text-lg font-bold tabular-nums" style={{ color: C.heading("#111827"), backgroundColor: "color-mix(in srgb, var(--og1) 12%, transparent)" }}>{String(n).padStart(2, "0")}</span>
      <span className="mt-1 text-[10px] uppercase tracking-wide" style={{ color: C.text("#9ca3af") }}>{lbl}</span>
    </div>
  );

  return (
    <div className="flex flex-col overflow-hidden rounded-2xl" style={{ backgroundColor: C.bg("#ffffff"), border: `1px solid ${C.border("#e5e7eb")}`, ["--og1" as string]: sc ? "var(--btn)" : primary, ["--og2" as string]: sc ? "var(--accent)" : accent } as CSSProperties}>
      {img.url ? (
        // eslint-disable-next-line @next/next/no-img-element
        <img src={img.url} alt={title} loading="lazy" className="aspect-video w-full object-cover" style={img.pos ? { objectPosition: img.pos } : undefined} />
      ) : (
        <div className="h-2" style={{ background: "linear-gradient(135deg, var(--og1), var(--og2))" }} />
      )}
      <div className="flex flex-1 flex-col p-5">
        {title && <h3 className="text-xl font-bold" style={{ color: C.heading("#111827") }}>{title}</h3>}
        {description && <p className="mt-1.5 text-sm" style={{ color: C.text("#4b5563") }}>{description}</p>}

        {code && !expired && (
          <button type="button" onClick={copy} className="mt-3 inline-flex items-center gap-2 self-start rounded-lg px-3 text-sm font-semibold" style={{ minHeight: 44, border: `1px dashed ${C.accent(accent)}`, color: C.accent(accent) }}>
            <span aria-hidden>🏷️</span> {copied ? "Copied ✓" : code}
          </button>
        )}

        {expired ? (
          <p className="mt-3 text-sm font-medium" style={{ color: C.text("#9ca3af") }}>Offer ended</p>
        ) : (
          <>
            {wantCountdown && (
              <div className="mt-4 flex gap-2">
                {cd ? (<>{box(cd.d, "Days")}{box(cd.h, "Hrs")}{box(cd.m, "Min")}{box(cd.s, "Sec")}</>) : (<>{box(0, "Days")}{box(0, "Hrs")}{box(0, "Min")}{box(0, "Sec")}</>)}
              </div>
            )}
            {showCountdown && targetMs != null && reduced && (
              <p className="mt-3 text-xs font-medium" style={{ color: C.accent(accent) }}>Ends {new Date(targetMs).toLocaleDateString("en-IN", { day: "numeric", month: "short" })}</p>
            )}
            {href && (
              <a href={href} target="_blank" rel="noreferrer" className="mt-5 flex items-center justify-center gap-2 rounded-xl px-5 text-sm font-semibold" style={{ minHeight: 48, backgroundColor: C.btn(primary), color: C.on("#ffffff") }}>
                {ctaLabel}
              </a>
            )}
          </>
        )}
      </div>
    </div>
  );
}

export function OfferFestivalSection({ section, sc, ds, primary, accent, style, biz, editorPreview }: SectionRenderProps) {
  const C = colorFns(sc, primary, accent);
  const set = settingsOf(section);
  const heading = str(set.heading, "Festive offers");
  const subheading = str(set.subheading).trim();
  const showCountdown = bool(set.show_countdown, true);
  const expiredMode = (str(set.expired, "hide") === "show_ended" ? "show_ended" : "hide") as "hide" | "show_ended";
  // Slice-C layout option (WEBSITE_SECTION_OPTIONS_SPEC §3 row 14). Default "grid" = today's
  // exact 2-col grid (byte-identical); "carousel" slides the same offer cards (countdown
  // unchanged). <2 cards ⇒ the grid path (a one-item carousel is dishonest UI, §2b).
  const carousel = str(set.layout, "grid") === "carousel";
  const offers = blocksOf(section, "offer").filter((o) => str(o.title).trim() || str(o.description).trim());
  if (offers.length === 0) return null;

  const cards = offers.map((o, i) => (
    <OfferCard key={i} block={o} sc={sc} C={C} primary={primary} accent={accent} biz={biz} showCountdown={showCountdown} expiredMode={expiredMode} editorPreview={editorPreview} />
  ));

  return (
    <section className="px-6 py-16" style={sectionStyle(sc, ds)}>
      <SectionTitle heading={heading} subheading={subheading} C={C} ds={ds} accent={accent} style={style} />
      {carousel && offers.length >= 2 ? (
        <div className="mx-auto max-w-5xl">
          <SnapCarousel C={C} ariaLabel={heading || "Offers"} slides={cards} slideClass="w-[85vw] sm:w-[60%] lg:w-[45%]" />
        </div>
      ) : (
        <div className="mx-auto mt-10 grid max-w-5xl gap-5 sm:grid-cols-2 lg:grid-cols-2">
          {cards}
        </div>
      )}
    </section>
  );
}

// ═══════════════════════════════════════════════════════════════════════════════
// Floating WhatsApp button (theme-driven, §5b) — rendered ONCE, storefront-wide
// ═══════════════════════════════════════════════════════════════════════════════
export function FloatingWhatsApp({ theme, biz }: { theme?: WebsiteTheme; biz: WebsiteBusiness }) {
  if (!theme?.whatsapp_float) return null; // default off = freeze-safe
  const number = biz.whatsapp || biz.phone || "";
  const href = waLink(number, theme.whatsapp_float_text || `Hi ${biz.name}!`);
  if (!href) return null; // never a dead button
  const useBrand = (theme.whatsapp_float_color || "whatsapp") !== "button";
  const bg = useBrand ? "#25D366" : theme.primary || "#b45309";
  const label = (theme.whatsapp_float_label || "").trim();

  return (
    // z-30: above page content, but below the cart/product overlays (z-50). The product
    // page's sticky bottom buy bar (also z-30, full-width) sets --ss-bottombar-h to its
    // height, so the FAB LIFTS above it here; on every other page the var is unset (0) →
    // the FAB sits at its normal offset (byte-identical position).
    <a
      href={href}
      target="_blank"
      rel="noreferrer"
      aria-label={label || "Chat with us on WhatsApp"}
      className="group fixed z-30 flex items-center rounded-full text-white shadow-lg transition-transform hover:scale-105"
      style={{ right: 16, bottom: "calc(max(16px, env(safe-area-inset-bottom)) + var(--ss-bottombar-h, 0px))", minHeight: 56, minWidth: 56, backgroundColor: bg, paddingLeft: 0, paddingRight: 0 }}
    >
      <span className="relative grid h-14 w-14 place-items-center">
        {/* motion-safe pulse ring, scoped to the 56px circle (auto-disabled under
            prefers-reduced-motion). */}
        <span className="pointer-events-none absolute inset-0 rounded-full opacity-60 motion-safe:animate-ping motion-reduce:hidden" style={{ backgroundColor: bg }} aria-hidden />
        <span className="relative"><WaGlyph size={28} /></span>
      </span>
      {label && (
        <span className="max-w-0 overflow-hidden whitespace-nowrap pr-0 text-sm font-semibold opacity-0 transition-all duration-300 group-hover:max-w-[200px] group-hover:pr-5 group-hover:opacity-100 sm:inline">
          {label}
        </span>
      )}
    </a>
  );
}

// ═══════════════════════════════════════════════════════════════════════════════
// Shared leaf icons for the S6 media sections (currentColor, no external fetch)
// ═══════════════════════════════════════════════════════════════════════════════
function ChevronsIcon({ size = 18 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2.2} strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M9 7l-4 5 4 5" /><path d="M15 7l4 5-4 5" />
    </svg>
  );
}
function PlayIcon({ size = 26 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="currentColor" aria-hidden="true" style={{ marginLeft: 3 }}>
      <path d="M8 5v14l11-7z" />
    </svg>
  );
}

// ═══════════════════════════════════════════════════════════════════════════════
// 8 · before-after — paired-image reveal (native input[type=range] → clip-path) (§1)
// ═══════════════════════════════════════════════════════════════════════════════
type Focal = { url: string; pos?: string };

// LabeledPane is one aspect-locked, focal-cropped image with a forced-light corner
// pill on a 45% scrim (the single-image + mobile-stack before/after states).
function LabeledPane({ img, label, side, pad, radius, border }: { img: Focal; label?: string; side: "left" | "right"; pad: string; radius?: CSSProperties; border: string }) {
  return (
    <figure className="relative overflow-hidden" style={{ ...radius, border: `1px solid ${border}` }}>
      <div className="relative w-full" style={{ paddingTop: pad }}>
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img src={img.url} alt={label || ""} loading="lazy" className="absolute inset-0 h-full w-full object-cover" style={img.pos ? { objectPosition: img.pos } : undefined} />
        {label && <span className={`absolute bottom-2 ${side === "left" ? "left-2" : "right-2"} rounded-full px-2.5 py-1 text-[11px] font-semibold`} style={{ backgroundColor: "rgba(0,0,0,0.45)", color: "#ffffff" }}>{label}</span>}
      </div>
    </figure>
  );
}

// BeforeAfterCompare is the interactive slider: the range value drives --reveal, which
// clips the top (before) layer left-to-right over the base (after) layer. The range is
// a transparent full-cover overlay (it captures the drag); the 44px handle is visual.
// SSR renders at --reveal:start% → static side-by-side with no JS (the range is inert),
// hydration matches (state also starts at `start`), and there's never an auto-sweep.
function BeforeAfterCompare({ before, after, beforeLabel, afterLabel, pad, start, heading, C, primary, radius, className }: {
  before: Focal; after: Focal; beforeLabel?: string; afterLabel?: string; pad: string; start: number; heading: string; C: ColorFns; primary: string; radius?: CSSProperties; className?: string;
}) {
  const [reveal, setReveal] = useState(start);
  return (
    <div className={`relative overflow-hidden ${className ?? ""}`} style={{ ...radius, border: `1px solid ${C.border("#e5e7eb")}`, ["--reveal" as string]: `${reveal}%` } as CSSProperties}>
      <div className="relative w-full" style={{ paddingTop: pad }}>
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img src={after.url} alt={afterLabel || "After"} loading="lazy" className="absolute inset-0 h-full w-full object-cover" style={after.pos ? { objectPosition: after.pos } : undefined} />
        {afterLabel && <span className="absolute bottom-2 right-2 rounded-full px-2.5 py-1 text-[11px] font-semibold" style={{ backgroundColor: "rgba(0,0,0,0.45)", color: "#ffffff" }}>{afterLabel}</span>}
        <div className="absolute inset-0" style={{ clipPath: "inset(0 calc(100% - var(--reveal)) 0 0)" }}>
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img src={before.url} alt={beforeLabel || "Before"} loading="lazy" className="absolute inset-0 h-full w-full object-cover" style={before.pos ? { objectPosition: before.pos } : undefined} />
          {beforeLabel && <span className="absolute bottom-2 left-2 rounded-full px-2.5 py-1 text-[11px] font-semibold" style={{ backgroundColor: "rgba(0,0,0,0.45)", color: "#ffffff" }}>{beforeLabel}</span>}
        </div>
        {/* The transparent range input (top, z-10) captures the drag and precedes the
            visual handle so `peer-focus-visible` can ring the handle for keyboard users. */}
        <input
          type="range" min={0} max={100} step={1} value={reveal}
          onChange={(e) => setReveal(Number(e.target.value))}
          aria-label={heading ? `${heading}: reveal before vs after` : "Reveal before vs after"}
          aria-valuetext={`${Math.round(reveal)}% before`}
          className="peer absolute inset-0 z-10 h-full w-full cursor-ew-resize opacity-0"
        />
        <div className="pointer-events-none absolute inset-y-0" style={{ left: "var(--reveal)", transform: "translateX(-50%)" }}>
          <div className="absolute inset-y-0 left-1/2 w-0.5 -translate-x-1/2" style={{ backgroundColor: C.btn(primary) }} />
          <div className="absolute left-1/2 top-1/2 grid h-11 w-11 -translate-x-1/2 -translate-y-1/2 place-items-center rounded-full shadow-md ring-white peer-focus-visible:ring-2 peer-focus-visible:ring-offset-2" style={{ backgroundColor: C.btn(primary), color: C.on("#ffffff") }}>
            <ChevronsIcon />
          </div>
        </div>
      </div>
    </div>
  );
}

export function BeforeAfterSection({ section, sc, ds, primary, accent, style, editorPreview }: SectionRenderProps) {
  const C = colorFns(sc, primary, accent);
  const set = settingsOf(section);
  const heading = str(set.heading, "");
  const subheading = str(set.subheading).trim();
  const before = resolveImageValue(set.before_image);
  const after = resolveImageValue(set.after_image);
  const beforeLabel = str(set.before_label, "Before").trim();
  const afterLabel = str(set.after_label, "After").trim();
  const pad = ratioPad(set.ratio, "75%");
  const start = Math.min(100, Math.max(0, numOr(set.start, 50)));
  const stack = str(set.mobile_layout, "slider") === "stack";
  const radius = ds.radius ? { borderRadius: ds.radius } : undefined;
  const count = (before.url ? 1 : 0) + (after.url ? 1 : 0);

  // Zero images: editor placeholder / live hidden.
  if (count === 0) {
    if (!editorPreview) return null;
    return (
      <section className="px-6 py-16" style={sectionStyle(sc, ds)}>
        <SectionTitle heading={heading || "See the transformation"} subheading={subheading} C={C} ds={ds} accent={accent} style={style} />
        <div className="mx-auto mt-8 max-w-md rounded-2xl p-8 text-center" style={{ border: `1px dashed ${C.border("#d1d5db")}` }}>
          <p className="text-sm" style={{ color: C.text("#6b7280") }}>Add a <strong>before</strong> and an <strong>after</strong> photo to show the comparison slider.</p>
        </div>
      </section>
    );
  }

  return (
    <section className="px-6 py-16" style={sectionStyle(sc, ds)}>
      <SectionTitle heading={heading} subheading={subheading} C={C} ds={ds} accent={accent} style={style} />
      <div className="mx-auto mt-8 max-w-3xl">
        {count === 1 ? (
          // One image → show it alone (no slider to drag against nothing).
          <LabeledPane img={before.url ? before : after} label={before.url ? beforeLabel : afterLabel} side="left" pad={pad} radius={radius} border={C.border("#e5e7eb")} />
        ) : (
          <>
            {stack && (
              <div className="grid gap-3 sm:hidden">
                <LabeledPane img={before} label={beforeLabel} side="left" pad={pad} radius={radius} border={C.border("#e5e7eb")} />
                <LabeledPane img={after} label={afterLabel} side="left" pad={pad} radius={radius} border={C.border("#e5e7eb")} />
              </div>
            )}
            <BeforeAfterCompare
              before={before} after={after} beforeLabel={beforeLabel} afterLabel={afterLabel}
              pad={pad} start={start} heading={heading} C={C} primary={primary} radius={radius}
              className={stack ? "hidden sm:block" : ""}
            />
          </>
        )}
      </div>
    </section>
  );
}

// ═══════════════════════════════════════════════════════════════════════════════
// 9 · video — YouTube facade (poster → click → sandboxed nocookie iframe) (§3)
// ═══════════════════════════════════════════════════════════════════════════════
// youTubeId pulls the 11-char id from the backend-sanitised nocookie embed src (or a
// bare id), else "" (→ hidden/placeholder). The bytes are already charset-constrained.
function youTubeId(raw: string): string {
  const m = raw.match(/\/embed\/([A-Za-z0-9_-]{11})/);
  if (m) return m[1];
  return /^[A-Za-z0-9_-]{11}$/.test(raw) ? raw : "";
}
// youTubePlaySrc reuses the sanitised nocookie src (preserving a digits-only ?start=)
// and only appends autoplay/rel on the click-injected iframe (click = the gesture).
function youTubePlaySrc(raw: string, id: string): string {
  const base = /^https:\/\/www\.youtube-nocookie\.com\/embed\//.test(raw) ? raw : `https://www.youtube-nocookie.com/embed/${id}`;
  const [path, query = ""] = base.split("?");
  const params = new URLSearchParams(query);
  params.set("autoplay", "1");
  params.set("rel", "0");
  return `${path}?${params.toString()}`;
}

function VideoFacade({ id, src, title, C, primary, accent, sc, radius }: { id: string; src: string; title: string; C: ColorFns; primary: string; accent: string; sc: WebsiteScheme | null; radius?: CSSProperties }) {
  const [playing, setPlaying] = useState(false);
  const [posterOk, setPosterOk] = useState(true);
  // Poster fallback = the scheme's btn→accent gradient (behind the poster img); if the
  // ytimg poster 404s, onError drops the img and the gradient shows through.
  const gradient = sc ? "linear-gradient(135deg, var(--btn), var(--accent))" : `linear-gradient(135deg, ${primary}, ${accent})`;
  return (
    <div className="relative w-full overflow-hidden rounded-2xl" style={{ paddingTop: "56.25%", border: `1px solid ${C.border("#e5e7eb")}`, background: gradient, ...radius }}>
      {playing ? (
        <iframe
          src={youTubePlaySrc(src, id)}
          title={title}
          loading="lazy"
          referrerPolicy="strict-origin-when-cross-origin"
          sandbox="allow-scripts allow-same-origin allow-popups allow-popups-to-escape-sandbox allow-presentation"
          allow="autoplay; encrypted-media; picture-in-picture; fullscreen"
          allowFullScreen
          className="absolute inset-0 h-full w-full"
          style={{ border: 0 }}
        />
      ) : (
        <button type="button" onClick={() => setPlaying(true)} aria-label={title ? `Play video: ${title}` : "Play video"} className="group absolute inset-0 h-full w-full cursor-pointer">
          {posterOk && (
            // eslint-disable-next-line @next/next/no-img-element
            <img src={`https://i.ytimg.com/vi/${id}/hqdefault.jpg`} alt="" loading="lazy" onError={() => setPosterOk(false)} className="absolute inset-0 h-full w-full object-cover" />
          )}
          <span className="absolute inset-0" style={{ backgroundColor: "rgba(0,0,0,0.18)" }} />
          <span className="absolute left-1/2 top-1/2 grid h-16 w-16 -translate-x-1/2 -translate-y-1/2 place-items-center rounded-full shadow-lg transition-transform group-hover:scale-105" style={{ backgroundColor: C.btn(primary), color: C.on("#ffffff") }}>
            <PlayIcon />
          </span>
        </button>
      )}
    </div>
  );
}

export function VideoSection({ section, sc, ds, primary, accent, style, biz, editorPreview }: SectionRenderProps) {
  const C = colorFns(sc, primary, accent);
  const set = settingsOf(section);
  const heading = str(set.heading, "");
  const caption = str(set.caption).trim();
  const raw = str(set.url).trim();
  const id = youTubeId(raw);
  // Slice-C width option (WEBSITE_SECTION_OPTIONS_SPEC §3 row 17): default "narrow" =
  // max-w-3xl (today, byte-identical); "wide" = max-w-5xl for a bigger stage.
  const wide = str(set.width, "narrow") === "wide";
  const radius = ds.radius ? { borderRadius: ds.radius } : undefined;

  if (!id) {
    if (!editorPreview) return null;
    return (
      <section className="px-6 py-16" style={sectionStyle(sc, ds)}>
        <SectionTitle heading={heading || "Watch how it works"} C={C} ds={ds} accent={accent} style={style} />
        <div className="mx-auto mt-8 max-w-md rounded-2xl p-8 text-center" style={{ border: `1px dashed ${C.border("#d1d5db")}` }}>
          <p className="text-sm" style={{ color: C.text("#6b7280") }}>Paste a YouTube link to embed a video here.</p>
        </div>
      </section>
    );
  }

  return (
    <section className="px-6 py-16" style={sectionStyle(sc, ds)}>
      <SectionTitle heading={heading} C={C} ds={ds} accent={accent} style={style} />
      <div className={`mx-auto mt-8 ${wide ? "max-w-5xl" : "max-w-3xl"}`}>
        <VideoFacade id={id} src={raw} title={heading || `Video — ${biz.name}`} C={C} primary={primary} accent={accent} sc={sc} radius={radius} />
        {caption && <p className="mt-3 text-center text-sm" style={{ color: C.text("#6b7280") }}>{caption}</p>}
      </div>
    </section>
  );
}

// ═══════════════════════════════════════════════════════════════════════════════
// 10 · instagram-embed — one post/reel; caption + link OUTSIDE the sandboxed frame (§2)
// ═══════════════════════════════════════════════════════════════════════════════
// InstagramFrame — the sandboxed IG embed iframe in an aspect box. EXTRACTED verbatim
// from InstagramEmbedSection (byte-identical DOM there) so the flex section's
// `instagram` block reuses the exact same sandbox/referrer contract.
function InstagramFrame({ url, title, pad, borderColor }: { url: string; title: string; pad: string; borderColor: string }) {
  return (
    <div className="relative w-full overflow-hidden rounded-2xl" style={{ paddingTop: pad, border: `1px solid ${borderColor}` }}>
      <iframe
        src={url}
        title={title}
        loading="lazy"
        referrerPolicy="strict-origin-when-cross-origin"
        sandbox="allow-scripts allow-same-origin allow-popups allow-popups-to-escape-sandbox"
        className="absolute inset-0 h-full w-full"
        style={{ border: 0 }}
      />
    </div>
  );
}

export function InstagramEmbedSection({ section, sc, ds, primary, accent, style, biz, editorPreview }: SectionRenderProps) {
  const C = colorFns(sc, primary, accent);
  const set = settingsOf(section);
  const heading = str(set.heading, "");
  const url = str(set.url).trim(); // backend-sanitised https://www.instagram.com/{p|reel|tv}/{code}/embed
  const caption = str(set.caption).trim();
  const reel = str(set.media_type, "post") === "reel";
  const handle = str(set.handle).trim();

  if (!url) {
    if (!editorPreview) return null;
    return (
      <section className="px-6 py-16" style={sectionStyle(sc, ds)}>
        <SectionTitle heading={heading || "From our Instagram"} C={C} ds={ds} accent={accent} style={style} />
        <div className="mx-auto mt-8 max-w-md rounded-2xl p-8 text-center" style={{ border: `1px dashed ${C.border("#d1d5db")}` }}>
          <p className="text-sm" style={{ color: C.text("#6b7280") }}>Paste an Instagram post or reel link to feature it here.</p>
        </div>
      </section>
    );
  }

  // The "View on Instagram" href is derived from the already-validated embed URL by
  // dropping the trailing /embed — no raw input is concatenated into an href.
  const postLink = url.replace(/embed\/?$/, "");
  const pad = reel ? "177.78%" : "125%"; // reel 9:16 / post 4:5

  return (
    <section className="px-6 py-16" style={sectionStyle(sc, ds)}>
      <SectionTitle heading={heading} C={C} ds={ds} accent={accent} style={style} />
      <div className="mx-auto mt-8 w-full max-w-[400px]">
        <InstagramFrame url={url} title={heading || `Instagram — ${biz.name}`} pad={pad} borderColor={C.border("#e5e7eb")} />
        {caption && <p className="mt-3 text-sm leading-relaxed" style={{ color: C.text("#6b7280"), display: "-webkit-box", WebkitLineClamp: 3, WebkitBoxOrient: "vertical", overflow: "hidden" }}>{caption}</p>}
        <div className="mt-3 flex items-center justify-between gap-3">
          {handle ? <span className="text-sm font-medium" style={{ color: C.text("#374151") }}>{handle.startsWith("@") ? handle : `@${handle}`}</span> : <span aria-hidden />}
          <a href={postLink} target="_blank" rel="noreferrer noopener" className="inline-flex items-center gap-1 text-sm font-semibold" style={{ color: C.accent(accent), minHeight: 44 }}>
            View on Instagram <span aria-hidden>↗</span>
          </a>
        </div>
      </div>
    </section>
  );
}

// ═══════════════════════════════════════════════════════════════════════════════
// 11 · faq — native <details> accordion; zero-JS +/− via group-open [open] CSS (§4)
// ═══════════════════════════════════════════════════════════════════════════════
export function FaqSection({ section, sc, ds, primary, accent, style }: SectionRenderProps) {
  const C = colorFns(sc, primary, accent);
  const set = settingsOf(section);
  const heading = str(set.heading, "");
  const subheading = str(set.subheading).trim();
  const firstOpen = bool(set.first_open, true);
  const twoCol = str(set.layout, "list") === "two-col";
  const items = blocksOf(section, "item")
    .map((b) => ({ q: str(b.question).trim(), a: str(b.answer).trim() }))
    .filter((it) => it.q);
  if (items.length === 0) return null;

  const ink = C.heading("#111827");
  return (
    <section className="px-6 py-16" style={sectionStyle(sc, ds)}>
      <SectionTitle heading={heading} subheading={subheading} C={C} ds={ds} accent={accent} style={style} />
      <div className={`mx-auto mt-8 max-w-3xl ${twoCol ? "sm:columns-2 sm:gap-8" : ""}`}>
        {items.map((it, i) => (
          <details key={i} open={firstOpen && i === 0} className="group break-inside-avoid" style={{ borderBottom: `1px solid ${C.border("#e5e7eb")}` }}>
            <summary
              className="flex min-h-[44px] cursor-pointer list-none items-center justify-between gap-4 py-3.5 text-[15px] font-semibold outline-none focus-visible:[outline:2px_solid] focus-visible:outline-offset-2 [&::-webkit-details-marker]:hidden"
              style={{ color: ink, outlineColor: C.accent(accent) }}
            >
              <span>{it.q}</span>
              {/* +/− toggle: the horizontal bar stays, the vertical bar hides when open. */}
              <span className="relative block h-4 w-4 shrink-0" aria-hidden>
                <span className="absolute left-0 top-1/2 h-0.5 w-full -translate-y-1/2 rounded-full" style={{ backgroundColor: ink }} />
                <span className="absolute left-1/2 top-0 h-full w-0.5 -translate-x-1/2 rounded-full transition-opacity duration-200 group-open:opacity-0" style={{ backgroundColor: ink }} />
              </span>
            </summary>
            {it.a && <p className="whitespace-pre-line pb-4 text-sm leading-relaxed" style={{ color: C.text("#4b5563") }}>{it.a}</p>}
          </details>
        ))}
      </div>
    </section>
  );
}

// ═══════════════════════════════════════════════════════════════════════════════
// 12 · image-with-text — focal image + copy + optional (safe-url) button (§5)
// ═══════════════════════════════════════════════════════════════════════════════
export function ImageWithTextSection({ section, sc, ds, primary, accent, style }: SectionRenderProps) {
  const C = colorFns(sc, primary, accent);
  const set = settingsOf(section);
  const img = resolveImageValue(set.image);
  const imageRight = str(set.image_side, "left") === "right";
  const heading = str(set.heading, "");
  const body = str(set.body).trim();
  const btnLabel = str(set.button_label).trim();
  const btnLink = safeHttpUrl(str(set.button_link));
  const pad = ratioPad(set.ratio, "75%");
  const radius = ds.radius ? { borderRadius: ds.radius } : undefined;
  const hasImg = !!img.url;

  const text = (
    <div className={hasImg ? "" : "mx-auto max-w-2xl text-center"}>
      {heading && <h2 className={headingClass(style)} style={{ color: C.heading("#111827"), fontFamily: ds.headingFont, ...scaleHeading(headingClass(style), ds.headingScale) }}>{heading}</h2>}
      {style.rule && <div className={`mt-3 h-1 w-16 rounded-full ${hasImg ? "" : "mx-auto"}`} style={{ backgroundColor: C.accent(accent) }} />}
      {body && <p className="mt-4 whitespace-pre-line text-base leading-relaxed" style={{ color: C.text("#4b5563") }}>{body}</p>}
      {btnLabel && btnLink && (
        <a href={btnLink} target="_blank" rel="noreferrer noopener" className="mt-6 inline-flex items-center justify-center rounded-xl px-6 text-sm font-semibold" style={{ minHeight: 48, backgroundColor: C.btn(primary), color: C.on("#ffffff") }}>{btnLabel}</a>
      )}
    </div>
  );

  return (
    <section className="px-6 py-16" style={sectionStyle(sc, ds)}>
      {hasImg ? (
        // 360 stacks (image first in DOM = image on top); 768 2-col with order from side.
        <div className="mx-auto grid max-w-6xl items-center gap-8 md:grid-cols-2">
          <div className={imageRight ? "md:order-2" : "md:order-1"}>
            <div className="relative w-full overflow-hidden" style={{ paddingTop: pad, ...radius, border: `1px solid ${C.border("#e5e7eb")}` }}>
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img src={img.url} alt={heading} loading="lazy" className="absolute inset-0 h-full w-full object-cover" style={img.pos ? { objectPosition: img.pos } : undefined} />
            </div>
          </div>
          <div className={imageRight ? "md:order-1" : "md:order-2"}>{text}</div>
        </div>
      ) : (
        <div className="mx-auto max-w-6xl">{text}</div>
      )}
    </section>
  );
}

// ═══════════════════════════════════════════════════════════════════════════════
// 13 · multicolumn — 2-4 icon value-prop columns (§6)
// ═══════════════════════════════════════════════════════════════════════════════
const MULTICOL_LG: Record<number, string> = { 2: "lg:grid-cols-2", 3: "lg:grid-cols-3", 4: "lg:grid-cols-4" };

export function MulticolumnSection({ section, sc, ds, primary, accent, style }: SectionRenderProps) {
  const C = colorFns(sc, primary, accent);
  const set = settingsOf(section);
  const heading = str(set.heading, "");
  const subheading = str(set.subheading).trim();
  const cols = blocksOf(section, "column")
    .map((b) => ({ icon: str(b.icon, "star"), title: str(b.title).trim(), text: str(b.text).trim() }))
    .filter((c) => c.title || c.text);
  if (cols.length === 0) return null;
  const colStr = typeof set.columns === "number" ? String(set.columns) : str(set.columns, "3");
  const want = Math.min(4, Math.max(2, parseInt(colStr, 10) || 3));
  const eff = Math.min(want, Math.max(2, cols.length)); // clamp to block count, min 2
  const lg = MULTICOL_LG[eff] ?? "lg:grid-cols-3";
  // Slice-C display options (WEBSITE_SECTION_OPTIONS_SPEC §3 row 20). Defaults (center,
  // plain) → the EXACT legacy markup (byte-identical). `badge` tints a 48px accent chip
  // behind the icon (the team-monogram color-mix idiom); `align` left-aligns the section.
  const alignLeft = str(set.align, "center") === "left";
  const badge = str(set.icon_style, "plain") === "badge";
  const iconAlign = alignLeft ? "" : "mx-auto ";
  const iconRound = badge ? " rounded-full" : "";

  return (
    <section className="px-6 py-16" style={sectionStyle(sc, ds)}>
      <SectionTitle heading={heading} subheading={subheading} C={C} ds={ds} accent={accent} style={style} align={alignLeft ? "left" : "center"} />
      <div className={`mx-auto mt-10 grid max-w-5xl gap-8 sm:grid-cols-2 ${lg}`}>
        {cols.map((c, i) => (
          <div key={i} className={alignLeft ? "text-left" : "text-center"}>
            {c.icon !== "none" && (
              <span
                className={`${iconAlign}mb-3 inline-flex h-12 w-12 items-center justify-center${iconRound}`}
                style={badge
                  ? ({ color: C.accent(accent), ["--mc" as string]: sc ? "var(--accent)" : accent, backgroundColor: "color-mix(in srgb, var(--mc) 12%, transparent)" } as CSSProperties)
                  : { color: C.accent(accent) }}
              >
                <BadgeIcon kind={c.icon} size={30} />
              </span>
            )}
            {c.title && <h3 className="text-lg font-bold" style={{ color: C.heading("#111827") }}>{c.title}</h3>}
            {c.text && <p className="mt-2 text-sm leading-relaxed" style={{ color: C.text("#4b5563") }}>{c.text}</p>}
          </div>
        ))}
      </div>
    </section>
  );
}

// ═══════════════════════════════════════════════════════════════════════════════
// 14 · team — members grid/row; initials-monogram fallback for a photo-less member (§7)
// ═══════════════════════════════════════════════════════════════════════════════
function initials(name: string): string {
  const parts = name.trim().split(/\s+/).filter(Boolean);
  if (parts.length === 0) return "?";
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase();
  return (parts[0][0] + parts[parts.length - 1][0]).toUpperCase();
}

type Member = { photo: Focal; name: string; role: string; bio: string };

export function TeamSection({ section, sc, ds, primary, accent, style }: SectionRenderProps) {
  const C = colorFns(sc, primary, accent);
  const set = settingsOf(section);
  const heading = str(set.heading, "");
  const subheading = str(set.subheading).trim();
  const row = str(set.layout, "grid") === "row";
  const rounded = str(set.shape, "circle") === "rounded";
  const members: Member[] = blocksOf(section, "member")
    .map((b) => ({ photo: resolveImageValue(b.photo), name: str(b.name).trim(), role: str(b.role).trim(), bio: str(b.bio).trim() }))
    .filter((m) => m.name);
  if (members.length === 0) return null;

  const shape = rounded ? "rounded-2xl" : "rounded-full";
  const Card = ({ m }: { m: Member }) => (
    <div className="text-center">
      {m.photo.url ? (
        // eslint-disable-next-line @next/next/no-img-element
        <img src={m.photo.url} alt={m.name} loading="lazy" className={`mx-auto aspect-square w-28 object-cover ${shape}`} style={{ border: `1px solid ${C.border("#e5e7eb")}`, ...(m.photo.pos ? { objectPosition: m.photo.pos } : {}) }} />
      ) : (
        // Personalised fallback: an initials monogram (never a grey box). --mono routes
        // the btn colour through a CSS var so the color-mix() carries only safe bytes.
        <div className={`mx-auto grid aspect-square w-28 place-items-center ${shape}`} style={{ ["--mono" as string]: sc ? "var(--btn)" : primary, backgroundColor: "color-mix(in srgb, var(--mono) 12%, transparent)", color: C.heading("#111827") } as CSSProperties} aria-hidden>
          <span className="text-2xl font-bold tracking-wide">{initials(m.name)}</span>
        </div>
      )}
      <h3 className="mt-3 text-base font-bold" style={{ color: C.heading("#111827") }}>{m.name}</h3>
      {m.role && <p className="text-sm font-medium" style={{ color: C.accent(accent) }}>{m.role}</p>}
      {m.bio && <p className="mx-auto mt-2 max-w-xs text-sm leading-relaxed" style={{ color: C.text("#6b7280") }}>{m.bio}</p>}
    </div>
  );

  return (
    <section className="px-6 py-16" style={sectionStyle(sc, ds)}>
      <SectionTitle heading={heading} subheading={subheading} C={C} ds={ds} accent={accent} style={style} />
      {row ? (
        <div className="mx-auto mt-10 flex max-w-5xl snap-x snap-mandatory gap-6 overflow-x-auto pb-2 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
          {members.map((m, i) => (
            <div key={i} className="w-40 shrink-0 snap-center"><Card m={m} /></div>
          ))}
        </div>
      ) : (
        <div className="mx-auto mt-10 grid max-w-5xl grid-cols-2 gap-8 sm:grid-cols-3 lg:grid-cols-4">
          {members.map((m, i) => <Card key={i} m={m} />)}
        </div>
      )}
    </section>
  );
}

// ═══════════════════════════════════════════════════════════════════════════════
// 15 · rich-text — long-form prose for policy / About pages (S9 §0.1)
// ═══════════════════════════════════════════════════════════════════════════════
// The ONLY long-form block. Body is FLAT TEXT rendered whitespace-pre-line (no HTML
// sink) — a policy paste can never inject markup. narrow ⇒ max-w-3xl (~68ch reading
// measure), wide ⇒ max-w-5xl; align left|center. Data-only, 0-token; a legacy config
// never carries this type, so nothing here changes a legacy render.
export function RichTextSection({ section, sc, ds, primary, accent, style }: SectionRenderProps) {
  const C = colorFns(sc, primary, accent);
  const set = settingsOf(section);
  const heading = str(set.heading, "").trim();
  const body = str(set.body, "").trim();
  const wide = str(set.width, "narrow") === "wide";
  const center = str(set.align, "left") === "center";
  if (!heading && !body) return null;
  return (
    <section className="px-6 py-16" style={sectionStyle(sc, ds)}>
      <div className={`mx-auto ${wide ? "max-w-5xl" : "max-w-3xl"} ${center ? "text-center" : "text-left"}`}>
        {heading && (
          <h2 className={headingClass(style)} style={{ color: C.heading("#111827"), fontFamily: ds.headingFont, ...scaleHeading(headingClass(style), ds.headingScale) }}>{heading}</h2>
        )}
        {body && (
          <p className={`whitespace-pre-line text-base leading-relaxed ${heading ? "mt-5" : ""}`} style={{ color: C.text("#374151") }}>{body}</p>
        )}
      </div>
    </section>
  );
}

// ═══════════════════════════════════════════════════════════════════════════════
// 16 · flex — "Custom layout": a typed rows/columns composer of small blocks (S10)
// ═══════════════════════════════════════════════════════════════════════════════
// The section is a grid the blocks FLOW INTO in order (wrapping): 360 = single column
// always (blocks stack in order); ≥768 = the chosen 1/2/3-column grid. Every block is
// typed data (text/image/button/video/instagram/spacer) — never HTML — so the render
// stays 0-token and injection-free: embed URLs are the backend-caged srcs (reused
// VideoFacade / InstagramFrame), buttons only ever link to wa.me (shared waLink) or
// the #shop/#contact anchors (anchorPrefix-aware, the S9 hero/cta pattern).

const FLEX_MAX_BLOCKS = 8; // mirrors the Go registry cap (defensive on hand-edited configs)
const FLEX_MD_COLS: Record<string, string> = { "1": "", "2": "md:grid-cols-2", "3": "md:grid-cols-3" };
const FLEX_SPACER_H: Record<string, number> = { s: 16, m: 32, l: 64 };
// Carousel slide widths follow the existing `columns` knob (WEBSITE_SECTION_OPTIONS_SPEC
// §5): 1 ⇒ one wide slide, 2 ⇒ two-up on desktop, 3 (the reel case) ⇒ the reviews
// geometry. 360 is ALWAYS one slide + peek (85vw) so a reel is one-at-a-time.
const FLEX_SLIDE_CLASS: Record<string, string> = {
  "1": "w-[85vw] sm:w-[70%] lg:w-[46%]",
  "2": "w-[85vw] sm:w-[45%] lg:w-[47%]",
  "3": "w-[85vw] sm:w-[45%] lg:w-[31%]",
};

// flexLiveContent reports whether a block will produce output on the LIVE store — used
// to hide an effectively-empty section (spacers alone never count as content).
function flexLiveContent(b: WebsiteBlock, hasWa: boolean): boolean {
  const bs = (b.settings ?? {}) as Record<string, unknown>;
  switch (b.type) {
    case "text": return !!(str(bs.heading).trim() || str(bs.body).trim());
    case "image": return !!resolveImageValue(bs.image).url;
    case "button": {
      if (!str(bs.label).trim()) return false;
      return str(bs.link, "whatsapp") !== "whatsapp" || hasWa; // a dead wa button never shows
    }
    case "video": return !!youTubeId(str(bs.url).trim());
    case "instagram": return !!str(bs.url).trim();
    default: return false; // spacer / unknown never make a section worth showing alone
  }
}

function FlexTextBlock({ bs, C, ds }: { bs: Record<string, unknown>; C: ColorFns; ds: DesignSystem }) {
  const heading = str(bs.heading).trim();
  const body = str(bs.body).trim();
  const center = str(bs.align, "left") === "center";
  if (!heading && !body) return null;
  return (
    <div className={center ? "text-center" : "text-left"}>
      {heading && <h3 className="text-xl font-bold" style={{ color: C.heading("#111827"), fontFamily: ds.headingFont }}>{heading}</h3>}
      {body && <p className={`whitespace-pre-line text-base leading-relaxed ${heading ? "mt-3" : ""}`} style={{ color: C.text("#4b5563") }}>{body}</p>}
    </div>
  );
}

function FlexImageBlock({ bs, C, ds, editorPreview }: { bs: Record<string, unknown>; C: ColorFns; ds: DesignSystem; editorPreview: boolean }) {
  const img = resolveImageValue(bs.image);
  const pad = ratioPad(bs.ratio, "75%"); // default 4-3
  const caption = str(bs.caption).trim();
  const radius = ds.radius ? { borderRadius: ds.radius } : undefined;
  // Empty image: editor → the designed dashed placeholder (same aspect box, zero CLS
  // when the photo lands); live → nothing.
  if (!img.url) {
    if (!editorPreview) return null;
    return (
      <div className="relative w-full overflow-hidden rounded-2xl" style={{ paddingTop: pad, border: `1px dashed ${C.border("#d1d5db")}`, ...radius }}>
        <span className="absolute inset-0 grid place-items-center px-4 text-center text-sm" style={{ color: C.text("#6b7280") }}>Add a photo to this block.</span>
      </div>
    );
  }
  return (
    <figure>
      <div className="relative w-full overflow-hidden rounded-2xl" style={{ paddingTop: pad, border: `1px solid ${C.border("#e5e7eb")}`, ...radius }}>
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img src={img.url} alt={caption} loading="lazy" className="absolute inset-0 h-full w-full object-cover" style={img.pos ? { objectPosition: img.pos } : undefined} />
      </div>
      {caption && <figcaption className="mt-2 text-sm" style={{ color: C.text("#6b7280") }}>{caption}</figcaption>}
    </figure>
  );
}

function FlexButtonBlock({ bs, C, primary, biz, anchorPrefix, editorPreview }: { bs: Record<string, unknown>; C: ColorFns; primary: string; biz: WebsiteBusiness; anchorPrefix: string; editorPreview: boolean }) {
  const label = str(bs.label).trim();
  if (!label) return null;
  const outline = str(bs.style, "solid") === "outline";
  const link = str(bs.link, "whatsapp");

  let href: string | null;
  let external = false;
  if (link === "shop") href = `${anchorPrefix}#shop`;
  else if (link === "contact") href = `${anchorPrefix}#contact`;
  else { href = waLink(biz.whatsapp || biz.phone, `Hi ${biz.name}!`); external = true; }

  // WhatsApp link with no usable number: live → hide (never a dead button); editor → warn.
  if (!href) {
    if (!editorPreview) return null;
    return <p className="text-sm" style={{ color: "#b45309" }}>Add your WhatsApp number in <strong>Business settings</strong> to enable this button.</p>;
  }

  const btnStyle: CSSProperties = outline
    ? { minHeight: 48, border: `1px solid ${C.btn(primary)}`, color: C.btn(primary), backgroundColor: "transparent" }
    : { minHeight: 48, backgroundColor: C.btn(primary), color: C.on("#ffffff") };
  return (
    <div>
      <a href={href} {...(external ? { target: "_blank", rel: "noreferrer" } : {})} className="inline-flex w-full items-center justify-center gap-2 rounded-xl px-6 text-sm font-semibold sm:w-auto" style={btnStyle}>
        {link === "whatsapp" && <WaGlyph size={18} />}
        {label}
      </a>
    </div>
  );
}

function FlexVideoBlock({ bs, C, ds, sc, primary, accent, biz }: { bs: Record<string, unknown>; C: ColorFns; ds: DesignSystem; sc: WebsiteScheme | null; primary: string; accent: string; biz: WebsiteBusiness }) {
  const raw = str(bs.url).trim(); // backend-caged youtube-nocookie embed src
  const id = youTubeId(raw);
  const caption = str(bs.caption).trim();
  if (!id) return null; // empty/invalid (the cage returned "") → nothing
  const radius = ds.radius ? { borderRadius: ds.radius } : undefined;
  return (
    <figure>
      <VideoFacade id={id} src={raw} title={caption || `Video — ${biz.name}`} C={C} primary={primary} accent={accent} sc={sc} radius={radius} />
      {caption && <figcaption className="mt-2 text-sm" style={{ color: C.text("#6b7280") }}>{caption}</figcaption>}
    </figure>
  );
}

function FlexInstagramBlock({ bs, C, biz }: { bs: Record<string, unknown>; C: ColorFns; biz: WebsiteBusiness }) {
  const url = str(bs.url).trim(); // backend-caged https://www.instagram.com/{p|reel|tv}/{code}/embed
  const caption = str(bs.caption).trim();
  if (!url) return null; // empty/invalid (the cage returned "") → nothing
  return (
    <figure className="w-full max-w-[400px]">
      <InstagramFrame url={url} title={caption || `Instagram — ${biz.name}`} pad="125%" borderColor={C.border("#e5e7eb")} />
      {caption && <figcaption className="mt-2 text-sm" style={{ color: C.text("#6b7280") }}>{caption}</figcaption>}
    </figure>
  );
}

export function FlexSection({ section, sc, ds, primary, accent, style, biz, editorPreview, anchorPrefix = "" }: SectionRenderProps) {
  const C = colorFns(sc, primary, accent);
  const set = settingsOf(section);
  const heading = str(set.heading).trim();
  // Accept a stray numeric columns value like MulticolumnSection does (select stores strings).
  const colsKey = typeof set.columns === "number" ? String(set.columns) : str(set.columns, "2");
  const mdCols = FLEX_MD_COLS[colsKey] ?? "md:grid-cols-2";
  const alignCenter = str(set.align, "top") === "center";
  const blocks = (section.blocks ?? []).slice(0, FLEX_MAX_BLOCKS);
  const hasWa = !!waLink(biz.whatsapp || biz.phone);
  // The reel slider (WEBSITE_SECTION_OPTIONS_SPEC §5). Default "grid" = today's exact
  // grid render (byte-identical); only "carousel" diverges.
  const carousel = str(set.layout, "grid") === "carousel";

  // blockNode renders ONE block — the exact switch used by the grid below, extracted so
  // the carousel reuses the identical leaf components (same click/embed/a11y contract).
  const blockNode = (b: WebsiteBlock, i: number): ReactNode => {
    const bs = (b.settings ?? {}) as Record<string, unknown>;
    switch (b.type) {
      case "text": return <FlexTextBlock key={i} bs={bs} C={C} ds={ds} />;
      case "image": return <FlexImageBlock key={i} bs={bs} C={C} ds={ds} editorPreview={editorPreview} />;
      case "button": return <FlexButtonBlock key={i} bs={bs} C={C} primary={primary} biz={biz} anchorPrefix={anchorPrefix} editorPreview={editorPreview} />;
      case "video": return <FlexVideoBlock key={i} bs={bs} C={C} ds={ds} sc={sc} primary={primary} accent={accent} biz={biz} />;
      case "instagram": return <FlexInstagramBlock key={i} bs={bs} C={C} biz={biz} />;
      case "spacer": return <div key={i} aria-hidden style={{ height: FLEX_SPACER_H[str(bs.size, "m")] ?? 32 }} />;
      default: return null; // unknown block type (the backend drops it) — render nothing
    }
  };

  // Empty (or effectively empty) layout: live → nothing; editor → a guiding placeholder.
  // In the editor an image block always shows (its placeholder) and a labelled WhatsApp
  // button shows its warning, so the grid renders whenever something is visible.
  const showable = editorPreview
    ? blocks.some((b) => b.type === "image" || flexLiveContent(b, true))
    : blocks.some((b) => flexLiveContent(b, hasWa));
  if (!showable) {
    if (!editorPreview) return null;
    return (
      <section className="px-6 py-16" style={sectionStyle(sc, ds)}>
        <SectionTitle heading={heading || "Custom layout"} C={C} ds={ds} accent={accent} style={style} />
        <div className="mx-auto mt-8 max-w-md rounded-2xl p-8 text-center" style={{ border: `1px dashed ${C.border("#d1d5db")}` }}>
          <p className="text-sm" style={{ color: C.text("#6b7280") }}>Add text, photo, button or video blocks to build your own layout.</p>
        </div>
      </section>
    );
  }

  // Carousel mode: each block becomes a slide (spacers are meaningless as slides → skipped;
  // empty blocks would render an empty slide box → filtered out). <2 renderable slides ⇒
  // fall through to the grid (a one-item carousel is dishonest UI — §2b).
  const slideBlocks = carousel
    ? blocks.filter((b) => b.type !== "spacer" && (editorPreview ? (b.type === "image" || flexLiveContent(b, true)) : flexLiveContent(b, hasWa)))
    : [];
  if (carousel && slideBlocks.length >= 2) {
    return (
      <section className="px-6 py-16" style={sectionStyle(sc, ds)}>
        <SectionTitle heading={heading} C={C} ds={ds} accent={accent} style={style} />
        <div className="mx-auto max-w-6xl">
          <SnapCarousel
            slides={slideBlocks.map((b, i) => blockNode(b, i))}
            C={C}
            ariaLabel={heading || "Gallery"}
            slideClass={FLEX_SLIDE_CLASS[colsKey] ?? "w-[85vw] sm:w-[45%] lg:w-[31%]"}
          />
        </div>
      </section>
    );
  }

  return (
    <section className="px-6 py-16" style={sectionStyle(sc, ds)}>
      <SectionTitle heading={heading} C={C} ds={ds} accent={accent} style={style} />
      <div className={`mx-auto grid grid-cols-1 gap-8 ${colsKey === "1" ? "max-w-3xl" : "max-w-5xl"} ${mdCols} ${alignCenter ? "items-center" : "items-start"} ${heading ? "mt-10" : ""}`}>
        {blocks.map((b, i) => blockNode(b, i))}
      </div>
    </section>
  );
}

// renderNewSection dispatches a new-type section (S4 + S6 + S9) to its renderer, or null
// for a type this module doesn't own (SiteRenderer handles the legacy 7). Keeps
// SiteRenderer's switch lean and the new-type mapping in one place.
export function renderNewSection(type: string, props: SectionRenderProps): ReactNode {
  switch (type) {
    // S4 (India-P0)
    case "price-list": return <PriceListSection {...props} />;
    case "google-reviews": return <GoogleReviewsSection {...props} />;
    case "hours-location": return <HoursLocationSection {...props} />;
    case "trust-strip": return <TrustStripSection {...props} />;
    case "whatsapp-banner": return <WhatsAppBannerSection {...props} />;
    case "booking-cta": return <BookingCTASection {...props} />;
    case "offer-festival": return <OfferFestivalSection {...props} />;
    // S6 (personality + proof)
    case "before-after": return <BeforeAfterSection {...props} />;
    case "video": return <VideoSection {...props} />;
    case "instagram-embed": return <InstagramEmbedSection {...props} />;
    case "faq": return <FaqSection {...props} />;
    case "image-with-text": return <ImageWithTextSection {...props} />;
    case "multicolumn": return <MulticolumnSection {...props} />;
    case "team": return <TeamSection {...props} />;
    // S9 (multi-page)
    case "rich-text": return <RichTextSection {...props} />;
    // S10 (custom layout composer)
    case "flex": return <FlexSection {...props} />;
    default: return null;
  }
}

// NEW_SECTION_TYPES is the set this module renders (S4 + S6) — SiteRenderer uses it to
// decide whether a section is a new type (and, for google-reviews, to dedup the legacy
// band). A legacy config never carries any of these, so the branch never fires for one.
export const NEW_SECTION_TYPES = new Set([
  "price-list", "google-reviews", "hours-location", "trust-strip", "whatsapp-banner", "booking-cta", "offer-festival",
  "before-after", "video", "instagram-embed", "faq", "image-with-text", "multicolumn", "team",
  "rich-text",
  "flex",
]);
