// Marketing — help category + articles (DC-S2 overview v1; how-tos in Wave 2).
// The category + article pages automatically render
// <AvailabilityNote pillar="marketing" /> (app/help/ui.tsx), so this overview
// describes what Marketing does without connect steps. Verified against
// web/app/marketing/page.tsx. Types + rules: lib/help/types.ts; validated at
// import time by lib/help/validate.ts.

import type { HelpArticle, HelpCategory } from "./types";
import { P, Tip, UL } from "./primitives";

export const category: HelpCategory = {
  slug: "marketing",
  title: "Marketing",
  icon: "📣",
  description: "Broadcasts to bring more customers in.",
};

export const articles: HelpArticle[] = [
  {
    slug: "whatsapp-marketing-overview",
    category: "marketing",
    title: "What WhatsApp Marketing does",
    summary: "Reach customers on WhatsApp with approved messages — offers, new arrivals and nudges.",
    keywords: "marketing whatsapp broadcast campaign template contacts opt in audience offers overview",
    updated: "2026-07-04",
    sections: [
      {
        id: "what-it-does",
        title: "What it does",
        body: (
          <>
            <P>Marketing lets you reach past customers on WhatsApp with approved template messages — an offer, a new arrival, or a gentle nudge to come back. It&apos;s the difference between waiting for customers and bringing them in.</P>
          </>
        ),
      },
      {
        id: "how-it-works",
        title: "How it works",
        body: (
          <>
            <UL>
              <li><strong>Build your audience</strong> — import contacts from a CSV or add them by hand, with opt-in consent.</li>
              <li><strong>Create a template</strong> — design a message and submit it to WhatsApp for approval.</li>
              <li><strong>Send a campaign</strong> — pick a template and audience, and send with delivery tracking.</li>
            </UL>
          </>
        ),
      },
      {
        id: "opt-in",
        title: "Why opt-in matters",
        body: (
          <>
            <P>Only opted-in contacts receive marketing messages. That keeps your customers happy and your WhatsApp number healthy — so your messages keep getting delivered.</P>
            <Tip>Marketing rolls out with your plan. Check <strong>Subscriptions</strong> to see what&apos;s included for you.</Tip>
          </>
        ),
      },
    ],
  },
];
