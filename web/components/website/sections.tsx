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
import type { ReputationResponse, WebsiteBusiness, WebsiteScheme, WebsiteSection, WebsiteTheme } from "@/lib/api";
import { colorFns, schemeVars, scaleHeading, resolveImageValue, type ColorFns, type DesignSystem } from "@/components/website/scheme";
import { type TemplateStyle } from "@/components/website/templateStyles";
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
      {heading && <h2 className={style.heading} style={{ color: C.heading("#111827"), fontFamily: ds.headingFont, ...scaleHeading(style.heading, ds.headingScale) }}>{heading}</h2>}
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
      <div className="flex items-baseline justify-between gap-4 py-3" style={{ minHeight: 44, borderBottom: `1px solid ${C.border("#ececec")}` }}>
        <div className="min-w-0">
          <div className="text-[15px] font-semibold" style={{ color: C.heading("#111827") }}>{name}</div>
          {desc && <div className="mt-0.5 text-[13px] leading-snug" style={{ color: C.text("#6b7280") }}>{desc}</div>}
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

  // "Today" is time-dependent → resolve only after mount (empty on SSR + first client
  // render) so the bolded row never causes a hydration mismatch.
  const [todayKey, setTodayKey] = useState("");
  useEffect(() => setTodayKey(JS_DAY[new Date().getDay()]), []);

  // Truly empty (no hours, no fallback, no address, no map) → nothing to show.
  if (!hasHours && !fallbackHours && !address && !showMapFrame) return null;

  const directions = address ? `https://www.google.com/maps/search/?api=1&query=${encodeURIComponent(address)}` : null;

  const left = (
    <div>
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
          <div className="overflow-hidden rounded-xl" style={{ border: `1px solid ${C.border("#e5e7eb")}` }}>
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
    default:
      return (<svg {...p}><path d="M12 3l7 3v5c0 4.4-3 7.8-7 9-4-1.2-7-4.6-7-9V6l7-3z" /><path d="m9 12 2 2 4-4" /></svg>);
  }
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
  const offers = blocksOf(section, "offer").filter((o) => str(o.title).trim() || str(o.description).trim());
  if (offers.length === 0) return null;

  return (
    <section className="px-6 py-16" style={sectionStyle(sc, ds)}>
      <SectionTitle heading={heading} subheading={subheading} C={C} ds={ds} accent={accent} style={style} />
      <div className="mx-auto mt-10 grid max-w-5xl gap-5 sm:grid-cols-2 lg:grid-cols-2">
        {offers.map((o, i) => (
          <OfferCard key={i} block={o} sc={sc} C={C} primary={primary} accent={accent} biz={biz} showCountdown={showCountdown} expiredMode={expiredMode} editorPreview={editorPreview} />
        ))}
      </div>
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
    // z-30: above page content + a sticky buy bar, but below the cart/product modal (z-40).
    <a
      href={href}
      target="_blank"
      rel="noreferrer"
      aria-label={label || "Chat with us on WhatsApp"}
      className="group fixed z-30 flex items-center rounded-full text-white shadow-lg transition-transform hover:scale-105"
      style={{ right: 16, bottom: "max(16px, env(safe-area-inset-bottom))", minHeight: 56, minWidth: 56, backgroundColor: bg, paddingLeft: 0, paddingRight: 0 }}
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

// renderS4Section dispatches a new-type section to its renderer, or null for a type
// this module doesn't own (SiteRenderer handles the legacy 7). Keeps SiteRenderer's
// switch lean and the S4 mapping in one place.
export function renderS4Section(type: string, props: SectionRenderProps): ReactNode {
  switch (type) {
    case "price-list": return <PriceListSection {...props} />;
    case "google-reviews": return <GoogleReviewsSection {...props} />;
    case "hours-location": return <HoursLocationSection {...props} />;
    case "trust-strip": return <TrustStripSection {...props} />;
    case "whatsapp-banner": return <WhatsAppBannerSection {...props} />;
    case "booking-cta": return <BookingCTASection {...props} />;
    case "offer-festival": return <OfferFestivalSection {...props} />;
    default: return null;
  }
}

// S4_SECTION_TYPES is the set this module renders — SiteRenderer uses it to decide
// whether a section is an S4 type (and, for google-reviews, to dedup the legacy band).
export const S4_SECTION_TYPES = new Set(["price-list", "google-reviews", "hours-location", "trust-strip", "whatsapp-banner", "booking-cta", "offer-festival"]);
