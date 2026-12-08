import { PageCompanionsSlot } from "@/components/pets/Deferred";
import FeatureSlider from "@/components/pets/FeatureSlider";
import HeroSection from "@/components/pets/HeroSection";
import MotionRoot from "@/components/pets/MotionRoot";
import Navbar from "@/components/pets/Navbar";
import PetsPricing from "@/components/pets/PetsPricing";
import { PetsFooter, PilotSection } from "@/components/pets/PilotAndFooter";
import Walkthrough from "@/components/pets/Walkthrough";
import WorkspaceSwitcher from "@/components/pets/WorkspaceSwitcher";
import { PETS_URL, SITE_URL, SUPPORT_EMAIL } from "@/lib/config";
import { PETS_META } from "@/lib/pets";

const jsonLd = {
  "@context": "https://schema.org",
  "@graph": [
    {
      "@type": "Organization",
      name: "SmartSeller",
      url: SITE_URL,
      email: SUPPORT_EMAIL,
      areaServed: "IN",
    },
    {
      "@type": "WebSite",
      name: "SmartSeller Pets",
      url: `${PETS_URL}/`,
      description: PETS_META.description,
      inLanguage: "en-IN",
      publisher: { "@type": "Organization", name: "SmartSeller", url: SITE_URL },
    },
  ],
};

export default function PetsPage() {
  return (
    <MotionRoot>
      <script type="application/ld+json" dangerouslySetInnerHTML={{ __html: JSON.stringify(jsonLd) }} />
      <div className="min-h-screen overflow-x-clip bg-white text-pet-ink selection:bg-pet-coral/20">
        <Navbar />
        <main>
          <HeroSection />
          <Walkthrough />
          <FeatureSlider />
          <WorkspaceSwitcher />
          <PetsPricing />
          <PilotSection />
        </main>
        <PetsFooter />
        <PageCompanionsSlot />
      </div>
    </MotionRoot>
  );
}
