import type { Order } from "./api";

/** The one human label for an order's payment status, used by every screen that shows it. */
export const PAYMENT_STATUS_LABEL: Record<Order["payment_status"], string> = {
  paid: "Paid",
  unpaid: "Unpaid",
  failed: "Failed",
  refunded: "Refunded",
};

/** Label for a payment status; an unknown value is title-cased rather than shown raw. */
export function paymentStatusLabel(status: string): string {
  const known = (PAYMENT_STATUS_LABEL as Record<string, string>)[status];
  if (known) return known;
  const words = status.replace(/_/g, " ").trim();
  return words ? words[0].toUpperCase() + words.slice(1) : "";
}
