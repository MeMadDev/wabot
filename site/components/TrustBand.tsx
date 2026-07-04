import Reveal from "@/components/Reveal";

// Honest, animated credibility strip — NO invented customers, counts or
// testimonials (we have zero customers today; nothing here may pretend
// otherwise). Instead: a smooth marquee of what SmartSeller genuinely handles
// (live features only) plus who it's built for, under a live-green "always-on"
// pulse — the one sanctioned use of Live Green (an active/online signal).
const outcomes = [
  "Replies on WhatsApp in seconds",
  "Takes orders while you sleep",
  "Books appointments automatically",
  "Runs your online store",
  "Sends order updates on WhatsApp",
  "Collects Google reviews",
  "Speaks Hindi, Hinglish & English",
  "Built for salons, boutiques, clinics & home chefs",
];

function Item({ text, clone = false }: { text: string; clone?: boolean }) {
  return (
    <span
      aria-hidden={clone || undefined}
      className={`${clone ? "marquee-clone " : ""}flex shrink-0 items-center gap-3 pr-8 md:pr-12`}
    >
      <span className="h-1 w-1 shrink-0 rounded-full bg-orange-300" />
      <span className="whitespace-nowrap text-sm font-medium text-slate-600">{text}</span>
    </span>
  );
}

export default function TrustBand() {
  return (
    <section className="overflow-hidden border-b border-slate-100 bg-white">
      <Reveal y={14} blur={false}>
        <div className="py-8">
          <p className="mb-6 flex items-center justify-center gap-2.5 px-6 text-center text-xs font-semibold uppercase tracking-[0.18em] text-slate-400">
            <span className="relative flex h-2 w-2 shrink-0">
              <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-[#23b486] opacity-60" />
              <span className="relative inline-flex h-2 w-2 rounded-full bg-[#23b486]" />
            </span>
            SmartSeller is on the job — around the clock
          </p>

          {/* Seamless marquee: content rendered twice (clones aria-hidden), track
              slides -50%. Pauses on hover; wraps statically under reduced motion. */}
          <div className="marquee-group marquee-mask relative">
            <div className="marquee-track animate-marquee flex w-max items-center [animation-duration:44s]">
              {outcomes.map((t) => (
                <Item key={t} text={t} />
              ))}
              {outcomes.map((t) => (
                <Item key={`${t}-clone`} text={t} clone />
              ))}
            </div>
          </div>
        </div>
      </Reveal>
    </section>
  );
}
