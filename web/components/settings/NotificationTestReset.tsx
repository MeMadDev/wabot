"use client";

// Footer of the Notifications card: "Send a test notification" (10 s cooldown, the server's
// own line for every answer) and "Reset to defaults" (asked inline).

import { useEffect, useRef, useState } from "react";
import Spinner from "@/components/Spinner";
import { sendTestPing, type TestResult } from "@/components/pwa/pushClient";

const TEST_COOLDOWN_MS = 10_000;
const TONE = { success: "var(--success)", warn: "var(--warn)", danger: "var(--danger)" } as const;

export default function NotificationTestReset({
  canTest,
  onReset,
  onTested,
}: {
  canTest: boolean;
  onReset: () => Promise<void>;
  onTested: () => void;
}) {
  const [sending, setSending] = useState(false);
  const [cooldown, setCooldown] = useState(false);
  const [result, setResult] = useState<TestResult | null>(null);
  const [confirmReset, setConfirmReset] = useState(false);
  const [resetting, setResetting] = useState(false);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  useEffect(() => () => clearTimeout(timer.current), []);

  const test = async () => {
    setSending(true);
    setResult(null);
    const r = await sendTestPing();
    setSending(false);
    setResult(r);
    setCooldown(true);
    timer.current = setTimeout(() => setCooldown(false), TEST_COOLDOWN_MS);
    onTested();
  };

  return (
    <div className="space-y-3 pt-4" style={{ borderTop: "1px solid var(--border-soft)" }}>
      <div className="flex flex-wrap items-center justify-between gap-3">
        {canTest ? (
          <button type="button" className="btn btn-secondary sm:min-h-11 max-[389px]:w-full" onClick={test} disabled={sending || cooldown} aria-busy={sending}>
            {sending && <Spinner />}
            {sending ? "Sending…" : "Send a test notification"}
          </button>
        ) : (
          <span />
        )}
        {!confirmReset && (
          <button type="button" className="btn btn-ghost btn-sm min-h-11" onClick={() => setConfirmReset(true)}>
            Reset to defaults
          </button>
        )}
      </div>
      {result && (
        <p role="status" className="text-[13px]" style={{ color: TONE[result.tone] }}>{result.text}</p>
      )}
      {confirmReset && (
        <div className="flex flex-wrap items-center gap-2">
          <p className="mr-auto text-[13px]" style={{ color: "var(--text-secondary)" }}>Reset notification settings to the defaults?</p>
          <button type="button" className="btn btn-ghost btn-sm min-h-11" onClick={() => setConfirmReset(false)} disabled={resetting}>Cancel</button>
          <button
            type="button"
            className="btn btn-primary btn-sm min-h-11"
            disabled={resetting}
            aria-busy={resetting}
            onClick={async () => {
              setResetting(true);
              await onReset();
              setResetting(false);
              setConfirmReset(false);
            }}
          >
            {resetting ? "Resetting…" : "Reset"}
          </button>
        </div>
      )}
    </div>
  );
}
