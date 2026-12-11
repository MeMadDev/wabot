"use client";

import { useEffect, useState } from "react";
import Alert from "@/components/Alert";
import { useVertical } from "@/components/VerticalProvider";
import { api } from "@/lib/api";
import { whatsappPlan } from "@/lib/entitlements";
import { PET_SHOP_SKU } from "@/lib/products";
import { getPetTemplates, type PetFeatureState } from "@/lib/petApi";
import { PILOT_MAILTO } from "@/lib/pets";
import { dateIST, daysLeftIST } from "@/lib/pets/format";
import { SETUP_COPY } from "@/lib/pets/receipt";
import { TRIAL_COPY, trialBanner } from "@/lib/pets/trial";
import { TrialRequestSheet } from "./TrialRequestForm";
import { useTrialRequest } from "./useTrialRequest";
import { useConnectWhatsAppHref } from "@/lib/connectWhatsApp";

// What stands between a saved bill and a WhatsApp receipt (App. B §3.5 + Appendix A (e)):
// Setup mode, no number connected, the receipt template not approved, a blank shop name —
// most blocking first. (Live pet tools are themselves a live WhatsApp plan, so there is no
// "go live" step.) A running free trial adds its own line: until when, and a warning in the
// last days.
// - Counter bill (`compact`): the trial warning, then up to two banners.
// - Today (`today`, PET_CALM_UI_SPEC §1.8): one slot. The first setup banner wins it; with
//   none, a trial warning takes it. Every other trial line sits in Today's header, which
//   learns through `onSetupBanner` whether the slot is taken.

type Setup = { connected: boolean | null; receipt: PetFeatureState | null };

export type TrialLine = ReturnType<typeof trialBanner>;

/** The free-trial line while a trial runs, or null (no trial, or not known yet). */
export function usePetTrialLine(enabled = true): TrialLine | null {
  const { live, period, endsAt } = useVertical();
  // The shop's own live WhatsApp plan keeps replying after the trial; null = not known yet.
  const [ownWhatsApp, setOwnWhatsApp] = useState<boolean | null>(null);
  const onTrial = enabled && live && period === "trial";

  useEffect(() => {
    if (!onTrial) return;
    api
      .myProducts()
      .then((r) => setOwnWhatsApp(whatsappPlan(r.entitlements).via !== PET_SHOP_SKU))
      .catch(() => setOwnWhatsApp(false));
  }, [onTrial]);

  const daysLeft = onTrial ? daysLeftIST(endsAt) : null;
  if (daysLeft === null || ownWhatsApp === null) return null;
  return trialBanner(endsAt, daysLeft, ownWhatsApp);
}

export default function PetSetupBanners({
  shopNameMissing = false,
  compact = false,
  today,
}: {
  shopNameMissing?: boolean;
  compact?: boolean;
  /** Today only: the page's own trial line and a report of whether a setup banner holds the slot. */
  today?: { trial: TrialLine | null; onSetupBanner: (shown: boolean) => void };
}) {
  const { entitlement, live, refresh } = useVertical();
  const [setup, setSetup] = useState<Setup>({ connected: null, receipt: null });
  const [asking, setAsking] = useState(false);
  const connectHref = useConnectWhatsAppHref();
  const inSetup = entitlement === "test";
  // A Setup mode shop may still ask for the free trial (full banner only).
  const { request, loading: requestLoading, setRequest } = useTrialRequest(inSetup && !compact);
  const ownTrial = usePetTrialLine(!today);
  const t = today ? today.trial : ownTrial;

  useEffect(() => {
    if (!live) return;
    getPetTemplates()
      .then((t) => setSetup({ connected: t.connected, receipt: t.features.receipt ?? "not_submitted" }))
      .catch(() => {});
  }, [live]);

  const C = SETUP_COPY;
  const banners: React.ReactNode[] = [];

  // A trial line is a banner only in its last days; the calm line lives in Today's header.
  const trialWarn = t?.warn ? (
    <Alert key="trial" variant="warning" action={compact ? undefined : { label: TRIAL_COPY.talk, href: PILOT_MAILTO }}>
      {t.text}
    </Alert>
  ) : null;

  if (inSetup) {
    const open = request?.status === "open";
    banners.push(
      <Alert
        key="setup"
        variant="warning"
        title={compact ? undefined : C.setupTitle}
        action={compact || requestLoading || open ? undefined : { label: TRIAL_COPY.request, onClick: () => setAsking(true) }}
      >
        {compact ? C.setupShort : open ? `${C.setup} Request sent on ${dateIST(request?.created_at)}.` : C.setup}
      </Alert>,
    );
  } else if (live) {
    if (setup.connected === false) {
      banners.push(
        <Alert key="connect" variant="warning" title={C.connectTitle} action={{ label: "Connect WhatsApp", href: connectHref }}>
          {C.connect}
        </Alert>,
      );
    } else if (setup.connected && setup.receipt && setup.receipt !== "ready") {
      banners.push(
        setup.receipt === "waiting_for_approval" ? (
          <Alert key="tpl" variant="info" title={C.approvingTitle} action={{ label: "See status", href: C.settingsHref }}>
            {C.approving}
          </Alert>
        ) : setup.receipt === "rejected" ? (
          <Alert key="tpl" variant="warning" title={C.rejectedTitle} action={{ label: "Submit again", href: C.settingsHref }}>
            {C.rejected}
          </Alert>
        ) : (
          <Alert key="tpl" variant="warning" title={C.submitTitle} action={{ label: "Submit for approval", href: C.settingsHref }}>
            {C.submit}
          </Alert>
        ),
      );
    }
  }

  if (shopNameMissing) {
    banners.push(
      <Alert key="name" variant="warning" title={C.shopNameTitle} action={{ label: "Add shop name", href: "/settings" }}>
        {C.shopName}
      </Alert>,
    );
  }

  const hasSetup = banners.length > 0;
  const onSetupBanner = today?.onSetupBanner;
  useEffect(() => onSetupBanner?.(hasSetup), [onSetupBanner, hasSetup]);

  const shown = compact ? [trialWarn, ...banners.slice(0, 2)] : [hasSetup ? banners[0] : trialWarn];
  if (!shown.some(Boolean)) return null;
  return (
    <div className="space-y-3">
      {shown}
      {asking && (
        <TrialRequestSheet previous={request} onSent={setRequest} onAlreadyOn={refresh} onClose={() => setAsking(false)} />
      )}
    </div>
  );
}
