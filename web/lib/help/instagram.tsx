// Instagram — help category + articles (DC-S2 overview v1; how-tos gated on IG
// go-live land in Wave 2). The category + article pages automatically render
// <AvailabilityNote pillar="instagram" /> (app/help/ui.tsx), so articles here
// describe what Instagram does without promising connect steps that aren't
// switched on yet. Verified against web/app/instagram/page.tsx. Types + rules:
// lib/help/types.ts; validated at import time by lib/help/validate.ts.

import type { HelpArticle, HelpCategory } from "./types";
import { P, Tip, UL } from "./primitives";

export const category: HelpCategory = {
  slug: "instagram",
  title: "Instagram",
  icon: "📸",
  description: "Auto-replies and comment-to-DM funnels for your Instagram.",
};

export const articles: HelpArticle[] = [
  {
    slug: "instagram-automation-overview",
    category: "instagram",
    title: "What Instagram automation does",
    summary: "SmartSeller answers your DMs and turns post comments into conversations, 24/7.",
    keywords: "instagram automation dm auto reply comment funnel keyword overview followers messages",
    updated: "2026-07-04",
    sections: [
      {
        id: "what-it-does",
        title: "What it does",
        body: (
          <>
            <P>Instagram is where many Indian customers discover small businesses — but DMs pile up and go cold. When your account is connected, SmartSeller bridges that gap for you:</P>
            <UL>
              <li>Every new DM gets an instant, on-brand reply.</li>
              <li>Answers come 24/7, so no enquiry goes unanswered overnight.</li>
              <li>Your Instagram chats land in the same inbox as WhatsApp, so you manage everything in one place.</li>
            </UL>
          </>
        ),
      },
      {
        id: "comment-funnels",
        title: "Comment-to-DM funnels",
        body: (
          <>
            <P>Pick a keyword like <strong>PRICE</strong>. When someone comments it on any of your posts, SmartSeller automatically sends them a DM — your catalogue, a booking link, or whatever you choose. A comment becomes a conversation, hands-free.</P>
          </>
        ),
      },
      {
        id: "getting-connected",
        title: "Getting connected",
        body: (
          <>
            <P>When Instagram is switched on for your account, you&apos;ll link your Instagram Business or Creator account under <strong>Instagram → Connect</strong>. Meta handles the login — SmartSeller never sees your password, and you can disconnect any time.</P>
            <Tip>You can read these guides now — they&apos;ll match exactly what you see when Instagram goes live for you.</Tip>
          </>
        ),
      },
    ],
  },
];
