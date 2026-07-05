"use client";

import { useCallback, useRef, useState } from "react";
import type { WebsiteConfig } from "@/lib/api";

// useEditorHistory — the editor's undo/redo stack (WEBSITE_V4_S5 Part 3). The hook
// OWNS the working config: the page routes every edit through `update()`, and reads
// `config` back. Model = past[] / present / future[]:
//   • update(next, key?)  push present→past (≤DEPTH, drop oldest), set present, clear future
//   • undo()              present→future, last-past→present
//   • redo()              present→past, first-future→present
//   • reset(cfg)          new baseline (clears past + future) — for load/discard/restore
//
// COALESCING: `update(next, coalesceKey)` with the SAME key within COALESCE_MS replaces
// `present` WITHOUT a new past entry, so a burst of text keystrokes is ONE undo step.
// Structural edits (add/remove/reorder/toggle/scheme) pass NO key → always discrete.
//
// The stack is IN-MEMORY only and is NEVER cleared by save/publish/autosave — undo
// survives saves (durable recovery = the separate Version history). It does not survive
// a full reload (acceptable).
//
// StrictMode-safe: all ref/time reads happen in the event handler (which runs once),
// never inside a setState updater (which React double-invokes in dev). We keep a ref
// mirror of the stack so rapid successive calls read the latest committed value.

const DEPTH = 50;
const COALESCE_MS = 700;

interface Stack {
  past: WebsiteConfig[];
  present: WebsiteConfig | null;
  future: WebsiteConfig[];
}

export interface EditorHistory {
  config: WebsiteConfig | null;
  update: (next: WebsiteConfig, coalesceKey?: string) => void;
  reset: (cfg: WebsiteConfig) => void;
  undo: () => void;
  redo: () => void;
  canUndo: boolean;
  canRedo: boolean;
}

export function useEditorHistory(initial: WebsiteConfig | null, onChange?: () => void): EditorHistory {
  const [stack, setStack] = useState<Stack>({ past: [], present: initial, future: [] });
  const stackRef = useRef(stack);
  stackRef.current = stack; // mirror every render so handlers read the latest

  const coalesce = useRef<{ key: string; at: number } | null>(null);
  const onChangeRef = useRef(onChange);
  onChangeRef.current = onChange;

  const commit = (next: Stack) => {
    stackRef.current = next; // keep the mirror in sync immediately
    setStack(next);
  };

  const update = useCallback((next: WebsiteConfig, coalesceKey?: string) => {
    const s = stackRef.current;
    const now = Date.now();
    const co = coalesce.current;
    const canCoalesce = coalesceKey != null && co != null && co.key === coalesceKey && now - co.at < COALESCE_MS;
    coalesce.current = coalesceKey != null ? { key: coalesceKey, at: now } : null;

    if (canCoalesce) {
      commit({ past: s.past, present: next, future: [] });
    } else {
      const past = s.present != null ? [...s.past, s.present] : s.past;
      const trimmed = past.length > DEPTH ? past.slice(past.length - DEPTH) : past;
      commit({ past: trimmed, present: next, future: [] });
    }
    onChangeRef.current?.();
  }, []);

  const undo = useCallback(() => {
    coalesce.current = null;
    const s = stackRef.current;
    if (s.past.length === 0 || s.present == null) return;
    const prev = s.past[s.past.length - 1];
    commit({ past: s.past.slice(0, -1), present: prev, future: [s.present, ...s.future] });
    onChangeRef.current?.();
  }, []);

  const redo = useCallback(() => {
    coalesce.current = null;
    const s = stackRef.current;
    if (s.future.length === 0 || s.present == null) return;
    const next = s.future[0];
    commit({ past: [...s.past, s.present], present: next, future: s.future.slice(1) });
    onChangeRef.current?.();
  }, []);

  const reset = useCallback((cfg: WebsiteConfig) => {
    coalesce.current = null;
    commit({ past: [], present: cfg, future: [] });
  }, []);

  return {
    config: stack.present,
    update,
    reset,
    undo,
    redo,
    canUndo: stack.past.length > 0,
    canRedo: stack.future.length > 0,
  };
}
