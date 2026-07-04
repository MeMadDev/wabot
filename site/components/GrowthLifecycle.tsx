import React from "react";
import Reveal, { RevealGroup, RevealItem } from "@/components/Reveal";
import { Container, SectionHeading } from "@/components/ui";

// The Business Growth Lifecycle (MANIFESTO). The product organised by the customer
// journey, not by features. Each stage notes what SmartSeller does for you — and
// stays honest about what's live vs coming (brand §8).
type Stage = {
  n: string;
  name: string;
  line: string;
  points: string[];
  live: boolean;
  icon: React.ReactNode;
};

const STAGES: Stage[] = [
  {
    n: "01",
    name: "Discover",
    line: "Customers find you.",
    points: [
      "SEO storefront on Google",
      "Instagram DMs & comments (coming soon)",
      "Ads (rolling out)",
      "Scan-to-chat QR codes",
    ],
    live: true,
    icon: (
      <svg className="h-5 w-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={1.8}>
        <path strokeLinecap="round" strokeLinejoin="round" d="M21 21l-4.35-4.35M11 19a8 8 0 110-16 8 8 0 010 16z" />
      </svg>
    ),
  },
  {
    n: "02",
    name: "Engage",
    line: "“What’s the price?”",
    points: ["Answers instantly, 24/7", "Shares catalogue + photos", "Recommends the right product"],
    live: true,
    icon: (
      <svg className="h-5 w-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={1.8}>
        <path strokeLinecap="round" strokeLinejoin="round" d="M8 10h.01M12 10h.01M16 10h.01M21 12a8 8 0 01-11.5 7.2L3 21l1.8-6.5A8 8 0 1121 12z" />
      </svg>
    ),
  },
  {
    n: "03",
    name: "Convert",
    line: "Customer decides to buy.",
    points: ["Payment link + confirmation", "Order created automatically", "Invoice & delivery (rolling out)"],
    live: true,
    icon: (
      <svg className="h-5 w-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={1.8}>
        <path strokeLinecap="round" strokeLinejoin="round" d="M9 12l2 2 4-4m6 2a9 9 0 11-18 0 9 9 0 0118 0z" />
      </svg>
    ),
  },
  {
    n: "04",
    name: "Deliver",
    line: "Get it to their door.",
    points: ["Order & delivery updates", "Asks for a Google review", "Collects private feedback"],
    live: true,
    icon: (
      <svg className="h-5 w-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={1.8}>
        <path strokeLinecap="round" strokeLinejoin="round" d="M11.049 2.927c.3-.921 1.603-.921 1.902 0l1.519 4.674a1 1 0 00.95.69h4.915c.969 0 1.371 1.24.588 1.81l-3.976 2.888a1 1 0 00-.363 1.118l1.518 4.674c.3.922-.755 1.688-1.538 1.118l-3.976-2.888a1 1 0 00-1.176 0l-3.976 2.888c-.783.57-1.838-.196-1.538-1.118l1.518-4.674a1 1 0 00-.363-1.118L2.05 10.79c-.783-.57-.38-1.81.588-1.81h4.914a1 1 0 00.951-.69l1.518-4.674z" />
      </svg>
    ),
  },
  {
    n: "05",
    name: "Grow",
    line: "The relationship continues.",
    points: ["Win-back & repeat-purchase nudges", "Personalised campaigns", "Loyalty that runs itself"],
    live: false,
    icon: (
      <svg className="h-5 w-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={1.8}>
        <path strokeLinecap="round" strokeLinejoin="round" d="M13 7h8m0 0v8m0-8l-8 8-4-4-6 6" />
      </svg>
    ),
  },
];

export default function GrowthLifecycle() {
  return (
    // orange-50 tint (v2.5): Pricing moved above this section (white band) and
    // FAQ below stays paper-warm — the tint keeps the no-adjacent-repeat rhythm.
    <section id="lifecycle" className="bg-orange-50 py-24">
      <Container>
        <Reveal>
          <SectionHeading
            eyebrow="The Business Growth Lifecycle"
            title={
              <>
                Every customer, handled end to end.
              </>
            }
            sub="Those five channels run one journey. From the first “hi” to the repeat order, SmartSeller handles every stage for you, so no lead falls through and growth never stops after the first sale."
            className="mb-16"
          />
        </Reveal>

        <div className="relative">
          {/* Connecting line through the stages (desktop) */}
          <div className="pointer-events-none absolute left-0 right-0 top-[2.1rem] hidden h-px bg-gradient-to-r from-transparent via-slate-300 to-transparent lg:block" />

          <RevealGroup stagger={0.08} className="grid grid-cols-1 gap-6 sm:grid-cols-2 lg:grid-cols-5 lg:gap-4">
            {STAGES.map((s) => (
              <RevealItem key={s.name} className="h-full">
                <div className="relative flex h-full flex-col rounded-2xl border border-slate-200 bg-white p-6">
                  <div className="mb-4 flex items-center justify-between">
                    <span
                      className="flex h-11 w-11 items-center justify-center rounded-xl text-white shadow-sm"
                      style={{ backgroundImage: "linear-gradient(135deg, #5448d9 0%, #7b42e5 100%)" }}
                    >
                      {s.icon}
                    </span>
                    <span className="text-2xl font-bold text-slate-200">{s.n}</span>
                  </div>
                  <div className="mb-1 flex items-center gap-2">
                    <h3 className="text-lg font-bold text-slate-900">{s.name}</h3>
                    {!s.live && (
                      <span className="rounded-full bg-orange-50 px-2 py-0.5 text-[10px] font-semibold uppercase text-orange-700">
                        Soon
                      </span>
                    )}
                  </div>
                  <p className="mb-4 text-sm font-medium text-slate-500">{s.line}</p>
                  <ul className="mt-auto space-y-2 text-[13px] text-slate-600">
                    {s.points.map((p) => (
                      <li key={p} className="flex items-start gap-2">
                        <span className="mt-1.5 h-1 w-1 shrink-0 rounded-full bg-[#23b486]" />
                        <span>{p}</span>
                      </li>
                    ))}
                  </ul>
                </div>
              </RevealItem>
            ))}
          </RevealGroup>
        </div>
      </Container>
    </section>
  );
}
