"use client";

import { AnimatePresence, motion } from "framer-motion";
import { useEffect, useMemo, useRef, useState } from "react";
import { SCENES, STATUS_LABEL, WALKTHROUGH_HEADING } from "@/lib/pets";
import { StatusPill } from "./BrandMark";
import { usePrefersReducedMotion } from "./hooks";
import { Icon } from "./Icons";
import { SCENE_VIEWS } from "./WalkthroughScenes";

const TICK_MS = 100;
const TOTAL = SCENES.reduce((sum, s) => sum + s.duration, 0);
const STARTS = SCENES.reduce<number[]>((acc, s, i) => [...acc, i === 0 ? 0 : acc[i - 1] + SCENES[i - 1].duration], []);
const PANEL_ID = "walkthrough-stage";
const SOUND_KEY = "pets-walkthrough-sound";
const tabId = (id: string) => `walkthrough-tab-${id}`;

function advance(pos: { index: number; t: number }) {
  const t = pos.t + TICK_MS / 1000;
  const dur = SCENES[pos.index].duration;
  if (t < dur) return { index: pos.index, t };
  if (pos.index + 1 < SCENES.length) return { index: pos.index + 1, t: 0 };
  return { index: pos.index, t: dur };
}

export default function Walkthrough() {
  const reduceMotion = usePrefersReducedMotion();
  const [{ index, t }, setPos] = useState({ index: 0, t: 0 });
  const [playing, setPlaying] = useState(false);
  const [inView, setInView] = useState(false);
  const [pageVisible, setPageVisible] = useState(true);
  const [soundOn, setSoundOn] = useState(false);
  const sectionRef = useRef<HTMLElement>(null);
  const audioRef = useRef<HTMLAudioElement>(null);
  const autoplayed = useRef(false);
  const tRef = useRef(t);
  const scene = SCENES[index];
  const live = scene.status === "live";
  const atEnd = index === SCENES.length - 1 && t >= scene.duration;
  // The timer (and voice) only run while the stage is on screen in a visible tab.
  const running = playing && inView && pageVisible;

  useEffect(() => {
    tRef.current = t;
  }, [t]);

  useEffect(() => {
    if (!running) return;
    const id = window.setInterval(() => setPos(advance), TICK_MS);
    return () => window.clearInterval(id);
  }, [running]);

  useEffect(() => {
    if (atEnd) setPlaying(false);
  }, [atEnd]);

  // Sound is a per-session choice; it always starts off (browsers block autoplay with sound).
  useEffect(() => {
    if (window.sessionStorage.getItem(SOUND_KEY) === "on") setSoundOn(true);
  }, []);

  useEffect(() => {
    const el = sectionRef.current;
    if (!el) return;
    const io = new IntersectionObserver(([entry]) => setInView(Boolean(entry?.isIntersecting)), { threshold: 0.35 });
    io.observe(el);
    const onVisibility = () => setPageVisible(document.visibilityState === "visible");
    document.addEventListener("visibilitychange", onVisibility);
    return () => {
      io.disconnect();
      document.removeEventListener("visibilitychange", onVisibility);
    };
  }, []);

  // Autoplay once, the first time the walkthrough scrolls into view (never under reduced motion).
  useEffect(() => {
    if (!inView || autoplayed.current || reduceMotion) return;
    autoplayed.current = true;
    setPlaying(true);
  }, [inView, reduceMotion]);

  // One <audio> element: it plays the current scene's narration from the scene's current
  // offset while the walkthrough runs with sound on (or, under reduced motion, whenever
  // sound is on and the stage is visible), and pauses otherwise — voices never overlap.
  const voiceActive = soundOn && inView && pageVisible && (playing || reduceMotion);
  useEffect(() => {
    const audio = audioRef.current;
    if (!audio) return;
    if (!voiceActive) {
      audio.pause();
      return;
    }
    if (audio.getAttribute("src") !== scene.audio) {
      audio.src = scene.audio;
      audio.currentTime = reduceMotion ? 0 : tRef.current;
    }
    audio.play().catch((err: unknown) => {
      // Autoplay with sound was blocked (no user gesture yet): show the true state.
      if (err instanceof DOMException && err.name === "NotAllowedError") setSoundOn(false);
    });
  }, [voiceActive, scene.audio, reduceMotion]);

  const toggleSound = () => {
    const next = !soundOn;
    setSoundOn(next);
    window.sessionStorage.setItem(SOUND_KEY, next ? "on" : "off");
    if (next && !playing && !reduceMotion) {
      if (atEnd) setPos({ index: 0, t: 0 });
      setPlaying(true);
    }
  };

  const progress = Math.min(100, ((STARTS[index] + t) / TOTAL) * 100);

  const togglePlay = () => {
    if (reduceMotion) return;
    autoplayed.current = true;
    if (playing) {
      setPlaying(false);
      return;
    }
    if (atEnd) setPos({ index: 0, t: 0 });
    setPlaying(true);
  };

  const select = (i: number) => setPos({ index: i, t: 0 });

  const tabs = useRef<(HTMLButtonElement | null)[]>([]);
  const onTabKey = (e: React.KeyboardEvent) => {
    const last = SCENES.length - 1;
    const next =
      e.key === "ArrowRight" ? (index === last ? 0 : index + 1)
      : e.key === "ArrowLeft" ? (index === 0 ? last : index - 1)
      : e.key === "Home" ? 0
      : e.key === "End" ? last
      : null;
    if (next === null) return;
    e.preventDefault();
    select(next);
    tabs.current[next]?.focus();
  };

  const View = SCENE_VIEWS[scene.id];
  const visual = useMemo(() => <View t={t} playing={playing} />, [View, t, playing]);

  return (
    <section ref={sectionRef} id="walkthrough" className="bg-pet-soft py-12 sm:py-20">
      <audio ref={audioRef} preload="none" aria-hidden="true" />
      <div className="mx-auto max-w-5xl px-4 sm:px-6 lg:px-8">
        <div className="mb-5 sm:mb-8">
          <h2 className="text-2xl leading-tight font-extrabold text-pet-ink sm:text-4xl">{WALKTHROUGH_HEADING.title}</h2>
          <p className="mt-1.5 text-sm text-pet-ink-muted sm:text-base">{WALKTHROUGH_HEADING.sub}</p>
        </div>

        <div className="pet-shadow-float relative overflow-hidden rounded-[28px] border-2 border-pet-ink bg-white sm:rounded-[34px]">
          <div
            className="h-2 w-full bg-pet-line-faint"
            role="progressbar"
            aria-label="Walkthrough progress"
            aria-valuemin={0}
            aria-valuemax={100}
            aria-valuenow={Math.round(progress)}
          >
            <div className="h-full bg-pet-coral-deep transition-[width] duration-100 ease-linear" style={{ width: `${progress}%` }} />
          </div>

          <div className="relative flex flex-col gap-4 p-4 sm:gap-5 sm:p-7">
            <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-2.5">
              <div className="flex min-w-0 items-center gap-2.5 text-xs font-bold">
                <span className="shrink-0 rounded-full bg-pet-ink px-2.5 py-1 font-pet-mono text-[10px] text-white">
                  {scene.number} / {String(SCENES.length).padStart(2, "0")}
                </span>
                <StatusPill status={scene.status} className="whitespace-nowrap" />
              </div>
              <div className="flex shrink-0 items-center gap-2">
                <button
                  type="button"
                  onClick={toggleSound}
                  aria-pressed={soundOn}
                  className={`flex h-11 shrink-0 cursor-pointer items-center justify-center gap-1.5 rounded-full border px-3.5 text-xs font-bold transition-colors ${
                    soundOn
                      ? "border-pet-ink bg-pet-ink text-white hover:bg-pet-ink-2"
                      : "border-pet-line bg-pet-soft text-pet-ink hover:bg-pet-line-faint"
                  }`}
                >
                  <Icon name={soundOn ? "volume" : "volume-off"} className="h-4 w-4" />
                  <span>{soundOn ? WALKTHROUGH_HEADING.soundOn : WALKTHROUGH_HEADING.soundOff}</span>
                </button>
                {!reduceMotion && (
                  <button
                    type="button"
                    onClick={togglePlay}
                    aria-label={playing ? "Pause walkthrough" : "Play walkthrough"}
                    className={`flex h-11 shrink-0 cursor-pointer items-center justify-center gap-1.5 rounded-full px-4 text-xs font-bold transition-colors ${
                      playing
                        ? "border border-pet-line bg-pet-soft text-pet-ink hover:bg-pet-line-faint"
                        : "bg-pet-coral-deep text-white shadow-sm hover:bg-pet-coral-dark"
                    }`}
                  >
                    <Icon name={playing ? "pause" : "play"} filled className="h-3.5 w-3.5" />
                    <span>{playing ? WALKTHROUGH_HEADING.pause : WALKTHROUGH_HEADING.play}</span>
                  </button>
                )}
              </div>
            </div>

            <div
              className="pet-no-scrollbar -mx-1 flex items-center gap-1.5 overflow-x-auto px-1 pb-0.5"
              role="tablist"
              aria-label="Walkthrough scenes"
              onKeyDown={onTabKey}
            >
              {SCENES.map((sc, i) => {
                const selected = i === index;
                return (
                  <button
                    key={sc.id}
                    ref={(el) => {
                      tabs.current[i] = el;
                    }}
                    id={tabId(sc.id)}
                    type="button"
                    role="tab"
                    aria-selected={selected}
                    aria-controls={PANEL_ID}
                    tabIndex={selected ? 0 : -1}
                    onClick={() => select(i)}
                    className={`inline-flex min-h-[44px] shrink-0 cursor-pointer items-center rounded-full border px-3 text-[11px] font-bold transition-colors ${
                      selected
                        ? "border-pet-ink bg-pet-ink text-white"
                        : "border-pet-line bg-pet-soft text-pet-ink-muted hover:text-pet-ink"
                    }`}
                  >
                    <span className="mr-1 font-pet-mono opacity-75">{sc.number}</span>
                    {sc.tag}
                  </button>
                );
              })}
            </div>

            <div
              id={PANEL_ID}
              role="tabpanel"
              aria-labelledby={tabId(scene.id)}
              className="grid grid-cols-1 items-center gap-4 sm:gap-5 lg:grid-cols-12 lg:gap-8"
            >
              <div className="flex min-h-[172px] flex-col justify-start space-y-2.5 sm:min-h-[132px] sm:justify-center sm:space-y-3 lg:col-span-5">
                <p className="font-pet-mono text-[11px] font-bold text-pet-ink-muted uppercase">
                  {scene.tag} · {STATUS_LABEL[scene.status]}
                </p>
                <h3 className="text-xl leading-tight font-extrabold text-pet-ink sm:text-3xl">{scene.title}</h3>
                <p className="text-sm font-semibold text-pet-ink">{scene.benefit}</p>
                <ul className="space-y-1.5 sm:space-y-2">
                  {scene.highlights.map((item) => (
                    <li key={item} className="flex items-center gap-2 text-xs font-bold text-pet-ink sm:text-sm">
                      <span
                        className={`flex h-4 w-4 shrink-0 items-center justify-center rounded-full text-white ${
                          live ? "bg-pet-green-deep" : "bg-pet-coral-deep"
                        }`}
                      >
                        <Icon name="check" className="h-2.5 w-2.5" />
                      </span>
                      <span>{item}</span>
                    </li>
                  ))}
                </ul>
              </div>
              <div className="min-h-[400px] w-full sm:min-h-0 lg:col-span-7">
                <AnimatePresence mode="wait" initial={false}>
                  <motion.div
                    key={scene.id}
                    initial={{ opacity: 0, y: 10 }}
                    animate={{ opacity: 1, y: 0 }}
                    exit={{ opacity: 0, y: -8 }}
                    transition={{ duration: 0.25 }}
                    className="w-full"
                  >
                    {visual}
                  </motion.div>
                </AnimatePresence>
              </div>
            </div>

            <div className="flex items-center gap-3 rounded-2xl bg-pet-ink px-4 py-3 text-white sm:min-h-[60px]">
              <p className="text-xs leading-snug font-medium text-white/95 sm:text-sm">{scene.caption}</p>
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}
