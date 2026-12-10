"use client";

import { useState } from "react";
import type { ApiError } from "@/lib/api";
import { recordBillPayment, type Bill } from "@/lib/petApi";
import { CANCEL } from "@/lib/pets";
import { billPaymentLine, canRecordPayment, paidAtFor, PAYMENT_COPY as C, paymentErrorCopy, todayISTInput } from "@/lib/pets/payment";

// The payment state of one counter bill ("Due ₹X" / "Paid on … by UPI") and, for a due bill,
// "Record payment": Cash / UPI + the day (default today) → POST /bills/{id}/payment. The
// settled bill comes back from the server and replaces the one on screen (onPaid).
export default function PaymentPanel({ bill, onPaid }: { bill: Bill; onPaid: (b: Bill) => void }) {
  const [open, setOpen] = useState(false);
  const [method, setMethod] = useState<"cash" | "upi">("cash");
  const [day, setDay] = useState(todayISTInput());
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const line = billPaymentLine(bill);
  if (!line) return null;
  const minDay = todayISTInput(new Date(bill.created_at));

  const save = async () => {
    setBusy(true);
    setErr(null);
    try {
      const b = await recordBillPayment(bill.id, method, paidAtFor(day, bill.created_at));
      setOpen(false);
      onPaid(b);
    } catch (e) {
      setErr(paymentErrorCopy(e as ApiError));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div
      className="space-y-3 rounded-2xl p-4"
      style={{ backgroundColor: line.due ? "var(--warn-soft)" : "var(--bg-app)", border: line.due ? "1px solid var(--warn-border)" : undefined }}
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="pet-tabular text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{line.text}</span>
        {canRecordPayment(bill) && !open && (
          <button type="button" onClick={() => setOpen(true)} className="pet-btn-primary inline-flex h-11 items-center rounded-full px-4 text-sm font-semibold">
            {C.action}
          </button>
        )}
      </div>
      {open && (
        <div className="space-y-3">
          <p className="text-sm" style={{ color: "var(--text-secondary)" }}>{C.body}</p>
          <div>
            <p id={`pm-${bill.id}`} className="pet-mono" style={{ color: "var(--text-muted)" }}>{C.method}</p>
            <div className="pet-seg mt-1.5 grid grid-cols-2" role="radiogroup" aria-labelledby={`pm-${bill.id}`}>
              {(["cash", "upi"] as const).map((m) => (
                <button
                  key={m}
                  type="button"
                  role="radio"
                  aria-checked={method === m}
                  onClick={() => setMethod(m)}
                  className="h-11 rounded-full text-[15px] font-semibold"
                  style={{ color: method === m ? "var(--text-primary)" : "var(--text-secondary)" }}
                >
                  {m === "cash" ? "Cash" : "UPI"}
                </button>
              ))}
            </div>
          </div>
          <label className="block">
            <span className="pet-mono" style={{ color: "var(--text-muted)" }}>{C.date}</span>
            <input
              type="date"
              value={day}
              min={minDay}
              max={todayISTInput()}
              onChange={(e) => setDay(e.target.value)}
              className="mt-1.5 h-11 w-full rounded-xl px-3 text-[15px]"
              style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)", color: "var(--text-primary)" }}
            />
          </label>
          {err && (
            <p className="text-sm" role="alert" style={{ color: "var(--danger)" }}>{err}</p>
          )}
          <div className="flex gap-2">
            <button type="button" onClick={() => { setOpen(false); setErr(null); }} className="pet-btn-secondary h-11 rounded-full px-4 text-sm font-semibold">
              {CANCEL}
            </button>
            <button type="button" onClick={save} disabled={busy} aria-busy={busy} className="pet-btn-primary h-11 flex-1 rounded-full text-sm font-semibold">
              {busy ? C.saving : C.save}
            </button>
          </div>
        </div>
      )}
    </div>
  );
}
