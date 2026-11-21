"use client";

// Shared rules for the CRM's floating buttons (Setup guide pill + Ask Meera), so they
// never sit on top of page content. Chrome pads <main> by the stack height; the
// buttons themselves get out of the way while the owner scrolls down.

import { useEffect, useState } from "react";

/** Pages whose own composer owns the bottom edge on phones (chat inbox, test chat). */
export function isComposerPage(pathname: string | null | undefined): boolean {
  return /^\/bots\/[^/]+\/(chats|test)/.test(pathname ?? "");
}

/** DOM id of the Setup guide pill — Chrome/Meera read its presence via CSS :has(). */
export const SETUP_PILL_ID = "setup-guide-pill";

/** True while the user is scrolling DOWN (past the first screenful); false on scroll up
 *  or near the top. Listens in the capture phase so it sees window and <main> scrolls. */
export function useHideOnScrollDown(threshold = 8): boolean {
  const [hidden, setHidden] = useState(false);
  useEffect(() => {
    const last = new WeakMap<object, number>();
    const onScroll = (e: Event) => {
      const el = e.target instanceof Element ? e.target : document.scrollingElement;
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
