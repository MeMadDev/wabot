"use client";

// Shared rules for the CRM's floating buttons (Setup guide pill + Ask Meera). From lg they
// sit bottom-right on every page (below lg they live in the mobile top bar): Chrome pads
// <main> by the stack height so the end of a page is never under them, a page with a
// bottom-pinned bar lifts them above it (useFloatDock), and they slide away while the owner
// scrolls down.
//
// A full-screen view (chat thread, test chat) marks its root with `<div {...FLOAT_HIDE_PROPS}>`
// (or the bare attribute `data-float-hide`): below lg that hides the bottom tabs and zeroes
// --tabbar-h (globals.css, "Phone bottom tabs").

import { useEffect, useState } from "react";
import { usePathname } from "next/navigation";
import { useVertical } from "@/components/VerticalProvider";
import { PET_BILL } from "./pets";

/** The pet counter bill owns the whole viewport height (its own scroll panes + a send bar
 *  pinned to the bottom), so the shell adds no bottom padding there. Only when the bill
 *  actually renders (`petBill` = pet tools granted; otherwise it is the Early access card). */
export function isFullHeightPage(pathname: string | null | undefined, petBill = false): boolean {
  return petBill && (pathname ?? "") === PET_BILL;
}

/** isFullHeightPage for the current route + vertical (use inside the CRM shell). */
export function useFullHeightPage(): boolean {
  const pathname = usePathname();
  const { granted } = useVertical();
  return isFullHeightPage(pathname, granted);
}

/** CSS variable a page sets (via useFloatDock) to the height of a bar pinned to the bottom
 *  of the viewport — e.g. the counter bill's Send bar. Both floating buttons sit this far
 *  above the bottom-right corner, so they never cover it. 0 when unset. */
export const FLOAT_DOCK_VAR = "--float-dock";

/** Bottom offsets for the floating stack (bottom-right on every page, above any dock). */
export const FLOAT_BOTTOM_CLS = "bottom-[calc(var(--float-dock,0px)_+_var(--tabbar-h,0px)_+_1rem)]";
/** Meera sits above the Setup pill from sm up (both bottom-right). */
export const FLOAT_ABOVE_PILL_CLS = "sm:[body:has(#setup-guide-pill)_&]:bottom-[calc(var(--float-dock,0px)_+_var(--tabbar-h,0px)_+_4.25rem)]";

// Below lg Ask Meera and the Setup guide live in the mobile top bar (MOBILE_APP_UI_SPEC §5.6);
// the bottom edge belongs to the tabs. Pet mode from lg: the two sit side by side as one 44px
// row in the corner.
// (Full class literals: Tailwind only sees classes written out in the source.)
/** Ask Meera in pet mode: lg+ only, the right end of the row, a fixed width. */
export const PET_MEERA_CLS = "max-lg:hidden right-6 w-[8.5rem] justify-center bottom-[calc(var(--float-dock,0px)_+_1.5rem)]";
/** The Setup pill in pet mode: left of Ask Meera from lg (1.5rem + 8.5rem + 0.5rem gap). */
export const PET_PILL_LG_CLS = "lg:right-[10.5rem] lg:bottom-[calc(var(--float-dock,0px)_+_1.5rem)]";
/** Fired by the mobile top bar's Meera button (below lg); MeeraAssistant opens on it. */
export const OPEN_MEERA_EVENT = "meera:open";

/** Publish the height of a bottom-pinned bar (`ref`) as --float-dock while mounted. */
export function useFloatDock(ref: React.RefObject<HTMLElement | null>, enabled = true): void {
  useEffect(() => {
    const el = ref.current;
    if (!el || !enabled) return;
    const root = document.documentElement;
    const set = () => root.style.setProperty(FLOAT_DOCK_VAR, `${el.offsetHeight}px`);
    set();
    const ro = new ResizeObserver(set);
    ro.observe(el);
    return () => {
      ro.disconnect();
      root.style.removeProperty(FLOAT_DOCK_VAR);
    };
  }, [ref, enabled]);
}

/** Set on every floating launcher (Ask Meera, Setup guide pill). */
export const FLOATING_ATTR = "data-floating";
/** Set on a full-screen view's root: below lg the bottom tabs hide while it is mounted. */
export const FLOAT_HIDE_ATTR = "data-float-hide";
/** Spread onto a full-screen view's root element: `<div {...FLOAT_HIDE_PROPS}>`. */
export const FLOAT_HIDE_PROPS = { [FLOAT_HIDE_ATTR]: "" } as const;
/** Spread onto a floating launcher. */
export const FLOATING_PROPS = { [FLOATING_ATTR]: "" } as const;

/** DOM id of the mobile top bar's slot that SetupGuide portals its chip into (below lg). */
export const SETUP_CHIP_SLOT_ID = "setup-guide-chip-slot";

/** DOM id of the Setup guide pill — Chrome/Meera read its presence via CSS :has(). */
export const SETUP_PILL_ID = "setup-guide-pill";

/** True while the user is scrolling DOWN (past the first screenful); false on scroll up
 *  or near the top. Only the page itself counts — the window and the shell's <main> —
 *  never an inner pane, list or modal (capture phase, filtered by target). */
export function useHideOnScrollDown(threshold = 8): boolean {
  const [hidden, setHidden] = useState(false);
  useEffect(() => {
    const last = new WeakMap<object, number>();
    const onScroll = (e: Event) => {
      const el = e.target === document ? document.scrollingElement : e.target instanceof HTMLElement && e.target.tagName === "MAIN" ? e.target : null;
      if (!el) return;
      const y = el.scrollTop;
      const prev = last.get(el) ?? y;
      last.set(el, y);
      if (y < 80) setHidden(false);
      else if (y - prev > threshold) setHidden(true);
      else if (prev - y > threshold) setHidden(false);
    };
    document.addEventListener("scroll", onScroll, { capture: true, passive: true });
    return () => document.removeEventListener("scroll", onScroll, { capture: true });
  }, [threshold]);
  return hidden;
}

/** Classes that slide a floating button out of view while hidden. */
export function floatHideCls(hidden: boolean): string {
  return hidden ? "pointer-events-none translate-y-24 opacity-0" : "translate-y-0 opacity-100";
}
