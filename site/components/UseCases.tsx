import Reveal from "@/components/Reveal";
import { BrandIcon } from "@/components/BrandIcons";
import { Container, SectionHeading } from "@/components/ui";

// Honest, illustrative use-cases by vertical (NOT fabricated customer testimonials)
// — they describe what SmartSeller does for the businesses we serve most.
const cases = [
  { icon: "salon", title: "Salons & spas", tint: "from-rose-50 to-orange-50", text: "Bookings taken on WhatsApp 24/7, a services page that ranks on Google, and a calendar that fills itself." },
  { icon: "retail", title: "Boutiques & retail", tint: "from-violet-50 to-indigo-50", text: "A real online store with cart and checkout, plus an AI that shares your catalogue and closes orders in chat." },
  { icon: "restaurant", title: "Restaurants & home chefs", tint: "from-orange-50 to-pink-50", text: "An appetising menu site, WhatsApp orders with exact prices, and order updates sent to customers automatically." },
  { icon: "clinic", title: "Clinics & wellness", tint: "from-blue-50 to-cyan-50", text: "Appointment requests handled round the clock, a trustworthy site with your services and hours, and fewer missed calls." },
];

export default function UseCases() {
  return (
    <section className="bg-paper-warm py-24">
      <Container>
        <Reveal>
          <SectionHeading
            eyebrow="Built for you"
            title="Made for businesses like yours"
            sub="Whatever you sell, SmartSeller fits — here's what it does for the businesses we serve most."
            className="mb-16"
          />
        </Reveal>
        <div className="grid grid-cols-1 gap-6 sm:grid-cols-2 lg:grid-cols-4">
          {cases.map((c, i) => (
            <Reveal key={c.title} delay={i * 0.08} className="h-full">
              <div className="card-light flex h-full flex-col p-6">
                <div className={`mb-4 flex h-14 w-14 items-center justify-center rounded-2xl bg-gradient-to-br ${c.tint}`}>
                  <BrandIcon name={c.icon} className="h-7 w-7" />
                </div>
                <h3 className="mb-2 font-semibold text-slate-900">{c.title}</h3>
                <p className="text-sm leading-relaxed text-slate-600">{c.text}</p>
              </div>
            </Reveal>
          ))}
        </div>
      </Container>
    </section>
  );
}
