"use client";

// useOnboarding derives Setup Guide progress from REAL workspace state — the
// Shopify pattern (ONBOARDING_VIDEO_PLAN.md §2). The user never ticks a box:
// "Add your products" completes when products exist, "Connect your WhatsApp"
// when a bot has a number. Only watch/visit flags live in localStorage (keyed
// by user id), so v1 needs zero backend or schema changes.

import { useCallback, useEffect, useRef, useState } from "react";
import { usePathname } from "next/navigation";
import { api, isWhatsAppConnected, type BotConfig, type Product } from "@/lib/api";
import { useVertical } from "@/components/VerticalProvider";
import { getPetTemplates, getTrialRequest, listPetBills, listPetCustomers } from "@/lib/petApi";
import { deriveOwned } from "@/lib/entitlements";
import { supabase } from "@/lib/supabase";
import { ONBOARDING_STEPS, PET_ONBOARDING_STEPS, stepById, type OnboardingStep, type OnboardingStepId } from "@/lib/onboarding/videos";

type Flag = "welcome-seen" | "visited-test" | "visited-inbox" | "pill-hidden";

function lsKey(uid: string, flag: Flag) {
  return `ss-onb:${uid}:${flag}`;
}

function readFlag(uid: string, flag: Flag): boolean {
  if (typeof window === "undefined" || !uid) return false;
  try {
    return localStorage.getItem(lsKey(uid, flag)) === "1";
  } catch {
    return false;
  }
}

/** True once this user has opened their bot's Test chat (same flag the Setup Guide uses). */
export function hasVisitedTestChat(uid: string): boolean {
  return readFlag(uid, "visited-test");
}

export interface GuideStep extends OnboardingStep {
  done: boolean;
  href: string; // deepLink with {bot} resolved (falls back to /setup pre-bot)
}

// Re-derive progress on navigation, but never hammer the API: at most one
// refetch per REFRESH_MS unless refresh() is called explicitly (panel open).
const REFRESH_MS = 30_000;

/** What the pet checklist reads (null = that call isn't available for this shop). */
type PetFacts = {
  trialRequested: boolean | null;
  receiptSubmitted: boolean | null;
  hasBill: boolean | null;
  askedReminders: boolean | null;
};
const NO_PET_FACTS: PetFacts = { trialRequested: null, receiptSubmitted: null, hasBill: null, askedReminders: null };

/** The pet-shop facts behind the checklist. Tool calls need the admin grant; receipts can
 *  only be submitted once the tools are live. A failed call leaves its step out. The
 *  customer list (up to 200 rows, no smaller page on the API) is read only until the
 *  reminders step is done (`askedBefore`), not on every 30 s refresh after that. */
async function loadPetFacts(granted: boolean, live: boolean, askedBefore: boolean): Promise<PetFacts> {
  const ok = <T,>(p: Promise<T>) => p.catch(() => null);
  const [req, tpl, bills, customers] = await Promise.all([
    granted ? null : ok(getTrialRequest()),
    granted && live ? ok(getPetTemplates()) : null,
    granted ? ok(listPetBills({ limit: 1 })) : null,
    granted && !askedBefore ? ok(listPetCustomers()) : null,
  ]);
  const receipt = tpl?.features.receipt;
  return {
    trialRequested: granted ? null : req?.status === "open",
    receiptSubmitted: tpl ? receipt === "ready" || receipt === "waiting_for_approval" : null,
    hasBill: bills ? bills.length > 0 : null,
    askedReminders: askedBefore || (customers ? customers.some((c) => c.reminders?.status && c.reminders.status !== "not_asked") : null),
  };
}

export function useOnboarding() {
  const pathname = usePathname();
  const { isPet, granted, live, loading: verticalLoading } = useVertical();
  const [pet, setPet] = useState<PetFacts>(NO_PET_FACTS);
  const asked = useRef(false);
  const [uid, setUid] = useState("");
  const [bots, setBots] = useState<BotConfig[]>([]);
  const [products, setProducts] = useState<Product[]>([]);
  // The Setup Guide is a WhatsApp-onboarding flow (set up assistant → connect → inbox),
  // so it only applies to workspaces that own WhatsApp. Default false: the pill is gated
  // on `loaded` anyway, so a WhatsApp user never flashes, and a website/reviews-only user
  // is never pushed through it.
  const [waOwned, setWaOwned] = useState(false);
  const [loaded, setLoaded] = useState(false); // true only after a successful fetch
  const [flags, setFlags] = useState<Record<Flag, boolean>>({
    "welcome-seen": true, // pessimistic until the uid is known — avoids a modal flash
    "visited-test": false,
    "visited-inbox": false,
    "pill-hidden": true, // likewise — no pill flash for users who hid it
  });
  const [welcomeOpen, setWelcomeOpen] = useState(false);
  const lastFetch = useRef(0);

  const setFlag = useCallback(
    (flag: Flag) => {
      if (!uid) return;
      try {
        localStorage.setItem(lsKey(uid, flag), "1");
      } catch {
        /* private mode etc. — the session still works, progress just won't persist */
      }
      setFlags((f) => (f[flag] ? f : { ...f, [flag]: true }));
    },
    [uid],
  );

  useEffect(() => {
    supabase.auth.getSession().then(({ data }) => {
      const id = data.session?.user?.id ?? "";
      setUid(id);
      if (id)
        setFlags({
          "welcome-seen": readFlag(id, "welcome-seen"),
          "visited-test": readFlag(id, "visited-test"),
          "visited-inbox": readFlag(id, "visited-inbox"),
          "pill-hidden": readFlag(id, "pill-hidden"),
        });
    });
  }, []);

  const refresh = useCallback(() => {
    // Pet mode waits for the vertical's grant, which decides which steps exist.
    if (isPet && verticalLoading) return;
    lastFetch.current = Date.now();
    Promise.all([api.listBots(), api.listCatalogue(), api.myProducts(), isPet ? loadPetFacts(granted, live, asked.current) : NO_PET_FACTS])
      .then(([b, p, ent, facts]) => {
        setBots(b ?? []);
        setProducts(p ?? []);
        setWaOwned(deriveOwned(ent.entitlements).has("whatsapp"));
        setPet(facts);
        if (facts.askedReminders) asked.current = true;
        setLoaded(true);
      })
      .catch(() => {
        /* cold start / offline — keep the last known state */
      });
  }, [isPet, verticalLoading, granted, live]);

  useEffect(() => {
    if (uid) refresh();
  }, [uid, refresh]);

  // Visiting a surface IS the completion signal for the two "go look at it"
  // steps — watching the pathname here means zero edits to those pages.
  useEffect(() => {
    if (!uid || !pathname) return;
    if (/^\/bots\/[^/]+\/test/.test(pathname)) setFlag("visited-test");
    if (/^\/bots\/[^/]+\/chats/.test(pathname)) setFlag("visited-inbox");
    if (Date.now() - lastFetch.current > REFRESH_MS) refresh();
  }, [pathname, uid, setFlag, refresh]);

  // Welcome modal: auto-open ONCE, only for a brand-new workspace (no bots, no
  // products — so existing users and the Meta reviewer never see a surprise),
  // and only once the welcome video actually exists.
  useEffect(() => {
    if (!loaded || !uid) return;
    if (!waOwned || isPet) return; // WhatsApp-only flow — don't greet website/reviews-only users or pet shops
    if (flags["welcome-seen"]) return;
    if (bots.length > 0 || products.length > 0) {
      setFlag("welcome-seen"); // existing account — never nag later either
      return;
    }
    // No welcome video uploaded yet → nothing to watch, so the step must not
    // stay permanently incomplete: count it as seen until the video exists.
    if (stepById("dashboard").youtubeId) setWelcomeOpen(true);
    else setFlag("welcome-seen");
  }, [loaded, uid, waOwned, isPet, flags, bots.length, products.length, setFlag]);

  const closeWelcome = useCallback(() => {
    setWelcomeOpen(false);
    setFlag("welcome-seen");
  }, [setFlag]);

  const firstBot = bots.find((b) => b.id)?.id ?? "";
  const done: Partial<Record<OnboardingStepId, boolean>> = {
    dashboard: !!uid && flags["welcome-seen"],
    assistant: bots.length > 0,
    templates: bots.some((b) => (b.templates?.length ?? 0) > 0),
    products: products.length > 0,
    test: flags["visited-test"],
    connect: bots.some((b) => !!b.phone_number_id || !!b.whatsapp_connected),
    inbox: flags["visited-inbox"],
  };

  // Pet mode: the pet-shop checklist, every step from real data. Visiting a page never
  // ticks anything here; a step whose fact can't be read is left out.
  const petDone: Partial<Record<OnboardingStepId, boolean | null>> = {
    pet_trial: pet.trialRequested,
    pet_connect: bots.some((b) => isWhatsAppConnected(b)),
    pet_products: products.length > 0,
    pet_receipt: pet.receiptSubmitted,
    pet_first_bill: pet.hasBill,
    pet_reminders: pet.askedReminders,
  };
  const source = isPet
    ? PET_ONBOARDING_STEPS.filter((s) => petDone[s.id] !== null && petDone[s.id] !== undefined)
    : ONBOARDING_STEPS;

  const steps: GuideStep[] = source.map((s) => ({
    ...s,
    done: !!(isPet ? petDone[s.id] : done[s.id]),
    href: s.deepLink.includes("{bot}")
      ? firstBot
        ? s.deepLink.replace("{bot}", firstBot)
        : "/setup"
      : s.deepLink,
  }));

  const doneCount = steps.filter((s) => s.done).length;

  return {
    steps,
    doneCount,
    total: steps.length,
    allDone: loaded && doneCount === steps.length,
    loaded,
    welcomeOpen,
    closeWelcome,
    refresh,
    // "Hide this guide" — an existing user who doesn't want the pill can turn
    // it off for good; the videos stay available in the Help center. Also hidden
    // for workspaces that don't own WhatsApp (the guide is a WhatsApp flow).
    hidden: flags["pill-hidden"] || (!waOwned && !isPet),
    isPet,
    hideGuide: () => setFlag("pill-hidden"),
  };
}
