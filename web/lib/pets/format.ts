// Display helpers for the pet screens: IST times and dates, phone read-back, counts.
// Money is never formatted here: show the server's rupee strings (the pre-send estimate
// on the bill screen uses paiseLabel in lib/pets/bill.ts).

const IST = "Asia/Kolkata";

/** Time of day in IST ("10:44 am"); "" for a bad timestamp. */
export function timeIST(iso?: string): string {
  if (!iso) return "";
  const d = new Date(iso);
  if (isNaN(d.getTime())) return "";
  return new Intl.DateTimeFormat("en-IN", { timeZone: IST, hour: "numeric", minute: "2-digit", hour12: true }).format(d);
}

/** "Tue 9 Dec" in IST. */
export function dayIST(d: Date = new Date()): string {
  return new Intl.DateTimeFormat("en-IN", { timeZone: IST, weekday: "short", day: "numeric", month: "short" })
    .format(d)
    .replace(",", "");
}

/** "6 Dec" in IST; "" for a bad timestamp. */
export function dayMonth(iso?: string): string {
  if (!iso) return "";
  const d = new Date(iso);
  if (isNaN(d.getTime())) return "";
  return new Intl.DateTimeFormat("en-IN", { timeZone: IST, day: "numeric", month: "short" }).format(d);
}

export const PAYMENT_LABEL: Record<string, string> = { cash: "Cash", upi: "UPI", due: "Due" };

/** Items on a bill = the total quantity (2 × food + 1 toy = 3 items), everywhere. */
export function qtyCount(lines: { qty: number }[]): number {
  return lines.reduce((n, l) => n + l.qty, 0);
}

/** "3 items" for a bill's lines. */
export function itemsLabel(lines: { qty: number }[]): string {
  const n = qtyCount(lines);
  return `${n.toLocaleString("en-IN")} ${n === 1 ? "item" : "items"}`;
}

/** The 10-digit local part of any Indian format the counter may type or paste
 *  ("98200 12345", "098200…", "+91 98200…", "+91 0 98200…"). Capped at 10 digits. */
export function localDigits(input: string): string {
  let d = (input || "").replace(/\D/g, "");
  if (d.length > 10 && d.startsWith("91")) d = d.slice(2);
  d = d.replace(/^0+/, "");
  return d.slice(0, 10);
}

/** A 10-digit Indian mobile (starts 6–9): the only numbers receipts go to. */
export function isIndianMobile(local: string): boolean {
  return /^[6-9]\d{9}$/.test(local);
}

/** Read-back: a 10-digit mobile grouped "98200 12345"; anything else as given. */
export function groupPhone(local: string): string {
  return isIndianMobile(local) ? `${local.slice(0, 5)} ${local.slice(5)}` : local;
}

/** A stored 91XXXXXXXXXX phone as the counter reads it ("98200 12345"); other numbers as stored. */
export function displayPhone(phone: string): string {
  const d = (phone || "").replace(/\D/g, "");
  if (d.length === 12 && d.startsWith("91") && isIndianMobile(d.slice(2))) return groupPhone(d.slice(2));
  return phone;
}
