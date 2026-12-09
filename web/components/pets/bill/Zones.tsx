"use client";

import type { BillPayment } from "@/lib/petApi";
import type { ReceiptLanguage } from "@/lib/pets/bill";

// The bill's payment and receipt-language zones (App. B §4.6).

const PAYMENTS: { v: BillPayment; label: string }[] = [
  { v: "cash", label: "Cash" },
  { v: "upi", label: "UPI" },
  { v: "due", label: "Due" },
];

const LANGUAGE_LABEL: Record<ReceiptLanguage, string> = { en: "English", hinglish: "Hinglish" };

export function PaymentZone({ value, onChange }: { value: BillPayment; onChange: (p: BillPayment) => void }) {
  return (
    <div>
      <p id="pay-label" className="pet-mono" style={{ color: "var(--text-muted)" }}>Payment</p>
      <div className="pet-seg mt-1.5 grid grid-cols-3" role="radiogroup" aria-labelledby="pay-label">
        {PAYMENTS.map((p) => (
          <button
            key={p.v}
            type="button"
            role="radio"
            aria-checked={value === p.v}
            onClick={() => onChange(p.v)}
            className="h-12 rounded-full text-[15px] font-semibold"
            style={{ color: value === p.v ? "var(--text-primary)" : "var(--text-secondary)" }}
          >
            {p.label}
          </button>
        ))}
      </div>
      {value === "due" && <p className="mt-1.5 text-sm" style={{ color: "var(--text-muted)" }}>Saved as unpaid.</p>}
    </div>
  );
}

export function LanguageZone({ value, onChange }: { value: ReceiptLanguage; onChange: (l: ReceiptLanguage) => void }) {
  const other: ReceiptLanguage = value === "en" ? "hinglish" : "en";
  return (
    <p className="text-sm" style={{ color: "var(--text-secondary)" }}>
      Receipt in {LANGUAGE_LABEL[value]} ·{" "}
      <button
        type="button"
        className="inline-flex min-h-[44px] items-center font-semibold underline underline-offset-2"
        style={{ color: "var(--brand)" }}
        onClick={() => onChange(other)}
      >
        Change to {LANGUAGE_LABEL[other]}
      </button>
    </p>
  );
}
