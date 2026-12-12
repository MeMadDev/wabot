import type { BillingRecord } from "@/lib/api";

/** Ledger kind (products.KindRefundOwed): SmartSeller took a payment it did not apply (superseded by a newer plan, covered by a plan still billing, or the product already paid ahead; httpapi discardPlan), so the money is owed back. */
export const REFUND_OWED = "refund_owed";

export const isRefundOwed = (r: Pick<BillingRecord, "kind">) => r.kind === REFUND_OWED;

export const refundsOwed = (rows: readonly BillingRecord[] | null | undefined) => (rows ?? []).filter(isRefundOwed).length;

export const refundsOwedLabel = (n: number) => `${n} ${n === 1 ? "refund" : "refunds"} owed`;
