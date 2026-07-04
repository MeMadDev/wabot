// Troubleshooting — help category + articles. To add an article, append one
// object to `articles` (curated order = list/prev-next order). Types + rules:
// lib/help/types.ts; validated at import time by lib/help/validate.ts.

import { ROOT_DOMAIN } from "@/lib/config";
import type { HelpArticle, HelpCategory } from "./types";
import { Code, H, P, Tip, UL } from "./primitives";

export const category: HelpCategory = {
  slug: "troubleshooting",
  title: "Troubleshooting",
  icon: "🛠",
  description: "Fixes for the most common issues.",
};

export const articles: HelpArticle[] = [
  {
    slug: "bot-not-replying",
    category: "troubleshooting",
    title: "My bot isn't replying on WhatsApp",
    summary: "The checklist for messages that don't get a reply.",
    keywords: "no reply not working whatsapp messages not delivered down silent",
    updated: "2026-07-04",
    body: (
      <>
        <P>Run through this checklist:</P>
        <UL>
          <li>The bot is set to <strong>Active</strong> (not disabled).</li>
          <li>The bot shows <strong>Token connected ✓</strong>. If you connected in one click, the number and token are already set for you.</li>
          <li>If you connected manually: the <strong>Phone number ID</strong> matches the number in Meta, and a valid <strong>access token</strong> is saved.</li>
          <li>The Meta app is in <strong>Live</strong> mode (not Development).</li>
          <li>The webhook is subscribed to <strong>messages</strong>.</li>
        </UL>
        <P>If all of those look right and it still doesn&apos;t reply, try a message in <strong>Test Chat</strong> — if that works, the issue is with the WhatsApp/Meta connection rather than the bot itself.</P>
      </>
    ),
  },
  {
    slug: "website-changes-not-showing",
    category: "troubleshooting",
    title: "My website changes aren't showing",
    summary: "Why edits in the editor don't appear on your live store — until you publish.",
    keywords: "website changes not showing saved published publish editor live update stale cache",
    updated: "2026-07-04",
    body: (
      <>
        <P>Your store has two versions: the <strong>editor</strong> (what you&apos;re working on) and the <strong>live store</strong> (what customers see). Edits are saved as you go, but they only reach customers when you <strong>publish</strong>.</P>
        <H>The fix</H>
        <UL>
          <li>Open <strong>Website → Design / Editor</strong> and press <strong>Publish</strong> to push your latest changes live.</li>
          <li>Still looking the same? Refresh the live page, or open it in a private window — your browser may be showing an older copy.</li>
          <li>Make sure you&apos;re checking your published store address (<Code>yourshop.{ROOT_DOMAIN}</Code>), not the editor preview.</li>
        </UL>
        <Tip>The live preview beside the editor always shows your newest edits — handy for checking before you publish.</Tip>
      </>
    ),
    related: ["customise-your-storefront", "publish-and-your-store-address"],
  },
  {
    slug: "cant-go-live-paywall",
    category: "troubleshooting",
    title: "I can't go live / it's asking me to pay",
    summary: "Publishing or connecting shows a paywall because that channel isn't switched on yet.",
    keywords: "cant go live paywall pay publish connect blocked locked activate subscription entitlement",
    updated: "2026-07-04",
    body: (
      <>
        <P>Setting up is always free, but going live — publishing your website, connecting your WhatsApp number, or switching on your review QR — needs that channel <strong>switched on</strong>. If you see a payment prompt, it just means the channel isn&apos;t active yet.</P>
        <H>The fix</H>
        <UL>
          <li>Open <strong>Subscriptions</strong> and activate the channel you&apos;re trying to use (or take All-Access for everything).</li>
          <li>Already paid? Give it a moment and refresh — a locked channel unlocks as soon as payment succeeds.</li>
          <li>A channel marked <strong>Renewal due</strong> has lapsed — renew it from Subscriptions to bring it back.</li>
        </UL>
        <Tip>Not sure what you&apos;re paying for? See <em>Products &amp; pricing</em> and <em>Going live &amp; the paywall</em> in Billing.</Tip>
      </>
    ),
    related: ["going-live-and-the-paywall", "products-and-pricing", "buy-renew-and-lapses"],
  },
  {
    slug: "wrong-or-old-answers",
    category: "troubleshooting",
    title: "The bot gives wrong or old answers",
    summary: "How to correct the bot's behaviour.",
    keywords: "wrong incorrect outdated old answer hallucination fix tune prompt",
    updated: "2026-07-04",
    body: (
      <>
        <P>The bot&apos;s answers come from two places you control:</P>
        <UL>
          <li>The <strong>behaviour prompt</strong> — how it talks and what it does.</li>
          <li>Your <strong>templates</strong> — the fixed replies matched before the bot writes anything.</li>
        </UL>
        <P>Refine both in <strong>WhatsApp → AI Prompt &amp; Templates</strong>, press <strong>Save changes</strong>, then confirm the new behaviour in <strong>Test Chat</strong> before customers see it. If the bot quoted a wrong price, fix it in <strong>Products</strong> — the bot always uses the catalogue.</P>
      </>
    ),
  },
  {
    slug: "image-didnt-send",
    category: "troubleshooting",
    title: "An image didn't send",
    summary: "Why a product image may arrive as text instead.",
    keywords: "image photo not delivered failed broken url catalogue picture",
    updated: "2026-07-04",
    body: (
      <>
        <P>Hover the ⚠ on the message for the exact reason. The bot only sends <strong>real catalogue images</strong> — it never invents image links.</P>
        <P>If a particular image can&apos;t be fetched (for example a broken or blocked URL), the bot sends a <strong>text card</strong> with the product details instead, so the customer still gets the information.</P>
        <Tip>Make sure each product in your catalogue has a working image URL.</Tip>
      </>
    ),
  },
  {
    slug: "first-message-slow",
    category: "troubleshooting",
    title: "The first message is slow",
    summary: "Why the very first reply after idle can lag.",
    keywords: "slow delay first message cold start latency wait timeout",
    updated: "2026-07-04",
    body: (
      <>
        <P>After a period of inactivity our server goes to sleep to save resources, and the first request <strong>cold-starts</strong> it, which can take around 30–60 seconds.</P>
        <P>WhatsApp automatically retries during this time, so the reply still arrives — and we de-duplicate the retries, so the customer won&apos;t get repeated answers. Follow-up messages are fast.</P>
      </>
    ),
  },
];
