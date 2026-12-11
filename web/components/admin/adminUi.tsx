"use client";

import { useEffect, useRef, useState } from "react";
import { STATUS_TONE } from "@/components/StatusBadge";
import { CANCEL } from "@/lib/pets";
import { dateAfterDaysIST } from "@/lib/pets/format";

// Small pieces shared by the admin screens: cards, status and error lines, action buttons,
// an inline confirm and the trial-length form. Buttons are 44 px tall below `sm` (touch),
// 32 px from `sm` up (density).

/** Tap-target classes for every admin action button. */
export const ADMIN_BUTTON = "inline-flex min-h-11 items-center justify-center rounded-lg px-3 text-xs font-semibold sm:min-h-8";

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
      className={`${ADMIN_BUTTON} transition-all disabled:opacity-40 disabled:cursor-not-allowed`}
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
  const cancelRef = useRef<HTMLButtonElement>(null);
  const cancel = useRef(onCancel);
  useEffect(() => {
    cancel.current = onCancel;
  });
  // Focus lands on Cancel (the safe choice) once; Esc cancels from anywhere on the page.
  useEffect(() => {
    cancelRef.current?.focus();
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") cancel.current();
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, []);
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
          ref={cancelRef}
          type="button"
          onClick={onCancel}
          className={ADMIN_BUTTON}
          style={{ backgroundColor: "var(--bg-card)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
        >
          {CANCEL}
        </button>
        <button
          type="button"
          onClick={onConfirm}
          className={`${ADMIN_BUTTON} text-white`}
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
          className={ADMIN_BUTTON}
          style={{ backgroundColor: "var(--bg-card)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
        >
          {CANCEL}
        </button>
        <button
          type="submit"
          disabled={!valid || busy}
          className={`${ADMIN_BUTTON} disabled:cursor-not-allowed disabled:opacity-40`}
          style={{ backgroundColor: STATUS_TONE.info.bg, color: STATUS_TONE.info.fg }}
        >
          {busy ? "Saving…" : submitLabel}
        </button>
      </div>
    </form>
  );
}

/** Text inputs, selects and textareas on the admin cards. */
export const ADMIN_INPUT_STYLE = { backgroundColor: "var(--bg-app)", color: "var(--text-primary)", border: "1px solid var(--border)" };

/** The result line after an admin action. */
export type Msg = { ok: boolean; text: string };

export function Card({ children, className = "" }: { children: React.ReactNode; className?: string }) {
  return (
    <section className={`rounded-2xl p-5 ${className}`} style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      {children}
    </section>
  );
}

export function CardTitle({ children, aside }: { children: React.ReactNode; aside?: React.ReactNode }) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
      <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{children}</h2>
      {aside}
    </div>
  );
}

export function StatusLine({ msg }: { msg: Msg | null }) {
  if (!msg) return null;
  return (
    <p role="status" className="text-xs font-medium" style={{ color: msg.ok ? "var(--success)" : "var(--danger)" }}>
      {msg.text}
    </p>
  );
}

export function LoadError({ text, onRetry }: { text: string; onRetry: () => void }) {
  return (
    <div
      role="alert"
      className="flex flex-wrap items-center justify-between gap-3 rounded-xl px-4 py-3"
      style={{ backgroundColor: "var(--danger-soft)", border: "1px solid var(--danger-border)" }}
    >
      <p className="text-sm" style={{ color: "var(--text-secondary)" }}>{text}</p>
      <button type="button" onClick={onRetry} className={ADMIN_BUTTON} style={{ backgroundColor: "var(--bg-card)", color: "var(--text-primary)", border: "1px solid var(--border)" }}>
        Try again
      </button>
    </div>
  );
}

export function Skeleton({ rows = 3 }: { rows?: number }) {
  return (
    <div className="space-y-2" aria-busy="true">
      {Array.from({ length: rows }, (_, i) => (
        <div key={i} className="h-10 rounded-xl animate-pulse" style={{ backgroundColor: "var(--bg-hover)" }} />
      ))}
    </div>
  );
}

export function CopyId({ id }: { id: string }) {
  const [copied, setCopied] = useState(false);
  return (
    <button
      type="button"
      onClick={() => {
        void navigator.clipboard?.writeText(id).then(() => {
          setCopied(true);
          setTimeout(() => setCopied(false), 1500);
        });
      }}
      title={copied ? "Copied" : `Copy ID (${id})`}
      aria-label={copied ? "ID copied" : "Copy ID"}
      className="inline-flex h-11 w-11 shrink-0 items-center justify-center rounded-lg sm:h-8 sm:w-8"
      style={{ color: copied ? "var(--success)" : "var(--text-muted)", border: "1px solid var(--border)" }}
    >
      <svg className="h-4 w-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" aria-hidden>
        {copied ? <path d="M5 12.5 10 17.5 19 7.5" /> : <><rect x="9" y="9" width="11" height="11" rx="2" /><path d="M5 15V5a2 2 0 0 1 2-2h10" /></>}
      </svg>
    </button>
  );
}
