// Rupee ⇄ paise helpers for CLIENT-SIDE display math only — the server always
// recomputes money authoritatively (orders, quotes, payments). Extracted from
// ConvertOrderModal; StorefrontApp/editor panels keep their local copies for now
// (storefront-adjacent — migrating them is a logged fast-follow).

// priceToPaise digit-parses a catalogue price string ("₹1,400", "1400.50") into
// paise. Unparseable/empty = 0 (treated as "no price").
export function priceToPaise(s?: string): number {
  if (!s) return 0;
  const m = s.replace(/,/g, "").match(/[0-9]+(\.[0-9]{1,2})?/);
  return m ? Math.round(parseFloat(m[0]) * 100) : 0;
}

// paiseToRupees renders paise as an editable rupee string ("1400" / "1400.50").
export function paiseToRupees(p: number): string {
  const r = Math.trunc(p / 100);
  const sub = p % 100;
  return sub ? `${r}.${String(sub).padStart(2, "0")}` : String(r);
}

// inputToPaise parses a ₹ input field; NaN = not a valid amount.
export function inputToPaise(s: string): number {
  const t = s.trim().replace(/,/g, "");
  if (!/^[0-9]+(\.[0-9]{1,2})?$/.test(t)) return NaN;
  return Math.round(parseFloat(t) * 100);
}

// formatPrice renders a catalogue price string for DISPLAY as Indian rupees:
// "3499" / "Rs 3499" / "INR 3,499.5" → "₹3,499" / "₹3,499.5". Anything that isn't a
// plain amount ("₹799" already, "500–800", "On request") is shown as typed.
// Storage and input fields keep the owner's raw text.
export function formatPrice(s?: string): string {
  const t = (s ?? "").trim();
  const m = t.match(/^(?:rs\.?|inr|₹)?\s*([0-9][0-9,]*(?:\.[0-9]{1,2})?)\s*(?:\/-)?$/i);
  if (!m) return t;
  const n = parseFloat(m[1].replace(/,/g, ""));
  if (!isFinite(n)) return t;
  return `₹${n.toLocaleString("en-IN", { maximumFractionDigits: 2 })}`;
}
