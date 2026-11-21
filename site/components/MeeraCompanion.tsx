"use client";

import { useEffect, useRef, useState } from "react";
import Meera from "@/components/Meera";
import MeeraChat from "@/components/MeeraChat";

// MeeraCompanion — a persistent corner chat launcher. Meera sits in the bottom-left
// across the WHOLE site (hero → how-it-works → footer) and tapping her opens the
// "Ask Meera" assistant. She's a button now, so there's no scroll-driven mood change
// and no narrating speech bubble — just a calm, constant icon that never distracts
// from the page (incl. the immersive How-it-works scene, where only the icon shows).
export default function MeeraCompanion() {
  const [dismissed, setDismissed] = useState(false);
  const [chatOpen, setChatOpen] = useState(false);
  // Slide out of the way while the visitor scrolls DOWN (so she never covers what
  // they're reading on a phone); come back on scroll up or ~0.9s after they stop.
  const [tucked, setTucked] = useState(false);
  const lastY = useRef(0);
  useEffect(() => {
    let timer: ReturnType<typeof setTimeout> | undefined;
    const onScroll = () => {
      const y = window.scrollY;
      if (y > lastY.current + 4) setTucked(true);
      else if (y < lastY.current - 4) setTucked(false);
      lastY.current = y;
      clearTimeout(timer);
      timer = setTimeout(() => setTucked(false), 900);
    };
    window.addEventListener("scroll", onScroll, { passive: true });
    return () => {
      window.removeEventListener("scroll", onScroll);
      clearTimeout(timer);
    };
  }, []);

  if (dismissed) return null;

  // Chat open → show the assistant panel in place of the icon.
  if (chatOpen) {
    return (
      <div className="fixed bottom-3 left-3 z-50 sm:bottom-5 sm:left-5">
        <MeeraChat onClose={() => setChatOpen(false)} />
      </div>
    );
  }

  return (
    <div
      className={`fixed bottom-3 left-3 z-40 transition-all duration-300 sm:bottom-5 sm:left-5 ${
        tucked ? "pointer-events-none translate-y-24 opacity-0" : "translate-y-0 opacity-100"
      }`}
    >
      <button
        onClick={() => setChatOpen(true)}
        aria-label="Chat with Meera"
        className="relative h-12 w-12 cursor-pointer drop-shadow-xl transition-transform hover:scale-105 sm:h-[4.5rem] sm:w-[4.5rem]"
      >
        <Meera variant="face" mood="thriving" className="h-full w-full" />
        {/* chat affordance */}
        <span className="absolute -bottom-0.5 -right-0.5 grid h-5 w-5 place-items-center rounded-full bg-[#5448d9] text-xs text-white shadow ring-2 ring-white">💬</span>
      </button>
      <button
        onClick={() => setDismissed(true)}
        aria-label="Hide Meera"
        className="absolute -top-3 left-9 grid h-8 w-8 place-items-center sm:left-14"
      >
        <span className="grid h-5 w-5 place-items-center rounded-full bg-slate-900 text-xs text-white shadow">✕</span>
      </button>
    </div>
  );
}
