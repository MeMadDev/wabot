"use client";

import { useState } from "react";
import { STATUS_TONE } from "@/components/StatusBadge";
import { CANCEL } from "@/lib/pets";
import { dateAfterDaysIST } from "@/lib/pets/format";

// Small controls shared by the admin Pet shop card: action buttons, an inline confirm and
// the trial-length form.

/** Mirrors trial.MinDays / trial.MaxDays (+ the two one-tap lengths). */
export const TRIAL_DAYS = { min: 1, max: 90, short: 15, month: 30 } as const;

export function ActionButton({
  label,
  busyLabel,
  onClick,
  disabled,
  busy,
  tone,
}: {
  label: string;
  busyLabel: string;
  onClick: () => void;
  disabled: boolean;
  busy: boolean;
  tone: "success" | "info" | "danger" | "brand";
}) {
  const style =
    tone === "danger"
      ? { backgroundColor: "var(--danger-soft)", color: "var(--danger)" }
      : tone === "brand"
        ? { backgroundColor: "var(--brand-soft)", color: "var(--text-primary)" }
        : { backgroundColor: STATUS_TONE[tone].bg, color: STATUS_TONE[tone].fg };
  return (
    <button
      type="button"
      onClick={onClick}
      disabled={disabled}
      aria-busy={busy}
      className="rounded-lg px-3 py-1.5 text-xs font-semibold transition-all disabled:opacity-40 disabled:cursor-not-allowed"
      style={style}
    >
      {busy ? busyLabel : label}
    </button>
  );
}

export function ConfirmRow({
  text,
  confirmLabel,
  onConfirm,
  onCancel,
  tone = "danger",
}: {
  text: string;
  confirmLabel: string;
  onConfirm: () => void;
  onCancel: () => void;
  /** "brand" for a reversible switch (nothing is lost); "danger" otherwise. */
  tone?: "danger" | "brand";
}) {
  const brand = tone === "brand";
  return (
    <div
      role="alertdialog"
      aria-label={confirmLabel}
      className="mt-2 flex flex-col sm:flex-row sm:items-center gap-2 rounded-lg px-3 py-2.5"
      style={
        brand
          ? { backgroundColor: "var(--brand-soft)", border: "1px solid var(--border)" }
          : { backgroundColor: "var(--danger-soft)", border: "1px solid var(--danger-border)" }
      }
    >
      <p className="text-xs flex-1" style={{ color: "var(--text-secondary)" }}>{text}</p>
      <div className="flex gap-2 shrink-0">
        <button
          type="button"
          onClick={onCancel}
          className="rounded-lg px-3 py-1.5 text-xs font-semibold"
          style={{ backgroundColor: "var(--bg-card)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
        >
          {CANCEL}
        </button>
        <button
          type="button"
          onClick={onConfirm}
          className="rounded-lg px-3 py-1.5 text-xs font-semibold text-white"
          style={{ backgroundColor: brand ? "var(--brand)" : "var(--danger)" }}
        >
          {confirmLabel}
        </button>
      </div>
    </div>
  );
}

/** Pick a trial length in days (1–90, counted from today) with the date it ends on.
 *  `currentDays` (days left on a running trial) warns when the new end date comes earlier. */
export function DaysForm({
  initial,
  currentDays,
  submitLabel,
  busy,
  onSubmit,
  onCancel,
}: {
  initial: number;
  currentDays?: number | null;
  submitLabel: string;
  busy: boolean;
  onSubmit: (days: number) => void;
  onCancel: () => void;
}) {
  const [raw, setRaw] = useState(String(initial));
  const days = /^\d{1,3}$/.test(raw) ? Number(raw) : NaN;
  const valid = days >= TRIAL_DAYS.min && days <= TRIAL_DAYS.max;
  const earlier = valid && currentDays != null && days < currentDays;
  return (
    <form
      className="mt-2 flex flex-col gap-2 rounded-lg px-3 py-2.5 sm:flex-row sm:items-center"
      style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      onSubmit={(e) => {
        e.preventDefault();
        if (valid && !busy) onSubmit(days);
      }}
    >
      <label className="flex items-center gap-2 text-xs" style={{ color: "var(--text-secondary)" }}>
        Ends in
        <input
          value={raw}
          onChange={(e) => setRaw(e.target.value.replace(/\D/g, "").slice(0, 3))}
          inputMode="numeric"
          autoFocus
          aria-label="Trial length in days"
          aria-invalid={!valid}
          className="w-14 rounded-lg px-2 py-1.5 text-center text-sm focus:outline-none"
          style={{ backgroundColor: "var(--bg-app)", color: "var(--text-primary)", border: `1px solid ${valid ? "var(--border)" : "var(--danger-border)"}` }}
        />
        days from today
      </label>
      <p className="flex-1 text-xs" role="status" style={{ color: !valid ? "var(--danger)" : earlier ? "var(--warn)" : "var(--text-secondary)" }}>
        {!valid
          ? `Pick ${TRIAL_DAYS.min} to ${TRIAL_DAYS.max} days.`
          : earlier
            ? `Ends ${dateAfterDaysIST(days)} — earlier than the current end date (${dateAfterDaysIST(currentDays!)}).`
            : `Ends ${dateAfterDaysIST(days)}`}
      </p>
      <div className="flex shrink-0 gap-2">
        <button
          type="button"
          onClick={onCancel}
          className="rounded-lg px-3 py-1.5 text-xs font-semibold"
          style={{ backgroundColor: "var(--bg-card)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
        >
          {CANCEL}
        </button>
        <button
          type="submit"
          disabled={!valid || busy}
          className="rounded-lg px-3 py-1.5 text-xs font-semibold disabled:cursor-not-allowed disabled:opacity-40"
          style={{ backgroundColor: STATUS_TONE.info.bg, color: STATUS_TONE.info.fg }}
        >
          {busy ? "Saving…" : submitLabel}
        </button>
      </div>
    </form>
  );
}
