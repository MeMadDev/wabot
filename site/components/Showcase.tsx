"use client";

import { useRef, useState } from "react";
import { motion, useInView } from "framer-motion";
import Reveal from "@/components/Reveal";
import { Container, SectionHeading } from "@/components/ui";
import { SCENARIOS, type Scenario } from "@/components/demo/scenarios";
import useDemoTimeline from "@/components/demo/useDemoTimeline";
import WhatsAppDemo from "@/components/demo/WhatsAppDemo";
import ReviewDemo from "@/components/demo/ReviewDemo";
import DashboardMock from "@/components/demo/DashboardMock";
import StorefrontMock from "@/components/demo/StorefrontMock";

// Showcase — "See SmartSeller work": the centerpiece live product demo. We have no
// testimonials yet, so the product itself is the proof: one shared timeline plays
// the customer side (WhatsApp chat typing itself / the review QR page) and, in sync,
// the owner side (the outcome landing in the dashboard). Self-playing, loops with a
// pause, only runs while in view, and renders its final state statically under
// prefers-reduced-motion. Scenario tabs let visitors switch stories.

function DemoStage({ scenario, active }: { scenario: Scenario; active: boolean }) {
  const { step, loop } = useDemoTimeline({
    delays: scenario.delays,
    active,
    resetKey: scenario.id,
  });

  return (
    <div className="grid grid-cols-1 items-start gap-10 lg:grid-cols-2 lg:gap-8">
      {/* Customer side */}
      <div>
        <p className="mb-4 text-center text-xs font-semibold uppercase tracking-[0.18em] text-slate-400">
          What your customer sees
        </p>
        {scenario.demo === "whatsapp" && scenario.chat ? (
          <WhatsAppDemo
            contactName={scenario.contactName}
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
          What you see — without lifting a finger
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
  const [scenarioId, setScenarioId] = useState<Scenario["id"]>("salon");
  const scenario = SCENARIOS.find((s) => s.id === scenarioId) ?? SCENARIOS[0];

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
            sub="No testimonials yet — so watch the product itself: it replies in seconds, takes the order, and lands it in your dashboard."
            className="mb-10"
          />
        </Reveal>

        {/* Scenario tabs */}
        <Reveal>
          <div className="mb-2 flex justify-center">
            {/* Full-width equal thirds on mobile (44px touch targets), compact pill on sm+ */}
            <div
              role="tablist"
              aria-label="Demo scenarios"
              className="flex w-full max-w-md gap-1 rounded-full border border-slate-200 bg-white p-1 shadow-sm sm:w-auto"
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
                    className={`relative inline-flex min-h-11 flex-1 items-center justify-center rounded-full px-2 py-1.5 text-sm font-semibold leading-tight transition-colors sm:min-h-0 sm:flex-none sm:px-4 ${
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
                    <span className="relative">{s.label}</span>
                  </button>
                );
              })}
            </div>
          </div>
          <p className="mb-10 text-center text-[11px] text-slate-500">
            Plays on its own · illustrative demo businesses, real product behaviour
          </p>
        </Reveal>

        {/* The synced two-sided demo */}
        <div ref={stageRef}>
          <DemoStage key={scenario.id} scenario={scenario} active={inView} />
        </div>

        {/* Storefront sub-band: the store selling on its own address */}
        <div className="hairline mt-20" />
        <div className="mt-16 grid grid-cols-1 items-center gap-10 lg:grid-cols-2 lg:gap-16">
          <Reveal>
            <div>
              <p className="eyebrow mb-4 text-orange-600">And your store?</p>
              <h3 className="text-2xl font-bold leading-[1.15] text-slate-900 sm:text-3xl">
                Already live — <span className="text-gradient">selling on its own.</span>
              </h3>
              <p className="mt-4 text-lg leading-relaxed text-slate-500">
                Describe your business once and SmartSeller builds a real storefront on your own
                address — products, cart, checkout and payments. Every order lands in the same
                dashboard, and the customer gets WhatsApp updates automatically.
              </p>
              <ul className="mt-5 space-y-2.5">
                {[
                  "Your own address — yourshop.smartseller.in",
                  "Cart → checkout → payment → order, end to end",
                  "Order status updates sent on WhatsApp for you",
                ].map((t) => (
                  <li key={t} className="flex items-start gap-3 text-slate-600">
                    <svg
                      className="mt-0.5 h-5 w-5 shrink-0 text-orange-500"
                      fill="currentColor"
                      viewBox="0 0 20 20"
                      aria-hidden
                    >
                      <path
                        fillRule="evenodd"
                        d="M16.707 5.293a1 1 0 010 1.414l-8 8a1 1 0 01-1.414 0l-4-4a1 1 0 011.414-1.414L8 12.586l7.293-7.293a1 1 0 011.414 0z"
                        clipRule="evenodd"
                      />
                    </svg>
                    <span className="text-[15px]">{t}</span>
                  </li>
                ))}
              </ul>
            </div>
          </Reveal>
          <Reveal delay={0.1}>
            <StorefrontMock />
          </Reveal>
        </div>
      </Container>
    </section>
  );
}
