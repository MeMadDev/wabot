import { type Product, type Variant } from "@/lib/api";

// Helpers for the optional product option group (Size/Colour/…). A product with
// no options behaves exactly as before. Price/stock on an option override the
// product's when set, else inherit it.

export function hasVariants(p: Product): boolean {
  return !!(p.variants?.options && p.variants.options.length > 0);
}

export function variantOf(p: Product, label?: string): Variant | undefined {
  if (!label) return undefined;
  return p.variants?.options?.find((v) => v.label.toLowerCase() === label.toLowerCase());
}

// effectivePrice returns the display price for the (optionally) selected option.
export function effectivePrice(p: Product, label?: string): string {
  const v = variantOf(p, label);
  return v?.price && v.price.trim() ? v.price : p.price ?? "";
}

// effectiveProduct returns a product view with price/stock resolved for the
// selected option — so stockInfo() and price rendering "just work" on a variant.
export function effectiveProduct(p: Product, label?: string): Product {
  const v = variantOf(p, label);
  if (!v) return p;
  return {
    ...p,
    price: v.price && v.price.trim() ? v.price : p.price,
    stock: v.stock !== undefined && v.stock !== "" ? v.stock : p.stock,
  };
}

function num(s?: string): number {
  const m = (s || "").replace(/,/g, "").match(/[\d.]+/);
  return m ? parseFloat(m[0]) : 0;
}

// fromPrice returns the lowest option price (for a "From ₹X" card label) when a
// product's options carry their own prices; null when they don't.
export function fromPrice(p: Product): string | null {
  if (!hasVariants(p)) return null;
  const priced = (p.variants!.options || []).map((v) => v.price).filter((x): x is string => !!x && x.trim() !== "");
  if (priced.length === 0) return null;
  return priced.reduce((lo, cur) => (num(cur) < num(lo) ? cur : lo));
}
