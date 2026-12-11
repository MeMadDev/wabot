// India Standard Time calendar helpers shared across the CRM (the shop's clock).

export const IST_TZ = "Asia/Kolkata";

/** "2026-12-11": the IST calendar day of `d`. */
export function ymdIST(d: Date = new Date()): string {
  return new Intl.DateTimeFormat("en-CA", { timeZone: IST_TZ }).format(d);
}
