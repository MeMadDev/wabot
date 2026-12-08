import Image from "next/image";
import { LOGIN_URL, SITE_URL } from "@/lib/config";
import { HOW_IT_WORKS_STEPS, PET_MEDIA, PETS_FOOTER, PETS_PILOT, PILOT_MAILTO } from "@/lib/pets";
import { tryHref } from "@/lib/products";
import { StatusPill, WaggingMascot } from "./BrandMark";
import { Icon } from "./Icons";

export function PilotSection() {
  return (
    <section id="early-access" className="bg-white py-12 sm:py-20" aria-labelledby="pilot-title">
      <div className="mx-auto max-w-5xl px-4 sm:px-6 lg:px-8">
        <ol className="mb-8 grid grid-cols-1 gap-3 sm:mb-10 md:grid-cols-3 md:gap-4">
          {HOW_IT_WORKS_STEPS.map((s) => (
            <li key={s.step} className="rounded-[22px] border border-pet-line-soft bg-pet-soft p-4 sm:p-5">
              <div className="flex items-center justify-between gap-2">
                <span className="font-pet-mono text-sm font-bold text-pet-coral-deep">{s.step}</span>
                <StatusPill status={s.status} />
              </div>
              <h3 className="mt-2 text-lg font-extrabold text-pet-ink">{s.title}</h3>
              <p className="mt-1 text-sm leading-relaxed text-pet-ink-muted">{s.description}</p>
            </li>
          ))}
        </ol>

        <div className="pet-shadow-float grid grid-cols-1 items-center gap-6 rounded-[28px] bg-pet-coral-dark p-5 text-white sm:rounded-[32px] sm:p-10 lg:grid-cols-12 lg:gap-8">
          <div className="space-y-4 lg:col-span-7">
            <div className="relative h-20 w-20 overflow-hidden rounded-2xl border-2 border-white/80 shadow-md">
              <Image src={PET_MEDIA.happyDog} alt={PETS_PILOT.dogAlt} fill unoptimized sizes="80px" className="object-cover" />
            </div>
            <h2 id="pilot-title" className="text-3xl leading-tight font-extrabold sm:text-4xl">
              {PETS_PILOT.title}
            </h2>
            <p className="text-sm leading-relaxed text-white/95 sm:text-base">{PETS_PILOT.body}</p>
          </div>
          <div className="flex flex-col gap-3 lg:col-span-5">
            <a
              href={tryHref("whatsapp")}
              className="inline-flex min-h-[52px] items-center justify-center gap-2 rounded-full bg-white px-6 text-sm font-bold text-pet-ink transition-colors hover:bg-pet-gold-soft sm:text-base"
            >
              {PETS_PILOT.startFree}
              <Icon name="arrow-right" />
            </a>
            <a
              href={LOGIN_URL}
              className="inline-flex min-h-[52px] items-center justify-center rounded-full border-2 border-white/80 px-6 text-sm font-bold text-white transition-colors hover:bg-white/10 sm:text-base"
            >
              {PETS_PILOT.login}
            </a>
            <a
              href={PILOT_MAILTO}
              className="inline-flex min-h-[52px] items-center justify-center gap-2 rounded-full bg-pet-ink px-6 text-sm font-bold text-white transition-colors hover:bg-pet-ink-2 sm:text-base"
            >
              <Icon name="mail" />
              {PETS_PILOT.pilot}
            </a>
          </div>
        </div>
      </div>
    </section>
  );
}

export function PetsFooter() {
  const link = "inline-flex min-h-[44px] items-center hover:text-pet-ink";
  return (
    <footer id="pets-footer" className="border-t border-pet-line-soft bg-white py-8">
      <div className="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
        <div className="flex flex-col items-start justify-between gap-4 md:flex-row md:items-center">
          <div className="flex items-center gap-3">
            <WaggingMascot className="h-8 w-8" />
            <div>
              <p className="font-pet-display text-base font-extrabold text-pet-ink">
                SmartSeller <span className="text-pet-coral-deep">Pets</span>
              </p>
              <p className="max-w-sm text-xs text-pet-ink-muted">{PETS_FOOTER.tagline}</p>
            </div>
          </div>
          <nav aria-label="Footer" className="flex flex-wrap gap-x-5 text-xs font-semibold text-pet-ink-muted">
            <a href={`${SITE_URL}/privacy`} className={link}>
              {PETS_FOOTER.privacy}
            </a>
            <a href={`${SITE_URL}/terms`} className={link}>
              {PETS_FOOTER.terms}
            </a>
            <a href={LOGIN_URL} className={link}>
              {PETS_FOOTER.login}
            </a>
            <a href={SITE_URL} className={link}>
              {PETS_FOOTER.bySmartSeller}
            </a>
          </nav>
        </div>
        <p className="mt-6 text-[11px] leading-relaxed text-pet-ink-muted">{PETS_FOOTER.finePrint}</p>
      </div>
    </footer>
  );
}
