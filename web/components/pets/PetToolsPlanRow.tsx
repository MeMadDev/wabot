"use client";

import { useState } from "react";
import Link from "next/link";
import { useVertical } from "@/components/VerticalProvider";
import { SUPPORT_EMAIL } from "@/lib/config";
import { PET_BILL, PET_PRICING_NOTE, PILOT_MAILTO } from "@/lib/pets";
import { dateIST } from "@/lib/pets/format";
import { petTrialStage, TRIAL_COPY, TRIAL_STAGE, type PetTrialStage } from "@/lib/pets/trial";
import { planDisplayName, PET_PLAN_ID, PET_SHOP_SKU } from "@/lib/products";
import { StatusPill } from "./StatusPill";
import { TrialRequestSheet } from "./TrialRequestForm";
import { useTrialRequest } from "./useTrialRequest";

// Billing in pet mode (PET_TRIAL_PLAN §8): SmartSeller Pets — its own product, one price
// that includes WhatsApp replies — where it stands for this shop, and the one next step.
// It is never bought here: the owner asks for a free trial, SmartSeller switches it on.

type Next = "request" | "more_time" | "talk" | { label: string; href: string } | null;
type Steps = { next: Next; also?: Next };

/** The next step(s) per stage; the words come from TRIAL_STAGE. */
const STEPS: Record<PetTrialStage, Steps> = {
  none: { next: "request" },
  requested: { next: null },
  more_time: { next: "talk" },
  trial: { next: { label: "New bill", href: PET_BILL } },
  active: { next: { label: "New bill", href: PET_BILL } },
  setup: { next: "request", also: { label: "Open Counter bill", href: PET_BILL } },
  trial_ended: { next: "more_time", also: "talk" },
  ended: { next: "talk" },
};

const PETS = planDisplayName(PET_SHOP_SKU);

/** Billing's read-only "WhatsApp replies" line per stage (pet mode sells no WhatsApp plan of
 *  its own): the pill (TRIAL_STAGE's label unless set here) and the one line under it. */
const WA_PILL: Partial<Record<PetTrialStage, string>> = {
  none: "Comes with your trial",
  trial: "Included",
  active: "Included",
  trial_ended: "Paused",
  ended: "Paused",
};
const WA_LINE: Record<PetTrialStage, (ends: string) => string> = {
  none: () => `WhatsApp replies come with ${PETS}. They start when your free trial is switched on. Test chat is free now.`,
  requested: () => "WhatsApp replies start when we switch on your free trial.",
  more_time: () => "WhatsApp replies are paused until we hear back on your request.",
  setup: () => TRIAL_COPY.messagesNotLive,
  trial: (ends) => TRIAL_COPY.whatsappIncluded(ends),
  active: () => TRIAL_COPY.whatsappIncludedActive,
  trial_ended: () => "WhatsApp replies stopped when your free trial ended. Your chats are saved.",
  ended: () => TRIAL_COPY.whatsappPaused(false),
};
const WA_NOTE = "No separate WhatsApp plan needed.";

function useStage() {
  const v = useVertical();
  const t = useTrialRequest();
  const stage = petTrialStage(v.entitlement, v.period, t.request);
  const copy = TRIAL_STAGE[stage];
  return {
    ...v,
    ...t,
    loading: v.loading || t.loading,
    stage,
    copy,
    line: copy.line({ ends: dateIST(v.endsAt), requested: dateIST(t.request?.created_at) }),
  };
}

const BUTTON = "inline-flex min-h-11 w-full items-center justify-center rounded-full px-6 text-sm font-semibold";

/** SmartSeller Pets as one compact line (Settings → Your products): name, where it stands,
 *  and a link to the full row on Billing. Same stage rule as the Billing row. */
export function PetPlanSummary() {
  const { loading, copy } = useStage();
  return (
    <div className="flex items-center justify-between gap-3 rounded-xl px-4 py-3" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border-soft)" }}>
      <div className="min-w-0">
        <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{planDisplayName(PET_SHOP_SKU)}</p>
        <p className="text-xs" style={{ color: "var(--text-muted)" }}>{TRIAL_COPY.planSub}</p>
      </div>
      {loading ? (
        <span className="skeleton-line h-4 w-20 shrink-0" aria-hidden="true" />
      ) : (
        <span className="shrink-0">
          <StatusPill status={copy.status} label={copy.label} />
        </span>
      )}
    </div>
  );
}

/** `whatsappRow`: show where WhatsApp replies stand (Billing, when the shop holds no WhatsApp plan). */
export default function PetToolsPlanRow({ whatsappRow = false }: { whatsappRow?: boolean }) {
  const { loading, refresh, request, setRequest, stage, copy, line, endsAt } = useStage();
  const [asking, setAsking] = useState(false);
  const row = STEPS[stage];

  const step = (next: Next, primary: boolean) => {
    if (!next) return null;
    const cls = `${primary ? "pet-btn-primary" : "pet-btn-secondary"} ${BUTTON}`;
    if (next === "request" || next === "more_time") {
      return (
        <button type="button" onClick={() => setAsking(true)} className={cls}>
          {next === "request" ? TRIAL_COPY.request : TRIAL_COPY.askMoreTime}
        </button>
      );
    }
    if (next === "talk") {
      return (
        <div>
          <a href={PILOT_MAILTO} className={`pet-btn-secondary ${BUTTON}`}>
            {TRIAL_COPY.talk}
          </a>
          {/* mailto does nothing on a desktop without a mail app — the address, as text. */}
          <p className="mt-2 text-center text-xs" style={{ color: "var(--text-muted)" }}>
            Or email {SUPPORT_EMAIL}
          </p>
        </div>
      );
    }
    return (
      <Link href={next.href} className={cls}>
        {next.label}
      </Link>
    );
  };

  return (
    <section
      id={PET_PLAN_ID}
      className="scroll-mt-20 rounded-2xl p-5 sm:p-6 lg:scroll-mt-4"
      style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      aria-labelledby="pet-tools-plan"
      aria-busy={loading}
    >
      <div className="flex flex-wrap items-start justify-between gap-x-3 gap-y-1">
        <h3 id="pet-tools-plan" className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>
          {planDisplayName(PET_SHOP_SKU)}
        </h3>
        {loading ? <span className="skeleton-line h-4 w-20" aria-hidden="true" /> : <StatusPill status={copy.status} label={copy.label} />}
      </div>
      <p className="mt-1 text-sm" style={{ color: "var(--text-muted)" }}>
        {TRIAL_COPY.planSub}
      </p>
      {loading ? (
        <div className="mt-4 space-y-2" aria-hidden="true">
          <div className="skeleton-line h-4 w-full" />
          <div className="skeleton-line h-11 w-full" />
        </div>
      ) : (
        <>
          <p className="mt-4 text-sm leading-relaxed" style={{ color: "var(--text-secondary)" }}>
            {line}
          </p>
          {whatsappRow && (
            <div className="mt-4 pt-4" style={{ borderTop: "1px solid var(--border-soft)" }} aria-label="WhatsApp replies">
              <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
                <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>WhatsApp replies</p>
                <StatusPill status={copy.status} label={WA_PILL[stage] ?? copy.label} />
              </div>
              <p className="mt-1 text-sm" style={{ color: "var(--text-secondary)" }}>{WA_LINE[stage](dateIST(endsAt))}</p>
              <p className="mt-1 text-xs" style={{ color: "var(--text-muted)" }}>{WA_NOTE}</p>
            </div>
          )}
          {(row.next || row.also) && (
            <div className="space-y-3 pt-5">
              {step(row.next, row.next === "request" || row.next === "more_time")}
              {step(row.also ?? null, false)}
            </div>
          )}
        </>
      )}
      <p className="mt-4 text-xs" style={{ color: "var(--text-muted)" }}>
        {PET_PRICING_NOTE}
      </p>
      {asking && (
        <TrialRequestSheet
          previous={request}
          moreTime={stage === "trial_ended"}
          onSent={setRequest}
          onAlreadyOn={refresh}
          onClose={() => setAsking(false)}
        />
      )}
    </section>
  );
}
