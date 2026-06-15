import { SUPPORT_MAILTO } from "@/lib/config";
import { PLANS as plans } from "@/lib/plans";
import Reveal from "@/components/Reveal";
import { Container, SectionHeading } from "@/components/ui";

function IncludedIcon({ highlighted }: { highlighted: boolean }) {
  return (
    <svg
      className={`mt-0.5 h-4 w-4 shrink-0 ${highlighted ? "text-orange-200" : "text-emerald-500"}`}
      fill="currentColor"
      viewBox="0 0 20 20"
    >
      <path fillRule="evenodd" d="M16.707 5.293a1 1 0 010 1.414l-8 8a1 1 0 01-1.414 0l-4-4a1 1 0 011.414-1.414L8 12.586l7.293-7.293a1 1 0 011.414 0z" clipRule="evenodd" />
    </svg>
  );
}

function ExcludedIcon({ highlighted }: { highlighted: boolean }) {
  return (
    <svg
      className={`mt-0.5 h-4 w-4 shrink-0 ${highlighted ? "text-orange-300/50" : "text-slate-300"}`}
      fill="currentColor"
      viewBox="0 0 20 20"
    >
      <path fillRule="evenodd" d="M4.293 4.293a1 1 0 011.414 0L10 8.586l4.293-4.293a1 1 0 111.414 1.414L11.414 10l4.293 4.293a1 1 0 01-1.414 1.414L10 11.414l-4.293 4.293a1 1 0 01-1.414-1.414L8.586 10 4.293 5.707a1 1 0 010-1.414z" clipRule="evenodd" />
    </svg>
  );
}

export default function Pricing() {
  return (
    <section id="pricing" className="bg-white py-24">
      <Container>
        <Reveal>
          <SectionHeading
            eyebrow="Pricing"
            title="Simple, transparent pricing"
            sub="No hidden fees. No per-message charges. Start free, upgrade when you're ready."
            className="mb-4"
          />
        </Reveal>
        <p className="mb-14 text-center text-sm text-slate-400">
          + ₹2,000–5,000 one-time setup (catalog setup, bot training, website launch)
        </p>

        <div className="grid grid-cols-1 items-start gap-6 md:grid-cols-3 lg:gap-8">
          {plans.map((plan, i) => (
            <Reveal key={plan.name} delay={i * 0.1} className="h-full">
              <div
                className={`relative flex h-full flex-col rounded-2xl p-8 ${
                  plan.highlight
                    ? "bg-gradient-to-b from-orange-500 to-orange-600 shadow-2xl shadow-orange-500/30 md:-mt-4 md:pb-12"
                    : "border border-slate-200 bg-white"
                }`}
              >
                {plan.highlight && (
                  <div className="absolute -top-3.5 left-1/2 -translate-x-1/2 rounded-full bg-slate-900 px-5 py-1.5 text-xs font-bold tracking-wide text-white shadow-lg">
                    MOST POPULAR
                  </div>
                )}

                <div className="mb-6">
                  <h3 className={`mb-1 text-lg font-bold ${plan.highlight ? "text-white" : "text-slate-900"}`}>
                    {plan.name}
                  </h3>
                  <div className="mb-3 flex items-baseline gap-1">
                    <span className={`text-4xl font-bold tracking-tight ${plan.highlight ? "text-white" : "text-slate-900"}`}>
                      {plan.price}
                    </span>
                    <span className={`text-sm ${plan.highlight ? "text-orange-200" : "text-slate-500"}`}>
                      {plan.period}
                    </span>
                  </div>
                  <p className={`text-sm leading-relaxed ${plan.highlight ? "text-orange-100" : "text-slate-500"}`}>
                    {plan.description}
                  </p>
                </div>

                <ul className="mb-8 flex-1 space-y-3">
                  {plan.included.map((f) => (
                    <li key={f} className="flex items-start gap-3 text-sm">
                      <IncludedIcon highlighted={plan.highlight} />
                      <span className={plan.highlight ? "text-white" : "text-slate-700"}>{f}</span>
                    </li>
                  ))}
                  {plan.notIncluded.map((f) => (
                    <li key={f} className="flex items-start gap-3 text-sm">
                      <ExcludedIcon highlighted={plan.highlight} />
                      <span className={plan.highlight ? "text-orange-200/60" : "text-slate-400"}>{f}</span>
                    </li>
                  ))}
                </ul>

                <a
                  href={plan.ctaHref}
                  className={`block rounded-xl py-3.5 text-center font-semibold transition-all ${
                    plan.highlight
                      ? "bg-white text-orange-600 hover:bg-orange-50"
                      : "bg-slate-900 text-white hover:bg-slate-800"
                  }`}
                >
                  {plan.cta}
                </a>
              </div>
            </Reveal>
          ))}
        </div>

        <p className="mt-10 text-center text-sm text-slate-500">
          Need a custom plan or marketing managed service?{" "}
          <a href={SUPPORT_MAILTO} className="font-medium text-orange-600 hover:underline">
            Talk to us →
          </a>
        </p>
      </Container>
    </section>
  );
}
