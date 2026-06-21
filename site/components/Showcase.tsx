import Reveal from "@/components/Reveal";
import { Container, SectionHeading } from "@/components/ui";

// A browser-framed mock of a generated storefront — shows what the AI website
// builder produces. Pure CSS/SVG (no external images), on-brand, fast.
const items = [
  { emoji: "💄", name: "Bridal Makeup", price: "₹6,999", tint: "from-rose-100 to-orange-100" },
  { emoji: "💇", name: "Haircut & Style", price: "₹499", tint: "from-violet-100 to-indigo-100" },
  { emoji: "✨", name: "Facial & Glow", price: "₹899", tint: "from-orange-100 to-pink-100" },
];

export default function Showcase() {
  return (
    <section className="bg-white py-24">
      <Container className="max-w-6xl">
        <Reveal>
          <SectionHeading
            eyebrow="See it live"
            title="Your store, live in minutes"
            sub="Describe your business and AI builds a real storefront — your products, cart and checkout — on your own address, ready for Google."
            className="mb-12"
          />
        </Reveal>

        <Reveal>
          <div className="relative mx-auto max-w-4xl">
            {/* Glow under the browser frame */}
            <div className="pointer-events-none absolute -inset-x-10 -bottom-8 top-10 rounded-[2rem] bg-gradient-to-tr from-orange-200/40 to-blue-200/30 blur-2xl" />

            <div className="relative overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-2xl shadow-slate-900/10">
              {/* Browser chrome */}
              <div className="flex items-center gap-2 border-b border-slate-200 bg-slate-100 px-4 py-3">
                <span className="h-3 w-3 rounded-full bg-red-400" />
                <span className="h-3 w-3 rounded-full bg-amber-400" />
                <span className="h-3 w-3 rounded-full bg-emerald-400" />
                <div className="ml-3 flex-1 rounded-md border border-slate-200 bg-white px-3 py-1 text-xs text-slate-400">
                  🔒 glowsalon.smartseller.in
                </div>
              </div>

              {/* Mini storefront */}
              <div>
                <div className="bg-gradient-to-br from-indigo-50 to-violet-50 px-8 py-12 text-center">
                  <div className="text-2xl font-extrabold text-slate-900">Glow Family Salon</div>
                  <div className="mt-1 text-sm text-slate-500">
                    Bridal makeup & hair styling in Jaipur — 12 years
                  </div>
                  <div className="mt-5 inline-flex items-center gap-2 rounded-full bg-orange-500 px-5 py-2 text-xs font-semibold text-white shadow-lg shadow-orange-500/30">
                    Book on WhatsApp
                  </div>
                </div>
                <div className="grid grid-cols-3 gap-3 p-6 sm:gap-4 sm:p-8">
                  {items.map((it) => (
                    <div key={it.name} className="overflow-hidden rounded-xl border border-slate-100 shadow-sm">
                      <div className={`flex aspect-[4/3] items-center justify-center bg-gradient-to-br text-4xl ${it.tint}`}>
                        {it.emoji}
                      </div>
                      <div className="p-3">
                        <div className="truncate text-xs font-semibold text-slate-800">{it.name}</div>
                        <div className="mt-0.5 text-xs font-bold text-orange-500">{it.price}</div>
                      </div>
                    </div>
                  ))}
                </div>
              </div>
            </div>
          </div>
        </Reveal>
      </Container>
    </section>
  );
}
