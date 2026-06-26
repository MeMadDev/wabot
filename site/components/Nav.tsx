"use client";

import { useState, useEffect } from "react";
import { SIGNUP_URL, LOGIN_URL } from "@/lib/config";
import Logo from "@/components/Logo";

const navLinks = [
  { label: "How it works", href: "/#how-it-works" },
  { label: "What it does", href: "/#what-it-does" },
  { label: "Pricing", href: "/#pricing" },
  { label: "FAQ", href: "/#faq" },
];

export default function Nav() {
  const [scrolled, setScrolled] = useState(false);
  const [mobileOpen, setMobileOpen] = useState(false);
  const [hidden, setHidden] = useState(false); // hidden while the immersive scroll scene is pinned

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
          : "border-b border-transparent bg-transparent"
      }`}
    >
      <div className="container-px">
        <div className="flex h-16 items-center justify-between">
          <Logo light={onDark} />

          {/* Desktop links */}
          <div className="hidden items-center gap-8 md:flex">
            {navLinks.map((l) => (
              <a
                key={l.label}
                href={l.href}
                className={`text-sm font-medium transition-colors ${
                  onDark ? "text-slate-300 hover:text-white" : "text-slate-600 hover:text-slate-900"
                }`}
              >
                {l.label}
              </a>
            ))}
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
            <a
              href={SIGNUP_URL}
              className="rounded-xl bg-orange-500 px-5 py-2.5 text-sm font-semibold text-white shadow-lg shadow-orange-500/25 transition-all hover:-translate-y-px hover:bg-orange-600"
            >
              Try free →
            </a>
          </div>

          {/* Mobile hamburger */}
          <button
            onClick={() => setMobileOpen(!mobileOpen)}
            aria-label="Toggle menu"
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

      {/* Mobile drawer */}
      {mobileOpen && (
        <div className="space-y-1 border-t border-slate-100 bg-white px-6 py-4 shadow-lg md:hidden">
          {navLinks.map((l) => (
            <a
              key={l.label}
              href={l.href}
              onClick={() => setMobileOpen(false)}
              className="block rounded-lg px-2 py-2.5 font-medium text-slate-700 transition-colors hover:bg-slate-50 hover:text-orange-600"
            >
              {l.label}
            </a>
          ))}
          <div className="mt-3 flex flex-col gap-2 border-t border-slate-100 pt-4">
            <a href={LOGIN_URL} className="px-2 py-1 font-medium text-slate-600">
              Login
            </a>
            <a
              href={SIGNUP_URL}
              className="rounded-xl bg-orange-500 px-5 py-3 text-center font-semibold text-white transition-colors hover:bg-orange-600"
            >
              Try free →
            </a>
          </div>
        </div>
      )}
    </nav>
  );
}
