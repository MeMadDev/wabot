"use client";

import { useRef, useState } from "react";
import { motion, useInView } from "framer-motion";
import Reveal from "@/components/Reveal";
import { Container, SectionHeading } from "@/components/ui";
import { SCENARIOS, type Scenario } from "@/components/demo/scenarios";
import useDemoTimeline from "@/components/demo/useDemoTimeline";
import WhatsAppDemo from "@/components/demo/WhatsAppDemo";
import InstagramDemo from "@/components/demo/InstagramDemo";
import BroadcastDemo from "@/components/demo/BroadcastDemo";
import StorefrontDemo from "@/components/demo/StorefrontDemo";
import ReviewDemo from "@/components/demo/ReviewDemo";
import DashboardMock from "@/components/demo/DashboardMock";

// Showcase — "See SmartSeller work": the centerpiece live product demo, now one
// tab per pillar (Online Store · WhatsApp · Instagram · Reviews · Marketing).
// We have no testimonials yet, so the product itself is the proof: one shared
// timeline plays the customer side (storefront checkout / WhatsApp chat typing
// itself / Instagram DM / review QR page / a broadcast landing) and, in sync,
// the owner side (the outcome landing in the dashboard). Self-playing, loops
// with a pause, only runs while in view, and renders its final state statically
// under prefers-reduced-motion. Instagram + Marketing are coming-soon pillars —
// their tabs carry a visible "Soon" chip and the caption says so. All five
// stages stay mounted (inactive ones display:none) so every scenario's copy
// ships in the SSR markup.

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
    <div className="grid grid-cols-1 items-start gap-10 lg:grid-cols-2 lg:gap-8">
      {/* Customer side */}
      <div>
        <p className="mb-4 text-center text-xs font-semibold uppercase tracking-[0.18em] text-slate-400">
          What your customer sees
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
            footnote={scenario.review.footnote}
            step={step}
            loop={loop}
          />
        ) : null}
      </div>

      {/* Owner side */}
      <div>
        <p className="mb-4 text-center text-xs font-semibold uppercase tracking-[0.18em] text-slate-400">
          {scenario.id === "marketing"
            ? "What you see — one tap, whole campaign"
            : "What you see — without lifting a finger"}
        </p>
        <div className="mx-auto max-w-md lg:max-w-none">
          <DashboardMock scenario={scenario} step={step} loop={loop} />
        </div>
      </div>
    </div>
  );
}

export default function Showcase() {
  const stageRef = useRef<HTMLDivElement>(null);
  const inView = useInView(stageRef, { amount: 0.2 });
  const [scenarioId, setScenarioId] = useState<Scenario["id"]>(SCENARIOS[0].id);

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
            sub="No testimonials yet — so watch the product itself: all five things SmartSeller runs for you, each landing in the same dashboard."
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
                        {s.soon && (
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
            Plays on its own · illustrative demo businesses, real product behaviour · Instagram
            &amp; Marketing coming soon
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
