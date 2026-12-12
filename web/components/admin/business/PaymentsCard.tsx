"use client";

import type { BillingRecord } from "@/lib/api";
import { planDisplayName } from "@/lib/products";
import { inr } from "@/lib/pricing";
import { isRefundOwed, refundsOwed, refundsOwedLabel, REFUND_OWED } from "@/lib/billingLedger";
import StatusBadge from "@/components/StatusBadge";
import { dateTimeIST } from "@/lib/pets/format";
import { Card, CardTitle, LoadError, Skeleton } from "../adminUi";

/** Billing history words for the admin; an unknown kind or period reads as words, never a raw code. */
const BILLING_KIND: Record<string, string> = {
  adjustment: "Admin change",
  purchase: "Payment",
  renewal: "Renewal",
  subscription_charged: "Renewal",
  subscription_activated: "Subscription started",
  payment_captured: "Payment",
  refund: "Refund",
  [REFUND_OWED]: "Refund owed",
};
const BILLING_PERIOD: Record<string, string> = { trial: "free trial", monthly: "monthly", quarterly: "3 months", yearly: "yearly" };

const words = (code: string) => {
  const s = code.replace(/_/g, " ").trim();
  return s.charAt(0).toUpperCase() + s.slice(1);
};

/** "WhatsApp AI" + "3 months": the product and term words every ledger row starts with. */
function rowLabel(b: BillingRecord): { name: string; period: string } {
  return {
    name: b.sku === "message_pack" ? "Message pack" : planDisplayName(b.sku),
    period: b.period ? (BILLING_PERIOD[b.period] ?? b.period.replace(/_/g, " ")) : "",
  };
}

/** One refund_owed row: a payment SmartSeller took but did not apply; refund it in Razorpay. */
function RefundOwedRow({ b }: { b: BillingRecord }) {
  const { name, period } = rowLabel(b);
  return (
    <div className="rounded-xl px-4 py-3" style={{ backgroundColor: "var(--warn-soft)", border: "1px solid var(--warn-border)" }}>
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <StatusBadge tone="warn">Refund owed</StatusBadge>
            <span className="text-sm font-medium" style={{ color: "var(--text-primary)" }}>
              {name}
              {period ? <span style={{ color: "var(--text-muted)" }}> · {period}</span> : null}
            </span>
          </div>
          <p className="mt-1 text-xs" style={{ color: "var(--text-secondary)" }}>
            Paid but not applied: a newer plan replaced it, a plan that includes it was still billing, or the product was already paid ahead. Refund it in Razorpay.
          </p>
          <p className="mt-1 text-xs" style={{ color: "var(--text-muted)" }}>
            {b.razorpay_ref && (
              <>
                Payment id <span className="font-mono break-all select-all" style={{ color: "var(--text-primary)" }}>{b.razorpay_ref}</span>
                {" · "}
              </>
            )}
            {dateTimeIST(b.created_at, true)}
          </p>
        </div>
        <span className="shrink-0 text-sm font-semibold" style={{ color: "var(--warn)" }}>{inr(b.amount_paise)}</span>
      </div>
    </div>
  );
}

/** The shop's payments, newest first. `billing` null = still loading. */
export default function PaymentsCard({ billing, failed, onRetry }: { billing: BillingRecord[] | null; failed: boolean; onRetry: () => void }) {
  const owed = refundsOwed(billing);
  return (
    <Card className="space-y-3">
      <CardTitle aside={owed > 0 ? <StatusBadge tone="warn">{refundsOwedLabel(owed)}</StatusBadge> : undefined}>Payments</CardTitle>
      {failed ? (
        <LoadError text="Couldn't load payments." onRetry={onRetry} />
      ) : !billing ? (
        <Skeleton rows={2} />
      ) : billing.length === 0 ? (
        <p className="text-sm" style={{ color: "var(--text-muted)" }}>No payments yet.</p>
      ) : (
        <div className="space-y-2">
          {billing.map((b, i) => {
            if (isRefundOwed(b)) return <RefundOwedRow key={i} b={b} />;
            const { name, period } = rowLabel(b);
            return (
              <div
                key={i}
                className="flex items-center justify-between gap-3 rounded-xl px-4 py-2.5"
                style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border-soft)" }}
              >
                <div className="min-w-0">
                  <p className="text-sm font-medium" style={{ color: "var(--text-primary)" }}>
                    {name}{" "}
                    <span style={{ color: "var(--text-muted)" }}>· {BILLING_KIND[b.kind] ?? words(b.kind)}{period ? ` · ${period}` : ""}</span>
                  </p>
                  <p className="text-xs mt-0.5" style={{ color: "var(--text-muted)" }}>{dateTimeIST(b.created_at, true)}</p>
                </div>
                <span className="text-sm font-semibold shrink-0" style={{ color: b.amount_paise > 0 ? "var(--success)" : "var(--text-muted)" }}>
                  {b.amount_paise > 0 ? inr(b.amount_paise) : "—"}
                </span>
              </div>
            );
          })}
        </div>
      )}
    </Card>
  );
}
