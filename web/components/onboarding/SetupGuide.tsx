"use client";

// SetupGuide is the video-onboarding layer (ONBOARDING_VIDEO_PLAN.md):
//  • a floating "Setup guide" pill with live progress (derived from real data),
//  • a slide-over checklist — one short video + deep link per step,
//  • the welcome video modal, auto-opened once for brand-new workspaces,
//  • the single global video player, also serving every WatchHowChip.
// Mounted once in Chrome's Shell (the PaywallModal pattern); purely additive —
// it changes nothing about the existing screens.

import { useEffect, useState } from "react";
import Link from "next/link";
import Modal from "@/components/Modal";
import { FLOAT_BOTTOM_CLS, floatHideCls, PET_PILL_LG_CLS, SETUP_PILL_ID, useHideOnScrollDown } from "@/lib/floating";
import { usePathname } from "next/navigation";
import { PET_HOME } from "@/lib/pets";
import VideoModal from "@/components/onboarding/VideoModal";
import { useOnboarding, type GuideStep } from "@/lib/onboarding/useOnboarding";
import {
  stepById,
  youtubeEmbedUrl,
  WATCH_VIDEO_EVENT,
  type OnboardingStep,
  type OnboardingStepId,
} from "@/lib/onboarding/videos";

export default function SetupGuide() {
  const { steps, doneCount, total, allDone, loaded, welcomeOpen, closeWelcome, refresh, hidden, hideGuide, isPet } =
    useOnboarding();
  const [open, setOpen] = useState(false);
  const [video, setVideo] = useState<OnboardingStep | null>(null);

  // Any page can request a video by step id (WatchHowChip does exactly this).
  useEffect(() => {
    const handler = (e: Event) => {
      const id = (e as CustomEvent).detail?.id as OnboardingStepId | undefined;
      const step = id && stepById(id);
      if (step?.youtubeId) setVideo(step);
    };
    window.addEventListener(WATCH_VIDEO_EVENT, handler);
    return () => window.removeEventListener(WATCH_VIDEO_EVENT, handler);
  }, []);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setOpen(false);
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [open]);

  const nextStep = steps.find((s) => !s.done);
  const scrollHidden = useHideOnScrollDown();
  // Pet mode: on phones and tablets only Today shows the pill; from lg it sits beside Ask Meera.
  const pathname = usePathname();
  const petCls = isPet ? `${pathname === PET_HOME ? "" : "max-lg:hidden"} ${PET_PILL_LG_CLS}` : "";

  return (
    <>
      {/* Floating pill — disappears for good once every step is complete (or hidden) */}
      {loaded && total > 0 && !allDone && !hidden && (
        <button
          type="button"
          id={SETUP_PILL_ID}
          aria-label="Setup guide"
          onClick={() => {
            refresh();
            setOpen(true);
          }}
          className={`fixed right-4 z-[35] inline-flex h-11 items-center gap-2 rounded-full pl-3.5 pr-3 text-sm font-semibold text-white shadow-lg transition-all duration-200 hover:opacity-90 sm:pr-4 ${FLOAT_BOTTOM_CLS} ${petCls} ${floatHideCls(scrollHidden)}`}
          style={{ backgroundColor: "var(--brand)" }}
        >
          <PlayIcon className="h-3.5 w-3.5" />
          <span className="hidden sm:inline">Setup guide</span>
          <span className="rounded-full bg-white/20 px-2 py-0.5 text-xs tabular-nums">
            {doneCount}/{total}
          </span>
        </button>
      )}

      {/* Slide-over checklist */}
      {open && (
        <div className="fixed inset-0 z-[95]">
          <button
            aria-label="Close setup guide"
            onClick={() => setOpen(false)}
            className="absolute inset-0 bg-black/50 backdrop-blur-sm"
          />
          <aside
            className="absolute right-0 top-0 flex h-full w-full max-w-md flex-col"
            style={{ backgroundColor: "var(--bg-card)", borderLeft: "1px solid var(--border)" }}
            role="dialog"
            aria-modal="true"
            aria-label="Setup guide"
          >
            <div className="px-5 pb-4 pt-5" style={{ borderBottom: "1px solid var(--border)" }}>
              <div className="flex items-start justify-between gap-3">
                <div>
                  <h2 className="text-base font-bold" style={{ color: "var(--text-primary)" }}>
                    {isPet ? "Get your shop started" : "Get started with SmartSeller"}
                  </h2>
                  <p className="mt-0.5 text-xs" style={{ color: "var(--text-muted)" }}>
                    {isPet
                      ? "A few steps and your counter bills go out on WhatsApp. Each one ticks itself when it's done."
                      : "Watch a short video for each step — you'll be live in minutes."}
                  </p>
                </div>
                <button
                  onClick={() => setOpen(false)}
                  aria-label="Close"
                  className="grid h-9 w-9 shrink-0 place-items-center rounded-lg text-lg leading-none hover:opacity-70"
                  style={{ color: "var(--text-muted)" }}
                >
                  ✕
                </button>
              </div>
              <div className="mt-3 flex items-center gap-3">
                <div className="h-1.5 flex-1 overflow-hidden rounded-full" style={{ backgroundColor: "var(--bg-hover)" }}>
                  <div
                    className="h-full rounded-full transition-all"
                    style={{ width: `${(doneCount / total) * 100}%`, backgroundColor: "var(--brand)" }}
                  />
                </div>
                <span className="text-xs font-semibold tabular-nums" style={{ color: "var(--text-muted)" }}>
                  {doneCount} of {total}
                </span>
              </div>
            </div>

            <div className="flex-1 overflow-y-auto p-3">
              {steps.map((s, i) => (
                <StepRow
                  key={s.id}
                  step={s}
                  index={i}
                  isNext={s.id === nextStep?.id}
                  onPlay={() => setVideo(s)}
                  onNavigate={() => setOpen(false)}
                />
              ))}
            </div>

            <div className="px-5 py-3 text-center" style={{ borderTop: "1px solid var(--border)" }}>
              <button
                type="button"
                onClick={() => {
                  hideGuide();
                  setOpen(false);
                }}
                className="text-xs font-medium transition-all hover:opacity-70"
                style={{ color: "var(--text-muted)" }}
              >
                {isPet ? "Hide this guide — every step is explained in Help" : "Hide this guide — the videos stay available in Help"}
              </button>
            </div>
          </aside>
        </div>
      )}

      {/* Welcome modal — first login on a brand-new workspace only */}
      {welcomeOpen && <WelcomeModal onClose={closeWelcome} />}

      {/* The one video player behind every play button and chip */}
      {video && <VideoModal step={video} onClose={() => setVideo(null)} />}
    </>
  );
}

function StepRow({
  step,
  index,
  isNext,
  onPlay,
  onNavigate,
}: {
  step: GuideStep;
  index: number;
  isNext: boolean;
  onPlay: () => void;
  onNavigate: () => void;
}) {
  return (
    <div
      className="mb-2 flex gap-3 rounded-xl p-3"
      style={{
        backgroundColor: isNext ? "var(--brand-soft)" : "transparent",
        border: `1px solid ${isNext ? "color-mix(in srgb, var(--brand) 25%, transparent)" : "transparent"}`,
      }}
    >
      {step.done ? (
        <span
          className="mt-0.5 grid h-6 w-6 shrink-0 place-items-center rounded-full text-white"
          style={{ backgroundColor: "var(--emerald)" }}
        >
          <svg className="h-3.5 w-3.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={3} aria-hidden>
            <path strokeLinecap="round" strokeLinejoin="round" d="M5 13l4 4L19 7" />
          </svg>
        </span>
      ) : (
        <span
          className="mt-0.5 grid h-6 w-6 shrink-0 place-items-center rounded-full text-xs font-bold"
          style={{
            border: `1.5px solid ${isNext ? "var(--brand)" : "var(--border)"}`,
            color: isNext ? "var(--brand)" : "var(--text-muted)",
          }}
        >
          {index + 1}
        </span>
      )}

      <div className="min-w-0 flex-1">
        <p className="text-sm font-semibold" style={{ color: step.done ? "var(--text-muted)" : "var(--text-primary)" }}>
          {step.title}
          {isNext && (
            <span className="ml-2 rounded-full px-2 py-0.5 text-[10px] font-bold uppercase tracking-wider text-white" style={{ backgroundColor: "var(--brand)" }}>
              Next up
            </span>
          )}
        </p>
        <p className="mt-0.5 text-xs" style={{ color: "var(--text-muted)" }}>
          {step.blurb}
        </p>
        <div className="mt-2 flex flex-wrap items-center gap-2">
          {step.youtubeId && (
            <button
              type="button"
              onClick={onPlay}
              className="inline-flex items-center gap-1.5 rounded-full px-3 py-1.5 text-xs font-semibold transition-all hover:opacity-80"
              style={{ backgroundColor: "var(--brand-soft)", color: "var(--brand)" }}
            >
              <PlayIcon className="h-3 w-3" />
              Watch · {step.duration}
            </button>
          )}
          {!step.done && (
            <Link
              href={step.href}
              onClick={onNavigate}
              className="text-xs font-semibold transition-all hover:opacity-70"
              style={{ color: "var(--brand)" }}
            >
              Take me there →
            </Link>
          )}
        </div>
      </div>
    </div>
  );
}

// WelcomeModal greets a brand-new user with the 1-minute dashboard tour. It
// opens without a user gesture, so the video must NOT autoplay — the user
// presses play. It never re-opens (welcome-seen flag is set on close).
function WelcomeModal({ onClose }: { onClose: () => void }) {
  const tour = stepById("dashboard");
  return (
    <Modal onClose={onClose} className="w-full max-w-2xl">
      <div
        className="overflow-hidden rounded-2xl"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      >
        <div className="px-6 pb-4 pt-6 text-center">
          <h2 className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>
            Welcome to SmartSeller 🎉
          </h2>
          <p className="mt-1 text-sm" style={{ color: "var(--text-muted)" }}>
            Watch this 1-minute tour, then set up your WhatsApp assistant — you&apos;ll be
            live before your next customer messages you.
          </p>
        </div>
        <div className="aspect-video w-full bg-black">
          <iframe
            className="h-full w-full"
            src={youtubeEmbedUrl(tour.youtubeId, false)}
            title={tour.title}
            allow="encrypted-media; picture-in-picture; fullscreen"
            allowFullScreen
          />
        </div>
        <div className="flex flex-col gap-2 p-4 sm:flex-row sm:justify-center">
          <Link
            href="/setup"
            onClick={onClose}
            className="rounded-xl px-5 py-2.5 text-center text-sm font-semibold text-white transition-all hover:opacity-90"
            style={{ backgroundColor: "var(--brand)" }}
          >
            Start setup →
          </Link>
          <button
            type="button"
            onClick={onClose}
            className="rounded-xl px-5 py-2.5 text-sm font-semibold transition-all hover:opacity-70"
            style={{ color: "var(--text-muted)" }}
          >
            I&apos;ll explore first
          </button>
        </div>
      </div>
    </Modal>
  );
}

function PlayIcon({ className }: { className?: string }) {
  return (
    <svg className={className} viewBox="0 0 12 12" fill="currentColor" aria-hidden>
      <path d="M3 1.8v8.4c0 .5.55.8.98.55l6.6-4.2a.65.65 0 000-1.1l-6.6-4.2A.65.65 0 003 1.8z" />
    </svg>
  );
}
