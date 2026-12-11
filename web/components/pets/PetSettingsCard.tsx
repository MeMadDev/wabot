"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useConnectWhatsAppHref } from "@/lib/connectWhatsApp";
import Alert from "@/components/Alert";
import type { ApiError } from "@/lib/api";
import {
  getPetTemplates,
  getSendWindow,
  saveSendWindow,
  submitPetTemplates,
  type PetFeatureState,
  type PetTemplate,
  type PetTemplates,
  type SendWindow,
} from "@/lib/petApi";
import { ToneChip } from "./ui";
import { CONNECT_WHATSAPP, type ReceiptTone } from "@/lib/pets/receipt";
import { NETWORK_ERROR, PILOT_STARTS } from "@/lib/pets";

// Settings → pet shop (granted pet mode only; App. A (e) "load-bearing"): the WhatsApp
// message pack (no approved receipt template = no receipts) with "Submit for WhatsApp
// approval", and the reminders send window.

const FEATURE: Record<PetFeatureState, { label: string; tone: ReceiptTone }> = {
  ready: { label: "Ready", tone: "success" },
  waiting_for_approval: { label: "Waiting for WhatsApp approval", tone: "neutral" },
  rejected: { label: "Not approved", tone: "danger" },
  not_submitted: { label: "Not submitted", tone: "warn" },
  not_available: { label: "Coming later", tone: "neutral" },
};

const PURPOSE_LABEL: Record<string, string> = {
  receipt: "Counter bill receipts",
  refill_due: "Refill reminders",
  grooming_confirmed: "Grooming booking confirmations",
  grooming_day_before: "Grooming day-before reminders",
  grooming_due: "Grooming due reminders",
  care_due: "Vaccination & care reminders",
};
/** Reminder purposes: "not_available" until their slice ships — one "Coming later" row, never submitted. */
const LATER_PURPOSES = ["refill_due", "grooming_confirmed", "grooming_day_before", "grooming_due", "care_due"];

/** The server's per-template submit errors are fixed lines (PET_API "POST /templates/submit"). */
const META_UNREACHABLE = "couldn't reach whatsapp";

/** One per-template failure → owner copy. Meta unreachable has no cooldown ("try again
 *  now"); "didn't accept" / "submitted recently" wait 10 minutes. */
function templateFailure(t: PetTemplate): { text: string; retryNow: boolean } {
  const what = PURPOSE_LABEL[t.purpose] ?? "a message";
  const e = (t.error ?? "").toLowerCase();
  if (e.startsWith(META_UNREACHABLE)) return { text: "Couldn't reach WhatsApp. Try again now.", retryNow: true };
  if (e.startsWith("submitted recently")) return { text: `'${what}' was submitted a moment ago. Try again in a few minutes.`, retryNow: false };
  return { text: `WhatsApp didn't accept '${what}'. Try again later.`, retryNow: false };
}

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

function submitErrorCopy(e: ApiError): { text: string; connect?: boolean } {
  switch (e.code) {
    case "pet_shop_not_live":
      return { text: PILOT_STARTS };
    case "whatsapp_not_connected":
      return { text: "Connect your WhatsApp number first.", connect: true };
    case "unavailable":
      return { text: "Not available right now. Please try again later." };
    default:
      return { text: e.status ? e.message : NETWORK_ERROR };
  }
}

export default function PetSettingsCard({ live }: { live: boolean }) {
  return (
    <>
      <ReceiptsPack live={live} />
      <SendWindowCard />
    </>
  );
}

function ReceiptsPack({ live }: { live: boolean }) {
  const [data, setData] = useState<PetTemplates | null>(null);
  const [loadErr, setLoadErr] = useState(false);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<ReturnType<typeof submitErrorCopy> | null>(null);
  const connectHref = useConnectWhatsAppHref();
  const [result, setResult] = useState<PetTemplate[] | null>(null);

  const load = useCallback(() => {
    setLoadErr(false);
    getPetTemplates()
      .then(setData)
      .catch(() => setLoadErr(true));
  }, []);
  useEffect(load, [load]);

  // Arriving from a "Turn on receipts" link (/settings#pet-receipts): scroll once it renders.
  useEffect(() => {
    if (data && window.location.hash === "#pet-receipts") document.getElementById("pet-receipts")?.scrollIntoView({ block: "start" });
  }, [data]);

  const toSubmit = (data?.templates ?? []).filter((t) => t.purpose === "receipt" && (t.status === "not_submitted" || t.status === "rejected")).length;

  const submit = async () => {
    setBusy(true);
    setErr(null);
    setResult(null);
    try {
      const r = await submitPetTemplates(["en", "hinglish"]);
      setResult(r.templates);
      load();
    } catch (e) {
      setErr(submitErrorCopy(e as ApiError));
    } finally {
      setBusy(false);
    }
  };

  const failures = (result ?? []).filter((t) => t.error).map(templateFailure);
  // One line per distinct message ("Couldn't reach WhatsApp" for several reads once).
  const failureLines = [...new Set(failures.map((f) => f.text))];
  const receipt = data?.features.receipt;
  const laterStates = LATER_PURPOSES.map((k) => (data?.features as Record<string, PetFeatureState | undefined> | undefined)?.[k] ?? "not_available");
  const laterReady = laterStates.filter((x) => x === "ready").length;
  const laterWaiting = laterStates.filter((x) => x === "waiting_for_approval").length;

  return (
    <section id="pet-receipts" className="scroll-mt-6 rounded-2xl p-5 space-y-4" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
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
        <div className="space-y-2" aria-busy="true">
          <div className="skeleton-line h-10 w-full" />
          <div className="skeleton-line h-10 w-full" />
        </div>
      ) : (
        <>
          {!data.connected && (
            <Alert variant="warning" size="sm" action={{ label: "Connect WhatsApp", href: connectHref }}>
              Connect your WhatsApp number to send receipts.
            </Alert>
          )}
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl px-3 py-2.5" style={{ border: "1px solid var(--border)" }}>
            <span className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>
              {PURPOSE_LABEL.receipt}
              {(() => {
                const rej = data.templates.find((t) => t.purpose === "receipt" && t.status === "rejected" && t.reject_reason);
                return rej ? (
                  <span className="block text-xs font-normal" style={{ color: "var(--text-muted)" }}>
                    WhatsApp said: {rej.reject_reason!.toLowerCase().replace(/_/g, " ")}
                  </span>
                ) : null;
              })()}
            </span>
            <ToneChip tone={FEATURE[receipt ?? "not_submitted"].tone}>{FEATURE[receipt ?? "not_submitted"].label}</ToneChip>
          </div>
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl px-3 py-2.5" style={{ border: "1px solid var(--border-soft)" }}>
            <span className="text-sm" style={{ color: "var(--text-secondary)" }}>
              Reminder messages
              <span className="block text-xs" style={{ color: "var(--text-muted)" }}>
                Refills, grooming and vaccination
                {laterReady ? ` · ${laterReady} ready` : ""}
                {laterWaiting ? ` · ${laterWaiting} waiting for WhatsApp` : ""}
              </span>
            </span>
            <ToneChip tone={FEATURE.not_available.tone}>{FEATURE.not_available.label}</ToneChip>
          </div>
          {!data.synced && data.connected && (
            <p className="text-xs" style={{ color: "var(--text-muted)" }}>Showing the last status we have — WhatsApp is checked at most once a minute.</p>
          )}

          {err && (
            <Alert variant="error" size="sm" action={err.connect ? { label: CONNECT_WHATSAPP.label, href: connectHref } : undefined}>
              {err.text}
            </Alert>
          )}
          {result && failures.length === 0 && (
            <Alert variant="success" size="sm">Sent to WhatsApp for approval. It usually takes a few minutes to a day.</Alert>
          )}
          {failureLines.length > 0 && (
            <Alert variant="warning" size="sm">
              {failureLines.map((t) => (
                <span key={t} className="block">{t}</span>
              ))}
            </Alert>
          )}

          {toSubmit > 0 ? (
            <div className="space-y-2">
              <button
                type="button"
                onClick={submit}
                disabled={busy || !data.connected || !live}
                className="min-h-11 rounded-xl px-4 py-2.5 text-sm font-semibold text-white transition-all disabled:opacity-50 hover:opacity-90"
                style={{ backgroundColor: "var(--brand)" }}
              >
                {busy ? "Submitting…" : failures.some((f) => f.retryNow) ? "Try again" : receipt === "rejected" ? "Submit again for WhatsApp approval" : "Submit for WhatsApp approval"}
              </button>
              {!live ? (
                <p className="text-xs" style={{ color: "var(--text-muted)" }}>{PILOT_STARTS}</p>
              ) : (
                !data.connected && (
                  <p className="text-xs" style={{ color: "var(--text-muted)" }}>
                    Connect WhatsApp first.{" "}
                    <Link href={connectHref} className="inline-flex min-h-11 items-center font-semibold underline" style={{ color: "var(--brand)" }}>
                      {CONNECT_WHATSAPP.label}
                    </Link>
                  </p>
                )
              )}
            </div>
          ) : (
            receipt !== "ready" && (
              <p className="text-xs" style={{ color: "var(--text-muted)" }}>Everything is with WhatsApp. We&apos;ll use the receipt as soon as it&apos;s approved.</p>
            )
          )}
        </>
      )}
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
            className="min-h-11 rounded-xl px-4 py-2.5 text-sm font-semibold text-white transition-all disabled:opacity-50 hover:opacity-90"
            style={{ backgroundColor: "var(--brand)" }}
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
