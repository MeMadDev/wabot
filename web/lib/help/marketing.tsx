// Marketing — help category + articles. Marketing is now the paid-ads pillar
// (Meta Ads · Google Ads · Analytics), coming soon — it is NO LONGER where
// WhatsApp broadcasts live (those moved to WhatsApp → Broadcasts; see the
// "whatsapp-broadcasts" article in whatsapp.tsx). The article slug is kept
// stable (whatsapp-marketing-overview) so existing links don't 404.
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
  description: "Paid ads on Meta and Google to bring more customers in.",
};

export const articles: HelpArticle[] = [
  {
    slug: "whatsapp-marketing-overview",
    category: "marketing",
    title: "What Marketing does",
    summary: "Paid ads on Meta and Google, with one place to see what's working across your channels.",
    keywords: "marketing ads advertising meta facebook instagram google ads analytics campaigns paid reach coming soon overview",
    updated: "2026-07-17",
    sections: [
      {
        id: "what-it-does",
        title: "What it does",
        body: (
          <>
            <P>Marketing brings more customers in with paid advertising. SmartSeller sets up and runs ads across Meta (Facebook &amp; Instagram) and Google, and shows the results in one place — so you can see what&apos;s working without piecing it together yourself. It&apos;s coming soon.</P>
          </>
        ),
      },
      {
        id: "whats-coming",
        title: "What's coming",
        body: (
          <>
            <UL>
              <li><strong>Meta Ads</strong> — Facebook &amp; Instagram campaigns that turn scrollers into customers.</li>
              <li><strong>Google Ads</strong> — show up the moment someone searches for what you sell.</li>
              <li><strong>Analytics</strong> — one dashboard for spend, leads and sales across every channel.</li>
            </UL>
          </>
        ),
      },
      {
        id: "reach-customers-today",
        title: "Reach customers today, for free",
        body: (
          <>
            <P>While Ads is on the way, you can already reach your existing customers for free with <strong>WhatsApp broadcasts</strong> — send an approved template to your opted-in contacts and track delivery. Find it under <strong>WhatsApp → Broadcasts</strong>.</P>
            <Tip>Marketing is rolling out. Check <strong>Subscriptions</strong> to see what&apos;s included for you.</Tip>
          </>
        ),
      },
    ],
    related: ["whatsapp-broadcasts"],
  },
];
