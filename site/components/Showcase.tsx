"use client";

import { useEffect, useRef, useState } from "react";
import { motion, useInView } from "framer-motion";
import Reveal from "@/components/Reveal";
import { Container, SectionHeading } from "@/components/ui";
import { SCENARIOS, type Scenario } from "@/components/demo/scenarios";
import { DEFAULT_PRICES, fetchLivePrices, LAUNCH_FLAGSHIP, type LivePrices, type ProductSku } from "@/lib/products";
import useDemoTimeline from "@/components/demo/useDemoTimeline";
import WhatsAppDemo from "@/components/demo/WhatsAppDemo";
import InstagramDemo from "@/components/demo/InstagramDemo";
import BroadcastDemo from "@/components/demo/BroadcastDemo";
import StorefrontDemo from "@/components/demo/StorefrontDemo";
import ReviewDemo from "@/components/demo/ReviewDemo";
import DashboardMock from "@/components/demo/DashboardMock";

// Showcase — "See SmartSeller work": the centerpiece live product demo, one
// tab per pillar (Online Store · WhatsApp · Instagram · Reviews · Marketing).
// The product itself is the proof — watch the AI mind work: one shared
// timeline plays the customer side (storefront checkout / WhatsApp chat typing
// itself / Instagram DM / review QR page / a broadcast landing) and, in sync,
// the owner side (the outcome landing in the dashboard). On mobile both panels
// share one viewport (split view: shortened phone + slim dashboard strip
// directly beneath) so the cause→effect sync stays visible. Self-playing, loops
// with a pause, only runs while in view, and renders its final state statically
// under prefers-reduced-motion. Each tab's "Soon" chip + the honesty caption
// follow the SAME admin price book as Pricing/Deliverables (coming-soon pillars
// are tagged automatically). All five stages stay mounted (inactive ones
// display:none) so every scenario's copy ships in the SSR markup.

function DemoStage({
  scenario,
  selected,
  inView,
}: {
  scenario: Scenario;
  selected: boolean;
  inView: boolean;
}) {
  const { step, loop } = useDemoTimeline({
    delays: scenario.delays,
    // Only the visible tab plays; scrolling away pauses in place (resetKey
    // unchanged), switching tabs restarts the story from the top.
    active: selected && inView,
    resetKey: `${scenario.id}-${selected ? "on" : "off"}`,
  });

  return (
    // Mobile = split view: shortened phone + slim dashboard strip stacked tight,
    // so BOTH panels share one viewport and the outcome visibly lands while the
    // chat finishes. lg+ = side-by-side pair stretched to EQUAL height.
    // Equal heights across ALL five tabs, at every breakpoint: every phone is a
    // fixed-height PhoneFrame `fill` shell (h-[440px] mobile / h-[540px] lg —
    // per-scenario chrome flexes inside), the caption under the phone renders in
    // a fixed h-10 slot on every tab, and the dashboard skeleton is identical
    // per scenario. The phone column is therefore the same total in every
    // scenario, it sets the lg row height, and the dashboard card fills to
    // match (see DashboardMock) — so switching tabs never moves the stage.
    <div className="grid grid-cols-1 items-start gap-4 lg:grid-cols-2 lg:items-stretch lg:gap-8">
      {/* Customer side */}
      <div>
        <p className="mb-2 text-center text-[10px] font-semibold uppercase tracking-[0.18em] text-slate-400 lg:mb-4 lg:text-xs">
          <span className="lg:hidden">Your customer</span>
          <span className="hidden lg:inline">What your customer sees</span>
        </p>
        {scenario.demo === "storefront" && scenario.store ? (
          <StorefrontDemo store={scenario.store} step={step} loop={loop} />
        ) : scenario.demo === "whatsapp" && scenario.chat ? (
          <WhatsAppDemo
            contactName={scenario.contactName}
            chat={scenario.chat}
            step={step}
            loop={loop}
          />
        ) : scenario.demo === "instagram" && scenario.chat ? (
          <InstagramDemo
            contactName={scenario.contactName}
            chat={scenario.chat}
            step={step}
            loop={loop}
          />
        ) : scenario.demo === "broadcast" && scenario.chat ? (
          <BroadcastDemo
            businessName={scenario.contactName}
            chat={scenario.chat}
            step={step}
            loop={loop}
          />
        ) : scenario.review ? (
          <ReviewDemo
            business={scenario.contactName}
            question={scenario.review.question}
            draft={scenario.review.draft}
            step={step}
            loop={loop}
          />
        ) : null}
        {/* The honesty caption — a FIXED-height slot on every tab (not just the
            two that used to carry one) so all five phone columns total the same
            height and tab switches never shift the stage. */}
        <p className="mx-auto mt-2 flex h-10 max-w-[300px] items-start justify-center text-center text-[10px] leading-relaxed text-slate-400 lg:mt-3 lg:text-[11px]">
          {scenario.footnote}
        </p>
      </div>

      {/* Owner side — a flex column at lg so the dashboard card can grow to
          the stretched grid-row height (label on top, card fills the rest). */}
      <div className="lg:flex lg:flex-col">
        <p className="mb-2 text-center text-[10px] font-semibold uppercase tracking-[0.18em] text-slate-400 lg:mb-4 lg:text-xs">
          <span className="lg:hidden">You — live in your dashboard</span>
          <span className="hidden lg:inline">
            {scenario.id === "marketing"
              ? "What you see — one tap, whole campaign"
              : "What you see — without lifting a finger"}
          </span>
        </p>
        <div className="mx-auto max-w-md lg:flex lg:max-w-none lg:flex-1 lg:flex-col">
          <DashboardMock scenario={scenario} step={step} loop={loop} />
        </div>
      </div>
    </div>
  );
}

// Each demo scenario maps to a sellable pillar — so its "Soon" chip follows the
// SAME admin price book as Pricing/Deliverables (only "store" differs from its sku).
const SCENARIO_SKU: Record<Scenario["id"], ProductSku> = {
  store: "website",
  whatsapp: "whatsapp",
  instagram: "instagram",
  reviews: "reviews",
  marketing: "marketing",
};

/** "A", "A & B", "A, B & C" — for the honesty caption's coming-soon list. */
function humanList(items: string[]): string {
  if (items.length <= 1) return items[0] ?? "";
  return `${items.slice(0, -1).join(", ")} & ${items[items.length - 1]}`;
}

export default function Showcase() {
  const stageRef = useRef<HTMLDivElement>(null);
  const inView = useInView(stageRef, { amount: 0.2 });
  // Open on the launch flagship (WhatsApp) — resolved by SKU via SCENARIO_SKU so it
  // survives scenario reordering. Synchronous useState seed → SSR renders this tab
  // active (no hydration mismatch); prices only feed the "Soon" chips, so the live
  // fetch never jumps the tab.
  const [scenarioId, setScenarioId] = useState<Scenario["id"]>(
    () => SCENARIOS.find((s) => SCENARIO_SKU[s.id] === LAUNCH_FLAGSHIP)?.id ?? SCENARIOS[0].id,
  );
  // Live/soon per tab from the admin price book — seeded with the code defaults
  // (so SSR is correct, no flash), then corrected. "hidden" also reads as soon.
  const [prices, setPrices] = useState<LivePrices>(DEFAULT_PRICES);
  useEffect(() => {
    let alive = true;
    fetchLivePrices().then((p) => {
      if (alive) setPrices(p);
    });
    return () => {
      alive = false;
    };
  }, []);
  const soonOf = (s: Scenario) => prices.statusBySku[SCENARIO_SKU[s.id]] !== "live";
  const soonLabels = SCENARIOS.filter(soonOf).map((s) => s.label);

  return (
    // Neutral paper band: the phones + dark dashboard card carry the color, so the
    // backdrop stays calm (founder feedback: the tinted "colour grid" backdrop was
    // fighting the demo). The soft glow lives behind each phone, hero-style.
    <section id="demo" className="overflow-hidden bg-paper-warm py-24">
      <Container className="max-w-6xl">
        <Reveal>
          <SectionHeading
            eyebrow="Live demo"
            title={
              <>
                Don’t take our word for it. <span className="text-gradient">Watch it work.</span>
              </>
            }
            sub="This is a live demo — watch the AI mind behind SmartSeller run a business in real time: it replies in seconds, takes the order, and lands it in your dashboard."
            className="mb-10"
          />
        </Reveal>

        {/* Pillar tabs — five of them, so on mobile the row scrolls sideways
            behind edge fades (44px targets); on sm+ it's the centered pill. */}
        <Reveal>
          <div className="relative mb-2">
            <div
              className="pointer-events-none absolute inset-y-0 left-0 z-10 w-8 bg-gradient-to-r from-paper-warm to-transparent sm:hidden"
              aria-hidden
            />
            <div
              className="pointer-events-none absolute inset-y-0 right-0 z-10 w-8 bg-gradient-to-l from-paper-warm to-transparent sm:hidden"
              aria-hidden
            />
            <div className="overflow-x-auto px-4 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden sm:flex sm:justify-center sm:overflow-visible sm:px-0">
              <div
                role="tablist"
                aria-label="Demo scenarios — one per pillar"
                className="flex w-max gap-1 rounded-full border border-slate-200 bg-white p-1 shadow-sm"
              >
                {SCENARIOS.map((s) => {
                  const activeTab = s.id === scenarioId;
                  return (
                    <button
                      key={s.id}
                      type="button"
                      role="tab"
                      aria-selected={activeTab}
                      onClick={() => setScenarioId(s.id)}
                      className={`relative inline-flex min-h-11 items-center justify-center whitespace-nowrap rounded-full px-3.5 text-sm font-semibold leading-tight transition-colors sm:px-4 ${
                        activeTab ? "text-white" : "text-slate-500 hover:text-slate-800"
                      }`}
                    >
                      {activeTab && (
                        <motion.span
                          layoutId="showcase-tab-pill"
                          className="absolute inset-0 rounded-full"
                          style={{ backgroundImage: "linear-gradient(135deg,#5448d9,#7b42e5)" }}
                          transition={{ type: "spring", stiffness: 400, damping: 32 }}
                        />
                      )}
                      <span className="relative flex items-center gap-1.5">
                        {s.label}
                        {soonOf(s) && (
                          <span
                            className={`rounded-full px-1.5 py-px text-[9px] font-bold uppercase tracking-wide ${
                              activeTab ? "bg-white/20 text-white" : "bg-orange-50 text-orange-700"
                            }`}
                          >
                            Soon
                          </span>
                        )}
                      </span>
                    </button>
                  );
                })}
              </div>
            </div>
          </div>
          <p className="mb-10 text-center text-[11px] text-slate-500">
            Plays on its own · illustrative demo businesses, real product behaviour
            {soonLabels.length > 0 && ` · ${humanList(soonLabels)} coming soon`}
          </p>
        </Reveal>

        {/* The synced two-sided demo — every pillar stays mounted (SSR carries
            the copy); only the selected one is visible and playing. */}
        <div ref={stageRef}>
          {SCENARIOS.map((s) => (
            <div key={s.id} className={s.id === scenarioId ? undefined : "hidden"}>
              <DemoStage scenario={s} selected={s.id === scenarioId} inView={inView} />
            </div>
          ))}
        </div>
      </Container>
    </section>
  );
}
