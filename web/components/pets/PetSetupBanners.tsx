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
import { TRIAL_COPY, TRIAL_WARN_DAYS, trialBanner } from "@/lib/pets/trial";
import { TrialRequestSheet } from "./TrialRequestForm";
import { useTrialRequest } from "./useTrialRequest";
import { useConnectWhatsAppHref } from "@/lib/connectWhatsApp";

// What stands between a saved bill and a WhatsApp receipt (App. B §3.5 + Appendix A (e)):
// Setup mode, no number connected, the receipt template not approved, a blank shop name —
// at most the first two at once, most blocking first. (Live pet tools are themselves a
// live WhatsApp plan, so there is no "go live" step.) A running free trial adds its own
// line on top: until when, and a warning in the last days.

type Setup = { connected: boolean | null; receipt: PetFeatureState | null };

export default function PetSetupBanners({ shopNameMissing = false, compact = false }: { shopNameMissing?: boolean; compact?: boolean }) {
  const { entitlement, live, period, endsAt, refresh } = useVertical();
  const [setup, setSetup] = useState<Setup>({ connected: null, receipt: null });
  // The shop's own live WhatsApp plan keeps replying after the trial; null = not known yet.
  const [ownWhatsApp, setOwnWhatsApp] = useState<boolean | null>(null);
  const [asking, setAsking] = useState(false);
  const connectHref = useConnectWhatsAppHref();
  const onTrial = live && period === "trial";
  const inSetup = entitlement === "test";
  // A Setup mode shop may still ask for the free trial (full banner only).
  const { request, loading: requestLoading, setRequest } = useTrialRequest(inSetup && !compact);

  useEffect(() => {
    if (!live) return;
    getPetTemplates()
      .then((t) => setSetup({ connected: t.connected, receipt: t.features.receipt ?? "not_submitted" }))
      .catch(() => {});
  }, [live]);

  useEffect(() => {
    if (!onTrial) return;
    api
      .myProducts()
      .then((r) => setOwnWhatsApp(whatsappPlan(r.entitlements).via !== PET_SHOP_SKU))
      .catch(() => setOwnWhatsApp(false));
  }, [onTrial]);

  const C = SETUP_COPY;
  const banners: React.ReactNode[] = [];

  const daysLeft = onTrial ? daysLeftIST(endsAt) : null;
  let trial: React.ReactNode = null;
  if (daysLeft !== null && ownWhatsApp !== null && !(compact && daysLeft > TRIAL_WARN_DAYS)) {
    const t = trialBanner(endsAt, daysLeft, ownWhatsApp);
    trial = (
      <Alert variant={t.warn ? "warning" : "info"} action={t.warn && !compact ? { label: TRIAL_COPY.talk, href: PILOT_MAILTO } : undefined}>
        {t.text}
      </Alert>
    );
  }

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

  if (!banners.length && !trial) return null;
  return (
    <div className="space-y-3">
      {trial}
      {banners.slice(0, 2)}
      {asking && (
        <TrialRequestSheet previous={request} onSent={setRequest} onAlreadyOn={refresh} onClose={() => setAsking(false)} />
      )}
    </div>
  );
}
