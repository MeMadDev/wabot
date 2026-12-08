"use client";

import { AnimatePresence, motion } from "framer-motion";
import { useEffect, useState } from "react";
import { LOGIN_URL } from "@/lib/config";
import { PETS_HERO, PETS_NAV } from "@/lib/pets";
import { tryHref } from "@/lib/products";
import { WaggingMascot } from "./BrandMark";
import { Icon } from "./Icons";

export default function Navbar() {
  const [open, setOpen] = useState(false);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setOpen(false);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open]);

  return (
    <>
      <header className="sticky top-0 z-50 border-b border-pet-line-faint bg-white/95 backdrop-blur-md">
        <nav
          aria-label="Primary"
          className="mx-auto flex h-[68px] max-w-7xl items-center justify-between gap-4 px-4 sm:px-6 lg:px-8"
        >
          <a
            href="#top"
            onClick={() => setOpen(false)}
            className="flex min-w-0 items-center gap-3 rounded-xl pr-2 focus:outline-none focus-visible:ring-2 focus-visible:ring-pet-coral-deep"
          >
            <WaggingMascot className="h-9 w-9 shrink-0" />
            <span className="min-w-0 leading-tight">
              <span className="block font-pet-display text-lg font-extrabold tracking-tight text-pet-ink sm:text-xl">
                SmartSeller <span className="text-pet-coral-deep">Pets</span>
              </span>
              <span className="block text-[11px] font-medium text-pet-ink-muted">pets.smartseller.in</span>
            </span>
          </a>

          <div className="hidden items-center gap-7 lg:flex">
            {PETS_NAV.map((item) => (
              <a
                key={item.href}
                href={item.href}
                className="whitespace-nowrap text-sm font-semibold text-pet-ink-muted transition-colors hover:text-pet-ink"
              >
                {item.label}
              </a>
            ))}
          </div>

          <div className="hidden items-center gap-2 lg:flex">
            <a
              href={LOGIN_URL}
              className="inline-flex min-h-[44px] items-center whitespace-nowrap px-3 text-sm font-bold text-pet-ink hover:text-pet-coral-deep"
            >
              Log in
            </a>
            <a
              href={tryHref("whatsapp")}
              className="inline-flex min-h-[44px] items-center gap-2 whitespace-nowrap rounded-full bg-pet-ink px-5 text-sm font-bold text-white shadow-sm transition-colors hover:bg-pet-coral-deep"
            >
              {PETS_HERO.primaryCta}
              <Icon name="arrow-right" />
            </a>
          </div>

          <button
            type="button"
            onClick={() => setOpen((v) => !v)}
            className={`inline-flex h-11 w-11 shrink-0 cursor-pointer items-center justify-center rounded-xl border transition-colors lg:hidden ${
              open ? "border-pet-ink bg-pet-ink text-white" : "border-pet-line-faint bg-pet-soft text-pet-ink hover:bg-pet-sand"
            }`}
            aria-expanded={open}
            aria-controls="pets-mobile-nav"
            aria-label={open ? "Close menu" : "Open menu"}
          >
            <Icon name={open ? "x" : "menu"} className="h-5 w-5" />
          </button>
        </nav>

        <AnimatePresence>
          {open && (
            <motion.div
              id="pets-mobile-nav"
              initial={{ opacity: 0, y: -10, scale: 0.98 }}
              animate={{ opacity: 1, y: 0, scale: 1 }}
              exit={{ opacity: 0, y: -8, scale: 0.98 }}
              transition={{ duration: 0.18, ease: [0.22, 1, 0.36, 1] }}
              className="pointer-events-none absolute top-full right-0 left-0 z-50 px-3 pt-2.5 pb-3 lg:hidden"
            >
              <div className="pointer-events-auto space-y-2 rounded-[24px] border-2 border-pet-ink bg-white p-3 shadow-2xl">
                {PETS_NAV.map((item) => (
                  <a
                    key={item.href}
                    href={item.href}
                    onClick={() => setOpen(false)}
                    className="flex items-center justify-between gap-3 rounded-2xl border border-pet-line-soft bg-pet-soft px-3 py-2.5 transition-colors hover:bg-pet-gold-soft"
                  >
                    <span className="min-w-0">
                      <span className="block font-pet-display text-sm font-extrabold text-pet-ink">{item.label}</span>
                      <span className="block truncate text-[11px] font-medium text-pet-ink-muted">{item.hint}</span>
                    </span>
                    <Icon name="chevron-right" className="h-4 w-4 shrink-0 text-pet-ink-muted" />
                  </a>
                ))}
                <a
                  href={tryHref("whatsapp")}
                  className="mt-1 inline-flex min-h-[48px] w-full items-center justify-center gap-2 rounded-2xl bg-pet-coral-deep px-5 text-sm font-bold text-white shadow-md transition-colors hover:bg-pet-coral-dark"
                >
                  {PETS_HERO.primaryCta}
                  <Icon name="arrow-right" />
                </a>
                <a
                  href={LOGIN_URL}
                  className="inline-flex min-h-[48px] w-full items-center justify-center rounded-2xl border-2 border-pet-line-warm bg-white px-5 text-sm font-bold text-pet-ink"
                >
                  Log in
                </a>
              </div>
            </motion.div>
          )}
        </AnimatePresence>
      </header>

      <AnimatePresence>
        {open && (
          <motion.div
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            transition={{ duration: 0.16 }}
            onClick={() => setOpen(false)}
            aria-hidden="true"
            className="fixed inset-0 top-[68px] z-40 bg-pet-ink/30 backdrop-blur-[2px] lg:hidden"
          />
        )}
      </AnimatePresence>
    </>
  );
}
