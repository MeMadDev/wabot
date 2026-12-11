"use client";

import { useEffect, useRef, useState } from "react";
import type { Bill } from "@/lib/petApi";
import { receiptProgressLine, receiptReason, TOAST_COPY, tooLateCopy, ZERO_TOTAL } from "@/lib/pets/receipt";
import { FREE } from "@/lib/pets/format";
import { isTyping } from "@/lib/dom";
import { IconCheck, IconUndo, IconX } from "../PetIcons";
import { ReasonAction, ReceiptChip } from "../ui";

// The toast after Send (App. B §4.7 steps 2–4): "Bill #… saved · ₹…", an 8 s Undo with a
// countdown ring, then the receipt state as `bill` updates (useBillSend polls it). Sent
// hides after 4 s; anything that didn't go out stays until dismissed (or until the next
// bill starts once it has settled — useBillSend.clearSettledToast).

const UNDO_MAX_MS = 8_000;
const SERVER_MARGIN_MS = 2_000;
const SENT_HIDE_MS = 4_000;
const UNDONE_HIDE_MS = 6_000;
const RING_R = 16;
const RING_LEN = 2 * Math.PI * RING_R;

/** undone_restored = the bill went back into the (empty) form to fix and resend. */
export type UndoResult = "undone" | "undone_restored" | "too_late" | "error";

type Phase = "undo" | "undoing" | "undone" | "too_late" | "tracking";

/** Milliseconds from now until the server's undo_until.
 *  Why server-relative: the phone's clock can be minutes off, and an Undo shown past the
 *  server's window would fail (409). A fresh bill is measured with the server's OWN
 *  timestamps (undo_until − created_at), starting when the response arrived — that is
 *  skew-free. A replay (an old bill returned again) can only use the phone's clock. */
export function msToUndoUntil(bill: Bill, replayed: boolean): number {
  const until = Date.parse(bill.undo_until);
  if (isNaN(until)) return 0;
  const ms = replayed ? until - Date.now() : until - Date.parse(bill.created_at);
  return isNaN(ms) ? 0 : ms;
}

/** The visible Undo: at most 8 s, and always 2 s inside the server's window. */
export function undoWindowMs(bill: Bill, replayed: boolean): number {
  return Math.max(0, Math.min(UNDO_MAX_MS, msToUndoUntil(bill, replayed) - SERVER_MARGIN_MS));
}

export default function BillToast({
  bill,
  replayed,
  consentNote,
  compact,
  onUndo,
  onDismiss,
  onFocusPhone,
}: {
  bill: Bill;
  replayed: boolean;
  consentNote?: string | null;
  /** Below 768: one-line title, one-line status. */
  compact: boolean;
  onUndo: () => Promise<UndoResult>;
  onDismiss: () => void;
  onFocusPhone?: () => void;
}) {
  const [windowMs] = useState(() => undoWindowMs(bill, replayed));
  const [deadline] = useState(() => Date.now() + windowMs);
  const [phase, setPhase] = useState<Phase>(windowMs > 0 && bill.status !== "cancelled" ? "undo" : "tracking");
  const [undoErr, setUndoErr] = useState(false);
  const [restored, setRestored] = useState(false);
  const onDismissRef = useRef(onDismiss);
  useEffect(() => {
    onDismissRef.current = onDismiss;
  });

  // The Undo window (an absolute deadline, so a failed Undo never extends it).
  useEffect(() => {
    if (phase !== "undo") return;
    const t = window.setTimeout(() => setPhase((p) => (p === "undo" ? "tracking" : p)), Math.max(0, deadline - Date.now()));
    return () => window.clearTimeout(t);
  }, [phase, deadline]);

  // Sent → out of the way after 4 s. Undone → after 6 s.
  // A free bill has no receipt on purpose: nothing to wait for, so it steps aside too.
  const nothingToWait = bill.receipt?.status === "sent" || bill.receipt?.reason === ZERO_TOTAL;
  useEffect(() => {
    if (!(phase === "tracking" && nothingToWait) && phase !== "undone") return;
    const t = window.setTimeout(() => onDismissRef.current(), phase === "undone" ? UNDONE_HIDE_MS : SENT_HIDE_MS);
    return () => window.clearTimeout(t);
  }, [phase, nothingToWait]);

  const undo = async () => {
    if (phase !== "undo") return;
    setPhase("undoing");
    setUndoErr(false);
    const r = await onUndo();
    if (r === "undone" || r === "undone_restored") {
      setRestored(r === "undone_restored");
      setPhase("undone");
    } else if (r === "too_late") setPhase("too_late");
    else {
      // Network: nothing known. Offer Undo again while the window lasts.
      setUndoErr(true);
      setPhase("undo");
    }
  };

  // U = Undo (not while typing).
  useEffect(() => {
    if (phase !== "undo") return;
    const onKey = (e: KeyboardEvent) => {
      if ((e.key === "u" || e.key === "U") && !e.metaKey && !e.ctrlKey && !e.altKey && !isTyping(e.target)) {
        e.preventDefault();
        undo();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  });

  const undone = phase === "undone";
  // The reason (and its fix link) shows from the start — a not-queued receipt is
  // already known during the Undo window.
  const reason = undone || phase === "too_late" ? null : receiptReason(bill.receipt, bill.status);
  const line2 = undone
    ? restored
      ? TOAST_COPY.undoneRestored
      : TOAST_COPY.undone
    : phase === "too_late"
      ? tooLateCopy(bill.receipt)
      : reason
        ? reason.copy
        : receiptProgressLine(bill.receipt);

  const free = bill.total_paise === 0;
  const title = undone ? (
    <>Bill #{bill.number} undone</>
  ) : free ? (
    compact ? <>#{bill.number} · {FREE} bill saved</> : <>{FREE} bill #{bill.number} saved</>
  ) : compact ? (
    <>
      #{bill.number} · <span className="pet-tabular">{bill.total}</span> saved
    </>
  ) : (
    <>
      Bill #{bill.number} saved · <span className="pet-tabular">{bill.total}</span>
    </>
  );

  return (
    <div
      role="status"
      aria-live="polite"
      className={`pet-toast-in pet-shadow-card rounded-2xl ${compact ? "px-3 py-2.5" : "p-4"}`}
      style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
    >
      <div className={`flex ${compact ? "items-center gap-2.5" : "items-start gap-3"}`}>
        <span
          className={`grid shrink-0 place-items-center rounded-full ${compact ? "h-6 w-6" : "mt-0.5 h-7 w-7"}`}
          style={undone ? { backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)" } : { backgroundColor: "var(--success-soft)", color: "var(--success)" }}
          aria-hidden
        >
          {undone ? <IconUndo className="h-4 w-4" /> : <IconCheck className="h-4 w-4" />}
        </span>
        <div className="min-w-0 flex-1">
          <p className={`font-semibold ${compact ? "truncate text-sm" : "text-[15px]"}`} style={{ color: "var(--text-primary)" }}>{title}</p>
          {replayed && !undone && !compact && <p className="text-sm" style={{ color: "var(--text-secondary)" }}>{TOAST_COPY.replayed}</p>}
          <p className={`text-sm ${compact ? "line-clamp-1" : "mt-0.5"}`} style={{ color: "var(--text-secondary)" }} title={compact ? line2 : undefined}>
            {compact && replayed && !undone ? `${TOAST_COPY.replayed} ` : ""}
            {line2}
          </p>
          {consentNote && !undone && !compact && <p className="mt-0.5 text-sm" style={{ color: "var(--text-secondary)" }}>{consentNote}</p>}
          {undoErr && phase === "undo" && (
            <p className="mt-0.5 text-sm" role="alert" style={{ color: "var(--danger)" }}>{TOAST_COPY.undoNetwork}</p>
          )}
          {reason && (
            <div className={compact ? "-my-2" : ""}>
              <ReasonAction reason={reason} onFocusPhone={onFocusPhone} />
            </div>
          )}
          {phase === "tracking" && !reason && !compact && (
            <div className="mt-2">
              <ReceiptChip receipt={bill.receipt} billStatus={bill.status} />
            </div>
          )}
        </div>

        {phase === "undo" || phase === "undoing" ? (
          <button
            type="button"
            onClick={undo}
            disabled={phase === "undoing"}
            className={`relative grid h-11 shrink-0 place-items-center rounded-full text-sm font-semibold ${compact ? "px-2.5" : "min-w-[72px] px-3"}`}
            style={{ color: "var(--text-primary)", border: "1px solid var(--border)" }}
          >
            <span className="flex items-center gap-1.5">
              <svg width="20" height="20" viewBox="0 0 40 40" aria-hidden className="-rotate-90">
                <circle cx="20" cy="20" r={RING_R} fill="none" stroke="var(--border)" strokeWidth="5" />
                <circle
                  className="pet-ring"
                  cx="20"
                  cy="20"
                  r={RING_R}
                  fill="none"
                  stroke="currentColor"
                  strokeWidth="5"
                  strokeDasharray={RING_LEN}
                  style={{ ["--ring-len" as string]: `${RING_LEN}`, ["--ring-ms" as string]: `${windowMs}ms` }}
                />
              </svg>
              {phase === "undoing" ? "Undoing…" : "Undo"}
            </span>
          </button>
        ) : (
          <button
            type="button"
            onClick={onDismiss}
            aria-label="Dismiss"
            className={`-mr-2 grid h-11 w-11 shrink-0 place-items-center rounded-full transition-colors hover:bg-(--bg-hover) ${compact ? "" : "-mt-2"}`}
            style={{ color: "var(--text-muted)" }}
          >
            <IconX className="h-4 w-4" />
          </button>
        )}
      </div>
    </div>
  );
}
