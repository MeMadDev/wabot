"use client";

import type { BillingRecord } from "@/lib/api";
import { planDisplayName } from "@/lib/products";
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
};
const BILLING_PERIOD: Record<string, string> = { trial: "free trial", monthly: "monthly", quarterly: "3 months", yearly: "yearly" };

const words = (code: string) => {
  const s = code.replace(/_/g, " ").trim();
  return s.charAt(0).toUpperCase() + s.slice(1);
};

/** The shop's payments, newest first. `billing` null = still loading. */
export default function PaymentsCard({ billing, failed, onRetry }: { billing: BillingRecord[] | null; failed: boolean; onRetry: () => void }) {
  return (
    <Card className="space-y-3">
      <CardTitle>Payments</CardTitle>
      {failed ? (
        <LoadError text="Couldn't load payments." onRetry={onRetry} />
      ) : !billing ? (
        <Skeleton rows={2} />
      ) : billing.length === 0 ? (
        <p className="text-sm" style={{ color: "var(--text-muted)" }}>No payments yet.</p>
      ) : (
        <div className="space-y-2">
          {billing.map((b, i) => (
            <div
              key={i}
              className="flex items-center justify-between gap-3 rounded-xl px-4 py-2.5"
              style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border-soft)" }}
            >
              <div className="min-w-0">
                <p className="text-sm font-medium" style={{ color: "var(--text-primary)" }}>
                  {b.sku === "message_pack" ? "Message pack" : planDisplayName(b.sku)}{" "}
                  <span style={{ color: "var(--text-muted)" }}>· {BILLING_KIND[b.kind] ?? words(b.kind)}{b.period ? ` · ${BILLING_PERIOD[b.period] ?? b.period.replace(/_/g, " ")}` : ""}</span>
                </p>
                <p className="text-xs mt-0.5" style={{ color: "var(--text-muted)" }}>{dateTimeIST(b.created_at, true)}</p>
              </div>
              <span className="text-sm font-semibold shrink-0" style={{ color: b.amount_paise > 0 ? "var(--success)" : "var(--text-muted)" }}>
                {b.amount_paise > 0 ? `₹${Math.round(b.amount_paise / 100).toLocaleString("en-IN")}` : "—"}
              </span>
            </div>
          ))}
        </div>
      )}
    </Card>
  );
}
