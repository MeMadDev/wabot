"use client";

import { AnimatePresence, motion } from "framer-motion";
import { useEffect, useRef, useState } from "react";
import CompanionKittenStage from "./CompanionKittenStage";
import { Icon } from "./Icons";
import LivingPetCanvas from "./LivingPetCanvas";
import { useKittenWalk } from "./useKittenWalk";

const SIT_X = 56;
const TURN_X = 74;

/**
 * Puppy and kitten perched on the top rim of the hero photo (below 1440px). Tapping
 * either pet sends the kitten along the rim to sit beside the puppy, and back.
 * Loaded after idle via next/dynamic (ssr: false); never rendered under reduced motion.
 */
export default function HeroLedgeCompanions() {
  const hostRef = useRef<HTMLDivElement>(null);
  const [cardWidth, setCardWidth] = useState(358);
  const [hasTapped, setHasTapped] = useState(false);

  useEffect(() => {
    const parent = hostRef.current?.parentElement;
    if (!parent) return;
    const update = () => {
      const w = parent.getBoundingClientRect().width;
      if (w > 120) setCardWidth(w);
    };
    update();
    const ro = new ResizeObserver(update);
    ro.observe(parent);
    return () => ro.disconnect();
  }, []);

  const walkEntryX = Math.max(200, Math.round(cardWidth - 46));
  const distance = Math.abs(walkEntryX - TURN_X);
  const walkSec = Math.max(1.15, Number((distance / 155).toFixed(2)));
  const returnSec = Math.max(1.05, Number((distance / 170).toFixed(2)));

  const k = useKittenWalk({ walkSec, returnSec, tuckMs: 170, sitMs: 2350 });
  const onTap = (e: React.MouseEvent) => {
    e.stopPropagation();
    setHasTapped(true);
    k.toggle();
  };

  const targetX =
    k.phase === "sitting_idle"
      ? SIT_X
      : k.phase === "walking_left" || k.phase === "sitting_down" || k.phase === "standing_up"
        ? TURN_X
        : walkEntryX;
  const xTransition =
    k.phase === "walking_left"
      ? { duration: walkSec, ease: [0.16, 0.04, 0.84, 0.96] as const }
      : k.phase === "walking_right"
        ? { duration: returnSec, ease: [0.18, 0.04, 0.82, 0.96] as const }
        : k.phase === "sitting_idle"
          ? { duration: 0.34, ease: "easeOut" as const }
          : { duration: 0.24, ease: "easeInOut" as const };

  return (
    <div ref={hostRef} className="pointer-events-none absolute inset-0 z-30">
      <motion.div
        className="pointer-events-auto absolute -top-[52px] left-3 origin-bottom select-none sm:-top-[60px] sm:left-4"
        animate={{ rotate: k.phase === "sitting_idle" ? 2 : 0 }}
        transition={{ type: "spring", stiffness: 180, damping: 18 }}
      >
        <button
          type="button"
          onClick={onTap}
          aria-label={k.phase === "peeking" ? "Pet the puppy to call the kitten over" : "Pet the puppy to send the kitten back"}
          className="block cursor-pointer rounded-t-2xl focus:outline-none focus-visible:ring-2 focus-visible:ring-pet-coral-deep"
        >
          <LivingPetCanvas pet="puppy" tapTick={k.tapTick} className="h-auto w-[64px] drop-shadow-md sm:w-[74px]" />
        </button>
      </motion.div>

      <AnimatePresence>
        {k.phase === "peeking" && !hasTapped && (
          <motion.button
            type="button"
            onClick={onTap}
            initial={{ opacity: 0, y: 4 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, scale: 0.9 }}
            transition={{ duration: 0.25 }}
            className="pointer-events-auto absolute -top-[27px] left-[82px] inline-flex cursor-pointer items-center gap-1 rounded-full border border-pet-line-warm bg-white/95 px-2.5 py-0.5 text-[10px] font-bold text-pet-ink shadow-xs hover:bg-pet-soft sm:left-[96px]"
          >
            <span className="h-1.5 w-1.5 animate-pulse rounded-full bg-pet-coral-deep" />
            Tap pets
          </motion.button>
        )}
      </AnimatePresence>

      <motion.div
        className={`absolute top-[42%] -right-2 select-none sm:-right-3 ${k.showPeekKitten ? "pointer-events-auto" : "pointer-events-none"}`}
        initial={false}
        animate={{ x: k.showPeekKitten ? 0 : 38, y: "-50%", opacity: k.showPeekKitten ? 1 : 0 }}
        transition={
          k.phase === "tucking"
            ? { duration: 0.16, ease: [0.4, 0, 1, 1] }
            : { type: "spring", stiffness: 220, damping: 20 }
        }
      >
        <button
          type="button"
          onClick={onTap}
          tabIndex={k.showPeekKitten ? 0 : -1}
          aria-label="Tap the kitten to walk over and sit beside the puppy"
          className="block cursor-pointer rounded-l-2xl focus:outline-none focus-visible:ring-2 focus-visible:ring-pet-coral-deep"
        >
          <LivingPetCanvas pet="kitten" tapTick={k.tapTick} paused={!k.showPeekKitten} className="h-auto w-[48px] drop-shadow-md sm:w-[56px]" />
        </button>
      </motion.div>

      <motion.div
        className="pointer-events-none absolute -top-[53px] left-0 select-none sm:-top-[61px]"
        initial={false}
        animate={{ x: targetX, opacity: k.stageActive ? 1 : 0 }}
        transition={{ x: xTransition, opacity: { duration: 0.14, ease: "linear" } }}
      >
        <div className="relative h-[60px] w-[92px] sm:h-[68px] sm:w-[104px]">
          <CompanionKittenStage
            clip={k.stageClip}
            active={k.stageActive}
            flipX={k.phase === "walking_right"}
            playbackRate={
              k.phase === "sitting_down" ? 2.05 : k.phase === "walking_left" ? 1.15 : k.phase === "walking_right" ? 1.25 : 1
            }
            onSitDownSettled={k.onSitDownSettled}
            onStandUpSettled={k.onStandUpSettled}
            className="h-[60px] w-[92px] drop-shadow-md sm:h-[68px] sm:w-[104px]"
          />
          <button
            type="button"
            onClick={onTap}
            tabIndex={k.stageActive ? 0 : -1}
            aria-label="Tap the sitting kitten to walk back"
            className={`${k.stageActive ? "pointer-events-auto cursor-pointer" : "pointer-events-none"} absolute bottom-0 ${
              k.phase === "sitting_idle" ? "left-[22px] h-[56px] w-[48px]" : "left-[8px] h-[58px] w-[76px]"
            } rounded-2xl focus:outline-none focus-visible:ring-2 focus-visible:ring-pet-coral-deep`}
          />
          <AnimatePresence>
            {k.hearts > 0 && k.phase === "sitting_idle" && (
              <motion.span
                key={k.hearts}
                initial={{ opacity: 1, y: 6, x: 10, scale: 0.6 }}
                animate={{ opacity: 0, y: -22, x: 8, scale: 1.2 }}
                exit={{ opacity: 0 }}
                transition={{ duration: 1.45, ease: "easeOut" }}
                className="pointer-events-none absolute top-0 left-0 text-pet-coral-deep"
                aria-hidden="true"
              >
                <Icon name="heart" filled className="h-4 w-4" />
              </motion.span>
            )}
          </AnimatePresence>
        </div>
      </motion.div>
    </div>
  );
}
