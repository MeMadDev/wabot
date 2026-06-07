import Link from "next/link";

const APP_URL = "https://wabot-sooty.vercel.app";
const SIGNUP_URL = `${APP_URL}/signup`;

const chatMessages = [
  { type: "in" as const, text: "Hi! 👋 Price for a hair spa?" },
  { type: "out" as const, text: "Hi Priya! ✨ Hair Spa starts at ₹799. Book today or tomorrow?" },
  { type: "in" as const, text: "Tomorrow at 3pm please!" },
  { type: "out" as const, text: "✅ Confirmed for tomorrow, 3PM! See you then 🎉" },
  { type: "in" as const, text: "Do you have any offers this week?" },
  { type: "out" as const, text: "Yes! 🎊 20% off all services. Applied to your booking!" },
];

function CheckIcon() {
  return (
    <svg className="w-4 h-4 text-emerald-400 shrink-0" fill="currentColor" viewBox="0 0 20 20">
      <path fillRule="evenodd" d="M16.707 5.293a1 1 0 010 1.414l-8 8a1 1 0 01-1.414 0l-4-4a1 1 0 011.414-1.414L8 12.586l7.293-7.293a1 1 0 011.414 0z" clipRule="evenodd" />
    </svg>
  );
}

function PhoneMockup() {
  return (
    <div className="relative flex justify-center animate-float">
      {/* Glow behind phone */}
      <div className="absolute -inset-6 bg-orange-500/20 blur-3xl rounded-full pointer-events-none" />

      {/* Phone frame */}
      <div className="relative bg-gradient-to-b from-slate-600 to-slate-800 rounded-[3rem] p-[3px] shadow-2xl shadow-black/60 w-72">
        <div className="bg-[#0B141A] rounded-[2.9rem] overflow-hidden">
          {/* Top notch bar */}
          <div className="bg-[#0B141A] h-7 flex items-center justify-center">
            <div className="w-20 h-4 bg-slate-900 rounded-full" />
          </div>

          {/* WhatsApp header */}
          <div className="bg-[#202C33] px-4 py-3 flex items-center gap-3">
            <div className="w-9 h-9 rounded-full bg-emerald-700 flex items-center justify-center text-white text-sm font-bold shrink-0">
              S
            </div>
            <div className="flex-1 min-w-0">
              <p className="text-white text-sm font-semibold truncate">Seema&#39;s Salon</p>
              <p className="text-emerald-400 text-xs flex items-center gap-1">
                <span className="w-1.5 h-1.5 bg-emerald-400 rounded-full animate-pulse" />
                online · AI bot
              </p>
            </div>
          </div>

          {/* Chat messages */}
          <div
            className="p-3 space-y-2 overflow-hidden"
            style={{
              background: "url(\"data:image/svg+xml,%3Csvg width='100' height='100' xmlns='http://www.w3.org/2000/svg'%3E%3Crect width='100' height='100' fill='%230B141A'/%3E%3C/svg%3E\")",
              backgroundColor: "#0B141A",
            }}
          >
            {chatMessages.map((m, i) => (
              <div
                key={i}
                className={`px-3 py-2 rounded-xl text-xs text-white leading-relaxed max-w-[80%] ${
                  m.type === "in"
                    ? "bg-[#202C33] rounded-tl-none"
                    : "bg-[#005C4B] rounded-tr-none ml-auto"
                }`}
              >
                {m.text}
              </div>
            ))}
          </div>

          {/* Input bar */}
          <div className="bg-[#0B141A] px-3 py-3 flex items-center gap-2">
            <div className="flex-1 bg-[#2A3942] rounded-full px-3 py-2 text-xs text-slate-500">
              Message...
            </div>
            <div className="w-8 h-8 rounded-full bg-emerald-600 flex items-center justify-center shrink-0">
              <svg className="w-4 h-4 text-white" fill="currentColor" viewBox="0 0 24 24">
                <path d="M2.01 21L23 12 2.01 3 2 10l15 2-15 2z" />
              </svg>
            </div>
          </div>

          {/* Bottom bar */}
          <div className="bg-[#0B141A] h-5 flex items-center justify-center">
            <div className="w-24 h-1 bg-slate-600 rounded-full" />
          </div>
        </div>
      </div>

      {/* Floating badge — booking confirmed */}
      <div className="absolute -right-4 top-1/3 bg-white rounded-2xl px-4 py-2.5 shadow-xl border border-slate-100 text-xs font-medium text-slate-800 flex items-center gap-2">
        <span className="w-6 h-6 bg-emerald-100 rounded-full flex items-center justify-center text-emerald-600 text-xs">✓</span>
        <div>
          <p className="font-semibold text-slate-900">Booking confirmed</p>
          <p className="text-slate-400 text-xs">Tomorrow, 3PM · Seema&#39;s</p>
        </div>
      </div>

      {/* Floating badge — new order */}
      <div className="absolute -left-4 bottom-1/3 bg-white rounded-2xl px-4 py-2.5 shadow-xl border border-slate-100 text-xs font-medium flex items-center gap-2">
        <span className="text-lg">🛍️</span>
        <div>
          <p className="font-semibold text-slate-900">New order</p>
          <p className="text-slate-400 text-xs">₹799 · Hair Spa</p>
        </div>
      </div>
    </div>
  );
}

export default function Hero() {
  return (
    <section className="min-h-screen bg-[#080E1C] relative overflow-hidden flex items-center">
      {/* Dot grid background */}
      <div
        className="absolute inset-0 opacity-30"
        style={{
          backgroundImage: "radial-gradient(circle, #334155 1px, transparent 1px)",
          backgroundSize: "36px 36px",
        }}
      />
      {/* Gradient blobs */}
      <div className="absolute top-1/3 -left-48 w-96 h-96 bg-orange-500/10 rounded-full blur-3xl pointer-events-none" />
      <div className="absolute bottom-1/4 -right-48 w-96 h-96 bg-blue-600/10 rounded-full blur-3xl pointer-events-none" />

      <div className="relative max-w-7xl mx-auto px-6 lg:px-8 pt-24 pb-16 w-full">
        <div className="flex flex-col lg:flex-row items-center gap-12 lg:gap-20">

          {/* Left: copy */}
          <div className="flex-1 text-center lg:text-left">
            {/* Badge */}
            <div className="inline-flex items-center gap-2 bg-orange-500/10 border border-orange-500/20 text-orange-400 text-sm px-4 py-2 rounded-full mb-8">
              <span className="w-2 h-2 bg-orange-500 rounded-full animate-pulse" />
              WhatsApp AI — live and deployed
            </div>

            {/* Headline */}
            <h1 className="text-5xl lg:text-6xl xl:text-7xl font-bold text-white leading-[1.1] tracking-tight mb-6">
              Grow your<br />
              business.<br />
              <span className="bg-gradient-to-r from-orange-400 via-orange-500 to-amber-400 bg-clip-text text-transparent">
                Automatically.
              </span>
            </h1>

            {/* Sub-headline */}
            <p className="text-lg lg:text-xl text-slate-400 max-w-xl mb-10 leading-relaxed">
              WhatsApp AI that handles enquiries, takes orders, and books appointments —
              even at 2AM. Built for Indian salons, boutiques, clinics, and small businesses.
            </p>

            {/* CTAs */}
            <div className="flex flex-col sm:flex-row gap-4 justify-center lg:justify-start mb-12">
              <a
                href={SIGNUP_URL}
                className="bg-orange-500 hover:bg-orange-600 text-white font-semibold px-8 py-4 rounded-xl transition-all hover:shadow-xl hover:shadow-orange-500/30 text-center text-base"
              >
                Start Free Trial →
              </a>
              <a
                href="#how-it-works"
                className="border border-slate-600 hover:border-slate-400 text-slate-300 hover:text-white font-semibold px-8 py-4 rounded-xl transition-all text-center text-base"
              >
                See how it works ↓
              </a>
            </div>

            {/* Trust signals */}
            <div className="flex flex-wrap items-center gap-6 justify-center lg:justify-start">
              {[
                "Free 30-day trial",
                "No credit card needed",
                "Live in 5 minutes",
              ].map((t) => (
                <div key={t} className="flex items-center gap-2 text-slate-400 text-sm">
                  <CheckIcon />
                  {t}
                </div>
              ))}
            </div>
          </div>

          {/* Right: phone mockup */}
          <div className="flex-shrink-0 w-full max-w-xs lg:max-w-none lg:w-auto">
            <PhoneMockup />
          </div>
        </div>

        {/* Stats bar */}
        <div className="mt-20 grid grid-cols-2 md:grid-cols-4 gap-px bg-slate-800 rounded-2xl overflow-hidden">
          {[
            { value: "63M+", label: "MSMEs in India need this" },
            { value: "₹0", label: "To start — free trial" },
            { value: "5 min", label: "Average setup time" },
            { value: "24/7", label: "Your AI bot is always on" },
          ].map((s) => (
            <div key={s.label} className="bg-[#0D1526] px-6 py-5 text-center">
              <p className="text-2xl font-bold text-orange-400">{s.value}</p>
              <p className="text-slate-500 text-xs mt-1">{s.label}</p>
            </div>
          ))}
        </div>
      </div>
    </section>
  );
}
