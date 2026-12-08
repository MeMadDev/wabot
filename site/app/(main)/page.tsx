import Nav from "@/components/Nav";
import Hero from "@/components/Hero";
import TrustBand from "@/components/TrustBand";
import Problem from "@/components/Problem";
import Deliverables from "@/components/Deliverables";
import Solutions from "@/components/Solutions";
import MindSection from "@/components/MindSection";
import GrowthLifecycle from "@/components/GrowthLifecycle";
import Showcase from "@/components/Showcase";
import Pricing from "@/components/Pricing";
import Faq from "@/components/Faq";
import CtaBanner from "@/components/CtaBanner";
import Footer from "@/components/Footer";

// One story, demo-first (v2.5): the promise → the three pains in one tight strip →
// the LIVE DEMO (#demo — show, don't tell; the Marketing tab + dashboard panels now
// carry the "smart decisions" story, so the old DailyBrief section is retired) →
// the five channels as a concise recap → the MIND those channels feed (one customer
// view, Daily Brief, approve-first recommendations — the intelligence story) →
// PRICING (moved up in v2.5: the reader is sold by the demo + mind, so "Try Free"
// must not arrive too late) → the one journey the mind runs (lifecycle, now the
// depth-read for people still deciding) → FAQ → CTA. Primary CTA is always
// exactly "Try Free".
//
// Band rhythm (no two same-colour bands adjacent): ink → white (TrustBand) →
// orange-50 tint (Problem) → paper-warm (Showcase) → orange-50 tint (Deliverables)
// → white (Solutions — one SmartSeller per business type; pet shops link out to
// pets.smartseller.in) → ink (MindSection — the dark mid-page beat that makes the indigo orb pop)
// → white (Pricing) → orange-50 tint (Lifecycle — retinted in v2.5 so it neither
// clashes with Pricing's white above nor FAQ's paper-warm below) → paper-warm
// (FAQ) → ink (CTA).
export default function Home() {
  return (
    <>
      <Nav />
      <main>
        <Hero />
        <TrustBand />
        <Problem />
        <Showcase />
        <Deliverables />
        <Solutions />
        <MindSection />
        <Pricing />
        <GrowthLifecycle />
        <Faq />
        <CtaBanner />
      </main>
      <Footer />
    </>
  );
}
