"use client";

import { useState } from "react";
import { type Product } from "@/lib/api";
import { type TemplateStyle } from "@/components/website/templateStyles";
import ProductCard from "@/components/website/ProductCard";

// ProductGrid renders the storefront's products with two store-builder essentials:
//  • CATEGORIES — when products span more than one category, they're grouped under
//    category sub-headings. With one (or no) category it renders a single flat grid,
//    exactly as before.
//  • LOAD MORE — a flat grid shows the first PAGE items with a "Load more" button so
//    a large catalogue is fully reachable without a wall of products.
// Client component (load-more state) used inside SiteRenderer (SSR + editor).

const PAGE = 8;

function gridCols(cols: 2 | 3 | 4): string {
  if (cols === 2) return "sm:grid-cols-2";
  if (cols === 4) return "grid-cols-2 sm:grid-cols-3 lg:grid-cols-4";
  return "sm:grid-cols-2 lg:grid-cols-3";
}

export default function ProductGrid({
  products,
  style,
  primary,
  interactive,
  onProductClick,
}: {
  products: Product[];
  style: TemplateStyle;
  primary: string;
  interactive: boolean;
  onProductClick?: (p: Product) => void;
}) {
  const [visible, setVisible] = useState(PAGE);

  if (products.length === 0) {
    return <p className="col-span-full text-center text-sm" style={{ color: "#9ca3af" }}>Add products to your catalogue to feature them here.</p>;
  }

  // Group by category, preserving first-seen order.
  const order: string[] = [];
  const byCat = new Map<string, Product[]>();
  for (const p of products) {
    const c = (p.category || "").trim();
    if (!byCat.has(c)) {
      byCat.set(c, []);
      order.push(c);
    }
    byCat.get(c)!.push(p);
  }
  const realCats = order.filter((c) => c !== "");
  const grid = `grid gap-5 ${gridCols(style.cols)}`;
  const card = (p: Product) => (
    <ProductCard key={p.id} p={p} primary={primary} style={style} onClick={() => onProductClick?.(p)} interactive={interactive} />
  );

  // Multiple categories → grouped sections (1 category / none → flat grid as before).
  if (realCats.length > 1) {
    return (
      <div className="mx-auto mt-10 max-w-6xl space-y-12">
        {order.map((cat) => (
          <div key={cat || "more"}>
            <h3 className="mb-4 text-lg font-bold" style={{ color: "#111827" }}>{cat || "More"}</h3>
            <div className={grid}>{byCat.get(cat)!.map(card)}</div>
          </div>
        ))}
      </div>
    );
  }

  // Single / no category → flat grid with load-more.
  const shown = products.slice(0, visible);
  return (
    <div className="mx-auto mt-10 max-w-6xl">
      <div className={grid}>{shown.map(card)}</div>
      {visible < products.length && (
        <div className="mt-8 text-center">
          <button
            onClick={() => setVisible((v) => v + PAGE)}
            className="rounded-full border px-6 py-2.5 text-sm font-semibold transition-colors hover:bg-black/[0.03]"
            style={{ borderColor: primary, color: primary }}
          >
            Load more ({products.length - visible} more)
          </button>
        </div>
      )}
    </div>
  );
}
