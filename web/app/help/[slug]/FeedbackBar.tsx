"use client";

// "Was this helpful?" bar (DOCS_CENTER_DESIGN_SPEC.md §3.7). Local state only
// — zero backend. "No" opens a prefilled support mailto (every part passes
// through encodeURIComponent; the href is composed at click time so it can
// include the live window.location.href).

import { useState } from "react";
import { SUPPORT_EMAIL } from "@/lib/config";

export function FeedbackBar({ articleTitle }: { articleTitle: string }) {
  const [done, setDone] = useState(false);

  function onNo() {
    const subject = encodeURIComponent(`Docs feedback: ${articleTitle}`);
    const body = encodeURIComponent(
      `Article: ${window.location.href}\n\nWhat was missing or unclear?\n`
    );
    window.location.href = `mailto:${SUPPORT_EMAIL}?subject=${subject}&body=${body}`;
    setDone(true);
  }

  return (
    <div
      className="mt-10 flex flex-wrap items-center gap-3 border-t pt-6"
      style={{ borderColor: "var(--border-soft)" }}
    >
      {done ? (
        <p className="flex items-center gap-2 text-sm" style={{ color: "var(--text-secondary)" }}>
          <svg
            className="h-4 w-4"
            style={{ color: "var(--emerald)" }}
            fill="none"
            viewBox="0 0 24 24"
            stroke="currentColor"
            strokeWidth={2}
            aria-hidden
          >
            <path strokeLinecap="round" strokeLinejoin="round" d="M5 13l4 4L19 7" />
          </svg>
          Thanks for the feedback.
        </p>
      ) : (
        <>
          <span className="text-sm" style={{ color: "var(--text-secondary)" }}>
            Was this helpful?
          </span>
          <div className="flex gap-2">
            <button
              type="button"
              onClick={() => setDone(true)}
              className="flex h-11 sm:h-9 items-center gap-2 rounded-lg px-4 text-sm font-medium transition-colors hover:bg-[var(--bg-hover)]"
              style={{ color: "var(--text-secondary)", border: "1px solid var(--border)" }}
            >
              <svg className="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2} aria-hidden>
                <path
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  d="M14 10h4.764a2 2 0 011.789 2.894l-3.5 7A2 2 0 0115.263 21h-4.017c-.163 0-.326-.02-.485-.06L7 20m7-10V5a2 2 0 00-2-2h-.095c-.5 0-.905.405-.905.905 0 .714-.211 1.412-.608 2.006L7 11v9m7-10h-2M7 20H5a2 2 0 01-2-2v-6a2 2 0 012-2h2.5"
                />
              </svg>
              Yes
            </button>
            <button
              type="button"
              onClick={onNo}
              className="flex h-11 sm:h-9 items-center gap-2 rounded-lg px-4 text-sm font-medium transition-colors hover:bg-[var(--bg-hover)]"
              style={{ color: "var(--text-secondary)", border: "1px solid var(--border)" }}
            >
              <svg className="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2} aria-hidden>
                <path
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  d="M10 14H5.236a2 2 0 01-1.789-2.894l3.5-7A2 2 0 018.737 3h4.017c.163 0 .326.02.485.06L17 4m-7 10v5a2 2 0 002 2h.095c.5 0 .905-.405.905-.905 0-.714.211-1.412.608-2.006L17 13V4m-7 10h2m5-10h2a2 2 0 012 2v6a2 2 0 01-2 2h-2.5"
                />
              </svg>
              No
            </button>
          </div>
        </>
      )}
    </div>
  );
}
