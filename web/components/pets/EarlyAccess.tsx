"use client";

import { useState } from "react";
import Link from "next/link";
import { useVertical } from "@/components/VerticalProvider";
import { botHref, usePrimaryBot } from "@/lib/connectWhatsApp";
import { SETUP_HREF } from "@/lib/config";
import { PILOT_MAILTO } from "@/lib/pets";
import { dateIST } from "@/lib/pets/format";
import { petTrialStage, TRIAL_COPY, TRIAL_STAGE } from "@/lib/pets/trial";
import TrialRequestForm from "./TrialRequestForm";
import { CARD_STYLE } from "./ui";
import { useTrialRequest } from "./useTrialRequest";

// What a pet workspace sees on every pet tool screen until SmartSeller switches the tools
// on (PET_TRIAL_PLAN §4 + §8): ask for the free trial, "request sent", or "trial ended"
// with a way to ask for more time. The owner asks; an admin grants. No prices, no dates
// promised.

const SECONDARY = "pet-btn-secondary inline-flex h-11 items-center justify-center rounded-full px-6 text-sm font-semibold";
const PRIMARY = "pet-btn-primary inline-flex h-11 items-center justify-center rounded-full px-6 text-sm font-semibold";

export default function EarlyAccess() {
  const { entitlement, period, endsAt, refresh } = useVertical();
  const { request, loading, setRequest } = useTrialRequest();
  const [asking, setAsking] = useState(false);
  // With a bot: "Open WhatsApp" (its overview). Without one: "Set up WhatsApp" (the wizard).
  const botId = usePrimaryBot()?.id ?? null;

  const stage = petTrialStage(entitlement, period, request);
  const C = TRIAL_COPY;
  const requested = dateIST(request?.created_at);
  const ends = dateIST(endsAt);
  const line = TRIAL_STAGE[stage].line({ ends, requested });
  const head =
    stage === "requested"
      ? { title: C.open.title, body: `${line} ${C.open.after}` }
      : stage === "more_time"
        ? { title: C.moreTime.title, body: line }
        : stage === "trial_ended"
          ? { title: C.ended.title(ends), body: C.ended.body }
          : stage === "ended"
            ? C.paused
            : C.none;
  const eyebrow = stage === "none" ? TRIAL_STAGE.trial.label : TRIAL_STAGE[stage].label;

  const whatsappLink = (primary: boolean) => (
    <Link href={botId ? botHref(botId) : SETUP_HREF} className={primary ? PRIMARY : SECONDARY}>
      {botId ? "Open WhatsApp" : "Set up WhatsApp"}
    </Link>
  );
  const talk = (
    <a href={PILOT_MAILTO} className={SECONDARY}>
      {C.talk}
    </a>
  );
  const form = (
    <div className="mt-6 max-w-xl">
      <TrialRequestForm
        previous={request}
        onSent={(r) => {
          setRequest(r);
          setAsking(false);
        }}
        onAlreadyOn={refresh}
        submitLabel={stage === "trial_ended" ? C.askMoreTime : C.request}
        onCancel={stage === "trial_ended" ? () => setAsking(false) : undefined}
      />
    </div>
  );

  return (
    <section className="p-6 sm:p-8" style={CARD_STYLE} aria-busy={loading}>
      {loading ? (
        <div className="space-y-3" aria-label="Loading">
          <div className="skeleton-line h-4 w-28" />
          <div className="skeleton-line h-8 w-64 max-w-full" />
          <div className="skeleton-line h-16 w-full max-w-xl" />
        </div>
      ) : (
        <>
          <p className="pet-mono" style={{ color: "var(--text-muted)" }}>{eyebrow}</p>
          <h1 className="mt-2 text-2xl font-bold sm:text-[28px] lg:text-[32px]" style={{ color: "var(--text-primary)" }}>
            {head.title}
          </h1>
          <p className="mt-3 max-w-xl text-[15px] leading-relaxed" style={{ color: "var(--text-secondary)" }}>
            {head.body}
          </p>

          {stage === "none" && form}
          {(stage === "requested" || stage === "more_time") && <div className="mt-6 flex flex-col gap-3 sm:flex-row">{whatsappLink(true)}</div>}
          {stage === "trial_ended" &&
            (asking ? (
              form
            ) : (
              <div className="mt-6 flex flex-col gap-3 sm:flex-row">
                <button type="button" onClick={() => setAsking(true)} className={PRIMARY}>
                  {C.askMoreTime}
                </button>
                {talk}
              </div>
            ))}
          {stage === "ended" && (
            <div className="mt-6 flex flex-col gap-3 sm:flex-row">
              {whatsappLink(true)}
              {talk}
            </div>
          )}
        </>
      )}
    </section>
  );
}
