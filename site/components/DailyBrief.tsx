import Reveal from "@/components/Reveal";
import { Container } from "@/components/ui";

// The Daily Executive Brief — the product's soul (MANIFESTO). Shown as the next chapter
// and clearly badged "Coming soon" so we never over-promise (brand §8). Copy left,
// a realistic dark brief-card mock right.
export default function DailyBrief() {
  return (
    <section className="bg-white py-24">
      <Container>
        <div className="grid grid-cols-1 items-center gap-12 lg:grid-cols-2 lg:gap-16">
          {/* Copy */}
          <Reveal>
            <div>
              <p className="eyebrow mb-4 text-orange-600">The next chapter</p>
              <h2 className="text-3xl font-bold leading-[1.12] text-slate-900 sm:text-4xl">
                Open SmartSeller. <br />
                <span className="text-gradient">Know exactly what to do.</span>
              </h2>
              <p className="mt-5 text-lg leading-relaxed text-slate-500">
                Every morning, SmartSeller briefs you on what happened yesterday and the single best
                thing to do today — revenue, lost opportunities, and one-tap actions. No dashboards to
                dig through. The answers come to you.
              </p>
              <ul className="mt-6 space-y-3">
                {[
                  "What happened yesterday — revenue, orders, new customers",
                  "What you’re losing — abandoned carts, customers slipping away",
                  "Your next best action — recommended, ready in one tap",
                ].map((t) => (
                  <li key={t} className="flex items-start gap-3 text-slate-600">
                    <svg className="mt-0.5 h-5 w-5 shrink-0 text-orange-500" fill="currentColor" viewBox="0 0 20 20">
                      <path fillRule="evenodd" d="M16.707 5.293a1 1 0 010 1.414l-8 8a1 1 0 01-1.414 0l-4-4a1 1 0 011.414-1.414L8 12.586l7.293-7.293a1 1 0 011.414 0z" clipRule="evenodd" />
                    </svg>
                    <span className="text-[15px]">{t}</span>
                  </li>
                ))}
              </ul>
              <p className="mt-7 inline-flex items-center gap-2 rounded-full bg-orange-50 px-3.5 py-1.5 text-xs font-semibold uppercase tracking-wider text-orange-700">
                Coming soon · your AI Business Intelligence Manager
              </p>
            </div>
          </Reveal>

          {/* Brief card mock */}
          <Reveal delay={0.1}>
            <div className="grain relative overflow-hidden rounded-3xl bg-ink p-6 shadow-2xl shadow-[#5448d9]/20 sm:p-7">
              <div className="bg-dotgrid pointer-events-none absolute inset-0 opacity-30" />
              <div className="relative">
                {/* Header */}
                <div className="flex items-center justify-between">
                  <div>
                    <p className="text-sm font-semibold text-white">Good morning, Seema 👋</p>
                    <p className="text-xs text-slate-500">Tuesday · your daily brief</p>
                  </div>
                  <span className="inline-flex items-center gap-1.5 rounded-full bg-white/5 px-2.5 py-1 text-[10px] font-semibold uppercase tracking-wider text-slate-400">
                    Preview
                  </span>
                </div>

                {/* Yesterday stats */}
                <div className="mt-5 grid grid-cols-3 gap-2">
                  {[
                    { v: "₹12,400", l: "Revenue", up: "+18%" },
                    { v: "9", l: "Orders", up: "+2" },
                    { v: "4", l: "New customers", up: "+4" },
                  ].map((s) => (
                    <div key={s.l} className="rounded-xl border border-white/10 bg-white/[0.03] p-3">
                      <p className="text-lg font-bold text-white">{s.v}</p>
                      <p className="mt-0.5 text-[10px] text-slate-500">{s.l}</p>
                      <p className="mt-1 text-[10px] font-semibold text-[#23b486]">▲ {s.up}</p>
                    </div>
                  ))}
                </div>

                {/* Needs attention */}
                <div className="mt-4 rounded-xl border border-amber-400/20 bg-amber-400/[0.06] p-3.5">
                  <p className="text-[11px] font-semibold uppercase tracking-wider text-amber-300/90">
                    Needs your attention
                  </p>
                  <p className="mt-1.5 text-[13px] leading-relaxed text-slate-300">
                    3 customers haven’t ordered in 30 days · Hair Spa is nearly fully booked tomorrow.
                  </p>
                </div>

                {/* Recommended action */}
                <div
                  className="mt-3 rounded-xl p-4"
                  style={{ backgroundImage: "linear-gradient(135deg, #4f43d6 0%, #7b42e5 100%)" }}
                >
                  <p className="text-[11px] font-semibold uppercase tracking-wider text-white/80">
                    Recommended action
                  </p>
                  <p className="mt-1.5 text-sm font-medium leading-relaxed text-white">
                    Send a 10% win-back offer to those 3 customers — likely <b>+₹2,100</b> this week.
                  </p>
                  <div className="mt-3 inline-flex items-center gap-2 rounded-lg bg-white px-3.5 py-1.5 text-xs font-bold text-[#5448d9]">
                    Do it for me
                    <svg className="h-3.5 w-3.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2.5}>
                      <path strokeLinecap="round" strokeLinejoin="round" d="M5 12h14m-6-6l6 6-6 6" />
                    </svg>
                  </div>
                </div>
              </div>
            </div>
          </Reveal>
        </div>
      </Container>
    </section>
  );
}
