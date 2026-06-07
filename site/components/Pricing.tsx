const APP_URL = "https://wabot-sooty.vercel.app";
const SIGNUP_URL = `${APP_URL}/signup`;

type Plan = {
  name: string;
  price: string;
  period: string;
  description: string;
  highlight: boolean;
  cta: string;
  ctaHref: string;
  included: string[];
  notIncluded: string[];
};

const plans: Plan[] = [
  {
    name: "Starter",
    price: "₹999",
    period: "/month",
    description: "Perfect for getting started. WhatsApp AI that handles enquiries automatically.",
    highlight: false,
    cta: "Start Free Trial",
    ctaHref: SIGNUP_URL,
    included: [
      "WhatsApp AI chatbot",
      "Product catalog (up to 50 items)",
      "500 AI conversations/month",
      "Staff inbox + manual reply",
      "Basic website storefront",
      "Email support",
    ],
    notIncluded: ["Instagram automation", "Digital marketing", "Multi-staff access"],
  },
  {
    name: "Growth",
    price: "₹2,499",
    period: "/month",
    description: "The full platform. WhatsApp + website + Instagram + CRM, all working together.",
    highlight: true,
    cta: "Start Free Trial",
    ctaHref: SIGNUP_URL,
    included: [
      "Everything in Starter",
      "2,000 AI conversations/month",
      "Instagram DM automation",
      "Comment-to-DM funnels",
      "Full CRM (customer history)",
      "Broadcast campaigns",
      "Priority support",
    ],
    notIncluded: ["Digital marketing management"],
  },
  {
    name: "Pro",
    price: "₹4,999",
    period: "/month",
    description: "Unlimited conversations, multi-staff, and marketing — for serious growth.",
    highlight: false,
    cta: "Contact Us",
    ctaHref: "mailto:hello@onlinedukan.in",
    included: [
      "Everything in Growth",
      "Unlimited AI conversations",
      "Multi-staff access",
      "Digital marketing dashboard",
      "WhatsApp broadcast campaigns",
      "Dedicated account manager",
      "Custom domain support",
    ],
    notIncluded: [],
  },
];

function IncludedIcon({ highlighted }: { highlighted: boolean }) {
  return (
    <svg
      className={`w-4 h-4 mt-0.5 shrink-0 ${highlighted ? "text-orange-200" : "text-emerald-500"}`}
      fill="currentColor"
      viewBox="0 0 20 20"
    >
      <path
        fillRule="evenodd"
        d="M16.707 5.293a1 1 0 010 1.414l-8 8a1 1 0 01-1.414 0l-4-4a1 1 0 011.414-1.414L8 12.586l7.293-7.293a1 1 0 011.414 0z"
        clipRule="evenodd"
      />
    </svg>
  );
}

function ExcludedIcon({ highlighted }: { highlighted: boolean }) {
  return (
    <svg
      className={`w-4 h-4 mt-0.5 shrink-0 ${highlighted ? "text-orange-300/50" : "text-slate-300"}`}
      fill="currentColor"
      viewBox="0 0 20 20"
    >
      <path
        fillRule="evenodd"
        d="M4.293 4.293a1 1 0 011.414 0L10 8.586l4.293-4.293a1 1 0 111.414 1.414L11.414 10l4.293 4.293a1 1 0 01-1.414 1.414L10 11.414l-4.293 4.293a1 1 0 01-1.414-1.414L8.586 10 4.293 5.707a1 1 0 010-1.414z"
        clipRule="evenodd"
      />
    </svg>
  );
}

export default function Pricing() {
  return (
    <section id="pricing" className="py-24 bg-slate-50">
      <div className="max-w-7xl mx-auto px-6 lg:px-8">

        <div className="text-center mb-16">
          <p className="text-orange-500 font-semibold text-sm tracking-wide uppercase mb-3">
            Pricing
          </p>
          <h2 className="text-3xl lg:text-4xl font-bold text-slate-900 mb-4">
            Simple, transparent pricing
          </h2>
          <p className="text-lg text-slate-500 max-w-2xl mx-auto">
            No hidden fees. No per-message charges. Start free, upgrade when you&#39;re ready.
          </p>
          <p className="text-sm text-slate-400 mt-2">
            + ₹2,000–5,000 one-time setup fee (catalog setup, bot training, website launch)
          </p>
        </div>

        <div className="grid grid-cols-1 md:grid-cols-3 gap-8 items-start">
          {plans.map((plan) => (
            <div
              key={plan.name}
              className={`rounded-2xl p-8 flex flex-col relative ${
                plan.highlight
                  ? "bg-orange-500 shadow-2xl shadow-orange-500/30"
                  : "bg-white border border-slate-200"
              }`}
            >
              {plan.highlight && (
                <div className="absolute -top-4 left-1/2 -translate-x-1/2 bg-slate-900 text-white text-xs font-bold px-5 py-1.5 rounded-full tracking-wide">
                  MOST POPULAR
                </div>
              )}

              <div className="mb-6">
                <h3 className={`text-xl font-bold mb-1 ${plan.highlight ? "text-white" : "text-slate-900"}`}>
                  {plan.name}
                </h3>
                <div className="flex items-baseline gap-1 mb-3">
                  <span className={`text-4xl font-bold ${plan.highlight ? "text-white" : "text-slate-900"}`}>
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

              <ul className="space-y-3 mb-8 flex-1">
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
                className={`block text-center font-semibold py-3.5 rounded-xl transition-all ${
                  plan.highlight
                    ? "bg-white text-orange-600 hover:bg-orange-50"
                    : "bg-orange-500 text-white hover:bg-orange-600"
                }`}
              >
                {plan.cta}
              </a>
            </div>
          ))}
        </div>

        <p className="text-center text-slate-500 text-sm mt-10">
          Need a custom plan or marketing managed service?{" "}
          <a href="mailto:hello@onlinedukan.in" className="text-orange-500 hover:underline font-medium">
            Talk to us →
          </a>
        </p>
      </div>
    </section>
  );
}
