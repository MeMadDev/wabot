import Reveal from "@/components/Reveal";

// Honest, illustrative use-cases by vertical (NOT fabricated customer testimonials)
// — they describe what SmartSeller does for the businesses we serve most.
const cases = [
  { emoji: "💇", title: "Salons & spas", text: "Bookings taken on WhatsApp 24/7, a services page that ranks on Google, and a calendar that fills itself." },
  { emoji: "🛍️", title: "Boutiques & retail", text: "A real online store with cart and checkout, plus an AI that shares your catalogue and closes orders in chat." },
  { emoji: "🍱", title: "Restaurants & home chefs", text: "An appetising menu site, WhatsApp orders with exact prices, and order updates sent to customers automatically." },
  { emoji: "🩺", title: "Clinics & wellness", text: "Appointment requests handled round the clock, a trustworthy site with your services and hours, and fewer missed calls." },
];

export default function UseCases() {
  return (
    <section className="py-24 bg-slate-50">
      <div className="max-w-7xl mx-auto px-6 lg:px-8">
        <Reveal className="text-center mb-16">
          <p className="text-orange-500 font-semibold text-sm tracking-wide uppercase mb-3">Built for you</p>
          <h2 className="text-3xl lg:text-4xl font-bold text-slate-900 mb-4">Made for businesses like yours</h2>
          <p className="text-lg text-slate-500 max-w-2xl mx-auto">
            Whatever you sell, SmartSeller fits — here&apos;s what it does for the businesses we serve most.
          </p>
        </Reveal>
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-6">
          {cases.map((c, i) => (
            <Reveal key={c.title} delay={i * 0.08} className="h-full">
              <div className="h-full bg-white border border-slate-200 rounded-2xl p-6 hover:shadow-md hover:border-orange-200 transition-all">
                <div className="text-3xl mb-3">{c.emoji}</div>
                <h3 className="font-semibold text-slate-900 mb-2">{c.title}</h3>
                <p className="text-slate-600 text-sm leading-relaxed">{c.text}</p>
              </div>
            </Reveal>
          ))}
        </div>
      </div>
    </section>
  );
}
