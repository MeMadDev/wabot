"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import Link from "next/link";
import { useConnectWhatsAppHref } from "@/lib/connectWhatsApp";
import Alert from "@/components/Alert";
import type { ApiError } from "@/lib/api";
import { getPetTemplates, submitPetTemplates, type PetTemplate, type PetTemplates } from "@/lib/petApi";
import { CONNECT_WHATSAPP } from "@/lib/pets/receipt";
import { FEATURE, RECEIPTS_LABEL, receiptState } from "@/lib/pets/templates";
import { NETWORK_ERROR, PET_AUTO_ANCHOR, PILOT_STARTS } from "@/lib/pets";
import { PetCard, ToneChip } from "./ui";

// The messages SmartSeller sends for the shop (the pet template pack, `/api/pet/templates`):
// the counter-bill receipt (no approved receipt template = no receipts) with "Submit for
// WhatsApp approval", and the reminders, not submitted until reminders ship (founder,
// 2026-12-11). Lives on /broadcasts/templates#pet-auto; Settings shows a status line.

const REMINDERS_LABEL = "Reminder messages";

const PURPOSE_LABEL: Record<string, string> = {
  receipt: RECEIPTS_LABEL,
  refill_due: "Refill reminders",
  grooming_confirmed: "Grooming booking confirmations",
  grooming_day_before: "Grooming day-before reminders",
  grooming_due: "Grooming due reminders",
  care_due: "Vaccination & care reminders",
};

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

export default function PetAutoMessages({ live, scrollReady = true }: { live: boolean; scrollReady?: boolean }) {
  const [data, setData] = useState<PetTemplates | null>(null);
  const [loadErr, setLoadErr] = useState(false);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<ReturnType<typeof submitErrorCopy> | null>(null);
  const [result, setResult] = useState<PetTemplate[] | null>(null);
  const connectHref = useConnectWhatsAppHref();
  const scrolled = useRef(false);

  const load = useCallback(() => {
    setLoadErr(false);
    getPetTemplates()
      .then(setData)
      .catch(() => setLoadErr(true));
  }, []);
  useEffect(load, [load]);

  // Arriving from a deep link (#pet-auto): scroll once this card and everything above it has
  // rendered, so the jump does not land short while the samples are still loading.
  useEffect(() => {
    if (scrolled.current || !scrollReady || (!data && !loadErr)) return;
    if (window.location.hash !== `#${PET_AUTO_ANCHOR}`) return;
    scrolled.current = true;
    document.getElementById(PET_AUTO_ANCHOR)?.scrollIntoView({ block: "start" });
  }, [data, loadErr, scrollReady]);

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
  const receipt = receiptState(data);
  const rejected = data?.templates.find((t) => t.purpose === "receipt" && t.status === "rejected" && t.reject_reason);

  return (
    <section id={PET_AUTO_ANCHOR} className="scroll-mt-6 space-y-3" aria-labelledby="pet-auto-title">
      <div>
        <h2 id="pet-auto-title" className="text-base font-semibold" style={{ color: "var(--text-primary)" }}>Automatic messages</h2>
        <p className="mt-1 text-sm" style={{ color: "var(--text-muted)" }}>
          SmartSeller writes and sends these for your shop. You can&apos;t edit them; WhatsApp checks each one once before it can go out.
        </p>
      </div>

      <PetCard className="space-y-4 p-4 sm:p-5">
        {loadErr ? (
          <Alert variant="error" size="sm" action={{ label: "Try again", onClick: load }}>
            Couldn&apos;t load your message status.
          </Alert>
        ) : !data ? (
          <div className="space-y-2" aria-busy="true">
            <div className="skeleton-line h-12 w-full" />
            <div className="skeleton-line h-12 w-full" />
          </div>
        ) : (
          <>
            {!data.connected && (
              <Alert variant="warning" size="sm" action={{ label: CONNECT_WHATSAPP.label, href: connectHref }}>
                Connect your WhatsApp number to send receipts.
              </Alert>
            )}

            <div className="flex flex-wrap items-start justify-between gap-2">
              <div className="min-w-0">
                <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{RECEIPTS_LABEL}</p>
                <p className="mt-0.5 text-xs" style={{ color: "var(--text-muted)" }}>
                  Goes to the customer when you send a counter bill. Until it&apos;s approved, bills still save but no receipt is sent.
                </p>
                {rejected && (
                  <p className="mt-1 text-xs" style={{ color: "var(--danger)" }}>
                    WhatsApp said: {rejected.reject_reason!.toLowerCase().replace(/_/g, " ")}
                  </p>
                )}
              </div>
              <ToneChip tone={FEATURE[receipt].tone}>{FEATURE[receipt].label}</ToneChip>
            </div>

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
                  className="pet-btn-secondary min-h-11 w-full rounded-xl px-4 py-2.5 text-sm font-semibold sm:w-auto"
                >
                  {busy ? "Submitting…" : failures.some((f) => f.retryNow) ? "Try again" : receipt === "rejected" ? "Submit again for WhatsApp approval" : "Submit for WhatsApp approval"}
                </button>
                {!live ? (
                  <p className="text-xs" style={{ color: "var(--text-muted)" }}>{PILOT_STARTS}</p>
                ) : (
                  !data.connected && (
                    <p className="text-xs" style={{ color: "var(--text-muted)" }}>
                      Connect WhatsApp first.{" "}
                      <Link href={connectHref} className="inline-flex min-h-11 items-center font-semibold underline" style={{ color: "var(--link)" }}>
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

            <div className="flex flex-wrap items-start justify-between gap-2 border-t pt-4" style={{ borderColor: "var(--border-soft)" }}>
              <div className="min-w-0">
                <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{REMINDERS_LABEL}</p>
                <p className="mt-0.5 text-xs" style={{ color: "var(--text-muted)" }}>
                  Refills, grooming and vaccination. SmartSeller sends these for approval when reminders start.
                </p>
              </div>
              <ToneChip tone={FEATURE.not_available.tone}>{FEATURE.not_available.label}</ToneChip>
            </div>

            {!data.synced && data.connected && (
              <p className="text-xs" style={{ color: "var(--text-muted)" }}>Showing the last status we have. WhatsApp is checked at most once a minute.</p>
            )}
          </>
        )}
      </PetCard>
    </section>
  );
}
