import Nav from "@/components/Nav";
import Hero from "@/components/Hero";
import TrustBand from "@/components/TrustBand";
import Problem from "@/components/Problem";
import Deliverables from "@/components/Deliverables";
import MindSection from "@/components/MindSection";
import GrowthLifecycle from "@/components/GrowthLifecycle";
import Showcase from "@/components/Showcase";
import Pricing from "@/components/Pricing";
import Faq from "@/components/Faq";
import CtaBanner from "@/components/CtaBanner";
import Footer from "@/components/Footer";

// One story, demo-first (v2.4): the promise → the three pains in one tight strip →
// the LIVE DEMO (#demo — show, don't tell; the Marketing tab + dashboard panels now
// carry the "smart decisions" story, so the old DailyBrief section is retired) →
// the five channels as a concise recap → the MIND those channels feed (one customer
// view, Daily Brief, approve-first recommendations — the intelligence story) → the
// one journey the mind runs (lifecycle) → pricing (the same five channels) → FAQ →
// CTA. Primary CTA is always exactly "Try Free".
//
// Band rhythm (no two same-colour bands adjacent): ink → white (TrustBand) →
// orange-50 tint (Problem) → paper-warm (Showcase) → orange-50 tint (Deliverables)
// → ink (MindSection — the dark mid-page beat that makes the indigo orb pop)
// → paper-warm (Lifecycle) → white (Pricing) → paper-warm (FAQ) → ink (CTA).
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
        <MindSection />
        <GrowthLifecycle />
        <Pricing />
        <Faq />
        <CtaBanner />
      </main>
      <Footer />
    </>
  );
}
