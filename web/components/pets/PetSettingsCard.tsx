"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import Alert from "@/components/Alert";
import type { ApiError } from "@/lib/api";
import { getPetTemplates, getSendWindow, saveSendWindow, type PetTemplates, type SendWindow } from "@/lib/petApi";
import { ToneChip } from "./ui";
import { FEATURE, RECEIPTS_LABEL, receiptState } from "@/lib/pets/templates";
import { NETWORK_ERROR, PET_AUTO_HREF } from "@/lib/pets";

// Settings → pet shop (granted pet mode only): the receipt message's status with a link to
// Message templates (where it is submitted), and the reminders send window.

const DAYS = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];

function minuteLabel(m: number): string {
  const h = Math.floor(m / 60) % 24;
  const mm = m % 60;
  const ampm = h < 12 ? "am" : "pm";
  const h12 = h % 12 === 0 ? 12 : h % 12;
  return m === 1440 ? "Midnight" : `${h12}:${String(mm).padStart(2, "0")} ${ampm}`;
}

const SLOTS = Array.from({ length: 49 }, (_, i) => i * 30); // 00:00 … 24:00

/** A styled native select (the phone's own picker at the counter) with a token chevron. */
function Select({ label, value, onChange, children }: { label: string; value: string | number; onChange: (v: string) => void; children: React.ReactNode }) {
  return (
    <label className="space-y-1 text-xs font-semibold" style={{ color: "var(--text-secondary)" }}>
      <span>{label}</span>
      <span className="relative block">
        <select className="pet-input h-11 w-full appearance-none px-3 pr-9 text-sm" value={value} onChange={(e) => onChange(e.target.value)}>
          {children}
        </select>
        <svg className="pointer-events-none absolute right-3 top-1/2 h-4 w-4 -translate-y-1/2" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2} aria-hidden style={{ color: "var(--text-muted)" }}>
          <path strokeLinecap="round" strokeLinejoin="round" d="m6 9 6 6 6-6" />
        </svg>
      </span>
    </label>
  );
}

export default function PetSettingsCard() {
  return (
    <>
      <ReceiptsStatus />
      <SendWindowCard />
    </>
  );
}

function ReceiptsStatus() {
  const [data, setData] = useState<PetTemplates | null>(null);
  const [loadErr, setLoadErr] = useState(false);

  const load = useCallback(() => {
    setLoadErr(false);
    getPetTemplates()
      .then(setData)
      .catch(() => setLoadErr(true));
  }, []);
  useEffect(load, [load]);

  const receipt = receiptState(data);
  const toSubmit = receipt === "not_submitted" || receipt === "rejected";

  return (
    <section className="rounded-2xl p-5 space-y-3" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      <div>
        <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>WhatsApp receipts</h2>
        <p className="mt-1 text-xs" style={{ color: "var(--text-muted)" }}>
          WhatsApp checks your receipt message once before it can go out. Until it&apos;s approved, bills still save but no receipt is sent.
        </p>
      </div>
      {loadErr ? (
        <Alert variant="error" size="sm" action={{ label: "Try again", onClick: load }}>
          Couldn&apos;t load your message status.
        </Alert>
      ) : !data ? (
        <div className="skeleton-line h-10 w-full" aria-busy="true" />
      ) : (
        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{RECEIPTS_LABEL}</span>
          <ToneChip tone={FEATURE[receipt].tone}>{FEATURE[receipt].label}</ToneChip>
        </div>
      )}
      <Link href={PET_AUTO_HREF} className="inline-flex min-h-11 items-center text-sm font-semibold underline" style={{ color: "var(--link)" }}>
        {data && toSubmit ? "Submit on Message templates →" : "Message templates →"}
      </Link>
    </section>
  );
}

function SendWindowCard() {
  const [win, setWin] = useState<SendWindow | null>(null);
  const [saved, setSaved] = useState<SendWindow | null>(null);
  const [loadErr, setLoadErr] = useState(false);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  const load = useCallback(() => {
    setLoadErr(false);
    getSendWindow()
      .then((w) => {
        setWin(w);
        setSaved(w);
      })
      .catch(() => setLoadErr(true));
  }, []);
  useEffect(load, [load]);

  const dirty = !!win && !!saved && (win.open_minute !== saved.open_minute || win.close_minute !== saved.close_minute || (win.closed_day ?? null) !== (saved.closed_day ?? null));
  const invalid = !!win && win.open_minute >= win.close_minute;

  const save = async () => {
    if (!win || invalid) return;
    setBusy(true);
    setMsg(null);
    try {
      const w = await saveSendWindow({ open_minute: win.open_minute, close_minute: win.close_minute, closed_day: win.closed_day ?? null });
      setWin(w);
      setSaved(w);
      setMsg({ ok: true, text: "Saved." });
    } catch (e) {
      const x = e as ApiError;
      setMsg({ ok: false, text: x.status ? x.message : NETWORK_ERROR });
    } finally {
      setBusy(false);
    }
  };

  return (
    <section className="rounded-2xl p-5 space-y-4" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      <div>
        <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Reminder hours</h2>
        <p className="mt-1 text-xs" style={{ color: "var(--text-muted)" }}>
          Reminders wait for these hours (India time). Receipts go straight away — they answer a purchase that just happened.
        </p>
        <p className="mt-2 text-xs font-semibold" style={{ color: "var(--text-secondary)" }}>
          Reminder messages are coming soon. Set the hours now and they&apos;ll be used from the day reminders start.
        </p>
      </div>
      {loadErr ? (
        <Alert variant="error" size="sm" action={{ label: "Try again", onClick: load }}>
          Couldn&apos;t load your reminder hours.
        </Alert>
      ) : !win ? (
        <div className="skeleton-line h-11 w-full" aria-busy="true" />
      ) : (
        <>
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
            <Select label="From" value={win.open_minute} onChange={(v) => setWin({ ...win, open_minute: +v })}>
              {SLOTS.slice(0, -1).map((m) => (
                <option key={m} value={m}>{minuteLabel(m)}</option>
              ))}
            </Select>
            <Select label="Until" value={win.close_minute} onChange={(v) => setWin({ ...win, close_minute: +v })}>
              {SLOTS.slice(1).map((m) => (
                <option key={m} value={m}>{minuteLabel(m)}</option>
              ))}
            </Select>
            <Select label="Closed on" value={win.closed_day ?? ""} onChange={(v) => setWin({ ...win, closed_day: v === "" ? null : +v })}>
              <option value="">Open every day</option>
              {DAYS.map((d, i) => (
                <option key={d} value={i}>{d}</option>
              ))}
            </Select>
          </div>
          {invalid && <p className="text-xs" role="alert" style={{ color: "var(--danger)" }}>&quot;Until&quot; must be later than &quot;From&quot;.</p>}
          {msg && (
            <Alert variant={msg.ok ? "success" : "error"} size="sm">
              {msg.text}
            </Alert>
          )}
          <button
            type="button"
            onClick={save}
            disabled={busy || !dirty || invalid}
            className="pet-btn-secondary min-h-11 rounded-xl px-4 py-2.5 text-sm font-semibold"
          >
            {busy ? "Saving…" : "Save hours"}
          </button>
          {!dirty && !busy && <p className="text-xs" style={{ color: "var(--text-muted)" }}>Change a time to save.</p>}
        </>
      )}
    </section>
  );
}

export function PetBusinessNameHelp() {
  return (
    <p className="text-xs" style={{ color: "var(--text-muted)" }}>
      This name prints on WhatsApp receipts. Keep it to your shop name — links and phone numbers are removed.
    </p>
  );
}
