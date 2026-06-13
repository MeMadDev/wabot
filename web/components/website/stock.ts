import { type Product } from "@/lib/api";

// Inventory semantics for a product's optional `stock` string (Tier 2):
//   ""/non-numeric → untracked: always buyable, no badge (default).
//   "0" (or less)  → sold out: storefront hides the buy action, shows "Sold out".
//   small N        → low stock: shows an "Only N left" urgency badge.
export type StockInfo = { tracked: boolean; count: number; soldOut: boolean; low: boolean };

const LOW_THRESHOLD = 5;

export function stockInfo(p: Pick<Product, "stock">): StockInfo {
  const raw = (p.stock ?? "").trim();
  if (raw === "") return { tracked: false, count: 0, soldOut: false, low: false };
  const n = parseInt(raw, 10);
  if (Number.isNaN(n)) return { tracked: false, count: 0, soldOut: false, low: false };
  return { tracked: true, count: n, soldOut: n <= 0, low: n > 0 && n <= LOW_THRESHOLD };
}
