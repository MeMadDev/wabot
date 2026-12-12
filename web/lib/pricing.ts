// Price-book maths — the ONE place the CRM derives per-month prices and savings.
// The admin price book stores each plan as the TOTAL charged for its term
// (monthly ₹999 · 3 months ₹2,499 · yearly ₹8,999); everything shown is derived
// from those, so an edit in /admin/pricing stays consistent everywhere.
// Mirrors internal/products (TermPaise / PerMonthPaise / SavingPaise).
import type { ProductPrice } from "@/lib/api";

export type Term = "monthly" | "quarterly" | "yearly";
export const TERM_MONTHS: Record<Term, number> = { monthly: 1, quarterly: 3, yearly: 12 };
export const TERM_LABEL: Record<Term, string> = { monthly: "Monthly", quarterly: "3 months", yearly: "Yearly" };

type PriceLike = Pick<ProductPrice, "monthly_paise" | "quarterly_paise" | "annual_paise"> | undefined;
type SaleRow = Pick<ProductPrice, "monthly_paise" | "quarterly_paise" | "annual_paise" | "status">;

/** Total charged for the term (paise); 0 = not offered. */
export function termTotal(p: PriceLike, term: Term): number {
  if (!p) return 0;
  return (term === "monthly" ? p.monthly_paise : term === "quarterly" ? p.quarterly_paise : p.annual_paise) ?? 0;
}

/** Effective per-month price on the term, rounded to the nearest rupee (paise). */
export function perMonth(p: PriceLike, term: Term): number {
  const t = termTotal(p, term);
  return t > 0 ? Math.round(t / TERM_MONTHS[term] / 100) * 100 : 0;
}

/** Saving vs paying monthly for the same months (paise). */
export function saving(p: PriceLike, term: Term): number {
  const t = termTotal(p, term);
  const m = p?.monthly_paise ?? 0;
  if (term === "monthly" || t <= 0 || m <= 0) return 0;
  return Math.max(m * TERM_MONTHS[term] - t, 0);
}

/** Saving as a % of paying monthly. */
export function savingPct(p: PriceLike, term: Term): number {
  const m = p?.monthly_paise ?? 0;
  const s = saving(p, term);
  return m > 0 && s > 0 ? Math.round((s / (m * TERM_MONTHS[term])) * 100) : 0;
}

export const inr = (paise: number) => `₹${Math.round(paise / 100).toLocaleString("en-IN")}`;

/** The line under the big per-month price, e.g. "₹8,999 a year · one payment · save ₹2,989". */
export function termLine(p: PriceLike, term: Term): string {
  if (term === "monthly") return "billed monthly · auto-renews";
  const t = termTotal(p, term);
  if (t <= 0) return term === "quarterly" ? "not available for 3 months" : "not available yearly";
  const s = saving(p, term);
  const what = term === "quarterly" ? `${inr(t)} for 3 months` : `${inr(t)} a year`;
  return `${what} · one payment${s > 0 ? ` · save ${inr(s)}` : ""}`;
}

/** The owner holds the plan (paid, granted or due for renewal). */
export const holdsPlan = (state?: string) => state === "active" || state === "past_due";

/** Is a product for sale — the one rule for billing, dashboard, settings and signup.
 *  A plan the owner holds is live whatever its price row says (Renew and Cancel never
 *  disappear). Otherwise no price-book row, or a "live" row with no positive price on
 *  any term, is coming soon; else the price book's status wins. */
export function saleStatus(row: SaleRow | undefined, held = false): ProductPrice["status"] {
  if (held) return "live";
  if (!row) return "coming_soon";
  const terms = Object.keys(TERM_MONTHS) as Term[];
  return row.status === "live" && !terms.some((t) => termTotal(row, t) > 0) ? "coming_soon" : row.status;
}
