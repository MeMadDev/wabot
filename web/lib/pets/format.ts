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

/** "25 Dec 2026" in IST; "" for a bad timestamp. */
export function dateIST(iso?: string): string {
  if (!iso) return "";
  const d = new Date(iso);
  if (isNaN(d.getTime())) return "";
  return new Intl.DateTimeFormat("en-IN", { timeZone: IST, day: "numeric", month: "short", year: "numeric" }).format(d);
}

/** "12 Dec, 4:05 pm" (or "12 Dec 2026, 4:05 pm" with `year`) in IST; "" for a bad timestamp. */
export function dateTimeIST(iso?: string, year = false): string {
  if (!iso) return "";
  const d = new Date(iso);
  if (isNaN(d.getTime())) return "";
  return new Intl.DateTimeFormat("en-IN", {
    timeZone: IST,
    day: "numeric",
    month: "short",
    ...(year ? { year: "numeric" as const } : {}),
    hour: "numeric",
    minute: "2-digit",
    hour12: true,
  }).format(d);
}

const DAY_MS = 86_400_000;
const istDay = (d: Date) => Date.parse(`${new Intl.DateTimeFormat("en-CA", { timeZone: IST }).format(d)}T00:00:00Z`);

/** Whole IST calendar days from today to the day of `iso` (0 = it is today, never negative);
 *  null for a bad timestamp. */
export function daysLeftIST(iso?: string, now: Date = new Date()): number | null {
  if (!iso) return null;
  const d = new Date(iso);
  if (isNaN(d.getTime())) return null;
  return Math.max(0, Math.round((istDay(d) - istDay(now)) / DAY_MS));
}

/** "5 days left" / "1 day left" / "last day today". */
export function daysLeftLabel(n: number): string {
  return n === 0 ? "last day today" : `${n} ${n === 1 ? "day" : "days"} left`;
}

/** The IST date `days` days from today, as "25 Dec 2026" (where a trial of that length ends). */
export function dateAfterDaysIST(days: number, now: Date = new Date()): string {
  return dateIST(new Date(istDay(now) + days * DAY_MS + DAY_MS / 2).toISOString());
}

export const FREE = "Free";
/** Where an amount has nothing to show yet (no items, no sales). */
export const NO_AMOUNT = "—";

/** The one rule for money on pet screens: never "₹0". A zero amount reads "Free"; any
 *  other amount shows the server's rupee string (or the caller's formatted estimate). */
export function moneyOrFree(paise: number | null | undefined, text: string): string {
  return paise === 0 ? FREE : text;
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

/** Today's date in IST as YYYY-MM-DD (the max for a birthday field). */
export function todayISO(): string {
  return new Intl.DateTimeFormat("en-CA", { timeZone: IST }).format(new Date());
}

const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

function parseYMD(s: string): [number, number, number] | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(s || "");
  return m ? [Number(m[1]), Number(m[2]), Number(m[3])] : null;
}

/** A pet's age from its birthday (IST today): months under a year, years after.
 *  "" when there's no birthday. */
export function petAge(birthday: string, today: string = todayISO()): string {
  const b = parseYMD(birthday);
  const t = parseYMD(today);
  if (!b || !t) return "";
  let months = (t[0] - b[0]) * 12 + (t[1] - b[1]);
  if (t[2] < b[2]) months -= 1;
  if (months < 0) return "";
  if (months < 1) return "Under a month";
  if (months < 12) return `${months} ${months === 1 ? "month" : "months"}`;
  const y = Math.floor(months / 12);
  return `${y} ${y === 1 ? "yr" : "yrs"}`;
}

/** "Birthday 1 Mar"; "" when there's no birthday. */
export function birthdayLabel(birthday: string): string {
  const b = parseYMD(birthday);
  return b ? `Birthday ${b[2]} ${MONTHS[b[1] - 1]}` : "";
}

/** Last activity for a list row: the time today, else "6 Dec" (IST). */
export function activityLabel(iso?: string): string {
  if (!iso) return "";
  const d = new Date(iso);
  if (isNaN(d.getTime())) return "";
  const day = new Intl.DateTimeFormat("en-CA", { timeZone: IST }).format(d);
  return day === todayISO() ? timeIST(iso) : dayMonth(iso);
}
