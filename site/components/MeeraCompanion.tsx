"use client";

import { useState } from "react";
import { motion, useScroll, useTransform } from "framer-motion";
import Meera from "@/components/Meera";

// MeeraCompanion — our persona as a guide across the WHOLE site. A small avatar in
// the corner whose mood follows your scroll: overwhelmed near the top (the problem),
// thriving near the bottom (the payoff). It threads the struggle → growth story over
// every section. Desktop-only, dismissible, and pointer-light so it never blocks UI.
export default function MeeraCompanion() {
  const [dismissed, setDismissed] = useState(false);
  const { scrollYProgress } = useScroll();

  // Fade in after the hero, out at the very end.
  const wrap = useTransform(scrollYProgress, [0.04, 0.1, 0.96, 1], [0, 1, 1, 0]);
  // Crossfade her two moods around the page's midpoint.
  const stressed = useTransform(scrollYProgress, [0.1, 0.18, 0.46, 0.54], [0, 1, 1, 0]);
  const happy = useTransform(scrollYProgress, [0.5, 0.6], [0, 1]);
  const capStressed = stressed;
  const capHappy = happy;

  if (dismissed) return null;

  return (
    <motion.div style={{ opacity: wrap }} className="pointer-events-none fixed bottom-5 left-5 z-40 hidden items-end gap-2 sm:flex">
      <div className="pointer-events-auto relative h-16 w-16 drop-shadow-xl">
        <motion.div style={{ opacity: stressed }} className="absolute inset-0">
          <Meera variant="face" mood="overwhelmed" className="h-16 w-16" />
        </motion.div>
        <motion.div style={{ opacity: happy }} className="absolute inset-0">
          <Meera variant="face" mood="thriving" className="h-16 w-16" />
        </motion.div>
        <button
          onClick={() => setDismissed(true)}
          aria-label="Hide Meera"
          className="absolute -right-1 -top-1 grid h-5 w-5 place-items-center rounded-full bg-slate-900 text-[10px] text-white shadow"
        >
          ✕
        </button>
      </div>
      {/* caption that crossfades with her mood */}
      <div className="relative mb-2 h-7 w-44">
        <motion.span style={{ opacity: capStressed }} className="absolute inset-0 rounded-full rounded-bl-none border border-slate-200 bg-white px-3 py-1.5 text-[11px] font-medium text-slate-500 shadow">
          Drowning in messages…
        </motion.span>
        <motion.span style={{ opacity: capHappy }} className="absolute inset-0 rounded-full rounded-bl-none border border-emerald-200 bg-white px-3 py-1.5 text-[11px] font-semibold text-emerald-700 shadow">
          Now it runs itself ✨
        </motion.span>
      </div>
    </motion.div>
  );
}
