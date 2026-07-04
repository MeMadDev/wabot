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

// One story, one count: the promise (we'll handle the rest) → the three problems →
// HOW IT WORKS (every channel into one platform) → the FIVE channels SmartSeller runs
// (Website · WhatsApp · Reviews · Instagram · Marketing, from lib/products.ts) → the one
// journey those channels run (lifecycle) → the morning brief (the soul) → the live demo
// (#demo) → use-cases → pricing (the same five channels) → FAQ → CTA. Primary CTA is
// always exactly "Try Free".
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
