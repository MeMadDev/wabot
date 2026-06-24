import Nav from "@/components/Nav";
import Hero from "@/components/Hero";
import TrustBand from "@/components/TrustBand";
import Problem from "@/components/Problem";
import FlowScene from "@/components/FlowScene";
import Features from "@/components/Features";
import Showcase from "@/components/Showcase";
import UseCases from "@/components/UseCases";
import Pricing from "@/components/Pricing";
import Faq from "@/components/Faq";
import CtaBanner from "@/components/CtaBanner";
import Footer from "@/components/Footer";

// Page order tells one story: promise → the chaos owners live in → (scroll scene)
// every channel converges into one platform → the pillars → proof → pricing → CTA.
export default function Home() {
  return (
    <>
      <Nav />
      <main>
        <Hero />
        <TrustBand />
        <Problem />
        <FlowScene />
        <Features />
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
