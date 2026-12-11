"use client";

// iPhone "Add to Home Screen" steps (MOBILE_APP_UI_SPEC §2.4). iPhone push needs the
// Home Screen app, so this sheet is the iPhone's way in.

import ModalSheet from "@/components/ModalSheet";

const glyph = "inline-block h-4 w-4 align-[-2px] mx-0.5";

function ShareGlyph() {
  return (
    <svg className={glyph} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" role="img" aria-label="Share">
      <path d="M12 3v12M8 7l4-4 4 4" />
      <path d="M6 11H5a1 1 0 0 0-1 1v8a1 1 0 0 0 1 1h14a1 1 0 0 0 1-1v-8a1 1 0 0 0-1-1h-1" />
    </svg>
  );
}

function MoreGlyph() {
  return (
    <svg className={glyph} viewBox="0 0 24 24" fill="currentColor" role="img" aria-label="More">
      <circle cx="5" cy="12" r="1.8" />
      <circle cx="12" cy="12" r="1.8" />
      <circle cx="19" cy="12" r="1.8" />
    </svg>
  );
}

const STEPS: React.ReactNode[] = [
  <>
    <strong>Tap Share <ShareGlyph /> in Safari.</strong> On iOS 26, if you don&apos;t see it, tap More <MoreGlyph /> first, then Share.
  </>,
  <>
    <strong>Scroll down and tap &ldquo;Add to Home Screen&rdquo;.</strong>{" "}Not in the list? Scroll to the end, tap &ldquo;Edit Actions&rdquo; and add it.
  </>,
  <>
    <strong>Keep &ldquo;Open as Web App&rdquo; on, then tap Add.</strong>
  </>,
  <>
    <strong>Open SmartSeller from your Home Screen and log in once.</strong> Then turn on notifications there.
  </>,
];

export default function IosStepsSheet({ onDone }: { onDone: () => void }) {
  return (
    <ModalSheet
      title="Add to Home Screen"
      onClose={onDone}
      footer={
        <button type="button" className="btn btn-primary w-full sm:w-auto" onClick={onDone}>
          Done
        </button>
      }
    >
      <ol className="space-y-4">
        {STEPS.map((s, i) => (
          <li key={i} className="flex gap-3">
            <span
              aria-hidden
              className="grid h-7 w-7 shrink-0 place-items-center rounded-full text-sm font-semibold"
              style={{ backgroundColor: "var(--brand-soft)", color: "var(--brand-text)" }}
            >
              {i + 1}
            </span>
            <p className="text-[15px] leading-[22px]" style={{ color: "var(--text-secondary)" }}>
              {s}
            </p>
          </li>
        ))}
      </ol>
    </ModalSheet>
  );
}
