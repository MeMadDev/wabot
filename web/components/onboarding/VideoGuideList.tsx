"use client";

import { ONBOARDING_STEPS, requestVideo } from "@/lib/onboarding/videos";

// VideoGuideList is the Help-center playlist: every onboarding video, playable
// in place (via the global SetupGuide modal). Steps without an uploaded video
// are omitted; until any exist, an honest placeholder shows instead.
export default function VideoGuideList() {
  const available = ONBOARDING_STEPS.filter((s) => s.youtubeId);
  if (available.length === 0) {
    return (
      <p className="rounded-xl px-4 py-3 text-sm" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-muted)" }}>
        Video walkthroughs are being recorded — check back soon.
      </p>
    );
  }
  return (
    <div className="overflow-hidden rounded-xl" style={{ border: "1px solid var(--border)" }}>
      {available.map((s, i) => (
        <button
          key={s.id}
          type="button"
          onClick={() => requestVideo(s.id)}
          className="flex w-full items-center gap-3 px-4 py-3 text-left transition-colors hover:opacity-80"
          style={{ borderTop: i > 0 ? "1px solid var(--border)" : "none", backgroundColor: "var(--bg-card)" }}
        >
          <span className="grid h-8 w-8 shrink-0 place-items-center rounded-full" style={{ backgroundColor: "var(--brand-soft)", color: "var(--brand)" }}>
            <svg className="h-3 w-3" viewBox="0 0 12 12" fill="currentColor" aria-hidden>
              <path d="M3 1.8v8.4c0 .5.55.8.98.55l6.6-4.2a.65.65 0 000-1.1l-6.6-4.2A.65.65 0 003 1.8z" />
            </svg>
          </span>
          <span className="min-w-0 flex-1">
            <span className="block text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{s.title}</span>
            <span className="block truncate text-xs" style={{ color: "var(--text-muted)" }}>{s.blurb}</span>
          </span>
          <span className="shrink-0 text-xs tabular-nums" style={{ color: "var(--text-muted)" }}>{s.duration}</span>
        </button>
      ))}
    </div>
  );
}
