// Billing refusals as the page's sticky notice: the server's own sentence, a title naming
// what happened, Refresh and the support address where the server asks for them.
import type { ApiError } from "@/lib/api";

/** The sticky line under the header. A refusal from the billing API (409 / 429) arrives with
 *  the server's own sentence in `error`; it is shown as a warning with a title naming what
 *  happened, a Refresh button where the server asks the owner to refresh, and the support
 *  address where it asks them to contact SmartSeller. */
export type Notice = { text: string; variant: "info" | "warning" | "error"; title?: string; refresh?: boolean; contact?: boolean };
export type BillingAction = "checkout" | "verify" | "cancel" | "other";

export const info = (text: string): Notice => ({ text, variant: "info" });

// The Go answers each title covers (internal/httpapi):
//   checkout 409: msgAlreadyOnAutopay, msgOpenEndedGrant, msgPaidUntil, msgIncluded*/msgIncludes* (billing_checkout_guard.go)
//   verify 409:   msgPlanSuperseded, msgPlanCoveredByOn, msgPlanPaidTerm (billing_purchase.go), all "Contact SmartSeller"
//   verify 429:   msgVerifyTooMany (billing.go)
//   cancel 409:   msgPlanChangedDuringCancel (billing.go)
const REFUSAL_TITLE: Record<BillingAction, Partial<Record<number, string>>> = {
  checkout: { 409: "No payment needed" },
  verify: { 409: "Payment not applied", 429: "Payment not checked yet" },
  cancel: { 409: "Your plan changed" },
  other: {},
};

export function noticeFrom(e: unknown, action: BillingAction = "other"): Notice {
  const err = e as ApiError;
  const text = err?.message || "Something went wrong. Please try again.";
  const title = err?.status ? REFUSAL_TITLE[action][err.status] : undefined;
  if (!title) return { text, variant: "error" };
  return { text, variant: "warning", title, refresh: action !== "checkout", contact: action === "verify" && err.status === 409 };
}
