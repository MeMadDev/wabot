import type { Metadata } from "next";
import Nav from "@/components/Nav";
import Footer from "@/components/Footer";
import { alt, size } from "../opengraph-image";
import { Container, SectionHeading } from "@/components/ui";
import PetShopSteps from "@/components/petshop/PetShopSteps";
import { SIGNUP_URL, SUPPORT_EMAIL } from "@/lib/config";
import {
  PETSHOP_CLOSE,
  PETSHOP_EXPECT,
  PETSHOP_HERO,
  PETSHOP_STEPS_HEADING,
  PILOT_MAILTO,
} from "@/lib/petshop";

const TITLE = "Pet shop system on WhatsApp (coming soon) — SmartSeller";
// A page-level openGraph replaces the root one, which drops the file-based share
// card — so point at the root /opengraph-image explicitly.
const OG_IMAGE = { url: "/opengraph-image", ...size, alt };
const DESCRIPTION =
  "Coming soon for Indian pet shops: WhatsApp bills, refill reminders, grooming bookings and care reminders. See how it will work and join the pilot list.";

export const metadata: Metadata = {
  title: TITLE,
  description: DESCRIPTION,
  alternates: { canonical: "/pet-shop" },
  openGraph: {
    type: "website",
    siteName: "SmartSeller",
    locale: "en_IN",
    url: "/pet-shop",
    title: TITLE,
    description: DESCRIPTION,
    images: [OG_IMAGE],
  },
  twitter: { card: "summary_large_image", title: TITLE, description: DESCRIPTION, images: [OG_IMAGE] },
};

function PilotCtas({ liveNote }: { liveNote?: string }) {
  return (
    <>
      <div className="mt-8 flex flex-col justify-center gap-3 sm:flex-row">
        <a href={PILOT_MAILTO} className="btn-primary w-full sm:w-auto">
          {PETSHOP_HERO.primaryCta}
        </a>
        <a href={SIGNUP_URL} className="btn-ghost-dark w-full sm:w-auto">
          {PETSHOP_HERO.secondaryCta}
        </a>
      </div>
      <p className="mt-3 text-sm text-slate-400">
        or write to <span className="select-all text-slate-300">{SUPPORT_EMAIL}</span>
      </p>
      {liveNote && <p className="mx-auto mt-4 max-w-xl text-sm text-slate-400">{liveNote}</p>}
    </>
  );
}

export default function PetShopPage() {
  return (
    <>
      <Nav />
      <main>
        <section className="grain relative isolate overflow-hidden bg-ink pb-16 pt-28 sm:pb-20 sm:pt-36 lg:pb-24">
          <div className="bg-dotgrid pointer-events-none absolute inset-0 opacity-50" />
          <Container className="relative max-w-3xl text-center">
            <p className="inline-flex items-center gap-2 rounded-full border border-white/15 bg-white/5 px-3 py-1 text-xs font-semibold uppercase tracking-[0.14em] text-slate-200">
              <span aria-hidden className="h-1.5 w-1.5 rounded-full bg-orange-400" />
              {PETSHOP_HERO.pill}
            </p>
            <h1 className="mt-6 text-4xl font-bold leading-[1.08] text-white sm:text-5xl lg:text-6xl">
              {PETSHOP_HERO.titleBefore}
              <span className="text-gradient-shimmer">{PETSHOP_HERO.titleEmphasis}</span>
              {PETSHOP_HERO.titleAfter}
            </h1>
            <p className="mx-auto mt-5 max-w-2xl text-lg leading-relaxed text-slate-300 sm:text-xl">
              {PETSHOP_HERO.sub}
            </p>
            <PilotCtas />
            <p className="mt-8 text-sm text-slate-400">{PETSHOP_HERO.proof}</p>
          </Container>
        </section>

        <section id="how-it-works" className="bg-white py-16 sm:py-24">
          <Container>
            <SectionHeading
              eyebrow={PETSHOP_STEPS_HEADING.eyebrow}
              title={PETSHOP_STEPS_HEADING.title}
              sub={PETSHOP_STEPS_HEADING.sub}
            />
            <PetShopSteps />
          </Container>
        </section>

        <section className="bg-orange-50 py-16 sm:py-20">
          <Container>
            <SectionHeading eyebrow={PETSHOP_EXPECT.eyebrow} title={PETSHOP_EXPECT.title} />
            <div className="mt-10 grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
              {PETSHOP_EXPECT.cards.map((c) => (
                <div key={c.title} className="card-light p-6">
                  <h3 className="text-base font-bold text-slate-900">{c.title}</h3>
                  <p className="mt-2 text-sm leading-relaxed text-slate-600">{c.body}</p>
                </div>
              ))}
            </div>
            <p className="mx-auto mt-8 max-w-2xl text-center text-sm text-slate-500">
              {PETSHOP_EXPECT.smallPrint}
            </p>
          </Container>
        </section>

        <section className="grain relative isolate overflow-hidden bg-ink py-16 sm:py-24">
          <Container className="relative max-w-2xl text-center">
            <h2 className="text-3xl font-bold leading-tight text-white sm:text-4xl">{PETSHOP_CLOSE.title}</h2>
            <p className="mx-auto mt-5 max-w-xl text-lg leading-relaxed text-slate-300">{PETSHOP_CLOSE.body}</p>
            <PilotCtas liveNote={PETSHOP_CLOSE.liveNote} />
            <p className="mt-10 text-xs leading-relaxed text-slate-500">{PETSHOP_CLOSE.footnote}</p>
          </Container>
        </section>
      </main>
      <Footer />
    </>
  );
}
