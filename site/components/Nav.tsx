"use client";

import { useState, useEffect } from "react";
import { AnimatePresence, motion, useReducedMotion } from "framer-motion";
import { SIGNUP_URL, LOGIN_URL } from "@/lib/config";
import Logo from "@/components/Logo";
import { EASE } from "@/components/Reveal";

const navLinks = [
  { label: "How it works", href: "/#how-it-works", id: "how-it-works" },
  { label: "What it does", href: "/#what-it-does", id: "what-it-does" },
  { label: "Pricing", href: "/#pricing", id: "pricing" },
  { label: "FAQ", href: "/#faq", id: "faq" },
];

export default function Nav() {
  const [scrolled, setScrolled] = useState(false);
  const [mobileOpen, setMobileOpen] = useState(false);
  const [hidden, setHidden] = useState(false); // hidden while the immersive scroll scene is pinned
  const [active, setActive] = useState<string | null>(null);
  const reduced = useReducedMotion();

  useEffect(() => {
    const onScroll = () => setScrolled(window.scrollY > 16);
    onScroll();
    window.addEventListener("scroll", onScroll, { passive: true });
    const onFlow = (e: Event) => setHidden((e as CustomEvent).detail === true);
    window.addEventListener("flowscene-active", onFlow as EventListener);
    return () => {
      window.removeEventListener("scroll", onScroll);
      window.removeEventListener("flowscene-active", onFlow as EventListener);
    };
  }, []);

  // Active-section awareness: one IntersectionObserver over the linked section
  // ids — the link whose section crosses the middle band of the viewport lights
  // up. IO only (no scroll-position math on scroll events).
  useEffect(() => {
    const els = navLinks
      .map((l) => document.getElementById(l.id))
      .filter((el): el is HTMLElement => el !== null);
    if (els.length === 0) return;
    const io = new IntersectionObserver(
      (entries) => {
        for (const e of entries) {
          if (e.isIntersecting) setActive(e.target.id);
        }
      },
      { rootMargin: "-35% 0px -55% 0px" },
    );
    els.forEach((el) => io.observe(el));
    return () => io.disconnect();
  }, []);

  // The nav sits over the dark hero at the top (light text), then turns into a
  // frosted white bar once you scroll.
  const onDark = !scrolled;

  return (
    <nav
      className={`fixed inset-x-0 top-0 z-50 transition-all duration-300 ${
        hidden ? "-translate-y-full opacity-0 pointer-events-none" : ""
      } ${
        scrolled
          ? "border-b border-slate-200/70 bg-white/80 backdrop-blur-xl shadow-[0_1px_20px_-12px_rgba(15,23,42,0.4)]"
          : "border-b border-transparent bg-transparent backdrop-blur-none"
      }`}
    >
      <div className="container-px">
        {/* The bar tightens slightly once frosted — a quiet "the page is moving" cue. */}
        <div
          className={`flex items-center justify-between transition-[height] duration-300 ease-out ${
            scrolled ? "h-14" : "h-16"
          }`}
        >
          <Logo light={onDark} />

          {/* Desktop links */}
          <div className="hidden items-center gap-8 md:flex">
            {navLinks.map((l) => {
              const isActive = active === l.id;
              return (
                <a
                  key={l.label}
                  href={l.href}
                  className={`relative text-sm font-medium transition-colors ${
                    onDark
                      ? isActive
                        ? "text-white"
                        : "text-slate-300 hover:text-white"
                      : isActive
                        ? "text-slate-900"
                        : "text-slate-600 hover:text-slate-900"
                  }`}
                >
                  {l.label}
                  {/* Active-section marker */}
                  <span
                    className={`absolute -bottom-1.5 left-1/2 h-0.5 -translate-x-1/2 rounded-full bg-orange-500 transition-all duration-300 ${
                      isActive ? "w-4 opacity-100" : "w-0 opacity-0"
                    }`}
                  />
                </a>
              );
            })}
          </div>

          {/* Desktop CTAs */}
          <div className="hidden items-center gap-2 md:flex">
            <a
              href={LOGIN_URL}
              className={`rounded-lg px-4 py-2 text-sm font-medium transition-colors ${
                onDark ? "text-slate-300 hover:text-white" : "text-slate-600 hover:text-slate-900"
              }`}
            >
              Login
            </a>
            {/* Compact .btn-primary variant — same gradient system as every other primary CTA */}
            <a href={SIGNUP_URL} className="btn-primary px-5 py-2.5 text-sm">
              Try Free →
            </a>
          </div>

          {/* Mobile hamburger */}
          <button
            onClick={() => setMobileOpen(!mobileOpen)}
            aria-label="Toggle menu"
            aria-expanded={mobileOpen}
            className={`rounded-lg p-2 transition-colors md:hidden ${
              onDark ? "text-white hover:bg-white/10" : "text-slate-900 hover:bg-slate-100"
            }`}
          >
            <svg className="h-6 w-6" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
              {mobileOpen ? (
                <path strokeLinecap="round" strokeLinejoin="round" d="M6 18L18 6M6 6l12 12" />
              ) : (
                <path strokeLinecap="round" strokeLinejoin="round" d="M4 6h16M4 12h16M4 18h16" />
              )}
            </svg>
          </button>
        </div>
      </div>

      {/* Mobile drawer — slides open, links cascade in. Instant under reduced motion. */}
      <AnimatePresence>
        {mobileOpen && (
          <motion.div
            initial={{ height: 0, opacity: 0 }}
            animate={{ height: "auto", opacity: 1 }}
            exit={{ height: 0, opacity: 0 }}
            transition={reduced ? { duration: 0 } : { duration: 0.35, ease: EASE }}
            className="overflow-hidden border-t border-slate-100 bg-white shadow-lg md:hidden"
          >
            <motion.div
              initial={reduced ? false : "hidden"}
              animate="show"
              variants={{ hidden: {}, show: { transition: { staggerChildren: 0.05, delayChildren: 0.08 } } }}
              className="space-y-1 px-6 py-4"
            >
              {navLinks.map((l) => (
                <motion.a
                  key={l.label}
                  variants={{
                    hidden: { opacity: 0, x: -10 },
                    show: { opacity: 1, x: 0, transition: { duration: 0.35, ease: EASE } },
                  }}
                  href={l.href}
                  onClick={() => setMobileOpen(false)}
                  className="block rounded-lg px-2 py-2.5 font-medium text-slate-700 transition-colors hover:bg-slate-50 hover:text-orange-600"
                >
                  {l.label}
                </motion.a>
              ))}
              <motion.div
                variants={{
                  hidden: { opacity: 0, x: -10 },
                  show: { opacity: 1, x: 0, transition: { duration: 0.35, ease: EASE } },
                }}
                className="mt-3 flex flex-col gap-2 border-t border-slate-100 pt-4"
              >
                <a href={LOGIN_URL} className="px-2 py-1 font-medium text-slate-600">
                  Login
                </a>
                <a
                  href={SIGNUP_URL}
                  className="btn-primary px-5 py-3 text-sm"
                  onClick={() => setMobileOpen(false)}
                >
                  Try Free →
                </a>
              </motion.div>
            </motion.div>
          </motion.div>
        )}
      </AnimatePresence>
    </nav>
  );
}
