"use client";

import { useEffect, useState } from "react";
import { motion, useScroll, useTransform, type MotionValue } from "framer-motion";
import Meera from "@/components/Meera";
import MeeraChat from "@/components/MeeraChat";

// MeeraCompanion — our persona as a guide across the WHOLE site. A small corner
// avatar whose mood AND speech follow your scroll: she narrates the journey from
// "drowning in messages" (top) to "it runs itself" (bottom), one line per stretch
// of the page. Shown on mobile + desktop, dismissible, pointer-light.

// Each line + the scroll band (progress 0→1) it's visible over. Bands overlap a
// touch so a line is always on screen (never blank). Order = top → bottom of page.
const LINES: { t: string; band: [number, number, number, number] }[] = [
  { t: "Drowning in messages all day…", band: [0, 0.02, 0.1, 0.14] },
  { t: "WhatsApp, Insta, my site — I can't keep up 😮‍💨", band: [0.12, 0.16, 0.22, 0.26] },
  { t: "Then SmartSeller put every channel in one place.", band: [0.24, 0.28, 0.36, 0.4] },
  { t: "Now AI replies, takes orders & books — for me 🙌", band: [0.38, 0.42, 0.5, 0.54] },
  { t: "It even wins back my forgotten carts 🛒", band: [0.52, 0.56, 0.64, 0.68] },
  { t: "Smarter ads from my own data — more orders 📈", band: [0.66, 0.7, 0.78, 0.82] },
  { t: "I just list my products. It runs itself ✨", band: [0.8, 0.84, 0.98, 1] },
];

function Line({ p, line }: { p: MotionValue<number>; line: (typeof LINES)[number] }) {
  const opacity = useTransform(p, line.band, [0, 1, 1, 0]);
  const happy = line.band[0] >= 0.38;
  return (
    <motion.span
      style={{ opacity }}
      className={`absolute inset-0 flex items-center rounded-2xl rounded-bl-none border bg-white px-3 py-1.5 text-[11px] font-medium leading-snug shadow-lg ${
        happy ? "border-emerald-200 text-emerald-800" : "border-slate-200 text-slate-600"
      }`}
    >
      {line.t}
    </motion.span>
  );
}

export default function MeeraCompanion() {
  const [dismissed, setDismissed] = useState(false);
  const [chatOpen, setChatOpen] = useState(false); // click Meera → ask the assistant bot
  const [sceneActive, setSceneActive] = useState(false); // hide her while the immersive scene is pinned
  const { scrollYProgress } = useScroll();

  useEffect(() => {
    const onFlow = (e: Event) => setSceneActive((e as CustomEvent).detail === true);
    window.addEventListener("flowscene-active", onFlow as EventListener);
    return () => window.removeEventListener("flowscene-active", onFlow as EventListener);
  }, []);

  const wrap = useTransform(scrollYProgress, [0.03, 0.08, 0.97, 1], [0, 1, 1, 0]);
  // The two faces crossfade with PERFECT overlap (sum stays ≈1), so the avatar is
  // always fully visible — it never dips/fades when the mood switches.
  const stressed = useTransform(scrollYProgress, [0, 0.38, 0.46], [1, 1, 0]);
  const happy = useTransform(scrollYProgress, [0.38, 0.46], [0, 1]);

  if (dismissed) return null;

  // Chat open → show the assistant panel instead of the narrating avatar.
  if (chatOpen) {
    return (
      <div className="fixed bottom-3 left-3 z-50 sm:bottom-5 sm:left-5">
        <MeeraChat onClose={() => setChatOpen(false)} />
      </div>
    );
  }

  return (
    <div className={`transition-opacity duration-300 ${sceneActive ? "pointer-events-none opacity-0" : ""}`}>
      <motion.div
        style={{ opacity: wrap }}
        className="pointer-events-none fixed bottom-3 left-3 z-40 flex items-end gap-2 sm:bottom-5 sm:left-5"
      >
        {/* tap the avatar to open the chat; ✕ dismisses the companion */}
        <button
          onClick={() => setChatOpen(true)}
          aria-label="Chat with Meera"
          className="pointer-events-auto relative h-16 w-16 shrink-0 cursor-pointer drop-shadow-xl transition-transform hover:scale-105 sm:h-[4.5rem] sm:w-[4.5rem]"
        >
          <motion.div style={{ opacity: stressed }} className="absolute inset-0">
            <Meera variant="face" mood="overwhelmed" className="h-full w-full" />
          </motion.div>
          <motion.div style={{ opacity: happy }} className="absolute inset-0">
            <Meera variant="face" mood="thriving" className="h-full w-full" />
          </motion.div>
          {/* chat affordance */}
          <span className="absolute -bottom-0.5 -right-0.5 grid h-5 w-5 place-items-center rounded-full bg-[#5448d9] text-[10px] text-white shadow ring-2 ring-white">💬</span>
        </button>
        <button
          onClick={() => setDismissed(true)}
          aria-label="Hide Meera"
          className="pointer-events-auto absolute -top-1 left-[3.5rem] grid h-5 w-5 place-items-center rounded-full bg-slate-900 text-[10px] text-white shadow sm:left-16"
        >
          ✕
        </button>
        {/* speech bubble — scroll-driven lines crossfade through it; tap to chat */}
        <button onClick={() => setChatOpen(true)} className="pointer-events-auto relative mb-1.5 h-11 w-44 cursor-pointer text-left sm:mb-2 sm:w-56">
          {LINES.map((l, i) => (
            <Line key={i} p={scrollYProgress} line={l} />
          ))}
        </button>
      </motion.div>
    </div>
  );
}
