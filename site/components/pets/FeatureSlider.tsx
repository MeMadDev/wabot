"use client";

import { AnimatePresence, motion } from "framer-motion";
import { useCallback, useEffect, useRef, useState } from "react";
import { FEATURES_HEADING, SLIDE_FEATURES } from "@/lib/pets";
import { PawSticker } from "./BrandMark";
import { StickerSlot } from "./Deferred";
import { FeatureCard } from "./FeatureCard";
import FeatureModal from "./FeatureModal";
import { usePrefersReducedMotion } from "./hooks";
import { Icon } from "./Icons";

const AUTOPLAY_MS = 3800;

export default function FeatureSlider() {
  const reduceMotion = usePrefersReducedMotion();
  const trackRef = useRef<HTMLDivElement>(null);
  const lastScrollLeft = useRef(0);
  const forceTimer = useRef(0);
  const sectionRef = useRef<HTMLElement>(null);
  const [active, setActive] = useState(0);
  const [paused, setPaused] = useState(false);
  const [touched, setTouched] = useState(false);
  const [toggled, setToggled] = useState<Record<string, boolean>>({});
  const [hearts, setHearts] = useState(0);
  const [modal, setModal] = useState<number | null>(null);
  const [slideDir, setSlideDir] = useState(0);
  const [inView, setInView] = useState(false);

  const n = SLIDE_FEATURES.length;
  const current = SLIDE_FEATURES[active];

  const push = useCallback(
    (fx: number) => {
      if (reduceMotion) return;
      setSlideDir(fx > 0.08 ? 1 : fx < -0.08 ? -1 : 0);
      window.clearTimeout(forceTimer.current);
      forceTimer.current = window.setTimeout(() => setSlideDir(0), 980);
    },
    [reduceMotion],
  );
  useEffect(() => () => window.clearTimeout(forceTimer.current), []);

  // Autoplay (pointer + wide screens only) runs while the deck is on screen and
  // starts from the first card each time it scrolls into view.
  useEffect(() => {
    const el = sectionRef.current;
    if (!el) return;
    const io = new IntersectionObserver(([entry]) => setInView(Boolean(entry?.isIntersecting)), { threshold: 0.35 });
    io.observe(el);
    return () => io.disconnect();
  }, []);

  useEffect(() => {
    if (inView && !touched) setActive(0);
  }, [inView, touched]);

  const autoplay = inView && !paused && !touched && modal === null && !reduceMotion;
  useEffect(() => {
    const canHover = window.matchMedia("(hover: hover)").matches && window.innerWidth >= 768;
    if (!autoplay || !canHover) return;
    const id = window.setInterval(() => {
      push(0.85);
      setActive((prev) => (prev + 1) % n);
    }, AUTOPLAY_MS);
    return () => window.clearInterval(id);
  }, [autoplay, n, push]);

  useEffect(() => {
    const track = trackRef.current;
    const card = track?.children[active] as HTMLElement | undefined;
    if (!track || !card) return;
    track.scrollTo({ left: card.offsetLeft - track.offsetLeft, behavior: reduceMotion ? "auto" : "smooth" });
  }, [active, reduceMotion]);

  const closeModal = useCallback(() => setModal(null), []);
  const stepModal = useCallback((d: 1 | -1) => setModal((m) => (m === null ? m : (m + d + n) % n)), [n]);

  const onTrackScroll = () => {
    const track = trackRef.current;
    if (!track) return;
    const dx = track.scrollLeft - lastScrollLeft.current;
    lastScrollLeft.current = track.scrollLeft;
    if (Math.abs(dx) < 2) return;
    setTouched(true);
    push(dx > 0 ? 1 : -1);
  };

  const step = (delta: number) => {
    setTouched(true);
    push(delta);
    setActive((prev) => (prev + delta + n) % n);
  };

  const openModal = (i: number) => {
    setTouched(true);
    if (i !== active) push(i > active ? 1 : -1);
    setActive(i);
    setModal(i);
    setHearts((h) => h + 1);
  };

  const toggleDemo = (e: React.MouseEvent, id: string) => {
    e.stopPropagation();
    setTouched(true);
    setToggled((prev) => ({ ...prev, [id]: !prev[id] }));
    setHearts((h) => h + 1);
  };

  const lean = (sign: 1 | -1) =>
    reduceMotion
      ? undefined
      : {
          x: slideDir > 0 ? 6 * sign : slideDir < 0 ? -7 * sign : 0,
          rotate: slideDir > 0 ? 7 * sign : slideDir < 0 ? -7 * sign : 0,
          scale: slideDir !== 0 ? 1.05 : 1,
        };

  return (
    <section
      ref={sectionRef}
      id="features"
      aria-labelledby="features-title"
      onMouseEnter={() => setPaused(true)}
      onMouseLeave={() => setPaused(false)}
      onFocusCapture={() => setPaused(true)}
      onBlurCapture={() => setPaused(false)}
      className="overflow-hidden border-y border-pet-line-faint bg-white py-10 sm:py-14"
    >
      <div className="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
        <div className="mb-5 flex items-center justify-between gap-3">
          <div className="min-w-0">
            <h2 id="features-title" className="text-2xl leading-tight font-extrabold text-pet-ink sm:text-3xl">
              {FEATURES_HEADING.title}
            </h2>
            <p className="mt-0.5 text-xs font-semibold text-pet-ink-muted">
              {current.petMood} · {FEATURES_HEADING.hint}
            </p>
          </div>
          <div className="flex shrink-0 items-center gap-2">
            {([-1, 1] as const).map((d) => (
              <button
                key={d}
                type="button"
                onClick={() => step(d)}
                aria-label={d < 0 ? "Previous feature" : "Next feature"}
                className="flex h-11 w-11 cursor-pointer items-center justify-center rounded-full border border-pet-line-warm bg-pet-soft text-pet-ink transition-colors hover:bg-pet-ink hover:text-white"
              >
                <Icon name={d < 0 ? "chevron-left" : "chevron-right"} />
              </button>
            ))}
          </div>
        </div>

        <div className="relative overflow-visible sm:flex sm:items-center">
          <motion.div
            animate={lean(1)}
            transition={{ type: "spring", stiffness: 280, damping: 20 }}
            className="pointer-events-none absolute top-1/2 -left-2 z-20 shrink-0 -translate-y-1/2 select-none sm:static sm:mr-2 sm:translate-y-0"
          >
            <StickerSlot
              pet="puppy"
              active={slideDir !== 0}
              direction={slideDir || 1}
              playbackRate={1.35}
              loopStart={0.9}
              loopEnd={6.6}
              className="h-auto w-[44px] drop-shadow-md sm:w-[78px] lg:w-[104px]"
            />
          </motion.div>

          <motion.div
            ref={trackRef}
            onScroll={onTrackScroll}
            animate={reduceMotion ? undefined : { x: slideDir * 5 }}
            transition={{ type: "spring", stiffness: 320, damping: 24 }}
            className="pet-no-scrollbar -mt-2 -mb-10 flex flex-1 snap-x snap-mandatory gap-12 overflow-x-auto scroll-smooth px-7 pt-4 pb-12 sm:gap-4 sm:px-2 lg:-mx-3 lg:scroll-px-3 lg:px-3"
          >
            {SLIDE_FEATURES.map((card, i) => (
              <FeatureCard
                key={card.id}
                card={card}
                isActive={i === active}
                on={Boolean(toggled[card.id])}
                reduceMotion={reduceMotion}
                tilt={i % 2 === 0 ? -0.6 : 0.6}
                onOpen={() => openModal(i)}
                onToggle={(e) => toggleDemo(e, card.id)}
              />
            ))}
          </motion.div>

          <motion.div
            animate={lean(-1)}
            transition={{ type: "spring", stiffness: 280, damping: 20 }}
            className="pointer-events-none absolute top-1/2 -right-2 z-20 shrink-0 -translate-y-1/2 select-none sm:static sm:ml-2 sm:translate-y-0"
          >
            <StickerSlot
              pet="kitten"
              active={slideDir !== 0}
              direction={slideDir || 1}
              playbackRate={1.35}
              loopStart={0.8}
              loopEnd={6.8}
              className="h-auto w-[44px] drop-shadow-md sm:w-[78px] lg:w-[106px]"
            />
            <AnimatePresence>
              {hearts > 0 && !reduceMotion && (
                <motion.span
                  key={hearts}
                  initial={{ opacity: 1, y: 0, scale: 0.6 }}
                  animate={{ opacity: 0, y: -24, scale: 1.25 }}
                  exit={{ opacity: 0 }}
                  transition={{ duration: 0.6 }}
                  className="pointer-events-none absolute top-0 left-1 text-pet-coral-deep"
                  aria-hidden="true"
                >
                  <Icon name="heart" filled className="h-4 w-4" />
                </motion.span>
              )}
            </AnimatePresence>
          </motion.div>
        </div>

        <div className="mt-3 flex items-center justify-center">
          {SLIDE_FEATURES.map((card, i) => (
            <button
              key={card.id}
              type="button"
              onClick={() => {
                if (i !== active) push(i > active ? 1 : -1);
                setActive(i);
              }}
              aria-label={`Show ${card.title}`}
              aria-current={i === active}
              className="flex h-11 w-11 cursor-pointer items-center justify-center transition-transform hover:scale-125"
            >
              <PawSticker
                className={`transition-all ${i === active ? "h-4 w-4 scale-110 text-pet-coral-deep" : "h-3 w-3 text-pet-line-strong"}`}
              />
            </button>
          ))}
        </div>
      </div>

      <AnimatePresence>
        {modal !== null && (
          <FeatureModal
            key="feature-modal"
            feature={SLIDE_FEATURES[modal]}
            reduceMotion={reduceMotion}
            onClose={closeModal}
            onStep={stepModal}
          />
        )}
      </AnimatePresence>
    </section>
  );
}
