"use client";

import { useEffect, useRef, useState } from "react";
import { api, type CssNote } from "@/lib/api";

// useCssPreview — the debounced bridge between the raw custom-CSS box and the ONE server
// sanitizer (WEBSITE_V4 S10 §4). It NEVER sanitizes on the client (a JS mirror would drift
// from the Go cage and then the "we adjusted N things" surface would lie about what ships).
// Instead: raw CSS → POST /api/website/css/preview → {sanitized, notes, bytes, limit}.
//
//   • `sanitized` drives BOTH the centre preview (substituted into a preview-only config)
//     and the adjustments card — so what the owner sees == what publishes (the honesty axiom).
//   • Debounced ~500ms; the empty→non-empty edge (load / first char) fires immediately so a
//     saved store's CSS never flashes empty. In-flight calls abort on the next keystroke.
//   • Graceful degradation: on network/HTTP failure we KEEP the last-good sanitized (NEVER
//     the raw, unsanitized string) and expose `status:"error"` + `retry()`. Save/publish
//     re-sanitize server-side regardless, so nothing unsafe can ship even if this never lands.

const DEBOUNCE_MS = 500;
// Fallback until the endpoint tells us its real cap (cage maxCustomCSSBytes = 50 KiB).
export const DEFAULT_CSS_LIMIT = 50 * 1024;

export type CssPreviewStatus = "idle" | "checking" | "ok" | "error";

export interface CssPreviewState {
  sanitized: string; // last-good server-sanitized CSS (drives the preview + the <style>)
  notes: CssNote[]; // the adjustments the cage made (honesty surface)
  limit: number; // byte cap from the endpoint (falls back to DEFAULT_CSS_LIMIT)
  status: CssPreviewStatus; // idle | checking | ok | error (error = network/offline, last-good held)
  // error — the endpoint's HARD-reject message (200 + sanitized:"") when a structural cap
  // is exceeded (too many rules / nesting too deep). Distinct from status:"error" (offline):
  // here the call SUCCEEDED and told us nothing applies, so the panel warns + withholds
  // "Applied ✓". null on every normal (possibly-adjusted) result.
  error: string | null;
  retry: () => void; // re-run the last request (the lint-error / offline state)
}

// byteLen — UTF-8 byte length of the RAW input (the unit the cage's size cap enforces).
// This is a client-only hook/helper, so TextEncoder is always present; the .length branch
// is a defensive SSR fallback (ASCII-accurate) only.
export function byteLen(s: string): number {
  if (typeof TextEncoder !== "undefined") return new TextEncoder().encode(s).length;
  return s.length;
}

export function useCssPreview(raw: string): CssPreviewState {
  const [sanitized, setSanitized] = useState("");
  const [notes, setNotes] = useState<CssNote[]>([]);
  const [limit, setLimit] = useState(DEFAULT_CSS_LIMIT);
  const [status, setStatus] = useState<CssPreviewStatus>("idle");
  const [error, setError] = useState<string | null>(null); // hard-reject message (200 + error)

  const lastGoodRef = useRef(""); // never lost on error → the preview never falls back to raw
  const prevEmptyRef = useRef(true); // was the previous raw empty? (leading-edge fire)
  const abortRef = useRef<AbortController | null>(null);
  const nonceRef = useRef(0); // ignore responses from superseded calls

  const run = (css: string) => {
    const myNonce = ++nonceRef.current;
    abortRef.current?.abort();
    const ctrl = new AbortController();
    abortRef.current = ctrl;
    setStatus("checking");
    api
      .cssPreview(css, ctrl.signal)
      .then((res) => {
        if (ctrl.signal.aborted || myNonce !== nonceRef.current) return;
        lastGoodRef.current = res.sanitized;
        setSanitized(res.sanitized);
        setNotes(res.notes ?? []);
        setLimit(res.limit || DEFAULT_CSS_LIMIT);
        // A hard reject (structural cap) returns 200 with `error` set + sanitized:"" — the
        // call SUCCEEDED, so surface the message (the panel withholds "Applied ✓"). null on
        // the normal path clears any prior reject.
        setError(res.error ?? null);
        setStatus("ok");
      })
      .catch((err) => {
        if (ctrl.signal.aborted || myNonce !== nonceRef.current) return;
        if (err instanceof Error && err.name === "AbortError") return;
        // Network/HTTP failure ≠ a hard reject: keep last-good (never show raw), clear any
        // stale reject message, and offer Retry. Save re-sanitizes server-side regardless.
        setError(null);
        setStatus("error");
      });
  };

  useEffect(() => {
    const trimmed = raw.trim();
    if (trimmed === "") {
      // Empty ⇒ feature off. Invalidate any in-flight call and clear everything (no fetch).
      nonceRef.current++;
      abortRef.current?.abort();
      lastGoodRef.current = "";
      setSanitized("");
      setNotes([]);
      setError(null);
      setStatus("idle");
      prevEmptyRef.current = true;
      return;
    }
    const leading = prevEmptyRef.current; // fire NOW on load / first char (no empty flash)
    prevEmptyRef.current = false;
    if (leading) {
      run(raw);
      return;
    }
    setStatus("checking");
    const id = setTimeout(() => run(raw), DEBOUNCE_MS);
    return () => clearTimeout(id);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [raw]);

  // Abort any in-flight request on unmount.
  useEffect(() => () => abortRef.current?.abort(), []);

  const retry = () => {
    if (raw.trim()) run(raw);
  };

  return { sanitized, notes, limit, status, error, retry };
}
