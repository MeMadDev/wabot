"use client";

import type { SendPhase } from "./useBillSend";
import { IconSend } from "../PetIcons";

// The bill's total + Send (App. B §4.2 bottom bar / the ticket panel's foot): the hint
// for what's missing, the server error after a rejected bill, the "to 98200 12345"
// read-back, and the locked "Try again" state when the outcome is unknown.

export default function SendBar({
  phase,
  totalText,
  totalMuted = false,
  itemsText,
  readBack,
  hint,
  error,
  compact,
  onSend,
  onRetry,
  onEdit,
}: {
  phase: SendPhase;
  totalText: string;
  /** Nothing on the bill yet: the "—" reads muted. */
  totalMuted?: boolean;
  itemsText: string;
  readBack: string | null;
  /** What still blocks Send (null = ready). */
  hint: string | null;
  error: string | null;
  /** Phones: one-line hint. */
  compact: boolean;
  onSend: () => void;
  onRetry: () => void;
  onEdit: () => void;
}) {
  if (phase === "unknown") {
    return (
      <div className="space-y-2">
        <p className="text-sm font-semibold" role="alert" style={{ color: "var(--text-primary)" }}>
          Couldn&apos;t reach SmartSeller. Your bill is safe to retry.
        </p>
        <div className="flex gap-2">
          <button type="button" onClick={onEdit} className="pet-btn-secondary h-[52px] rounded-full px-4 text-sm font-semibold">
            Edit bill
          </button>
          <button type="button" onClick={onRetry} className="pet-btn-primary h-[52px] flex-1 rounded-full text-[15px] font-semibold">
            Try again
          </button>
        </div>
      </div>
    );
  }

  const line = error ?? (phase === "edit" ? hint : null);
  return (
    <div className="space-y-2">
      {line && (
        <p
          className={`text-sm ${compact ? "truncate" : ""}`}
          role={error ? "alert" : undefined}
          title={compact ? line : undefined}
          style={{ color: error ? "var(--danger)" : "var(--text-muted)" }}
        >
          {line}
        </p>
      )}
      <div className="flex items-center gap-3">
        <div className="min-w-0 shrink-0">
          <p className="pet-mono" style={{ color: "var(--text-muted)" }}>Total</p>
          <p className="pet-display pet-tabular text-2xl font-bold leading-tight md:text-[32px]" style={{ color: totalMuted ? "var(--text-muted)" : "var(--text-primary)" }}>{totalText}</p>
          <p className="text-xs" style={{ color: "var(--text-muted)" }}>{itemsText}</p>
        </div>
        <button
          type="button"
          onClick={onSend}
          disabled={!!hint}
          aria-busy={phase === "sending"}
          className="pet-btn-primary flex min-h-[52px] min-w-0 flex-1 flex-col items-center justify-center rounded-full px-4 py-1.5"
        >
          {phase === "sending" ? (
            <span className="inline-flex items-center gap-2 text-[15px] font-semibold">
              <span className="h-4 w-4 animate-spin rounded-full border-2 border-current border-t-transparent" aria-hidden />
              Saving…
            </span>
          ) : (
            <>
              <span className="inline-flex items-center gap-2 text-[15px] font-semibold">
                Send bill
                <IconSend className="h-4 w-4" />
              </span>
              {readBack && <span className="pet-tabular max-w-full truncate text-xs font-medium opacity-90">{readBack}</span>}
            </>
          )}
        </button>
      </div>
    </div>
  );
}
