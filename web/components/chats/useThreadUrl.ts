"use client";

// The inbox URL: ?needs=1 filters to chats that need a reply (dashboard, Today card),
// ?source= picks a channel (Instagram pillar), ?reply= seeds the reply box once, never
// auto-sent (Daily Brief), ?wa= names the open chat (Leads, bell, push, customer pages). Re-read on every URL change,
// not only on mount: a bell row or a push tap while the owner is already here is a
// same-route soft navigation. Each param is applied only when its value changes, so the
// owner's own filter choice survives the ?wa= history entries opening a chat makes.

import { useEffect, useRef } from "react";
import { useSearchParams } from "next/navigation";

export type ChatSource = "whatsapp" | "web" | "instagram";
const SOURCES: readonly string[] = ["whatsapp", "web", "instagram"];

/** lg and up shows the list and the thread side by side. */
export const isDesktopWidth = () =>
  typeof window !== "undefined" && window.matchMedia("(min-width: 1024px)").matches;

export function useThreadUrl({
  active,
  setActive,
  onNeeds,
  onSource,
  onReply,
  onOpenedElsewhere,
}: {
  active: string | null;
  setActive: (waId: string | null) => void;
  onNeeds: () => void;
  onSource: (s: ChatSource) => void;
  onReply: (text: string) => void;
  /** A link from elsewhere (bell, push, another page) named a chat while this page is open. */
  onOpenedElsewhere: (waId: string, alreadyOpen: boolean) => void;
}) {
  const searchParams = useSearchParams();
  const urlWa = searchParams.get("wa");
  const urlNeeds = searchParams.get("needs");
  const urlSource = searchParams.get("source");
  const urlReply = searchParams.get("reply");

  const replySeeded = useRef(false);
  useEffect(() => {
    if (replySeeded.current) return;
    replySeeded.current = true;
    if (urlReply) onReply(urlReply);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [urlReply]);

  useEffect(() => {
    if (urlNeeds === "1") onNeeds();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [urlNeeds]);

  useEffect(() => {
    if (urlSource && SOURCES.includes(urlSource)) onSource(urlSource as ChatSource);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [urlSource]);

  // The ?wa= value already acted on: our own pushes, pops and closes set it first, so only
  // a navigation from elsewhere opens a chat here.
  const handledWa = useRef<string | null>(null);
  const mounted = useRef(false);
  useEffect(() => {
    const firstRun = !mounted.current;
    mounted.current = true;
    const fresh = urlWa !== handledWa.current;
    handledWa.current = urlWa;
    if (!urlWa || !fresh) return;
    if (firstRun) {
      setActive(urlWa);
      return;
    }
    onOpenedElsewhere(urlWa, urlWa === active);
    // On a phone our back arrow pops this entry like one we pushed ourselves.
    if (!isDesktopWidth() && !window.history.state?.ssThread) {
      window.history.replaceState({ ssThread: true }, "", window.location.href);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [urlWa]);

  // Phone history: back (or forward) re-reads ?wa=.
  useEffect(() => {
    const onPop = () => {
      if (isDesktopWidth()) return;
      const wa = new URLSearchParams(window.location.search).get("wa");
      handledWa.current = wa;
      setActive(wa);
    };
    window.addEventListener("popstate", onPop);
    return () => window.removeEventListener("popstate", onPop);
  }, [setActive]);

  // The URL always names the open chat: a phone pushes it (back returns to the list),
  // desktop replaces it (no history entry), so a later link to another chat is always a
  // URL change. Pass a FRESH state object, never a spread of history.state: Next 16 skips
  // its router sync for a state that already carries its `__NA` marker, and then
  // useSearchParams keeps the old ?wa= (a later link to that chat would change nothing).
  // Next copies its own internals into the fresh object.
  const openThread = (waId: string) => {
    setActive(waId);
    handledWa.current = waId;
    const url = new URL(window.location.href);
    if (url.searchParams.get("wa") === waId) return;
    url.searchParams.set("wa", waId);
    if (isDesktopWidth()) window.history.replaceState({}, "", url.toString());
    else window.history.pushState({ ssThread: true }, "", url.toString());
  };

  const closeThread = () => {
    if (window.history.state?.ssThread) {
      window.history.back();
      return;
    }
    // Opened from a deep link: no entry of ours to pop, so drop ?wa= in place.
    const url = new URL(window.location.href);
    url.searchParams.delete("wa");
    handledWa.current = null;
    window.history.replaceState(null, "", url.toString());
    setActive(null);
  };

  return { openThread, closeThread };
}
