"use client";

import { motion } from "framer-motion";
import { useEffect, useRef } from "react";
import { FEATURES_HEADING, PETS_PILOT, type SlideFeature } from "@/lib/pets";
import { tryHref } from "@/lib/products";
import { StatusPill } from "./BrandMark";
import { FeatureGlyph, LOOKS } from "./FeatureCard";
import { Icon } from "./Icons";

const FOCUSABLE = 'a[href], button:not([disabled]), [tabindex]:not([tabindex="-1"])';

/**
 * Feature details dialog. Keeps focus inside while open (Tab wraps), locks page
 * scroll, closes on Escape or backdrop, steps with the arrow keys, and hands focus
 * back to whatever opened it. Render it inside <AnimatePresence>.
 */
export default function FeatureModal({
  feature,
  reduceMotion,
  onClose,
  onStep,
}: {
  feature: SlideFeature;
  reduceMotion: boolean;
  onClose: () => void;
  onStep: (delta: 1 | -1) => void;
}) {
  const dialogRef = useRef<HTMLDivElement>(null);
  const closeRef = useRef<HTMLButtonElement>(null);
  const keys = useRef({ onClose, onStep });

  useEffect(() => {
    keys.current = { onClose, onStep };
  }, [onClose, onStep]);

  useEffect(() => {
    const opener = document.activeElement as HTMLElement | null;
    const { overflow } = document.body.style;
    document.body.style.overflow = "hidden";
    closeRef.current?.focus();

    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") keys.current.onClose();
      else if (e.key === "ArrowRight") keys.current.onStep(1);
      else if (e.key === "ArrowLeft") keys.current.onStep(-1);
      else if (e.key === "Tab") {
        const items = dialogRef.current?.querySelectorAll<HTMLElement>(FOCUSABLE);
        if (!items || items.length === 0) return;
        const first = items[0];
        const last = items[items.length - 1];
        if (e.shiftKey && document.activeElement === first) {
          e.preventDefault();
          last.focus();
        } else if (!e.shiftKey && document.activeElement === last) {
          e.preventDefault();
          first.focus();
        }
      }
    };
    window.addEventListener("keydown", onKey);
    return () => {
      window.removeEventListener("keydown", onKey);
      document.body.style.overflow = overflow;
      opener?.focus?.({ preventScroll: true });
    };
  }, []);

  const both = Boolean(feature.shopExample && feature.clinicExample);
  const live = feature.status === "live";

  return (
    <motion.div
      initial={reduceMotion ? false : { opacity: 0 }}
      animate={{ opacity: 1 }}
      exit={reduceMotion ? undefined : { opacity: 0 }}
      onClick={onClose}
      className="fixed inset-0 z-50 flex items-center justify-center bg-pet-ink/65 p-4 backdrop-blur-sm"
    >
      <motion.div
        ref={dialogRef}
        role="dialog"
        aria-modal="true"
        aria-labelledby="feature-modal-title"
        initial={reduceMotion ? false : { opacity: 0, scale: 0.94, y: 16 }}
        animate={{ opacity: 1, scale: 1, y: 0 }}
        exit={reduceMotion ? undefined : { opacity: 0, scale: 0.96, y: 10 }}
        transition={{ type: "spring", stiffness: 320, damping: 26 }}
        onClick={(e) => e.stopPropagation()}
        className="relative max-h-[90vh] w-full max-w-2xl space-y-6 overflow-y-auto overscroll-contain rounded-[28px] border-2 border-pet-ink bg-white p-5 shadow-2xl sm:p-8"
      >
        <div className="flex items-start justify-between gap-4">
          <div className="flex min-w-0 items-center gap-3.5">
            <div className={`flex h-12 w-12 shrink-0 items-center justify-center rounded-2xl ${LOOKS[feature.id].icon}`}>
              <FeatureGlyph icon={feature.icon} className="h-6 w-6" />
            </div>
            <div className="min-w-0">
              <StatusPill status={feature.status} />
              <h3 id="feature-modal-title" className="text-2xl font-extrabold text-pet-ink sm:text-3xl">
                {feature.title}
              </h3>
            </div>
          </div>
          <button
            ref={closeRef}
            type="button"
            onClick={onClose}
            aria-label="Close feature details"
            className="flex h-11 w-11 shrink-0 cursor-pointer items-center justify-center rounded-full border border-pet-line-warm bg-pet-soft text-pet-ink transition-colors hover:bg-pet-ink hover:text-white"
          >
            <Icon name="x" className="h-5 w-5" />
          </button>
        </div>

        <p className="text-sm leading-relaxed text-pet-ink sm:text-base">{feature.overview}</p>

        <div className="space-y-3 rounded-2xl border border-pet-line-soft bg-pet-soft p-4 sm:p-5">
          <p className="font-pet-mono text-xs font-extrabold tracking-wider text-pet-ink-muted uppercase">
            {FEATURES_HEADING.stepsTitle}
          </p>
          <ul className="space-y-2.5">
            {feature.steps.map((s) => (
              <li key={s} className="flex items-start gap-2.5 text-xs text-pet-ink sm:text-sm">
                <span className="mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-pet-green-deep text-white">
                  <Icon name="check" className="h-3 w-3" />
                </span>
                <span className="leading-relaxed">{s}</span>
              </li>
            ))}
          </ul>
        </div>

        {(feature.shopExample || feature.clinicExample) && (
          <div className={`grid gap-3 text-xs sm:text-sm ${both ? "sm:grid-cols-2" : ""}`}>
            {feature.shopExample && (
              <div className="rounded-2xl border border-pet-green-line bg-pet-green-soft/75 p-3.5 font-medium text-pet-ink">
                <span className="font-bold">{FEATURES_HEADING.shopLabel}</span>
                {feature.shopExample}
              </div>
            )}
            {feature.clinicExample && (
              <div className="rounded-2xl border border-pet-gold-line bg-pet-gold-soft/70 p-3.5 font-medium text-pet-ink">
                <span className="font-bold">{FEATURES_HEADING.clinicLabel}</span>
                {feature.clinicExample}
              </div>
            )}
          </div>
        )}

        <p className="text-xs font-medium text-pet-ink-muted">{feature.statusDetail}</p>

        <div className="flex flex-wrap items-center justify-between gap-3 border-t border-pet-line-faint pt-4">
          <div className="flex items-center gap-2">
            {([-1, 1] as const).map((d) => (
              <button
                key={d}
                type="button"
                onClick={() => onStep(d)}
                className="inline-flex min-h-[44px] cursor-pointer items-center gap-1.5 rounded-full border border-pet-line-warm bg-pet-soft px-3.5 text-xs font-bold text-pet-ink hover:bg-pet-line-faint"
              >
                {d < 0 && <Icon name="chevron-left" className="h-3.5 w-3.5" />}
                {d < 0 ? "Previous" : "Next"}
                {d > 0 && <Icon name="chevron-right" className="h-3.5 w-3.5" />}
              </button>
            ))}
          </div>
          <a
            href={live ? tryHref("whatsapp") : "#early-access"}
            onClick={onClose}
            className="inline-flex min-h-[44px] items-center gap-2 rounded-full bg-pet-coral-deep px-5 text-xs font-bold text-white transition-colors hover:bg-pet-coral-dark sm:text-sm"
          >
            {live ? PETS_PILOT.startFree : PETS_PILOT.pilot}
            <Icon name="arrow-right" />
          </a>
        </div>
      </motion.div>
    </motion.div>
  );
}
