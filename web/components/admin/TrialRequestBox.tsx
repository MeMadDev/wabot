"use client";

import type { TrialRequest } from "@/lib/petApi";
import { dateIST, displayPhone } from "@/lib/pets/format";
import { ActionButton } from "./petAdminUi";

// An open SmartSeller Pets trial request on the admin Pet shop card: who asked, their
// answers, and Start / Decline.
export default function TrialRequestBox({
  request,
  startButtons,
  trialRunning,
  declining,
  disabled,
  onDecline,
}: {
  request: TrialRequest;
  /** The start-trial buttons, or null when a trial or a paid plan is already on. */
  startButtons: React.ReactNode;
  trialRunning: boolean;
  declining: boolean;
  disabled: boolean;
  onDecline: () => void;
}) {
  return (
    <div className="rounded-xl px-4 py-3" style={{ backgroundColor: "var(--warn-soft)", border: "1px solid var(--warn-border)" }}>
      <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>
        Trial requested {dateIST(request.created_at)}
      </p>
      <p className="mt-0.5 text-xs break-words" style={{ color: "var(--text-secondary)" }}>
        {request.shop_name}, {request.city} · {displayPhone(request.whatsapp_phone)}
      </p>
      {request.note && (
        <p className="mt-1 text-xs break-words whitespace-pre-wrap" style={{ color: "var(--text-secondary)" }}>
          &ldquo;{request.note}&rdquo;
        </p>
      )}
      <div className="mt-3 flex flex-wrap items-center gap-2">
        {startButtons}
        <ActionButton label="Decline" busyLabel="Declining…" tone="danger" busy={declining} disabled={disabled} onClick={onDecline} />
      </div>
      {trialRunning && (
        <p className="mt-2 text-xs" style={{ color: "var(--text-secondary)" }}>
          A trial is already running — use Extend… below to move its end date, or decline the request.
        </p>
      )}
    </div>
  );
}
