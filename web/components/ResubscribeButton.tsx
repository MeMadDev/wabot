"use client";

import { useState } from "react";
import Alert from "@/components/Alert";
import { useVertical } from "@/components/VerticalProvider";
import { api, apiErrorText, type ResubscribeResult } from "@/lib/api";

// Staff turn WhatsApp messages back on for an opted-out customer, in the ACTIVE mode only
// (POST /api/customers/{phone}/resubscribe, optional audit `reason`). Mount it whatever
// the state: the button shows only while `optedOut`, and the result line stays after the
// parent refetches (onDone) and the person is no longer opted out.
const CONFIRM = "They'll get messages from this mode's number again.";
const REASON_LABEL = "Why? (optional)";
const REASON_PLACEHOLDER = "e.g. customer asked in person";
const REASON_MAX = 200;
const DONE = "Re-subscribed. They'll get messages from this mode's number again.";
const DONE_NOT_ON_LISTS = "Re-subscribed for this mode. They're not on broadcast lists until they opt in again.";
const STILL_OUT =
  "They're still opted out. Their earlier STOP covers another mode and couldn't be lifted here. Write to SmartSeller and we'll check.";

type Msg = { tone: "success" | "error" | "warning"; text: string };

function resultMsg(r: ResubscribeResult): Msg {
  if (r.opted_out) return { tone: "warning", text: STILL_OUT };
  return { tone: "success", text: r.legacy_split ? DONE_NOT_ON_LISTS : DONE };
}

export default function ResubscribeButton({
  phone,
  optedOut,
  onDone,
}: {
  phone: string;
  optedOut: boolean;
  onDone: (r: ResubscribeResult) => void;
}) {
  const { isPet } = useVertical();
  const [confirming, setConfirming] = useState(false);
  const [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<Msg | null>(null);

  if (!optedOut && !msg) return null;

  const secondary = isPet
    ? "pet-btn-secondary inline-flex h-11 items-center rounded-full px-4 text-sm font-semibold"
    : "inline-flex min-h-11 items-center rounded-xl px-4 text-sm font-semibold";
  const primary = isPet
    ? "pet-btn-primary inline-flex h-11 items-center rounded-full px-4 text-sm font-semibold"
    : "inline-flex min-h-11 items-center rounded-xl px-4 text-sm font-semibold text-white";
  const secondaryStyle = isPet ? undefined : { backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" };
  const primaryStyle = isPet ? undefined : { backgroundColor: "var(--brand)" };
  const inputStyle = { backgroundColor: "var(--bg-card)", border: "1px solid var(--border)", color: "var(--text-primary)" };

  const run = async () => {
    setBusy(true);
    setMsg(null);
    try {
      const r = await api.resubscribeCustomer(phone, reason);
      setConfirming(false);
      setReason("");
      setMsg(resultMsg(r));
      onDone(r);
    } catch (e) {
      setMsg({ tone: "error", text: apiErrorText(e) });
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="space-y-2">
      {optedOut && (confirming ? (
        <div className="space-y-3">
          <p className="text-sm" style={{ color: "var(--text-secondary)" }}>{CONFIRM}</p>
          <label className="block max-w-md">
            <span className="text-xs font-semibold" style={{ color: "var(--text-muted)" }}>{REASON_LABEL}</span>
            <input
              value={reason}
              onChange={(e) => setReason(e.target.value)}
              maxLength={REASON_MAX}
              placeholder={REASON_PLACEHOLDER}
              disabled={busy}
              className="mt-1 h-11 w-full rounded-xl px-3 text-sm focus:outline-none"
              style={inputStyle}
            />
          </label>
          <div className="flex flex-wrap gap-2">
            <button type="button" onClick={run} disabled={busy} aria-busy={busy} className={`${primary} disabled:opacity-60`} style={primaryStyle}>
              {busy ? "Re-subscribing…" : "Re-subscribe"}
            </button>
            <button type="button" onClick={() => setConfirming(false)} disabled={busy} className={secondary} style={secondaryStyle}>
              Cancel
            </button>
          </div>
        </div>
      ) : (
        <button type="button" onClick={() => { setMsg(null); setConfirming(true); }} className={secondary} style={secondaryStyle}>
          Re-subscribe
        </button>
      ))}
      {msg && <Alert variant={msg.tone} size="sm">{msg.text}</Alert>}
    </div>
  );
}
