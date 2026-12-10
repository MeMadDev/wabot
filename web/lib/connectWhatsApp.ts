"use client";

// Where every "Connect WhatsApp" button goes: the bot's Configuration → Connect WhatsApp
// card (one-click Embedded Signup, `#connect` on /bots/[id]/settings). Before the shop has
// a bot, /setup creates one first. One bot lookup per signed-in user, shared by every
// caller; it is dropped when the user changes (sign-out, another account in the tab) and
// after a connect or a new bot (invalidateConnectWhatsApp), so no screen keeps a stale
// "Connect" or another account's bot.
import { useEffect, useState } from "react";
import { api, isWhatsAppConnected, primaryBot } from "./api";
import { SETUP_HREF } from "./config";
import { supabase } from "./supabase";

/** A bot's WhatsApp overview. */
export const botHref = (botId: string) => `/bots/${encodeURIComponent(botId)}`;
/** The Connect WhatsApp card for a bot. */
export const connectHref = (botId: string) => `${botHref(botId)}/settings#connect`;
/** "Connect WhatsApp" for a known bot, or the setup wizard when there is none yet. */
export const connectOrSetupHref = (botId: string | null | undefined) => (botId ? connectHref(botId) : SETUP_HREF);

type Primary = { id: string; connected: boolean } | null;

let cache: { user: string | null; p: Promise<Primary> } | null = null;
let currentUser: string | null | undefined;
const listeners = new Set<() => void>();

/** Forget the cached bot and tell every mounted hook to look again. */
export function invalidateConnectWhatsApp(): void {
  cache = null;
  listeners.forEach((l) => l());
}

let watching = false;
function watchAuth() {
  if (watching || typeof window === "undefined") return;
  watching = true;
  supabase.auth.onAuthStateChange((_e, session) => {
    const user = session?.user?.id ?? null;
    if (currentUser === undefined) {
      // The first event names the session the cached lookup already ran under.
      currentUser = user;
      if (cache) cache.user = user;
      return;
    }
    if (user === currentUser) return;
    currentUser = user;
    invalidateConnectWhatsApp();
  });
}

function primary(): Promise<Primary> {
  watchAuth();
  const user = currentUser ?? null;
  if (cache && cache.user === user) return cache.p;
  const entry = {
    user,
    p: api
      .listBots()
      .then((bots): Primary => {
        const b = primaryBot(bots ?? []);
        return b?.id ? { id: b.id, connected: isWhatsAppConnected(b) } : null;
      })
      .catch(() => {
        if (cache === entry) cache = null; // try again next time
        return null;
      }),
  };
  cache = entry;
  return entry.p;
}

/** The shop's primary bot: { id, connected }, null with no bot, undefined while loading. */
export function usePrimaryBot(): Primary | undefined {
  const [p, setP] = useState<Primary | undefined>(undefined);
  const [version, setVersion] = useState(0);
  useEffect(() => {
    const bump = () => setVersion((v) => v + 1);
    listeners.add(bump);
    return () => {
      listeners.delete(bump);
    };
  }, []);
  useEffect(() => {
    let alive = true;
    primary().then((x) => alive && setP(x));
    return () => {
      alive = false;
    };
  }, [version]);
  return p;
}

/** href for "Connect WhatsApp": the bot's connect card, or /setup when there is no bot yet. */
export function useConnectWhatsAppHref(): string {
  return connectOrSetupHref(usePrimaryBot()?.id);
}

/** The shop's WhatsApp number is connected: true / false, undefined while unknown. */
export function useWhatsAppConnected(): boolean | undefined {
  const p = usePrimaryBot();
  return p === undefined ? undefined : !!p?.connected;
}

/** A link action that may be the "Connect WhatsApp" step (resolved to this shop's card). */
export type LinkAction = { label: string; href: string } | { label: string; connectWhatsApp: true };

/** Resolves a LinkAction to { label, href } for Alert / Link. */
export function useLinkAction(): (a: LinkAction) => { label: string; href: string } {
  const connect = useConnectWhatsAppHref();
  return (a) => ("connectWhatsApp" in a ? { label: a.label, href: connect } : a);
}
