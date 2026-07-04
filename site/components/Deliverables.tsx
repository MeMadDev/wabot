import Reveal, { RevealGroup, RevealItem } from "@/components/Reveal";
import { Container, SectionHeading } from "@/components/ui";
import { BrandIcon } from "@/components/BrandIcons";
import { PRODUCTS } from "@/lib/products";

// What SmartSeller actually delivers — the concrete deliverables (the loved "what we
// deliver" cards), under the new heading. Sourced from the single product list
// (lib/products.ts) so the site, pricing, and CRM never disagree (TEAM R1). Each card
// leads with the OUTCOME, names the deliverable, and stays honest about live vs coming.

function StatusPill({ live }: { live: boolean }) {
  return live ? (
    <span className="inline-flex shrink-0 items-center gap-1.5 rounded-full bg-emerald-50 px-2.5 py-0.5 text-[11px] font-semibold text-emerald-700">
      <span className="h-1.5 w-1.5 rounded-full bg-[#23b486]" /> Live now
    </span>
  ) : (
    <span className="inline-flex shrink-0 items-center rounded-full bg-orange-50 px-2.5 py-0.5 text-[11px] font-semibold text-orange-700">
      Coming soon
    </span>
  );
}

function Tick() {
  return (
    <svg className="mt-0.5 h-4 w-4 shrink-0 text-orange-500" fill="currentColor" viewBox="0 0 20 20">
      <path fillRule="evenodd" d="M16.707 5.293a1 1 0 010 1.414l-8 8a1 1 0 01-1.414 0l-4-4a1 1 0 011.414-1.414L8 12.586l7.293-7.293a1 1 0 011.414 0z" clipRule="evenodd" />
    </svg>
  );
}

export default function Deliverables() {
  return (
    <section id="what-it-does" className="bg-white py-24">
      <Container>
        <Reveal>
          <SectionHeading
            eyebrow="What SmartSeller does for you"
            title={
              <>
                Everything a growing business needs.
                <br />
                <span className="text-gradient">Handled.</span>
              </>
            }
            sub={
              <>
                One SmartSeller runs five channels for you — Website, WhatsApp and Reviews live
                today; Instagram and Marketing are next. It works 24/7 like a full team, without
                the cost.{" "}
                <span className="font-semibold text-slate-700">
                  And you&apos;re always in control: step into any conversation, anytime.
                </span>
              </>
            }
            className="mb-16"
          />
        </Reveal>

        <RevealGroup stagger={0.07} className="grid grid-cols-1 gap-6 md:grid-cols-2 lg:grid-cols-3">
          {PRODUCTS.map((p) => {
            const live = p.status === "live";
            return (
              <RevealItem key={p.sku} className="h-full">
                <div
                  className={`group relative flex h-full flex-col overflow-hidden rounded-2xl border p-7 transition-all duration-300 ${
                    live
                      ? "border-slate-200 bg-white hover:-translate-y-1 hover:border-orange-200 hover:shadow-[0_30px_60px_-30px_rgba(15,23,42,0.25)]"
                      : "border-slate-200 bg-slate-50/60 hover:border-slate-300"
                  }`}
                >
                  {live && (
                    <span className="absolute inset-x-0 top-0 h-1 bg-gradient-to-r from-orange-400 to-violet-500 opacity-0 transition-opacity duration-300 group-hover:opacity-100" />
                  )}

                  <div className="mb-5 flex items-start justify-between gap-3">
                    <span className="grid h-12 w-12 shrink-0 place-items-center rounded-xl bg-slate-50">
                      <BrandIcon name={p.sku} className="h-7 w-7" />
                    </span>
                    <StatusPill live={live} />
                  </div>

                  <p className="text-xs font-semibold uppercase tracking-wider text-slate-400">{p.name}</p>
                  <h3 className="mt-1 text-xl font-bold leading-snug text-slate-900">{p.outcome}</h3>
                  <p className="mt-2 text-sm leading-relaxed text-slate-500">{p.tagline}.</p>

                  <ul className="mt-5 space-y-2.5">
                    {p.features.map((f) => (
                      <li key={f} className="flex items-start gap-2.5 text-sm text-slate-600">
                        <Tick />
                        <span>{f}</span>
                      </li>
                    ))}
                  </ul>
                </div>
              </RevealItem>
            );
          })}

          {/* The unifying idea — one SmartSeller, one customer. */}
          <RevealItem className="h-full">
            <div className="grain relative flex h-full flex-col justify-center overflow-hidden rounded-2xl bg-ink p-7 text-white">
              <div className="bg-dotgrid pointer-events-none absolute inset-0 opacity-40" />
              <div className="relative">
                <h3 className="text-xl font-bold leading-snug">One SmartSeller. One customer.</h3>
                <p className="mt-2 text-sm leading-relaxed text-slate-400">
                  Add a product once and it powers all five channels. Every chat, order and review
                  lands in one place, so your business runs as one, not as ten apps you juggle.
                </p>
                <p className="mt-4 inline-flex items-center gap-2 text-sm font-semibold text-[#23b486]">
                  <span className="h-1.5 w-1.5 rounded-full bg-[#23b486]" /> Everything connected
                </p>
              </div>
            </div>
          </RevealItem>
        </RevealGroup>
      </Container>
    </section>
  );
}
