"use client";

import { useEffect, useMemo, useState } from "react";
import { type Product, type ProductRating, type WebsiteScheme } from "@/lib/api";
import { type TemplateStyle } from "@/components/website/templateStyles";
import { colorFns, type DesignSystem } from "@/components/website/scheme";
import ProductCard from "@/components/website/ProductCard";

// ProductGrid renders the storefront's products with the store-builder essentials:
//  • CATEGORIES — when products span more than one category, they're grouped under
//    category sub-headings. With one (or no) category it renders a single flat grid.
//  • LOAD MORE — a flat grid shows the first PAGE items with a "Load more" button so
//    a large catalogue is fully reachable without a wall of products.
//  • BROWSE (search · filter · sort) — for larger catalogues a toolbar lets shoppers
//    search by name, filter by category, and sort by price/name. The toolbar is
//    additive: with no active query/filter/sort the layout is identical to before
//    (grouped categories or flat+load-more), so the live storefront look is preserved.
// Client component (browse + load-more state) used inside SiteRenderer (SSR + editor).

const PAGE = 8;

function gridCols(cols: 2 | 3 | 4): string {
  if (cols === 2) return "sm:grid-cols-2";
  if (cols === 4) return "grid-cols-2 sm:grid-cols-3 lg:grid-cols-4";
  return "sm:grid-cols-2 lg:grid-cols-3";
}

// num pulls the first numeric value out of a price string ("₹1,299" → 1299) for sorting.
function num(s?: string): number {
  const m = (s || "").replace(/,/g, "").match(/[\d.]+/);
  return m ? parseFloat(m[0]) : 0;
}

type Sort = "featured" | "price-asc" | "price-desc" | "name";

const SORTS: { value: Sort; label: string }[] = [
  { value: "featured", label: "Featured" },
  { value: "price-asc", label: "Price: Low to High" },
  { value: "price-desc", label: "Price: High to Low" },
  { value: "name", label: "Name: A to Z" },
];

export default function ProductGrid({
  products,
  style,
  primary,
  interactive,
  onProductClick,
  productHref,
  ratings,
  categoryOrder,
  sc = null,
  ds,
  colsOverride,
  imageAspect,
}: {
  products: Product[];
  style: TemplateStyle;
  primary: string;
  interactive: boolean;
  onProductClick?: (p: Product) => void;
  productHref?: (p: Product) => string | undefined; // live store: card → real <Link href>
  ratings?: Record<string, ProductRating>;
  categoryOrder?: string[]; // owner's preferred category order (from the categories table)
  sc?: WebsiteScheme | null; // parent section's scheme, null = legacy literal path
  ds?: DesignSystem; // shape/width tokens; undefined = template defaults
  // colsOverride / imageAspect (WEBSITE_SECTION_OPTIONS_SPEC §4.1) — the services section's
  // explicit `columns` / `image_aspect` display options. Both undefined ⇒ the template's own
  // grid columns + each card variant's baked aspect (byte-identical to today).
  colsOverride?: 2 | 3 | 4;
  imageAspect?: string;
}) {
  // C.x(lit) → scheme var when `sc` is set, else the exact legacy literal. maxW
  // overrides the content band only when the content-width token is set.
  const C = colorFns(sc, primary, primary);
  const maxW = ds?.maxW ? { maxWidth: ds.maxW } : undefined;
  const [visible, setVisible] = useState(PAGE);
  const [query, setQuery] = useState("");
  const [cat, setCat] = useState(""); // "" = all categories
  const [sort, setSort] = useState<Sort>("featured");

  // Category order: the owner's configured order first (categoryOrder), then any
  // remaining categories in first-seen order; the empty "" bucket keeps its place.
  const { order, realCats } = useMemo(() => {
    const seen: string[] = [];
    const set = new Set<string>();
    for (const p of products) {
      const c = (p.category || "").trim();
      if (!set.has(c)) { set.add(c); seen.push(c); }
    }
    const rank = (c: string) => {
      const i = (categoryOrder ?? []).findIndex((x) => x.toLowerCase() === c.toLowerCase());
      return i === -1 ? Number.MAX_SAFE_INTEGER : i;
    };
    const realCats = seen.filter((c) => c !== "").sort((a, b) => rank(a) - rank(b));
    // Keep the empty bucket last in the grouped view.
    const order = seen.includes("") ? [...realCats, ""] : realCats;
    return { order, realCats };
  }, [products, categoryOrder]);

  // A toolbar is worth showing once the catalogue is big enough to browse.
  const showTools = products.length > PAGE || realCats.length > 1;
  const q = query.trim().toLowerCase();
  const active = q !== "" || cat !== "" || sort !== "featured";

  // The filtered + sorted list (only consulted in "browse" mode).
  const filtered = useMemo(() => {
    let list = products;
    if (cat) list = list.filter((p) => (p.category || "").trim() === cat);
    if (q) {
      list = list.filter((p) =>
        `${p.name} ${p.description || ""}`.toLowerCase().includes(q),
      );
    }
    if (sort !== "featured") {
      list = [...list].sort((a, b) => {
        if (sort === "name") return a.name.localeCompare(b.name);
        const pa = num(a.price);
        const pb = num(b.price);
        return sort === "price-asc" ? pa - pb : pb - pa;
      });
    }
    return list;
  }, [products, cat, q, sort]);

  // Reset the load-more window whenever the browse criteria change.
  useEffect(() => {
    setVisible(PAGE);
  }, [query, cat, sort]);

  if (products.length === 0) {
    return <p className="col-span-full text-center text-sm" style={{ color: "#9ca3af" }}>Add products to your catalogue to feature them here.</p>;
  }

  const grid = `grid gap-5 ${gridCols(colsOverride ?? style.cols)}`;
  const card = (p: Product) => (
    <ProductCard key={p.id} p={p} primary={primary} style={style} onClick={() => onProductClick?.(p)} href={productHref?.(p)} interactive={interactive} rating={ratings?.[String(p.id)]} sc={sc} ds={ds} imageAspect={imageAspect} />
  );

  // ── Browse toolbar (search · category pills · sort) ──────────────────────────
  const toolbar = showTools && (
    <div className="mx-auto mt-8 max-w-6xl" style={maxW}>
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div className="relative w-full sm:max-w-xs">
          <svg className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2" fill="none" stroke="#9ca3af" strokeWidth="2" viewBox="0 0 24 24" aria-hidden="true">
            <circle cx="11" cy="11" r="7" /><path d="m20 20-3.5-3.5" strokeLinecap="round" />
          </svg>
          <input
            type="search"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Search products…"
            aria-label="Search products"
            className="w-full rounded-full border bg-white py-2 pl-9 pr-3 text-base outline-none transition-colors focus:border-current"
            style={{ backgroundColor: C.bg(), borderColor: C.border("#e5e7eb"), color: C.heading("#111827"), minHeight: 44 }}
          />
        </div>
        <div className="flex items-center gap-2 text-sm" style={{ color: C.text("#6b7280") }}>
          <label htmlFor="pg-sort" className="shrink-0">Sort</label>
          <select
            id="pg-sort"
            value={sort}
            onChange={(e) => setSort(e.target.value as Sort)}
            className="rounded-full border bg-white px-3 py-2 text-sm outline-none"
            style={{ backgroundColor: C.bg(), borderColor: C.border("#e5e7eb"), color: C.heading("#111827"), minHeight: 44 }}
          >
            {SORTS.map((s) => (
              <option key={s.value} value={s.value}>{s.label}</option>
            ))}
          </select>
        </div>
      </div>
      {realCats.length > 1 && (
        <div className="mt-3 flex flex-wrap gap-2">
          {["", ...realCats].map((c) => {
            const on = cat === c;
            return (
              <button
                key={c || "all"}
                onClick={() => setCat(c)}
                className="inline-flex min-h-[44px] items-center rounded-full border px-3.5 py-1.5 text-xs font-semibold transition-colors"
                style={
                  on
                    ? { backgroundColor: C.btn(primary), borderColor: C.btn(primary), color: C.on("#fff") }
                    : { backgroundColor: C.bg("#fff"), borderColor: C.border("#e5e7eb"), color: C.text("#374151") }
                }
              >
                {c === "" ? "All" : c}
              </button>
            );
          })}
        </div>
      )}
    </div>
  );

  // ── Browse mode: any active control → one flat, filtered grid + load-more ────
  if (active) {
    const shown = filtered.slice(0, visible);
    return (
      <div>
        {toolbar}
        <div className="mx-auto mt-8 max-w-6xl" style={maxW}>
          {shown.length === 0 ? (
            <p className="py-10 text-center text-sm" style={{ color: "#9ca3af" }}>No products match your search.</p>
          ) : (
            <div className={grid}>{shown.map(card)}</div>
          )}
          {visible < filtered.length && (
            <div className="mt-8 text-center">
              <button
                onClick={() => setVisible((v) => v + PAGE)}
                className="inline-flex min-h-[44px] items-center justify-center rounded-full border px-6 py-2.5 text-sm font-semibold transition-colors hover:bg-black/[0.03]"
                style={{ borderColor: C.btn(primary), color: C.btn(primary) }}
              >
                Load more ({filtered.length - visible} more)
              </button>
            </div>
          )}
        </div>
      </div>
    );
  }

  // ── Default (no active control) — identical layout to before ─────────────────
  // Multiple categories → grouped sections; one / none → flat grid with load-more.
  if (realCats.length > 1) {
    const byCat = new Map<string, Product[]>();
    for (const p of products) {
      const c = (p.category || "").trim();
      if (!byCat.has(c)) byCat.set(c, []);
      byCat.get(c)!.push(p);
    }
    return (
      <div>
        {toolbar}
        <div className="mx-auto mt-10 max-w-6xl space-y-12" style={maxW}>
          {order.map((c) => (
            <div key={c || "more"}>
              <h3 className="mb-4 text-lg font-bold" style={{ color: C.heading("#111827") }}>{c || "More"}</h3>
              <div className={grid}>{byCat.get(c)!.map(card)}</div>
            </div>
          ))}
        </div>
      </div>
    );
  }

  const shown = products.slice(0, visible);
  return (
    <div>
      {toolbar}
      <div className="mx-auto mt-10 max-w-6xl" style={maxW}>
        <div className={grid}>{shown.map(card)}</div>
        {visible < products.length && (
          <div className="mt-8 text-center">
            <button
              onClick={() => setVisible((v) => v + PAGE)}
              className="inline-flex min-h-[44px] items-center justify-center rounded-full border px-6 py-2.5 text-sm font-semibold transition-colors hover:bg-black/[0.03]"
              style={{ borderColor: primary, color: primary }}
            >
              Load more ({products.length - visible} more)
            </button>
          </div>
        )}
      </div>
    </div>
  );
}
