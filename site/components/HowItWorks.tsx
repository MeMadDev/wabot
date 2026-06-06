const APP_URL = "https://wabot-sooty.vercel.app";

const steps = [
  {
    number: "01",
    title: "Sign up in 30 seconds",
    description:
      "Create your account. No credit card needed. Start with a free 30-day trial — full access to all features from day one.",
    detail: "Just your name, email, and business name. That's it.",
  },
  {
    number: "02",
    title: "AI builds your bot from your website",
    description:
      "Paste your business website URL. Our AI scrapes it, reads your services and prices, and drafts your entire bot — templates, responses, and product catalog — in under a minute.",
    detail: "No prompt engineering. No manual setup. The AI does the work.",
  },
  {
    number: "03",
    title: "Go live on WhatsApp",
    description:
      "Connect your WhatsApp number. Your AI bot goes live. It starts handling customer enquiries, bookings, and orders automatically — so you don't have to.",
    detail: "You see every conversation and can step in anytime from the staff inbox.",
  },
];

export default function HowItWorks() {
  return (
    <section id="how-it-works" className="py-24 bg-[#080E1C] relative overflow-hidden">
      {/* Ambient glow */}
      <div className="absolute top-0 left-1/4 w-96 h-96 bg-orange-500/5 rounded-full blur-3xl pointer-events-none" />
      <div className="absolute bottom-0 right-1/4 w-96 h-96 bg-blue-500/5 rounded-full blur-3xl pointer-events-none" />

      <div className="relative max-w-7xl mx-auto px-6 lg:px-8">
        <div className="text-center mb-16">
          <p className="text-orange-500 font-semibold text-sm tracking-wide uppercase mb-3">
            Getting Started
          </p>
          <h2 className="text-3xl lg:text-4xl font-bold text-white mb-4">
            Up and running in{" "}
            <span className="text-orange-500">5 minutes</span>
          </h2>
          <p className="text-lg text-slate-400 max-w-2xl mx-auto">
            No tech skills needed. If you can use WhatsApp, you can set up OnlineDukan.
          </p>
        </div>

        <div className="grid grid-cols-1 md:grid-cols-3 gap-8 lg:gap-12 mb-16">
          {steps.map((step, i) => (
            <div key={step.number} className="relative">
              {/* Connector line (desktop only, between steps) */}
              {i < steps.length - 1 && (
                <div className="hidden md:block absolute top-7 left-full w-full h-px bg-gradient-to-r from-orange-500/30 to-transparent -translate-y-0.5 z-0" />
              )}

              <div className="relative z-10 flex flex-col items-center text-center md:items-start md:text-left">
                <div className="w-14 h-14 rounded-2xl bg-orange-500/10 border border-orange-500/20 flex items-center justify-center mb-6 shrink-0">
                  <span className="text-orange-400 text-xl font-bold">{step.number}</span>
                </div>
                <h3 className="text-xl font-semibold text-white mb-3">{step.title}</h3>
                <p className="text-slate-400 leading-relaxed mb-3 text-sm">{step.description}</p>
                <p className="text-slate-600 text-sm italic">{step.detail}</p>
              </div>
            </div>
          ))}
        </div>

        {/* Demo preview box */}
        <div className="bg-[#0D1526] border border-slate-800 rounded-2xl p-8 lg:p-12 flex flex-col lg:flex-row items-center gap-8">
          <div className="flex-1">
            <div className="flex items-center gap-2 mb-3">
              <span className="w-2 h-2 bg-orange-500 rounded-full animate-pulse" />
              <p className="text-orange-400 text-sm font-medium">Try it right now</p>
            </div>
            <h3 className="text-2xl font-bold text-white mb-3">
              See your AI bot in action — before you connect WhatsApp
            </h3>
            <p className="text-slate-400 leading-relaxed mb-2">
              Create a bot from your website URL. Chat with it in our in-app test panel. Only connect
              WhatsApp when you&#39;re happy with how it responds.
            </p>
            <p className="text-slate-500 text-sm">
              No phone number required to start.
            </p>
          </div>
          <div className="flex-shrink-0">
            <a
              href={APP_URL}
              className="inline-block bg-orange-500 hover:bg-orange-600 text-white font-semibold px-10 py-4 rounded-xl transition-all hover:shadow-xl hover:shadow-orange-500/25 whitespace-nowrap"
            >
              Start your free trial →
            </a>
          </div>
        </div>
      </div>
    </section>
  );
}
