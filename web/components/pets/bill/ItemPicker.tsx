"use client";

import { forwardRef } from "react";
import type { Product } from "@/lib/api";
import { paiseLabel } from "@/lib/pets/bill";
import { useMedia } from "@/lib/dom";
import { IconSearch } from "../PetIcons";
import { IconPlus } from "@/components/nav/NavIcons";

// Items picker (App. B §4.5): search + Quick item, then "Recent on this phone" and all
// products A–Z. Rows below 1280px, a tile grid from 1280px. The price shown is the
// pre-send estimate: price_paise null → "Set price", 0 → "Free".

/** A catalogue product's price for the estimate; null = needs a price on the bill. */
export function catalogPaise(p: Product): number | null {
  if (p.variants?.options?.length) return null;
  return typeof p.price_paise === "number" ? p.price_paise : null;
}

type Props = {
  products: Product[] | null;
  error: boolean;
  onRetry: () => void;
  recent: Product[];
  search: string;
  onSearch: (s: string) => void;
  qtyById: Map<number, number>;
  pulseId: number | null;
  onAdd: (p: Product) => void;
  onQuick: () => void;
  /** Why a quick item can't be added (null = it can). */
  quickLimit: string | null;
  /** Why a NEW line can't be added; products already on the bill still increment. */
  lineLimit: string | null;
  tiles: boolean;
};

const ItemPicker = forwardRef<HTMLInputElement, Props>(function ItemPicker(
  { products, error, onRetry, recent, search, onSearch, qtyById, pulseId, onAdd, onQuick, quickLimit, lineLimit, tiles },
  searchRef,
) {
  const narrow = useMedia("(max-width: 399px)");
  const q = search.trim().toLowerCase();
  const all = products ?? [];
  const results = q ? all.filter((p) => p.name.toLowerCase().includes(q)) : null;
  const blocked = (p: Product) => !!lineLimit && !qtyById.get(p.id!);

  const quickBtn = (big = false) => (
    <button
      type="button"
      onClick={onQuick}
      disabled={!!quickLimit}
      className={`${big ? "pet-btn-primary h-12 px-6" : "pet-btn-secondary h-12 px-4"} inline-flex shrink-0 items-center justify-center gap-1.5 rounded-full text-sm font-semibold`}
    >
      <IconPlus className="h-4 w-4" />
      Quick item
    </button>
  );

  const list = (items: Product[]) =>
    tiles ? (
      <div className="grid grid-cols-[repeat(auto-fill,minmax(150px,1fr))] gap-3">
        {items.map((p) => (
          <Tile key={p.id} p={p} qty={qtyById.get(p.id!) ?? 0} pulse={pulseId === p.id} onAdd={onAdd} disabled={blocked(p)} />
        ))}
      </div>
    ) : (
      <ul className="divide-y divide-(--border-soft)">
        {items.map((p) => (
          <Row key={p.id} p={p} qty={qtyById.get(p.id!) ?? 0} pulse={pulseId === p.id} onAdd={onAdd} disabled={blocked(p)} />
        ))}
      </ul>
    );

  if (products && products.length === 0 && !error) {
    return (
      <div className="rounded-2xl p-5 text-center" style={{ backgroundColor: "var(--bg-app)" }}>
        <div>{quickBtn(true)}</div>
        <p className="mt-3 text-[15px]" style={{ color: "var(--text-secondary)" }}>
          No products yet. Add a quick item to bill now — it&apos;s saved to Products for next time.
        </p>
        {quickLimit && <p className="mt-2 text-sm" style={{ color: "var(--text-muted)" }}>{quickLimit}</p>}
      </div>
    );
  }

  return (
    <div className="space-y-4">
      <div className="flex gap-2">
        <div className="pet-input flex h-12 min-w-0 flex-1 items-center gap-2 px-3">
          <IconSearch className="h-4 w-4 shrink-0" />
          <input
            ref={searchRef}
            type="search"
            aria-label="Search products"
            placeholder={narrow ? "Search" : "Search products"}
            className="h-full min-w-0 flex-1 bg-transparent text-base outline-none"
            value={search}
            onChange={(e) => onSearch(e.target.value)}
            onKeyDown={(e) => {
              const first = results?.find((p) => !blocked(p));
              if (e.key === "Enter" && !e.ctrlKey && !e.metaKey && first) {
                e.preventDefault();
                onAdd(first);
              }
            }}
          />
        </div>
        {quickBtn()}
      </div>
      {(lineLimit || quickLimit) && <p className="text-sm" style={{ color: "var(--text-muted)" }}>{lineLimit ?? quickLimit}</p>}

      {error ? (
        <div className="rounded-2xl p-4 text-sm" style={{ backgroundColor: "var(--bg-app)", color: "var(--text-secondary)" }}>
          <p>Couldn&apos;t load your products. You can still add quick items.</p>
          <button type="button" onClick={onRetry} className="pet-btn-secondary mt-3 h-11 rounded-full px-4 font-semibold">
            Try again
          </button>
        </div>
      ) : !products ? (
        <div className="space-y-2" aria-busy="true" aria-label="Loading products">
          {[0, 1, 2, 3, 4, 5].map((i) => (
            <div key={i} className="skeleton-line h-12 w-full" />
          ))}
        </div>
      ) : results ? (
        results.length ? (
          list(results)
        ) : (
          <p className="text-sm" style={{ color: "var(--text-muted)" }}>
            No product matches “{search.trim()}”. Add it as a quick item.
          </p>
        )
      ) : (
        <>
          {recent.length > 0 && (
            <section aria-labelledby="recent-items-h">
              <h3 id="recent-items-h" className="pet-mono mb-2" style={{ color: "var(--text-muted)" }}>Recent on this phone</h3>
              {list(recent)}
            </section>
          )}
          <section aria-labelledby="all-items-h">
            <h3 id="all-items-h" className="pet-mono mb-2" style={{ color: "var(--text-muted)" }}>All products</h3>
            {list(all)}
          </section>
        </>
      )}
    </div>
  );
});

export default ItemPicker;

function QtyBadge({ qty, pulse }: { qty: number; pulse: boolean }) {
  if (!qty) return null;
  return (
    <span
      key={pulse ? `p${qty}` : `s${qty}`}
      className={`pet-tabular inline-grid h-6 min-w-6 place-items-center rounded-full px-1.5 text-xs font-bold text-white ${pulse ? "pet-pulse" : ""}`}
      style={{ backgroundColor: "var(--brand)" }}
      aria-label={`${qty} on the bill`}
    >
      {qty}
    </span>
  );
}

function priceColor(p: Product): string {
  return catalogPaise(p) == null ? "var(--warn)" : "var(--text-secondary)";
}

function Row({ p, qty, pulse, onAdd, disabled }: { p: Product; qty: number; pulse: boolean; onAdd: (p: Product) => void; disabled: boolean }) {
  return (
    <li>
      <button
        type="button"
        onClick={() => onAdd(p)}
        disabled={disabled}
        className="-mx-2 flex min-h-14 w-[calc(100%+1rem)] items-center gap-3 rounded-xl px-2 text-left transition-colors hover:bg-(--bg-hover) disabled:opacity-50"
      >
        <span className="min-w-0 flex-1 truncate text-[15px] font-medium" style={{ color: "var(--text-primary)" }}>{p.name}</span>
        <span className="pet-tabular shrink-0 text-sm" style={{ color: priceColor(p) }}>{paiseLabel(catalogPaise(p))}</span>
        <QtyBadge qty={qty} pulse={pulse} />
        <span className="grid h-11 w-11 shrink-0 place-items-center rounded-full" style={{ border: "1px solid var(--border)", color: "var(--text-secondary)" }} aria-hidden>
          <IconPlus className="h-4 w-4" />
        </span>
        <span className="sr-only">Add {p.name}</span>
      </button>
    </li>
  );
}

function Tile({ p, qty, pulse, onAdd, disabled }: { p: Product; qty: number; pulse: boolean; onAdd: (p: Product) => void; disabled: boolean }) {
  return (
    <button
      type="button"
      onClick={() => onAdd(p)}
      disabled={disabled}
      className="relative flex h-[88px] flex-col justify-between rounded-2xl p-3 text-left transition-colors hover:bg-(--bg-hover) disabled:opacity-50"
      style={{ backgroundColor: "var(--bg-card)", border: qty ? "2px solid var(--brand)" : "1px solid var(--border)" }}
    >
      <span className="line-clamp-2 pr-6 text-sm font-semibold leading-snug" style={{ color: "var(--text-primary)" }}>{p.name}</span>
      <span className="pet-tabular text-sm" style={{ color: priceColor(p) }}>{paiseLabel(catalogPaise(p))}</span>
      <span className="absolute right-2 top-2">
        <QtyBadge qty={qty} pulse={pulse} />
      </span>
      <span className="sr-only">Add {p.name}</span>
    </button>
  );
}
