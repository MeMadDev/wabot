import Nav from "@/components/Nav";
import Hero from "@/components/Hero";
import TrustBand from "@/components/TrustBand";
import Problem from "@/components/Problem";
import Deliverables from "@/components/Deliverables";
import GrowthLifecycle from "@/components/GrowthLifecycle";
import DailyBrief from "@/components/DailyBrief";
import Showcase from "@/components/Showcase";
import Pricing from "@/components/Pricing";
import Faq from "@/components/Faq";
import CtaBanner from "@/components/CtaBanner";
import Footer from "@/components/Footer";

// One story, demo-first (v2.1): the promise → the three pains in one tight strip →
// the LIVE DEMO (#demo — show, don't tell) → the five channels as a concise recap →
// the morning brief (the soul) → the one journey those channels run (lifecycle) →
// pricing (the same five channels) → FAQ → CTA. Primary CTA is always exactly
// "Try Free".
//
// Band rhythm (no two same-colour bands adjacent): ink → white (TrustBand) →
// orange-50 tint (Problem) → paper-warm (Showcase) → orange-50 tint (Deliverables)
// → white (DailyBrief) → paper-warm (Lifecycle) → white (Pricing) → paper-warm
// (FAQ) → ink (CTA). DailyBrief sits between Deliverables and Lifecycle so its
// white band never touches Pricing's white band.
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
        <DailyBrief />
        <GrowthLifecycle />
        <Pricing />
        <Faq />
        <CtaBanner />
      </main>
      <Footer />
    </>
  );
}
