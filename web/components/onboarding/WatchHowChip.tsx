"use client";

import { requestVideo, stepById, type OnboardingStepId } from "@/lib/onboarding/videos";

// WatchHowChip is the one-line contextual entry point to an onboarding video —
// dropped beside an existing header, it opens that step's video in the global
// SetupGuide modal (via the smartseller:watch-video event, so pages stay a
// one-line change). Renders nothing until the step's video has been uploaded.
export default function WatchHowChip({
  step,
  className = "",
}: {
  step: OnboardingStepId;
  className?: string;
}) {
  if (!stepById(step).youtubeId) return null;
  return (
    <button
      type="button"
      onClick={() => requestVideo(step)}
      className={`inline-flex shrink-0 items-center gap-1.5 rounded-full px-3 py-1.5 text-xs font-semibold transition-all hover:opacity-80 ${className}`}
      style={{ backgroundColor: "var(--brand-soft)", color: "var(--brand)" }}
    >
      <PlayIcon />
      Watch how
    </button>
  );
}

function PlayIcon() {
  return (
    <svg className="h-3 w-3" viewBox="0 0 12 12" fill="currentColor" aria-hidden>
      <path d="M3 1.8v8.4c0 .5.55.8.98.55l6.6-4.2a.65.65 0 000-1.1l-6.6-4.2A.65.65 0 003 1.8z" />
    </svg>
  );
}
