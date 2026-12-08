"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import type { StageClip } from "./CompanionKittenStage";

export type WalkPhase =
  | "peeking"
  | "tucking"
  | "walking_left"
  | "sitting_down"
  | "sitting_idle"
  | "standing_up"
  | "walking_right";

/**
 * The shared "tap a pet → kitten walks over, sits beside the puppy, walks back"
 * state machine used by the hero ledge and the desktop gutter companions.
 */
export function useKittenWalk({
  walkSec,
  returnSec,
  tuckMs,
  sitMs,
}: {
  walkSec: number;
  returnSec: number;
  tuckMs: number;
  sitMs: number;
}) {
  const [phase, setPhase] = useState<WalkPhase>("peeking");
  const [tapTick, setTapTick] = useState(0);
  const [hearts, setHearts] = useState(0);
  // Transitions read the ref (always current, even inside timers) and then set state.
  const phaseRef = useRef<WalkPhase>("peeking");
  const timers = useRef<number[]>([]);

  const go = useCallback((next: WalkPhase) => {
    phaseRef.current = next;
    setPhase(next);
  }, []);
  const clear = useCallback(() => {
    timers.current.forEach((t) => window.clearTimeout(t));
    timers.current = [];
  }, []);
  const later = useCallback((fn: () => void, ms: number) => {
    timers.current.push(window.setTimeout(fn, ms));
  }, []);
  useEffect(() => clear, [clear]);

  const settleSit = useCallback(() => {
    if (phaseRef.current !== "sitting_down") return;
    go("sitting_idle");
    setHearts((c) => c + 1);
  }, [go]);

  const walkBack = useCallback(() => {
    if (phaseRef.current !== "standing_up") return;
    go("walking_right");
    later(() => go("peeking"), Math.round(returnSec * 1000));
  }, [go, later, returnSec]);

  const onSitDownSettled = useCallback(() => {
    clear();
    settleSit();
  }, [clear, settleSit]);

  const toggle = useCallback(() => {
    const cur = phaseRef.current;
    if (cur !== "peeking" && cur !== "sitting_idle") return;
    setTapTick((n) => n + 1);
    clear();
    if (cur === "peeking") {
      go("tucking");
      later(() => go("walking_left"), tuckMs);
      later(() => {
        go("sitting_down");
        later(settleSit, sitMs);
      }, tuckMs + Math.round(walkSec * 1000));
    } else {
      go("standing_up");
      later(walkBack, 720);
    }
  }, [clear, go, later, settleSit, sitMs, tuckMs, walkBack, walkSec]);

  const stageActive = phase !== "peeking" && phase !== "tucking";
  const stageClip: StageClip =
    phase === "sitting_down"
      ? "sitDown"
      : phase === "sitting_idle"
        ? "sitIdle"
        : phase === "standing_up"
          ? "standUp"
          : "walk";

  return {
    phase,
    tapTick,
    hearts,
    toggle,
    stageActive,
    stageClip,
    showPeekKitten: !stageActive,
    onSitDownSettled,
    onStandUpSettled: walkBack,
  };
}
