"use client";

import Link from "next/link";
import type { Bill } from "@/lib/petApi";
import { displayPhone, itemsLabel, moneyOrFree, PAYMENT_LABEL, timeIST } from "@/lib/pets/format";
import { ReceiptChip, ReceiptReason, SheetFrame } from "./ui";

// One bill, read-only: lines, total, payment, receipt state + reason (App. B §3.3).
// Every amount is the server's rupee string.
export default function BillSheet({ bill, onClose }: { bill: Bill; onClose: () => void }) {
  const voided = bill.status === "cancelled";
  return (
    <SheetFrame
      title={`Bill #${bill.number}`}
      onClose={onClose}
      footer={
        <Link
          href={`/orders?order=${encodeURIComponent(bill.id)}`}
          className="pet-btn-secondary flex h-12 w-full items-center justify-center rounded-full text-sm font-semibold"
        >
          Open in Orders
        </Link>
      }
    >
      <p className="pet-mono" style={{ color: "var(--text-muted)" }}>
        {timeIST(bill.created_at)} · {PAYMENT_LABEL[bill.payment] ?? bill.payment}
        {bill.payment === "due" ? " · unpaid" : ""}
      </p>
      <p className="mt-2 text-[15px] font-semibold" style={{ color: "var(--text-primary)" }}>
        {bill.customer_name || displayPhone(bill.customer_phone)}
      </p>
      {bill.customer_name && (
        <p className="text-sm" style={{ color: "var(--text-secondary)" }}>{displayPhone(bill.customer_phone)}</p>
      )}

      <ul className="mt-4 divide-y divide-(--border-soft) border-y border-(--border-soft)">
        {bill.items.map((it, i) => (
          <li key={i} className="flex items-start justify-between gap-3 py-2.5 text-sm">
            <div className="min-w-0">
              <p className="truncate font-medium" style={{ color: "var(--text-primary)" }}>{it.name}</p>
              <p className="pet-tabular text-xs" style={{ color: "var(--text-muted)" }}>
                {it.qty} × {moneyOrFree(it.unit_price_paise, it.unit_price)}
              </p>
            </div>
            <span className="pet-tabular shrink-0 font-semibold" style={{ color: "var(--text-primary)" }}>
              {moneyOrFree(it.line_total_paise, it.line_total)}
            </span>
          </li>
        ))}
      </ul>
      <div className="mt-3 flex items-baseline justify-between">
        <span className="text-sm" style={{ color: "var(--text-secondary)" }}>Total · {itemsLabel(bill.items)}</span>
        <span className={`pet-display pet-tabular text-2xl font-bold ${voided ? "line-through" : ""}`} style={{ color: "var(--text-primary)" }}>
          {moneyOrFree(bill.total_paise, bill.total)}
        </span>
      </div>

      <div className="mt-5 space-y-2 rounded-2xl p-4" style={{ backgroundColor: "var(--bg-app)" }}>
        <div className="flex items-center justify-between gap-2">
          <span className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>WhatsApp receipt</span>
          <ReceiptChip receipt={bill.receipt} billStatus={bill.status} />
        </div>
        <ReceiptReason receipt={bill.receipt} billStatus={bill.status} />
      </div>
    </SheetFrame>
  );
}
