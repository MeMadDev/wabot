"use client";

import { useEffect, useState } from "react";
import Alert from "@/components/Alert";
import { useVertical } from "@/components/VerticalProvider";
import { api } from "@/lib/api";
import { getPetTemplates, type PetFeatureState } from "@/lib/petApi";
import { SETUP_COPY } from "@/lib/pets/receipt";

// What stands between a saved bill and a WhatsApp receipt (App. B §3.5 + Appendix A (e)):
// trial mode, the WhatsApp plan not live, no number connected, the receipt template not
// approved, a blank shop name. At most the first two apply at once, most blocking first.

type Setup = { waPlanLive: boolean | null; connected: boolean | null; receipt: PetFeatureState | null };

export default function PetSetupBanners({ shopNameMissing = false, compact = false }: { shopNameMissing?: boolean; compact?: boolean }) {
  const { entitlement, live } = useVertical();
  const [setup, setSetup] = useState<Setup>({ waPlanLive: null, connected: null, receipt: null });

  useEffect(() => {
    if (!live) return;
    api
      .getWhatsAppUsage()
      .then((u) => setSetup((s) => ({ ...s, waPlanLive: !!u.live })))
      .catch(() => {});
    getPetTemplates()
      .then((t) => setSetup((s) => ({ ...s, connected: t.connected, receipt: t.features.receipt ?? "not_submitted" })))
      .catch(() => {});
  }, [live]);

  const C = SETUP_COPY;
  const banners: React.ReactNode[] = [];

  if (entitlement === "test") {
    banners.push(
      <Alert key="trial" variant="warning" title={compact ? undefined : C.trialTitle}>
        {compact ? C.trialShort : C.trial}
      </Alert>,
    );
  } else if (live) {
    if (setup.waPlanLive === false) {
      banners.push(
        <Alert key="golive" variant="warning" title={C.goLiveTitle} action={{ label: "Go live", href: "/billing" }}>
          {C.goLive}
        </Alert>,
      );
    }
    if (setup.connected === false) {
      banners.push(
        <Alert key="connect" variant="warning" title={C.connectTitle} action={{ label: "Connect WhatsApp", href: "/setup" }}>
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

  if (!banners.length) return null;
  return <div className="space-y-3">{banners.slice(0, 2)}</div>;
}
