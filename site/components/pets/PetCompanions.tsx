"use client";

import { AnimatePresence, motion, useMotionValue, useSpring } from "framer-motion";
import { useCallback, useEffect, useRef, useState } from "react";
import CompanionKittenStage from "./CompanionKittenStage";
import { Icon } from "./Icons";
import LivingPetCanvas, { type Listener } from "./LivingPetCanvas";
import { useKittenWalk } from "./useKittenWalk";

const BODY_SPRING = { stiffness: 260, damping: 20, mass: 0.6 };
const SIT_X = 41;
const TURN_X = 62;

/**
 * Desktop (≥1440px) gutter companions: a puppy bottom-left and a kitten peeking
 * from the right edge; they follow the pointer, lean into scrolling, and the kitten
 * walks over when either is tapped. Hidden while the feature deck or footer is on
 * screen. Loaded after idle via next/dynamic (ssr: false), never under reduced motion.
 */
export default function PetCompanions() {
  const [width, setWidth] = useState(1440);
  const [nearRightEdge, setNearRightEdge] = useState(false);
  const [deckInView, setDeckInView] = useState(false);
  const [footerInView, setFooterInView] = useState(false);
  const gaze = useRef(new Set<Listener<[number, number]>>());
  const force = useRef(new Set<Listener<[number, number]>>());
  const rawPupY = useMotionValue(0);
  const rawCatY = useMotionValue(0);
  const pupY = useSpring(rawPupY, BODY_SPRING);
  const catY = useSpring(rawCatY, BODY_SPRING);

  const subscribeGaze = useCallback((l: Listener<[number, number]>) => {
    gaze.current.add(l);
    return () => void gaze.current.delete(l);
  }, []);
  const subscribeForce = useCallback((l: Listener<[number, number]>) => {
    force.current.add(l);
    return () => void force.current.delete(l);
  }, []);

  useEffect(() => {
    const sync = () => setWidth(window.innerWidth);
    sync();
    window.addEventListener("resize", sync);
    return () => window.removeEventListener("resize", sync);
  }, []);

  const wide = width >= 1440;
  const hidden = deckInView || footerInView;

  useEffect(() => {
    if (!wide) return;
    let raf: number | null = null;
    let latest: { x: number; y: number } | null = null;
    let lastY = window.scrollY;
    let resetTimer = 0;

    const onMove = (e: PointerEvent) => {
      latest = { x: e.clientX, y: e.clientY };
      if (raf !== null) return;
      raf = window.requestAnimationFrame(() => {
        raf = null;
        if (!latest) return;
        const p = latest;
        gaze.current.forEach((l) => l(p.x, p.y));
        setNearRightEdge(p.x >= window.innerWidth - 200);
      });
    };
    const onScroll = () => {
      const dy = window.scrollY - lastY;
      lastY = window.scrollY;
      if (Math.abs(dy) < 1) return;
      const n = Math.max(-1, Math.min(1, dy / 20));
      force.current.forEach((l) => l(0, n));
      rawPupY.set(-n * 12);
      rawCatY.set(-n * 14);
      window.clearTimeout(resetTimer);
      resetTimer = window.setTimeout(() => {
        force.current.forEach((l) => l(0, 0));
        rawPupY.set(0);
        rawCatY.set(0);
      }, 240);
    };
    window.addEventListener("pointermove", onMove, { passive: true });
    window.addEventListener("scroll", onScroll, { passive: true });

    const watch = (id: string, set: (v: boolean) => void, threshold: number) => {
      const el = document.getElementById(id);
      if (!el) return null;
      const io = new IntersectionObserver(([e]) => set(Boolean(e?.isIntersecting)), { threshold });
      io.observe(el);
      return io;
    };
    const deck = watch("features", setDeckInView, 0.1);
    const footer = watch("pets-footer", setFooterInView, 0.05);

    return () => {
      window.removeEventListener("pointermove", onMove);
      window.removeEventListener("scroll", onScroll);
      window.clearTimeout(resetTimer);
      if (raf !== null) window.cancelAnimationFrame(raf);
      deck?.disconnect();
      footer?.disconnect();
    };
  }, [wide, rawCatY, rawPupY]);

  const walkEntryX = width - 14;
  const distance = Math.abs(walkEntryX - TURN_X);
  const walkSec = Math.max(2.1, Number((distance / 475).toFixed(2)));
  const returnSec = Math.max(1.9, Number((distance / 520).toFixed(2)));
  const k = useKittenWalk({ walkSec, returnSec, tuckMs: 180, sitMs: 2500 });

  if (!wide) return null;

  const onTap = (e: React.MouseEvent) => {
    e.stopPropagation();
    k.toggle();
  };
  const targetX =
    k.phase === "sitting_idle"
      ? SIT_X
      : k.phase === "walking_left" || k.phase === "sitting_down" || k.phase === "standing_up"
        ? TURN_X
        : walkEntryX;
  const puppyLabel =
    k.phase === "peeking" ? "Pet the puppy to call the kitten over" : "Pet the puppy to send the kitten back";

  return (
    <div className="pointer-events-none fixed inset-0 z-40 overflow-hidden">
      <motion.div
        className={`fixed bottom-0 left-1 origin-bottom select-none ${hidden ? "pointer-events-none" : "pointer-events-auto"}`}
        initial={{ y: 120, opacity: 0 }}
        animate={{ y: hidden ? 120 : 0, opacity: hidden ? 0 : 1, rotate: k.phase === "sitting_idle" ? 2.5 : 0 }}
        transition={{ type: "spring", stiffness: 170, damping: 18 }}
      >
        <motion.button
          type="button"
          onClick={onTap}
          tabIndex={hidden ? -1 : 0}
          aria-label={puppyLabel}
          style={{ y: pupY }}
          whileHover={{ scale: 1.04 }}
          whileTap={{ scale: 0.96 }}
          className="block cursor-pointer rounded-t-2xl focus:outline-none focus-visible:ring-2 focus-visible:ring-pet-coral-deep"
        >
          <LivingPetCanvas
            pet="puppy"
            subscribeGaze={subscribeGaze}
            subscribeForce={subscribeForce}
            tapTick={k.tapTick}
            paused={hidden}
            className="pet-drop h-auto w-[68px]"
          />
        </motion.button>
      </motion.div>

      <motion.div
        className={`fixed right-0 select-none ${k.showPeekKitten && !hidden ? "pointer-events-auto" : "pointer-events-none"}`}
        style={{ top: "46%" }}
        initial={{ x: 140, y: "-50%", opacity: 0 }}
        animate={{
          x: hidden || !k.showPeekKitten ? 140 : nearRightEdge ? 0 : 8,
          y: "-50%",
          opacity: hidden || !k.showPeekKitten ? 0 : 1,
        }}
        transition={
          k.phase === "tucking"
            ? { duration: 0.22, ease: [0.4, 0, 1, 1] }
            : { type: "spring", stiffness: 210, damping: 20 }
        }
      >
        <motion.button
          type="button"
          onClick={onTap}
          tabIndex={k.showPeekKitten && !hidden ? 0 : -1}
          aria-label="Tap the kitten to walk over and sit beside the puppy"
          style={{ y: catY }}
          whileHover={{ scale: 1.05 }}
          whileTap={{ scale: 0.95 }}
          className="block cursor-pointer rounded-l-2xl focus:outline-none focus-visible:ring-2 focus-visible:ring-pet-coral-deep"
        >
          <LivingPetCanvas
            pet="kitten"
            subscribeGaze={subscribeGaze}
            subscribeForce={subscribeForce}
            tapTick={k.tapTick}
            paused={hidden || !k.showPeekKitten}
            className="pet-drop h-auto w-[92px]"
          />
        </motion.button>
      </motion.div>

      <motion.div
        className="pointer-events-none fixed bottom-0 left-0 select-none"
        initial={false}
        animate={{ x: targetX, y: hidden ? 120 : 0, opacity: k.stageActive && !hidden ? 1 : 0 }}
        transition={{
          x:
            k.phase === "walking_left"
              ? { duration: walkSec, ease: [0.16, 0.04, 0.84, 0.96] }
              : k.phase === "walking_right"
                ? { duration: returnSec, ease: [0.18, 0.04, 0.82, 0.96] }
                : { duration: 0.3, ease: "easeOut" },
          y: { type: "spring", stiffness: 200, damping: 22 },
          opacity: { duration: 0.14, ease: "linear" },
        }}
      >
        <div className="relative h-[68px] w-[104px]">
          <CompanionKittenStage
            clip={k.stageClip}
            active={k.stageActive && !hidden}
            flipX={k.phase === "walking_right"}
            playbackRate={
              k.phase === "sitting_down" ? 2.25 : k.phase === "walking_left" ? 1.35 : k.phase === "walking_right" ? 1.45 : 1
            }
            onSitDownSettled={k.onSitDownSettled}
            onStandUpSettled={k.onStandUpSettled}
            className="pet-drop h-[68px] w-[104px]"
          />
          <button
            type="button"
            onClick={onTap}
            tabIndex={k.stageActive && !hidden ? 0 : -1}
            aria-label="Tap the sitting kitten to walk back"
            className={`${k.stageActive && !hidden ? "pointer-events-auto cursor-pointer" : "pointer-events-none"} absolute bottom-0 ${
              k.phase === "sitting_idle" ? "left-[29px] h-[64px] w-[46px]" : "left-[10px] h-[66px] w-[84px]"
            } rounded-2xl focus:outline-none focus-visible:ring-2 focus-visible:ring-pet-coral-deep`}
          />
          <AnimatePresence>
            {k.hearts > 0 && k.phase === "sitting_idle" && !hidden && (
              <motion.span
                key={k.hearts}
                initial={{ opacity: 1, y: 6, x: 18, scale: 0.5 }}
                animate={{ opacity: 0, y: -22, x: 14, scale: 1.2 }}
                exit={{ opacity: 0 }}
                transition={{ duration: 0.9, ease: "easeOut" }}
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
