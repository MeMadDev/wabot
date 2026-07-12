// The onboarding video registry — the single place a recorded video plugs into
// the product (ONBOARDING_VIDEO_PLAN.md §1/§3). Each step of the Setup Guide
// maps to one short YouTube video (unlisted, played via youtube-nocookie).
//
// `youtubeId` starts empty: until a step's video is uploaded, its play button
// and "Watch how" chips simply don't render, and the welcome modal doesn't
// auto-open. Filling in an ID lights that step up everywhere — no other change.

export type OnboardingStepId =
  | "dashboard"
  | "assistant"
  | "templates"
  | "products"
  | "test"
  | "connect"
  | "inbox";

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
    blurb: "One catalogue powers WhatsApp and your website.",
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

export function stepById(id: OnboardingStepId): OnboardingStep {
  return ONBOARDING_STEPS.find((s) => s.id === id)!;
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
