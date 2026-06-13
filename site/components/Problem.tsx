import Reveal from "@/components/Reveal";

const problems = [
  {
    emoji: "🌙",
    title: "Answering WhatsApp at 2AM",
    description:
      "Every missed message is a lost customer. But you can't be on your phone 24/7. Your business can't scale when the owner is always on call.",
    border: "border-red-200",
    bg: "bg-red-50",
    iconBg: "bg-red-100",
    advantage: null,
  },
  {
    emoji: "🌐",
    title: "No website that works",
    description:
      "You need Google visibility, but Shopify is expensive and too complex. Most small businesses have nothing — or a dead page nobody visits.",
    border: "border-amber-200",
    bg: "bg-amber-50",
    iconBg: "bg-amber-100",
    advantage: {
      icon: "✨",
      text: "Our fix: Pre-built templates, zero code. Add your products and services — we design, host, and rank it on Google for you.",
    },
  },
  {
    emoji: "📸",
    title: "Instagram followers, zero sales",
    description:
      "300 likes. 0 orders. Customers ask prices in DMs — you reply to each one by hand, for hours. Most never convert. All that effort, wasted.",
    border: "border-purple-200",
    bg: "bg-purple-50",
    iconBg: "bg-purple-100",
    advantage: null,
  },
];

export default function Problem() {
  return (
    <section className="py-24 bg-slate-50">
      <div className="max-w-7xl mx-auto px-6 lg:px-8">
        <Reveal className="text-center mb-16">
          <p className="text-orange-500 font-semibold text-sm tracking-wide uppercase mb-3">
            The Problem
          </p>
          <h2 className="text-3xl lg:text-4xl font-bold text-slate-900 mb-4">
            Sound familiar?
          </h2>
          <p className="text-lg text-slate-500 max-w-2xl mx-auto">
            India has 63 million small businesses. Most of them are trapped in the same three
            problems — and they don&#39;t have to be.
          </p>
        </Reveal>

        <div className="grid grid-cols-1 md:grid-cols-3 gap-6 lg:gap-8">
          {problems.map((p, i) => (
            <Reveal key={p.title} delay={i * 0.1} className="h-full">
            <div
              className={`h-full border ${p.border} ${p.bg} rounded-2xl p-8 flex flex-col hover:shadow-md transition-shadow`}
            >
              <div className={`w-12 h-12 ${p.iconBg} rounded-xl flex items-center justify-center text-2xl mb-5 shrink-0`}>
                {p.emoji}
              </div>
              <h3 className="text-lg font-semibold text-slate-900 mb-3 leading-snug">
                {p.title}
              </h3>
              <p className="text-slate-600 leading-relaxed text-sm flex-1">
                {p.description}
              </p>

              {p.advantage && (
                <div className="mt-5 bg-white/70 border border-emerald-200 rounded-xl px-4 py-3 flex items-start gap-2">
                  <span className="text-base shrink-0">{p.advantage.icon}</span>
                  <p className="text-emerald-800 text-xs leading-relaxed font-medium">
                    {p.advantage.text}
                  </p>
                </div>
              )}
            </div>
            </Reveal>
          ))}
        </div>

        <div className="text-center mt-12">
          <p className="text-slate-500 text-lg">
            SmartSeller solves all three.{" "}
            <a href="#features" className="text-orange-500 font-semibold hover:underline">
              See how →
            </a>
          </p>
        </div>
      </div>
    </section>
  );
}
