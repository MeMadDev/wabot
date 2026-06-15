import { SIGNUP_URL } from "@/lib/config";
import { Container } from "@/components/ui";

const chatMessages = [
  { type: "in" as const, text: "Hi! 👋 Price for a hair spa?" },
  { type: "out" as const, text: "Hi Priya! ✨ Hair Spa starts at ₹799. Book today or tomorrow?" },
  { type: "in" as const, text: "Tomorrow at 3pm please!" },
  { type: "out" as const, text: "✅ Confirmed for tomorrow, 3PM! See you then 🎉" },
  { type: "in" as const, text: "Any offers this week?" },
  { type: "out" as const, text: "Yes! 🎊 20% off all services — applied to your booking." },
];

function CheckIcon() {
  return (
    <svg className="h-4 w-4 shrink-0 text-emerald-400" fill="currentColor" viewBox="0 0 20 20">
      <path
        fillRule="evenodd"
        d="M16.707 5.293a1 1 0 010 1.414l-8 8a1 1 0 01-1.414 0l-4-4a1 1 0 011.414-1.414L8 12.586l7.293-7.293a1 1 0 011.414 0z"
        clipRule="evenodd"
      />
    </svg>
  );
}

function PhoneMockup() {
  return (
    <div className="relative flex animate-float justify-center">
      {/* Layered glow behind the phone */}
      <div className="pointer-events-none absolute -inset-10 rounded-full bg-orange-500/25 blur-3xl" />
      <div className="pointer-events-none absolute -inset-2 rounded-full bg-emerald-500/10 blur-2xl" />

      {/* Phone frame */}
      <div className="relative w-72 rounded-[3rem] bg-gradient-to-b from-slate-700 to-slate-900 p-[3px] shadow-2xl shadow-black/60">
        <div className="overflow-hidden rounded-[2.9rem] bg-[#0B141A]">
          {/* Notch */}
          <div className="flex h-7 items-center justify-center bg-[#0B141A]">
            <div className="h-4 w-20 rounded-full bg-black/70" />
          </div>

          {/* WhatsApp header */}
          <div className="flex items-center gap-3 bg-[#202C33] px-4 py-3">
            <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-emerald-700 text-sm font-bold text-white">
              S
            </div>
            <div className="min-w-0 flex-1">
              <p className="truncate text-sm font-semibold text-white">Seema&#39;s Salon</p>
              <p className="flex items-center gap-1 text-xs text-emerald-400">
                <span className="h-1.5 w-1.5 animate-pulse rounded-full bg-emerald-400" />
                online · AI bot
              </p>
            </div>
          </div>

          {/* Chat */}
          <div className="space-y-2 overflow-hidden bg-[#0B141A] p-3">
            {chatMessages.map((m, i) => (
              <div
                key={i}
                className={`max-w-[82%] rounded-xl px-3 py-2 text-xs leading-relaxed text-white ${
                  m.type === "in"
                    ? "rounded-tl-none bg-[#202C33]"
                    : "ml-auto rounded-tr-none bg-[#005C4B]"
                }`}
              >
                {m.text}
              </div>
            ))}
          </div>

          {/* Input bar */}
          <div className="flex items-center gap-2 bg-[#0B141A] px-3 py-3">
            <div className="flex-1 rounded-full bg-[#2A3942] px-3 py-2 text-xs text-slate-500">
              Message…
            </div>
            <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-emerald-600">
              <svg className="h-4 w-4 text-white" fill="currentColor" viewBox="0 0 24 24">
                <path d="M2.01 21L23 12 2.01 3 2 10l15 2-15 2z" />
              </svg>
            </div>
          </div>
          <div className="flex h-5 items-center justify-center bg-[#0B141A]">
            <div className="h-1 w-24 rounded-full bg-slate-700" />
          </div>
        </div>
      </div>

      {/* Floating proof badges */}
      <div className="absolute -right-5 top-[28%] flex items-center gap-2 rounded-2xl border border-slate-100 bg-white px-4 py-2.5 shadow-xl">
        <span className="flex h-6 w-6 items-center justify-center rounded-full bg-emerald-100 text-xs text-emerald-600">
          ✓
        </span>
        <div className="text-xs">
          <p className="font-semibold text-slate-900">Booking confirmed</p>
          <p className="text-slate-400">Tomorrow, 3PM · Seema&#39;s</p>
        </div>
      </div>

      <div className="absolute -left-5 bottom-[26%] flex items-center gap-2 rounded-2xl border border-slate-100 bg-white px-4 py-2.5 shadow-xl">
        <span className="text-lg">🛍️</span>
        <div className="text-xs">
          <p className="font-semibold text-slate-900">New order · ₹799</p>
          <p className="text-slate-400">Paid online · Hair Spa</p>
        </div>
      </div>
    </div>
  );
}

export default function Hero() {
  return (
    <section className="grain relative isolate overflow-hidden bg-ink">
      {/* Background system: dot grid + colored glows + bottom fade into the page */}
      <div className="bg-dotgrid pointer-events-none absolute inset-0 opacity-60" />
      <div className="pointer-events-none absolute -left-40 top-24 h-[28rem] w-[28rem] rounded-full bg-orange-500/15 blur-[120px]" />
      <div className="pointer-events-none absolute -right-40 top-1/3 h-[28rem] w-[28rem] rounded-full bg-blue-600/15 blur-[120px]" />
      <div className="pointer-events-none absolute inset-x-0 bottom-0 h-32 bg-gradient-to-b from-transparent to-[#080e1c]" />

      <Container className="relative w-full pb-20 pt-32 lg:pb-28 lg:pt-36">
        <div className="flex flex-col items-center gap-14 lg:flex-row lg:gap-20">
          {/* Copy */}
          <div className="flex-1 text-center lg:text-left">
            <div className="mb-6 inline-flex items-center gap-2 rounded-full border border-white/10 bg-white/5 px-4 py-1.5 text-xs font-medium text-slate-300 backdrop-blur">
              <span className="relative flex h-2 w-2">
                <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-emerald-400 opacity-75" />
                <span className="relative inline-flex h-2 w-2 rounded-full bg-emerald-400" />
              </span>
              Website · Online store · WhatsApp AI — one platform
            </div>

            <h1 className="text-5xl font-bold leading-[1.05] tracking-tight text-white sm:text-6xl xl:text-7xl">
              Grow your
              <br />
              business.
              <br />
              <span className="text-gradient">Automatically.</span>
            </h1>

            <p className="mx-auto mt-6 max-w-xl text-lg leading-relaxed text-slate-400 lg:mx-0">
              One platform builds your{" "}
              <span className="text-slate-200">website, online store and WhatsApp AI</span> — it
              takes orders, books appointments and answers customers in Hindi, Hinglish or English,
              24/7. Built for India&apos;s salons, boutiques, clinics and small shops.
            </p>

            <div className="mt-9 flex flex-col justify-center gap-3 sm:flex-row lg:justify-start">
              <a href={SIGNUP_URL} className="btn-primary">
                Start free trial →
              </a>
              <a href="#how-it-works" className="btn-ghost-dark">
                See how it works
              </a>
            </div>

            <div className="mt-9 flex flex-wrap items-center justify-center gap-x-6 gap-y-3 lg:justify-start">
              {["Free 30-day trial", "No credit card needed", "Live in 5 minutes"].map((t) => (
                <div key={t} className="flex items-center gap-2 text-sm text-slate-400">
                  <CheckIcon />
                  {t}
                </div>
              ))}
            </div>
          </div>

          {/* Mockup */}
          <div className="w-full max-w-xs flex-shrink-0 lg:w-auto lg:max-w-none">
            <PhoneMockup />
          </div>
        </div>

        {/* Stats bar */}
        <div className="mt-20 grid grid-cols-2 gap-px overflow-hidden rounded-2xl border border-white/10 bg-white/5 md:grid-cols-4">
          {[
            { value: "63M+", label: "Indian MSMEs need this" },
            { value: "₹0", label: "To start — free trial" },
            { value: "5 min", label: "Average setup time" },
            { value: "24/7", label: "Your AI is always on" },
          ].map((s) => (
            <div key={s.label} className="bg-[#0c1422] px-6 py-6 text-center">
              <p className="text-2xl font-bold text-orange-400 sm:text-3xl">{s.value}</p>
              <p className="mt-1 text-xs text-slate-500">{s.label}</p>
            </div>
          ))}
        </div>
      </Container>
    </section>
  );
}
