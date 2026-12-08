import { LOGIN_URL } from "@/lib/config";
import { PET_MEDIA, PETS_HERO } from "@/lib/pets";
import { tryHref } from "@/lib/products";
import { PawSticker, StatusPill } from "./BrandMark";
import { HeroCompanionsSlot } from "./Deferred";
import { Icon } from "./Icons";
import LazyVideo from "./LazyVideo";

export default function HeroSection() {
  return (
    <section id="top" className="relative overflow-hidden bg-white pt-4 pb-10 sm:pt-12 sm:pb-16">
      <div className="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
        <div className="grid grid-cols-1 items-center gap-8 lg:grid-cols-12 lg:gap-12">
          <div
            className="space-y-4 sm:space-y-5 lg:col-span-6"
          >
            <h1 className="text-[32px] leading-[1.06] font-extrabold text-pet-ink sm:text-5xl lg:text-[62px]">
              {PETS_HERO.titleLead}{" "}
              <span className="relative inline-block text-pet-coral-deep">
                {PETS_HERO.titleEmphasis}
                <svg
                  viewBox="0 0 220 14"
                  fill="none"
                  className="absolute -bottom-1.5 left-0 h-3 w-full text-pet-gold"
                  preserveAspectRatio="none"
                  aria-hidden="true"
                >
                  <path d="M3 10.5C55 3.5 150 2 217 9.5" stroke="currentColor" strokeWidth="6" strokeLinecap="round" />
                </svg>
              </span>{" "}
              {PETS_HERO.titleTail}
            </h1>

            <p className="max-w-lg text-[15px] leading-snug text-pet-ink-muted sm:text-xl sm:leading-relaxed">
              {PETS_HERO.subBefore}
              <strong className="font-semibold text-pet-ink">{PETS_HERO.subStrong}</strong>
              {PETS_HERO.subAfter}
            </p>

            <ul className="flex flex-col gap-1.5" aria-label="What is available">
              {PETS_HERO.statusRow.map((s) => (
                <li key={s.label}>
                  <StatusPill status={s.status} label={s.label} plain />
                </li>
              ))}
            </ul>

            <div className="flex flex-col items-stretch gap-2.5 pt-0.5 sm:flex-row sm:flex-wrap sm:items-center sm:gap-3">
              <a
                href={tryHref("whatsapp")}
                className="inline-flex min-h-[48px] items-center justify-center gap-2.5 rounded-full bg-pet-coral-deep px-6 text-sm font-bold text-white shadow-lg shadow-pet-coral-deep/25 transition-all hover:-translate-y-0.5 hover:bg-pet-coral-dark sm:px-7 sm:text-base"
              >
                {PETS_HERO.primaryCta}
                <Icon name="arrow-right" />
              </a>
              <a
                href="#walkthrough"
                className="inline-flex min-h-[48px] items-center justify-center gap-2 rounded-full border border-pet-line-warm bg-pet-soft px-6 text-sm font-bold text-pet-ink transition-colors hover:bg-pet-sand sm:px-7 sm:text-base"
              >
                {PETS_HERO.secondaryCta}
              </a>
            </div>

            <p className="text-[13px] text-pet-ink-muted">
              {PETS_HERO.underCtaLead}{" "}
              <a href={LOGIN_URL} className="font-bold text-pet-ink underline-offset-2 hover:underline">
                {PETS_HERO.underCtaLogin}
              </a>
            </p>
          </div>

          <div
            className="relative mt-12 sm:mt-16 lg:col-span-6 lg:mt-12 min-[1440px]:mt-0"
          >
            <div className="relative">
              <div
                className="absolute inset-x-0 top-2 -bottom-2 translate-x-1.5 rounded-[32px] bg-pet-gold sm:-inset-4 sm:translate-x-0 sm:rotate-2 sm:rounded-[44px]"
                aria-hidden="true"
              />
              <HeroCompanionsSlot />
              <div
                className="pet-shadow-float absolute -top-5 -right-3 z-30 hidden h-14 w-14 rotate-6 items-center justify-center rounded-2xl border-4 border-white bg-pet-coral text-white motion-safe:animate-pet-float min-[1440px]:flex"
                aria-hidden="true"
              >
                <PawSticker className="h-7 w-7 text-white" />
              </div>
              <div className="pet-shadow-float relative aspect-[4/3] overflow-hidden rounded-[28px] border-4 border-white bg-pet-soft sm:rounded-[34px]">
                <LazyVideo
                  src={PET_MEDIA.shopVideo}
                  poster={PET_MEDIA.shopPoster}
                  alt={PETS_HERO.videoAlt}
                  priority
                  sizes="(min-width: 1024px) 50vw, 100vw"
                />
              </div>
            </div>

            <div className="pet-shadow-float relative z-20 mt-3.5 block w-full rounded-2xl bg-pet-ink p-3 text-white sm:absolute sm:right-4 sm:-bottom-5 sm:mt-0 sm:w-[300px] sm:p-3.5">
              <div className="mb-0.5 flex items-center justify-between gap-2 sm:mb-1">
                <span className="inline-flex items-center gap-1.5 font-pet-mono text-[10px] font-bold text-pet-mint uppercase">
                  <Icon name="message" className="h-3 w-3" />
                  {PETS_HERO.pillTag}
                </span>
                <Icon name="check-circle" className="h-3.5 w-3.5 text-pet-mint" />
              </div>
              <p className="text-xs leading-snug text-white/95">{PETS_HERO.pillText}</p>
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}
