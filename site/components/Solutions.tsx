"use client";

import { useEffect, useState } from "react";
import Reveal, { RevealGroup, RevealItem } from "@/components/Reveal";
import { BrandIcon } from "@/components/BrandIcons";
import { Container, SectionHeading } from "@/components/ui";
import { fetchLivePrices } from "@/lib/products";
import {
  SOLUTION_STATUS_LABEL,
  SOLUTIONS,
  SOLUTIONS_HEADING,
  type Solution,
  type SolutionStatus,
} from "@/lib/solutions";

// Solutions by business type: one SmartSeller, set up per vertical. Main-site
// tokens only (orange-* is the indigo brand ramp here); the pets paw is an icon.

const PILL: Record<SolutionStatus, string> = {
  live: "bg-emerald-50 text-emerald-700",
  soon: "bg-orange-50 text-orange-700",
  early: "bg-orange-50 text-orange-700",
  later: "bg-slate-100 text-slate-600",
};

function StatusPill({ status }: { status: SolutionStatus }) {
  return (
    <span className={`inline-flex shrink-0 items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs font-semibold ${PILL[status]}`}>
      {status === "live" && <span className="h-1.5 w-1.5 rounded-full bg-live" />}
      {SOLUTION_STATUS_LABEL[status]}
    </span>
  );
}

function SolutionIcon({ id }: { id: Solution["id"] }) {
  if (id === "every") return <BrandIcon name="whatsapp" className="h-6 w-6" />;
  if (id === "pets") {
    return (
      <svg viewBox="0 0 32 32" className="h-6 w-6 text-pets-mark" fill="currentColor" aria-hidden="true">
        <ellipse cx="9.5" cy="11.5" rx="2.6" ry="3.4" transform="rotate(-18 9.5 11.5)" />
        <ellipse cx="16" cy="8.8" rx="2.5" ry="3.5" />
        <ellipse cx="22.5" cy="11.5" rx="2.6" ry="3.4" transform="rotate(18 22.5 11.5)" />
        <path d="M16 14.5c-4.2 0-7.2 3.2-7.2 6.4 0 2.4 1.8 4.1 4.1 4.1 1.3 0 2.1-.5 3.1-.5s1.8.5 3.1.5c2.3 0 4.1-1.7 4.1-4.1 0-3.2-3-6.4-7.2-6.4Z" />
      </svg>
    );
  }
  return (
    <svg viewBox="0 0 24 24" className="h-6 w-6 text-slate-600" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M11 2v2M5 2v2M5 3H4a2 2 0 0 0-2 2v4a6 6 0 0 0 12 0V5a2 2 0 0 0-2-2h-1M8 15a6 6 0 0 0 12 0v-3" />
      <circle cx="20" cy="10" r="2" />
    </svg>
  );
}

export default function Solutions() {
  // "Live now" on the first card follows the admin price book's WhatsApp status.
  const [whatsappLive, setWhatsappLive] = useState(true);
  useEffect(() => {
    let alive = true;
    fetchLivePrices().then((p) => {
      if (alive) setWhatsappLive(p.statusBySku.whatsapp === "live");
    });
    return () => {
      alive = false;
    };
  }, []);

  return (
    <section id="solutions" className="bg-white py-16 sm:py-20">
      <Container>
        <Reveal>
          <SectionHeading
            eyebrow={SOLUTIONS_HEADING.eyebrow}
            title={SOLUTIONS_HEADING.title}
            sub={SOLUTIONS_HEADING.sub}
            className="mb-10 sm:mb-12"
          />
        </Reveal>

        <RevealGroup stagger={0.06} className="mx-auto grid max-w-5xl grid-cols-1 gap-4 lg:grid-cols-3 lg:gap-5">
          {SOLUTIONS.map((s) => {
            const status: SolutionStatus = s.id === "every" && !whatsappLive ? "soon" : s.status;
            return (
              <RevealItem key={s.id} className="h-full">
                <article className="flex h-full flex-col gap-4 rounded-2xl border border-slate-200 bg-white p-5 transition-colors hover:border-orange-200 sm:grid sm:grid-cols-[auto_1fr] sm:items-center sm:gap-x-5 min-[45rem]:grid-cols-[auto_1fr_auto] lg:flex lg:items-stretch lg:p-6">
                  <span className="grid h-11 w-11 shrink-0 place-items-center rounded-xl bg-slate-50 sm:row-span-2 min-[45rem]:row-span-1 lg:row-span-1">
                    <SolutionIcon id={s.id} />
                  </span>
                  <div className="min-w-0 lg:flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <h3 className="text-base font-bold text-slate-900 sm:text-lg">{s.title}</h3>
                      <StatusPill status={status} />
                    </div>
                    <p className="mt-1.5 text-sm leading-relaxed text-slate-600">{s.body}</p>
                  </div>
                  {s.cta.style === "button" ? (
                    <a
                      href={s.cta.href}
                      className="inline-flex min-h-[44px] w-full items-center justify-center rounded-xl bg-orange-600 px-5 text-sm font-semibold text-white transition-colors hover:bg-orange-700 sm:col-start-2 sm:w-auto sm:justify-self-start min-[45rem]:col-start-3 lg:w-full"
                    >
                      {s.cta.label}
                    </a>
                  ) : (
                    <a
                      href={s.cta.href}
                      className="inline-flex min-h-[44px] items-center text-sm font-semibold text-orange-700 hover:text-orange-800 sm:col-start-2 min-[45rem]:col-start-3"
                    >
                      {s.cta.label}
                    </a>
                  )}
                </article>
              </RevealItem>
            );
          })}
        </RevealGroup>
      </Container>
    </section>
  );
}
