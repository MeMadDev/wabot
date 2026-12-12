// The onboarding video registry — the single place a recorded video plugs into
// the product (ONBOARDING_VIDEO_PLAN.md §1/§3). Each step of the Setup Guide
// maps to one short YouTube video (unlisted, played via youtube-nocookie).
//
// `youtubeId` starts empty: until a step's video is uploaded, its play button
// and "Watch how" chips simply don't render, and the welcome modal doesn't
// auto-open. Filling in an ID lights that step up everywhere — no other change.

import { PET_AUTO_HREF } from "@/lib/pets";
import { PET_PLAN_HREF } from "@/lib/products";

export type OnboardingStepId =
  | "dashboard"
  | "assistant"
  | "templates"
  | "products"
  | "test"
  | "connect"
  | "inbox"
  // Pet mode (SmartSeller Pets) — no videos yet
  | "pet_trial"
  | "pet_connect"
  | "pet_products"
  | "pet_receipt"
  | "pet_first_bill"
  | "pet_reminders";

export interface OnboardingStep {
  id: OnboardingStepId;
  title: string;
  blurb: string; // one line under the title in the checklist
  youtubeId: string; // "" = video not recorded yet
  duration: string; // shown next to the play button, e.g. "1:15"
  // Where "Take me there" goes. "{bot}" is replaced with the first bot's id
  // when one exists; steps that need a bot fall back to /setup until then.
  deepLink: string;
}

export const ONBOARDING_STEPS: OnboardingStep[] = [
  {
    id: "dashboard",
    title: "Know your dashboard",
    blurb: "Your control room — customers, orders, and replies at a glance.",
    youtubeId: "",
    duration: "1:15",
    deepLink: "/",
  },
  {
    id: "assistant",
    title: "Create your AI assistant",
    blurb: "It talks to your customers on WhatsApp, 24 hours a day.",
    youtubeId: "",
    duration: "1:30",
    deepLink: "/setup",
  },
  {
    id: "templates",
    title: "Set up instant replies",
    blurb: "Fixed answers for greetings, menus, and price lists.",
    youtubeId: "",
    duration: "1:00",
    deepLink: "/bots/{bot}/settings",
  },
  {
    id: "products",
    title: "Add your products",
    blurb: "Your assistant quotes their exact prices on WhatsApp.",
    youtubeId: "",
    duration: "1:00",
    deepLink: "/products",
  },
  {
    id: "test",
    title: "Test your assistant",
    blurb: "Chat with it privately before customers do.",
    youtubeId: "",
    duration: "0:45",
    deepLink: "/bots/{bot}/test",
  },
  {
    id: "connect",
    title: "Connect your WhatsApp",
    blurb: "Two minutes, and your assistant goes live.",
    youtubeId: "",
    duration: "1:00",
    deepLink: "/bots/{bot}/settings",
  },
  {
    id: "inbox",
    title: "Master your inbox",
    blurb: "Every conversation in one place — jump in anytime.",
    youtubeId: "",
    duration: "1:00",
    deepLink: "/bots/{bot}/chats",
  },
];

/** The pet-shop checklist (pet mode). Every step is derived from real data in
 *  useOnboarding; a step the shop can't take yet is left out, never shown as done. */
export const PET_ONBOARDING_STEPS: OnboardingStep[] = [
  {
    id: "pet_trial",
    title: "Request your free trial",
    blurb: "Counter bills on WhatsApp, pet profiles and replies. We switch it on for you.",
    youtubeId: "",
    duration: "",
    deepLink: PET_PLAN_HREF,
  },
  {
    id: "pet_connect",
    title: "Connect your WhatsApp",
    blurb: "One tap with Meta. Receipts and replies go from your shop's own number.",
    youtubeId: "",
    duration: "",
    deepLink: "/bots/{bot}/settings#connect",
  },
  {
    id: "pet_products",
    title: "Add your products",
    blurb: "Bills and WhatsApp replies use these exact prices.",
    youtubeId: "",
    duration: "",
    deepLink: "/products",
  },
  {
    id: "pet_receipt",
    title: "Submit the receipt message for approval",
    blurb: "WhatsApp checks it once. Then every bill sends a receipt.",
    youtubeId: "",
    duration: "",
    deepLink: PET_AUTO_HREF,
  },
  {
    id: "pet_first_bill",
    title: "Make your first bill",
    blurb: "Phone number, items, Send. The customer gets it on WhatsApp.",
    youtubeId: "",
    duration: "",
    deepLink: "/pet/bill",
  },
  {
    id: "pet_reminders",
    title: "Ask a customer about reminders",
    blurb: "Note a yes at the counter or ask on WhatsApp. Reminders go only to customers who said yes.",
    youtubeId: "",
    duration: "",
    deepLink: "/pet/customers",
  },
];

export function stepById(id: OnboardingStepId): OnboardingStep {
  return [...ONBOARDING_STEPS, ...PET_ONBOARDING_STEPS].find((s) => s.id === id)!;
}

// Anywhere in the CRM can request a video by step id (the PaywallModal event
// pattern) — SetupGuide owns the single modal and listens for this.
export const WATCH_VIDEO_EVENT = "smartseller:watch-video";

export function requestVideo(id: OnboardingStepId) {
  if (typeof window === "undefined") return;
  window.dispatchEvent(new CustomEvent(WATCH_VIDEO_EVENT, { detail: { id } }));
}

// autoplay only when the iframe mounts from an explicit user tap; the welcome
// modal auto-opens without a gesture, so it must let the user press play.
export function youtubeEmbedUrl(youtubeId: string, autoplay = true): string {
  return `https://www.youtube-nocookie.com/embed/${youtubeId}?rel=0&modestbranding=1&autoplay=${autoplay ? 1 : 0}`;
}
