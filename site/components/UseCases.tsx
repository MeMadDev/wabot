import Reveal, { RevealGroup, RevealItem } from "@/components/Reveal";
import { BrandIcon } from "@/components/BrandIcons";
import { Container, SectionHeading } from "@/components/ui";
import { SIGNUP_URL } from "@/lib/config";

// Honest, illustrative use-cases by vertical (NOT fabricated customer testimonials).
// Each one leads with the outcome SmartSeller delivers for that business, and only
// claims what's live today: WhatsApp AI, the storefront, Reviews and order updates.
const cases = [
  {
    icon: "salon",
    title: "Salons & spas",
    tint: "from-rose-50 to-orange-50",
    text: "A calendar that fills itself: bookings taken on WhatsApp 24/7, a services page that ranks on Google, and five-star reviews collected after every visit.",
  },
  {
    icon: "retail",
    title: "Boutiques & retail",
    tint: "from-violet-50 to-indigo-50",
    text: "Sales that close without you: a real online store with cart and checkout, and every price question answered in chat with exact prices until the order is placed.",
  },
  {
    icon: "restaurant",
    title: "Restaurants & home chefs",
    tint: "from-orange-50 to-pink-50",
    text: "Orders that run themselves: an appetising menu site, WhatsApp orders with exact prices, and customers kept updated automatically from confirmed to delivered.",
  },
  {
    icon: "clinic",
    title: "Clinics & wellness",
    tint: "from-blue-50 to-cyan-50",
    text: "No more missed calls: appointment requests handled round the clock, a trustworthy site with your services and hours, and a Google reputation that grows on its own.",
  },
];

export default function UseCases() {
  return (
    <section className="bg-paper-warm py-24">
      <Container>
        <Reveal>
          <SectionHeading
            eyebrow="Built for you"
            title="Made for businesses like yours"
            sub="Whatever you sell, SmartSeller fits. Here's what it does for the businesses we serve most."
            className="mb-16"
          />
        </Reveal>
        <RevealGroup stagger={0.08} className="grid grid-cols-1 gap-6 sm:grid-cols-2 lg:grid-cols-4">
          {cases.map((c) => (
            <RevealItem key={c.title} className="h-full">
              <div className="card-light flex h-full flex-col p-6">
                <div className={`mb-4 flex h-14 w-14 items-center justify-center rounded-2xl bg-gradient-to-br ${c.tint}`}>
                  <BrandIcon name={c.icon} className="h-7 w-7" />
                </div>
                <h3 className="mb-2 font-semibold text-slate-900">{c.title}</h3>
                <p className="text-sm leading-relaxed text-slate-600">{c.text}</p>
              </div>
            </RevealItem>
          ))}
        </RevealGroup>

        <Reveal className="mt-12 text-center">
          <p className="text-lg text-slate-500">
            Don&apos;t see your business? SmartSeller adapts to whatever you sell.{" "}
            <a href={SIGNUP_URL} className="font-semibold text-orange-600 hover:underline">
              Try Free →
            </a>
          </p>
        </Reveal>
      </Container>
    </section>
  );
}
