import Nav from "@/components/Nav";
import Hero from "@/components/Hero";
import TrustBand from "@/components/TrustBand";
import Problem from "@/components/Problem";
import FlowScene from "@/components/FlowScene";
import Deliverables from "@/components/Deliverables";
import GrowthLifecycle from "@/components/GrowthLifecycle";
import DailyBrief from "@/components/DailyBrief";
import Showcase from "@/components/Showcase";
import UseCases from "@/components/UseCases";
import Pricing from "@/components/Pricing";
import Faq from "@/components/Faq";
import CtaBanner from "@/components/CtaBanner";
import Footer from "@/components/Footer";

// One story: promise (we'll handle the rest) → the chaos of juggling tools → HOW IT WORKS
// (every channel into one platform) → WHAT SmartSeller delivers → the lifecycle it runs →
// the morning brief (the soul) → proof → pricing → CTA.
export default function Home() {
  return (
    <>
      <Nav />
      <main>
        <Hero />
        <TrustBand />
        <Problem />
        <FlowScene />
        <Deliverables />
        <GrowthLifecycle />
        <DailyBrief />
        <Showcase />
        <UseCases />
        <Pricing />
        <Faq />
        <CtaBanner />
      </main>
      <Footer />
    </>
  );
}
