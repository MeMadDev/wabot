// Due counter bills: the one payment line and the "Record payment" copy (PET_API "Record a
// due bill as paid"). Money is the server's rupee strings.
import type { ApiError } from "@/lib/api";
import type { Bill } from "@/lib/petApi";
import { dateIST, PAYMENT_LABEL } from "./format";
import { NETWORK_ERROR } from "../pets";
import { paymentStatusLabel } from "../paymentStatus";

export const PAID_VIA_LABEL: Record<string, string> = { cash: "cash", upi: "UPI" };

/** "Due ₹450" / "Paid on 9 Dec 2026 by UPI" / null (cancelled, or a free bill). */
export function billPaymentLine(b: Pick<Bill, "status" | "due_paise" | "due" | "paid_at" | "paid_via" | "total_paise">): { text: string; due: boolean } | null {
  if (b.status === "cancelled") return null;
  if (b.due_paise > 0) return { text: `Due ${b.due ?? ""}`.trim(), due: true };
  if (b.paid_at && b.total_paise > 0) {
    const via = b.paid_via ? ` by ${PAID_VIA_LABEL[b.paid_via] ?? b.paid_via}` : "";
    return { text: `Paid on ${dateIST(b.paid_at)}${via}`, due: false };
  }
  return null;
}

/** The payment word in a bill's header: "Cancelled", "Due", "Paid later · UPI" once a due
 *  bill is settled, else how it was paid ("Cash" / "UPI"). */
export function billHeaderPayment(b: Pick<Bill, "status" | "payment" | "due_paise" | "paid_later" | "paid_via">): string {
  if (b.status === "cancelled") return "Cancelled";
  if (b.due_paise > 0) return "Due";
  if (b.paid_later) return b.paid_via ? `Paid later · ${PAID_VIA_LABEL[b.paid_via] ?? b.paid_via}` : "Paid later";
  return PAYMENT_LABEL[b.payment] ?? b.payment;
}

/** The short payment word under an order row's amount: none for a cancelled order (its
 *  status says it) or a free counter bill; "Due" for an unpaid counter bill (the same due
 *  rule as billPaymentLine); else the order's payment status. */
export function orderRowPayment(o: { status: string; source?: string; amount: number; payment_status: string }): string | null {
  if (o.status === "cancelled") return null;
  if (o.source === "counter") {
    if (o.amount === 0) return null;
    if (o.payment_status !== "paid") return "Due";
  }
  return paymentStatusLabel(o.payment_status);
}

/** A due bill that can be settled now. */
export const canRecordPayment = (b: Pick<Bill, "status" | "due_paise">) => b.status !== "cancelled" && b.due_paise > 0;

export const PAYMENT_COPY = {
  action: "Record payment",
  body: "Note how and when they paid. Nothing is sent to the customer.",
  method: "Paid by",
  date: "Paid on",
  save: "Save payment",
  saving: "Saving…",
};

/** Plain copy for each error the payment call can answer. */
export function paymentErrorCopy(e: ApiError): string {
  switch (e.code) {
    case "invalid":
      return "Pick a date between the bill's date and today.";
    case "not_found":
      return "This bill isn't in your shop any more. Refresh and try again.";
    case "bill_cancelled":
      return "This bill was cancelled, so there's nothing to collect.";
    case "bill_not_due":
      return "This bill was already paid at the counter.";
    default:
      return e.status ? e.message : NETWORK_ERROR;
  }
}

/** Today's date in IST as YYYY-MM-DD (the date input's value and max). */
export function todayISTInput(now: Date = new Date()): string {
  return new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Kolkata" }).format(now);
}

/** RFC 3339 for a picked IST day: undefined (server default = now) when it's today, else
 *  noon IST that day — or the bill's own time when it was made later that same day. */
export function paidAtFor(day: string, billCreatedAt: string, now: Date = new Date()): string | undefined {
  if (!day || day === todayISTInput(now)) return undefined;
  const noon = `${day}T12:00:00+05:30`;
  return Date.parse(billCreatedAt) > Date.parse(noon) ? billCreatedAt : noon;
}
