"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { useVertical } from "@/components/VerticalProvider";
import { PET_PLAN_HREF, PET_PLAN_ID, PET_SHOP_SKU, PRODUCT_MAP, planDisplayName, type ProductSku } from "@/lib/products";
import { PILOT_MAILTO } from "@/lib/pets";
import { dateIST } from "@/lib/pets/format";
import { petTrialStage, TRIAL_COPY, TRIAL_STAGE, type PetTrialStage } from "@/lib/pets/trial";
import { useTrialRequest } from "@/components/pets/useTrialRequest";

// Listens for the global "smartseller:paywall" event (dispatched by api.ts on a 402
// from a go-live endpoint) and shows an upgrade modal that deep-links to /billing.
// In pet mode nothing is bought there: SmartSeller Pets includes WhatsApp replies and
// starts with a free trial the owner asks for, so the modal leads to the Pets row.
type PaywallDetail = { product?: string; upgradeUrl?: string; message?: string };

/** The layer of the app-wide modals (this one and MessageLimitModal): above the full-screen
 *  phone views (PhoneOverlay, z-100) and the chat's photo viewer (z-110), where a send can
 *  hit a 402. A full literal so Tailwind generates it. */
export const GLOBAL_MODAL_LAYER = "z-[120]";

const PETS = planDisplayName(PET_SHOP_SKU);
const SEE_PETS = `See ${PETS}`;

type PetStep = { body: string; cta: string; mail?: boolean };

/** Pet mode's wording and button by where the shop stands with SmartSeller Pets. The button
 *  opens the Pets row on Billing (which holds the matching next step), or writes to us. */
function petPaywall(stage: PetTrialStage, dates: { ends: string; requested: string }): PetStep {
  switch (stage) {
    case "none":
    case "setup":
      return { body: TRIAL_COPY.subscriptionNone.sub, cta: TRIAL_COPY.request };
    case "trial_ended":
      return { body: "Your free trial has ended, so WhatsApp replies are paused. Your bills and customers are saved.", cta: TRIAL_COPY.askMoreTime };
    case "ended":
      return { body: TRIAL_COPY.whatsappPaused(false), cta: TRIAL_COPY.talk, mail: true };
    case "trial":
    case "active":
      // Pets is on, so a 402 here is not about the plan: nothing to buy, we check it.
      return { body: "Something stopped this message. Talk to us and we'll check.", cta: TRIAL_COPY.talk, mail: true };
    default:
      return { body: TRIAL_STAGE[stage].line(dates), cta: SEE_PETS };
  }
}

/** The pet-mode modal. Mounted only while open, so the trial request is read only then. */
function PetPaywall({ onClose }: { onClose: () => void }) {
  const router = useRouter();
  const { entitlement, period, endsAt } = useVertical();
  const trial = useTrialRequest();
  // Until the request is read the stage is unknown: a neutral way to the Pets row.
  const step: PetStep = trial.loading
    ? { body: TRIAL_COPY.planSub, cta: SEE_PETS }
    : petPaywall(petTrialStage(entitlement, period, trial.request), {
        ends: dateIST(endsAt),
        requested: dateIST(trial.request?.created_at),
      });
  const goToPets = () => {
    onClose();
    // Already on Billing: the page won't re-read the hash, so bring the row into view here.
    const row = window.location.pathname === "/billing" ? document.getElementById(PET_PLAN_ID) : null;
    if (row) row.scrollIntoView({ behavior: "smooth", block: "start" });
    else router.push(PET_PLAN_HREF);
  };
  return (
    <PaywallFrame
      icon="🐾"
      title={`WhatsApp replies come with ${PETS}`}
      body={step.body}
      cta={step.cta}
      href={step.mail ? PILOT_MAILTO : undefined}
      onGo={step.mail ? onClose : goToPets}
      onClose={onClose}
    />
  );
}

export default function PaywallModal() {
  const router = useRouter();
  const { isPet } = useVertical();
  const [detail, setDetail] = useState<PaywallDetail | null>(null);

  useEffect(() => {
    const handler = (e: Event) => setDetail((e as CustomEvent<PaywallDetail>).detail ?? {});
    window.addEventListener("smartseller:paywall", handler);
    return () => window.removeEventListener("smartseller:paywall", handler);
  }, []);

  if (!detail) return null;

  const close = () => setDetail(null);
  if (isPet) return <PetPaywall onClose={close} />;

  const product = detail.product ? PRODUCT_MAP[detail.product as ProductSku] : undefined;
  const name = product?.name ?? "this product";
  const upgradeUrl = detail.upgradeUrl || "/billing";
  const goToBilling = () => {
    close();
    router.push(detail.product ? `${upgradeUrl}?go=${detail.product}` : upgradeUrl);
  };

  return (
    <PaywallFrame
      icon={product?.icon ?? "🚀"}
      title={`Go live with ${name}`}
      body={`You've been trying ${name} for free. To take it live, activate a subscription — pay only for what you go live with.`}
      cta="View subscriptions →"
      onGo={goToBilling}
      onClose={close}
    />
  );
}

function PaywallFrame({ icon, title, body, cta, href, onGo, onClose }: { icon: string; title: string; body: string; cta: string; href?: string; onGo: () => void; onClose: () => void }) {
  const ctaClass = "flex flex-1 min-h-11 items-center justify-center rounded-xl py-3 text-sm font-semibold text-white transition-all hover:opacity-90";
  return (
    <div className={`fixed inset-0 ${GLOBAL_MODAL_LAYER} flex items-center justify-center p-4`} role="dialog" aria-modal="true" aria-label={title}>
      <button aria-label="Close" onClick={onClose} className="absolute inset-0 bg-black/60 backdrop-blur-sm" />
      <div
        className="relative w-full max-w-md max-h-[90dvh] overflow-y-auto rounded-2xl p-6 animate-fade-up"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      >
        <div
          className="w-12 h-12 rounded-2xl flex items-center justify-center text-2xl mb-4"
          style={{ backgroundColor: "var(--brand-soft)" }}
          aria-hidden
        >
          {icon}
        </div>
        <h2 className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>
          {title}
        </h2>
        <p className="mt-2 text-sm" style={{ color: "var(--text-muted)" }}>
          {body}
        </p>

        <div className="mt-6 flex items-center gap-3">
          {href ? (
            <a href={href} onClick={onGo} className={ctaClass} style={{ backgroundColor: "var(--brand)" }}>
              {cta}
            </a>
          ) : (
            <button onClick={onGo} className={ctaClass} style={{ backgroundColor: "var(--brand)" }}>
              {cta}
            </button>
          )}
          <button
            onClick={onClose}
            className="min-h-11 rounded-xl px-4 py-3 text-sm font-semibold transition-all hover:bg-[var(--bg-hover)]"
            style={{ color: "var(--text-muted)", border: "1px solid var(--border)" }}
          >
            Maybe later
          </button>
        </div>
      </div>
    </div>
  );
}
