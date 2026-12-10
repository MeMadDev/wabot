"use client";

import { useState } from "react";
import Alert from "@/components/Alert";
import ResubscribeButton from "@/components/ResubscribeButton";
import { useConnectWhatsAppHref, useLinkAction, useWhatsAppConnected } from "@/lib/connectWhatsApp";
import type { ApiError } from "@/lib/api";
import { askPetConsent, setPetConsent, type PetCustomer, type RemindersConsent } from "@/lib/petApi";
import { displayPhone } from "@/lib/pets/format";
import { canAsk, canNoteCounterYes, CONSENT_COPY, consentResult, consentStatusLine, stoppedByCustomer, type ConsentResult } from "@/lib/pets/consent";
import { IconBell, IconLockSmall } from "../PetIcons";
import { PetCard, SheetFrame } from "../ui";

// Reminders consent card (App. B §5.2): the status line by source, Ask on WhatsApp,
// "They said yes at the counter" and "Turn off reminders", every result mapped in
// lib/pets/consent.ts. Ask and counter-yes follow canAsk / canNoteCounterYes — the same
// rule as the counter bill: none when the customer stopped reminders themselves (ruling 7)
// or opted out of WhatsApp.

type Confirm = "counter_yes" | "turn_off" | null;

export default function ConsentCard({
  customer,
  onReminders,
  onChanged,
  onToast,
}: {
  customer: PetCustomer;
  onReminders: (r: RemindersConsent) => void;
  /** Consent changed (or turned out to be locked): refetch the customer + their messages. */
  onChanged: () => void;
  onToast: (text: string) => void;
}) {
  const [asking, setAsking] = useState(false);
  const [askedToday, setAskedToday] = useState(false);
  /** WhatsApp refused today's question (slot used): Ask is off until tomorrow. */
  const [askClosed, setAskClosed] = useState(false);
  const [saving, setSaving] = useState(false);
  const [result, setResult] = useState<ConsentResult | null>(null);
  const [confirm, setConfirm] = useState<Confirm>(null);
  /** After outside_window the counter yes is the way forward: first, and primary. */
  const [counterFirst, setCounterFirst] = useState(false);

  const r = customer.reminders;
  const line = consentStatusLine(customer);
  const optedOut = customer.whatsapp_opted_out;
  const locked = stoppedByCustomer(r) && !optedOut;
  const granted = r?.status === "granted";
  const who = customer.name || displayPhone(customer.phone);
  const waConnected = useWhatsAppConnected();
  const connectHref = useConnectWhatsAppHref();
  const linkAction = useLinkAction();
  // No number connected: Ask can't send, so it shows disabled with the reason up front.
  const noNumber = waConnected === false;
  const askable = canAsk(customer);
  const counterYesOk = canNoteCounterYes(customer);

  const ask = async () => {
    if (asking || askedToday || askClosed) return;
    setAsking(true);
    setResult(null);
    try {
      await askPetConsent(customer.id);
      setResult(consentResult(null));
      setAskedToday(true);
    } catch (e) {
      const res = consentResult(e as ApiError);
      // Rate-limited: the disabled button says it ("Already asked today"); no alert too.
      if (res.rateLimited) setAskedToday(true);
      else setResult(res);
      if (res.askClosed) setAskClosed(true);
      if (res.revealCounter) setCounterFirst(true);
    } finally {
      setAsking(false);
    }
  };

  const put = async (status: "granted" | "revoked") => {
    setSaving(true);
    setResult(null);
    try {
      const res = await setPetConsent(customer.id, status);
      onReminders(res.reminders);
      setConfirm(null);
      setCounterFirst(false);
      onToast(status === "granted" ? CONSENT_COPY.counterYesDone : CONSENT_COPY.turnedOff(res.cancelled));
      onChanged();
    } catch (e) {
      const err = e as ApiError;
      setConfirm(null);
      setResult(consentResult(err));
      // They stopped reminders in the meantime: show their real state.
      if (err.code === "consent_locked") onChanged();
    } finally {
      setSaving(false);
    }
  };

  const askBtn = askable && (
    <button
      type="button"
      onClick={ask}
      disabled={asking || askedToday || askClosed || noNumber}
      title={noNumber ? CONSENT_COPY.askNeedsNumber : undefined}
      aria-busy={asking}
      className="pet-btn-secondary inline-flex h-11 items-center gap-2 rounded-full px-4 text-sm font-semibold"
    >
      {asking && <span className="h-4 w-4 animate-spin rounded-full border-2 border-current border-t-transparent" aria-hidden />}
      {asking ? CONSENT_COPY.asking : askedToday ? CONSENT_COPY.askedToday : askClosed ? CONSENT_COPY.askTomorrow : CONSENT_COPY.ask}
    </button>
  );
  const counterYesBtn = counterYesOk && (
    <button
      type="button"
      onClick={() => setConfirm("counter_yes")}
      className={`${counterFirst ? "pet-btn-primary" : "pet-btn-secondary"} inline-flex h-11 items-center rounded-full px-4 text-sm font-semibold`}
    >
      {CONSENT_COPY.counterYes}
    </button>
  );

  return (
    <PetCard className="p-5" aria-labelledby="consent-h">
      <div className="flex items-center gap-2">
        <IconBell className="h-4 w-4" />
        <h2 id="consent-h" className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>{CONSENT_COPY.title}</h2>
      </div>
      <p className="mt-2 flex items-start gap-2 text-[15px] font-semibold" style={{ color: line.on ? "var(--success)" : "var(--text-primary)" }}>
        <span className="mt-1.5 h-2 w-2 shrink-0 rounded-full" style={{ backgroundColor: line.on ? "var(--live-green)" : "var(--text-muted)" }} aria-hidden />
        {line.text}
      </p>
      <p className="mt-1 text-sm" style={{ color: "var(--text-muted)" }}>{CONSENT_COPY.help}</p>
      <p className="mt-2 rounded-xl px-3 py-2 text-sm" role="note" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)" }}>
        {CONSENT_COPY.comingSoon}
      </p>
      {askable && noNumber && (
        <Alert variant="warning" size="sm" className="mt-3" action={{ label: "Connect WhatsApp", href: connectHref }}>
          {CONSENT_COPY.askNeedsNumber}
        </Alert>
      )}

      {optedOut && (
        <p className="mt-3 rounded-xl px-3 py-2 text-sm" role="note" style={{ backgroundColor: "var(--danger-soft)", border: "1px solid var(--danger-border)", color: "var(--text-primary)" }}>
          {CONSENT_COPY.waOut}
        </p>
      )}
      {/* Staff turn WhatsApp back on for Pets mode only; reminders consent is unchanged. */}
      <div className="mt-3 empty:hidden">
        <ResubscribeButton phone={customer.phone} optedOut={optedOut} onDone={onChanged} />
      </div>
      {locked && (
        <p className="mt-3 flex items-start gap-2 text-sm" style={{ color: "var(--text-secondary)" }}>
          <IconLockSmall className="mt-0.5 h-4 w-4 shrink-0" />
          {CONSENT_COPY.locked}
        </p>
      )}

      {result && (
        <Alert variant={result.tone} size="sm" className="mt-3" action={result.action ? linkAction(result.action) : undefined}>
          {result.text}
        </Alert>
      )}

      {(askable || counterYesOk || granted) && (
        <div className="mt-4 flex flex-wrap gap-2">
          {counterFirst ? (
            <>
              {counterYesBtn}
              {askBtn}
            </>
          ) : (
            <>
              {askBtn}
              {counterYesBtn}
            </>
          )}
          {granted && (
            <button
              type="button"
              onClick={() => setConfirm("turn_off")}
              className="pet-btn-secondary inline-flex h-11 items-center rounded-full px-4 text-sm font-semibold"
              style={{ color: "var(--danger)" }}
            >
              {CONSENT_COPY.turnOff}
            </button>
          )}
        </div>
      )}

      {confirm && (
        <SheetFrame
          title={confirm === "counter_yes" ? CONSENT_COPY.counterYesTitle : CONSENT_COPY.turnOffTitle}
          onClose={() => !saving && setConfirm(null)}
          footer={
            <div className="flex gap-3">
              <button type="button" onClick={() => setConfirm(null)} disabled={saving} className="pet-btn-secondary h-12 flex-1 rounded-full text-sm font-semibold">
                {CONSENT_COPY.cancel}
              </button>
              <button
                type="button"
                onClick={() => put(confirm === "counter_yes" ? "granted" : "revoked")}
                disabled={saving}
                className="pet-btn-primary h-12 flex-1 rounded-full text-sm font-semibold"
              >
                {saving ? "Saving…" : confirm === "counter_yes" ? CONSENT_COPY.counterYesConfirm : CONSENT_COPY.turnOffConfirm}
              </button>
            </div>
          }
        >
          <p className="pt-1 text-[15px]" style={{ color: "var(--text-secondary)" }}>
            {confirm === "counter_yes" ? CONSENT_COPY.counterYesBody(who) : CONSENT_COPY.turnOffBody(who)}
          </p>
        </SheetFrame>
      )}
    </PetCard>
  );
}
