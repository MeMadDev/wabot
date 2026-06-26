import Reveal from "@/components/Reveal";
import Meera from "@/components/Meera";
import { Container, SectionHeading } from "@/components/ui";

type Problem = {
  title: string;
  description: string;
  icon: React.ReactNode;
  fix?: string;
};

const MoonIcon = (
  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={1.8} className="h-6 w-6">
    <path d="M21 12.8A9 9 0 1111.2 3a7 7 0 009.8 9.8Z" strokeLinejoin="round" />
  </svg>
);
const GlobeIcon = (
  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={1.8} className="h-6 w-6">
    <circle cx="12" cy="12" r="9" />
    <path d="M3 12h18M12 3c2.5 2.5 2.5 15 0 18M12 3c-2.5 2.5-2.5 15 0 18" />
  </svg>
);
const HeartIcon = (
  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={1.8} className="h-6 w-6">
    <path d="M19.5 5.5a4.6 4.6 0 00-7-.5L12 6l-.5-1a4.6 4.6 0 00-7 .5c-1.6 2 .1 5 2 7l5.5 5 5.5-5c1.9-2 3.6-5 2-7Z" strokeLinejoin="round" />
  </svg>
);

const problems: Problem[] = [
  {
    title: "Answering WhatsApp at 2 AM",
    description:
      "Every missed message is a lost customer — but you can't be on your phone 24/7. Your business can't scale when the owner is always on call.",
    icon: MoonIcon,
  },
  {
    title: "No website that actually works",
    description:
      "You need to show up on Google, but Shopify is expensive and too complex. Most small businesses have nothing — or a dead page nobody visits.",
    icon: GlobeIcon,
    fix: "We build it for you. Pre-built templates, zero code — add your products and we design, host, and rank it on Google.",
  },
  {
    title: "Instagram followers, zero sales",
    description:
      "300 likes, 0 orders. Customers ask prices in DMs — you reply to each by hand, for hours. Most never convert. All that effort, wasted.",
    icon: HeartIcon,
  },
];

export default function Problem() {
  return (
    <section className="bg-paper-warm py-24">
      <Container>
        <Reveal>
          <SectionHeading
            eyebrow="The problem"
            title="Sound familiar?"
            sub="India has 63 million small businesses. Most are trapped in the same three problems — and they don't have to be."
            className="mb-10"
          />
        </Reveal>

        {/* Meet Meera — overwhelmed. The same owner shows up thriving in the closing CTA. */}
        <Reveal>
          <div className="mb-14 flex justify-center">
            <Meera mood="overwhelmed" className="h-52 w-52 sm:h-60 sm:w-60" />
          </div>
        </Reveal>

        <div className="grid grid-cols-1 gap-6 md:grid-cols-3">
          {problems.map((p, i) => (
            <Reveal key={p.title} delay={i * 0.1} className="h-full">
              <div className="card-light flex h-full flex-col p-8">
                <div className="mb-6 flex h-12 w-12 items-center justify-center rounded-xl bg-slate-900 text-white">
                  {p.icon}
                </div>
                <h3 className="mb-3 text-lg font-semibold leading-snug text-slate-900">{p.title}</h3>
                <p className="flex-1 text-sm leading-relaxed text-slate-600">{p.description}</p>

                {p.fix && (
                  <div className="mt-6 flex items-start gap-2.5 rounded-xl border border-emerald-200 bg-emerald-50/70 px-4 py-3">
                    <svg className="mt-0.5 h-4 w-4 shrink-0 text-emerald-600" fill="currentColor" viewBox="0 0 20 20">
                      <path fillRule="evenodd" d="M16.707 5.293a1 1 0 010 1.414l-8 8a1 1 0 01-1.414 0l-4-4a1 1 0 011.414-1.414L8 12.586l7.293-7.293a1 1 0 011.414 0z" clipRule="evenodd" />
                    </svg>
                    <p className="text-xs font-medium leading-relaxed text-emerald-800">
                      <span className="font-semibold">Our fix:</span> {p.fix}
                    </p>
                  </div>
                )}
              </div>
            </Reveal>
          ))}
        </div>

        <div className="mt-12 text-center">
          <p className="text-lg text-slate-500">
            SmartSeller handles all three — and the rest.{" "}
            <a href="/#what-it-does" className="font-semibold text-orange-600 hover:underline">
              See how →
            </a>
          </p>
        </div>
      </Container>
    </section>
  );
}
