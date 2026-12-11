"use client";

import Modal from "@/components/Modal";
import { youtubeEmbedUrl, type OnboardingStep } from "@/lib/onboarding/videos";

// VideoModal plays one onboarding video (16:9, lazy — the iframe only exists
// while the modal is open, so nothing loads until the user asks for it).
export default function VideoModal({
  step,
  onClose,
}: {
  step: OnboardingStep;
  onClose: () => void;
}) {
  return (
    <Modal onClose={onClose} className="w-full max-w-3xl">
      <div
        className="overflow-hidden rounded-2xl"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      >
        <div className="flex items-center justify-between gap-3 px-4 py-3">
          <p className="min-w-0 truncate text-sm font-bold" style={{ color: "var(--text-primary)" }}>
            {step.title}
          </p>
          <button
            onClick={onClose}
            aria-label="Close video"
            className="-my-1.5 -mr-2 grid h-11 w-11 shrink-0 place-items-center rounded-lg text-lg leading-none transition-colors hover:opacity-70"
            style={{ color: "var(--text-muted)" }}
          >
            ✕
          </button>
        </div>
        <div className="aspect-video w-full bg-black">
          <iframe
            className="h-full w-full"
            src={youtubeEmbedUrl(step.youtubeId)}
            title={step.title}
            allow="autoplay; encrypted-media; picture-in-picture; fullscreen"
            allowFullScreen
          />
        </div>
      </div>
    </Modal>
  );
}
