// IST time labels for the bell and the device list (MOBILE_APP_UI_SPEC §3.6, §4.4).

import { ymdIST } from "@/lib/ist";
import { dayMonth, timeIST } from "@/lib/pets/format";

/** "today" | "yesterday" | "earlier", by IST calendar day. */
export function dayBucket(iso: string, now = new Date()): "today" | "yesterday" | "earlier" {
  const d = new Date(iso);
  const day = ymdIST(d);
  if (day === ymdIST(now)) return "today";
  if (day === ymdIST(new Date(now.getTime() - 86_400_000))) return "yesterday";
  return "earlier";
}

/** "now", "4 min", "2:14 pm", "Yesterday 9:05 pm", "3 Dec". */
export function shortWhen(iso: string, now = new Date()): string {
  const d = new Date(iso);
  if (isNaN(d.getTime())) return "";
  const mins = Math.floor((now.getTime() - d.getTime()) / 60_000);
  if (mins < 1) return "now";
  if (mins < 60) return `${mins} min`;
  const b = dayBucket(iso, now);
  if (b === "today") return timeIST(iso);
  if (b === "yesterday") return `Yesterday ${timeIST(iso)}`;
  return dayMonth(iso);
}

/** "today, 2:14 pm" / "yesterday, 9:05 pm" / "3 Dec". */
export function pingWhen(iso: string, now = new Date()): string {
  const b = dayBucket(iso, now);
  if (b === "today") return `today, ${timeIST(iso)}`;
  if (b === "yesterday") return `yesterday, ${timeIST(iso)}`;
  return dayMonth(iso);
}

/** Minutes from midnight → "10:00 pm". */
export function minutesLabel(m: number): string {
  const h = Math.floor(m / 60) % 24;
  const mm = String(m % 60).padStart(2, "0");
  const h12 = h % 12 === 0 ? 12 : h % 12;
  return `${h12}:${mm} ${h < 12 ? "am" : "pm"}`;
}
