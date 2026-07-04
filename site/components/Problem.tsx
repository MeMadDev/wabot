import Reveal, { RevealGroup, RevealItem } from "@/components/Reveal";
import { Container, Eyebrow } from "@/components/ui";

// The pain, in one tight breath. The TrustBand marquee above already carries the
// story, so this strip just names the three walls every owner hits — one line
// each — and bridges straight into the live demo one scroll below (v2.1: the
// demo is the proof; this is only the setup).

const MoonIcon = (
  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={1.8} className="h-5 w-5">
    <path d="M21 12.8A9 9 0 1111.2 3a7 7 0 009.8 9.8Z" strokeLinejoin="round" />
  </svg>
);
const GlobeIcon = (
  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={1.8} className="h-5 w-5">
    <circle cx="12" cy="12" r="9" />
    <path d="M3 12h18M12 3c2.5 2.5 2.5 15 0 18M12 3c-2.5 2.5-2.5 15 0 18" />
  </svg>
);
const HeartIcon = (
  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={1.8} className="h-5 w-5">
    <path d="M19.5 5.5a4.6 4.6 0 00-7-.5L12 6l-.5-1a4.6 4.6 0 00-7 .5c-1.6 2 .1 5 2 7l5.5 5 5.5-5c1.9-2 3.6-5 2-7Z" strokeLinejoin="round" />
  </svg>
);

const pains = [
  { icon: MoonIcon, text: "Messages at 2 AM — every missed reply is a lost customer." },
  { icon: GlobeIcon, text: "No website that works — customers search, find nothing, move on." },
  { icon: HeartIcon, text: "Instagram full of likes that never turn into orders." },
];

export default function Problem() {
  // Softly brand-tinted band (bg-orange-50): sits between TrustBand's white and
  // the demo's paper-warm so no two neighbouring bands share a colour.
  return (
    <section className="bg-orange-50 py-14 sm:py-16">
      <Container>
        <Reveal className="text-center">
          <Eyebrow className="mb-3">The problem</Eyebrow>
          <h2 className="text-2xl font-bold leading-snug text-slate-900 sm:text-3xl">
            Sound familiar?
          </h2>
        </Reveal>

        <RevealGroup className="mx-auto mt-8 grid max-w-4xl grid-cols-1 gap-3 md:grid-cols-3 md:gap-5">
          {pains.map((p) => (
            <RevealItem key={p.text}>
              <div className="flex items-center gap-3 rounded-xl border border-slate-200/70 bg-white px-4 py-3 md:h-full md:items-start md:py-4">
                <span className="grid h-9 w-9 shrink-0 place-items-center rounded-lg bg-slate-900 text-white">
                  {p.icon}
                </span>
                <p className="text-sm font-medium leading-snug text-slate-700">{p.text}</p>
              </div>
            </RevealItem>
          ))}
        </RevealGroup>

        <Reveal className="mt-7 text-center">
          <p className="text-base text-slate-500">
            SmartSeller takes all three off your plate.{" "}
            <a
              href="/#demo"
              className="inline-flex min-h-11 items-center px-1 font-semibold text-orange-600 hover:underline"
            >
              Watch it work live ↓
            </a>
          </p>
        </Reveal>
      </Container>
    </section>
  );
}
