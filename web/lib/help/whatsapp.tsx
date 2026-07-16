// WhatsApp AI — help category + articles. To add an article, append one
// object to `articles` (curated order = list/prev-next order). Types + rules:
// lib/help/types.ts; validated at import time by lib/help/validate.ts.
// Note: share-link-and-widget moved here from the dissolved "account"
// category (DOCS_CENTER_PLAN.md IA) — slug + content unchanged.

import { WEBHOOK_URL } from "@/lib/config";
import type { HelpArticle, HelpCategory } from "./types";
import { Code, OL, P, Step, Steps, Tip, UL } from "./primitives";

export const category: HelpCategory = {
  slug: "whatsapp",
  title: "WhatsApp AI",
  icon: "💬",
  description: "Create, test and connect your WhatsApp assistant.",
};

export const articles: HelpArticle[] = [
  {
    slug: "create-your-whatsapp-bot",
    category: "whatsapp",
    title: "Create your WhatsApp bot",
    summary: "Generate a bot from a link, or build it manually.",
    keywords: "new bot setup create generate link manual prompt",
    updated: "2026-07-04",
    body: (
      <>
        <P>Under <strong>WhatsApp</strong>, click <strong>Set up your bot</strong>. Two ways to build:</P>
        <UL>
          <li><strong>Generate from a link (recommended)</strong> — paste your website/shop URL. SmartSeller reads it and drafts the bot name, behaviour prompt, quick-reply templates and products. Works for both shops and service businesses.</li>
          <li><strong>Manual</strong> — write the bot name, prompt and templates yourself.</li>
        </UL>
        <Tip>You don&apos;t need a WhatsApp number to create a bot — leave it blank and try it in Test Chat first.</Tip>
      </>
    ),
  },
  {
    slug: "test-your-bot",
    category: "whatsapp",
    title: "Try your bot in Test Chat",
    summary: "Chat with your bot using the real engine — nothing is sent.",
    keywords: "test chat preview try simulate try before live",
    updated: "2026-07-04",
    body: (
      <>
        <P>Open the <strong>Test Chat</strong> tab and message your bot like a customer. It runs the <strong>real engine</strong> — templates, replies and product recommendations — so what you see is what customers get.</P>
        <UL>
          <li>Tap buttons and list options exactly as a customer would on WhatsApp.</li>
          <li>Nothing is sent to WhatsApp and nothing is saved.</li>
        </UL>
        <P>Refine your prompt and products, then test again until you&apos;re happy.</P>
      </>
    ),
  },
  {
    slug: "connect-whatsapp",
    category: "whatsapp",
    title: "Connect your WhatsApp number",
    summary: "Go live on your own number — in one click, or by pasting your Meta details.",
    keywords: "connect whatsapp meta phone number id access token webhook live embedded signup one click",
    updated: "2026-07-04",
    sections: [
      {
        id: "before-you-start",
        title: "Before you start",
        body: (
          <>
            <P>Each bot answers exactly <strong>one</strong> WhatsApp number. You connect it from <strong>WhatsApp → Configuration</strong>, in the <strong>Connect WhatsApp</strong> section. Until it&apos;s connected you&apos;ll see a <strong>No token</strong> badge — that&apos;s fine, keep using Test Chat freely.</P>
            <Tip>You don&apos;t need to connect anything to test your bot. Only connect when you&apos;re ready for real customers.</Tip>
          </>
        ),
      },
      {
        id: "one-click",
        title: "Connect in one click",
        body: (
          <>
            <P>The easiest way is the green <strong>Connect with WhatsApp</strong> button. It opens a secure Meta window that walks you through everything:</P>
            <Steps>
              <Step title="Tap Connect with WhatsApp">A Meta window opens. Keep the SmartSeller tab open behind it.</Step>
              <Step title="Follow Meta&apos;s steps">Pick your business and number, verify the one-time code, and set your PIN — Meta handles it all.</Step>
              <Step title="Done">The window closes and your number goes live. There are no IDs or tokens to copy — SmartSeller stores everything securely for you.</Step>
            </Steps>
            <P>If you don&apos;t see this button, one-click connect isn&apos;t switched on for your account yet — use the manual steps below.</P>
          </>
        ),
      },
      {
        id: "manually",
        title: "Connect manually",
        body: (
          <>
            <P>Prefer to do it yourself? In the same <strong>Connect WhatsApp</strong> section, under <strong>Or connect manually</strong>:</P>
            <OL>
              <li>Paste the <strong>Phone number ID</strong> (from Meta for Developers → your app → WhatsApp → API Setup).</li>
              <li>Paste the <strong>access token</strong>. It&apos;s stored encrypted and never shown back — once saved the badge reads &ldquo;Token connected ✓&rdquo;.</li>
              <li>In Meta: set the webhook URL to <Code>{WEBHOOK_URL}</Code>, subscribe to <strong>messages</strong>, and put the app in <strong>Live</strong> mode.</li>
            </OL>
          </>
        ),
      },
      {
        id: "one-number-one-bot",
        title: "One number, one bot",
        body: (
          <>
            <P>A WhatsApp number can only be linked to one bot at a time. To move a number to another bot, set it on the new bot and clear it on the old one.</P>
            <P>If your bot connects but doesn&apos;t reply, work through <em>My bot isn&apos;t replying on WhatsApp</em> in Troubleshooting.</P>
          </>
        ),
      },
    ],
  },
  {
    slug: "prompt-and-templates",
    category: "whatsapp",
    title: "AI prompt & templates",
    summary: "Shape how your bot talks and add instant canned replies.",
    keywords: "prompt behaviour templates greeting menu pricing tone language",
    updated: "2026-07-04",
    body: (
      <>
        <P>In <strong>WhatsApp → Configuration</strong> you control how your bot behaves:</P>
        <UL>
          <li><strong>Behaviour prompt</strong> — describe how the bot should talk and what it should do (tone, language, taking orders, when to hand over to a human). Think of it like training a new staff member.</li>
          <li><strong>Templates</strong> — instant, fixed replies matched <em>before</em> the bot writes anything, perfect for greetings, menus and pricing. Each template has a short description SmartSeller uses to pick the right one.</li>
        </UL>
        <P>Click <strong>Save changes</strong> — edits go live immediately, no restart needed. Try them in <strong>Test Chat</strong> first.</P>
      </>
    ),
  },
  {
    slug: "the-smart-inbox",
    category: "whatsapp",
    title: "The smart inbox",
    summary: "Read chats, see delivery status, and reply in one tap.",
    keywords: "inbox conversations chats reply ticks delivery read failed quick replies",
    updated: "2026-07-04",
    body: (
      <>
        <P>The <strong>WhatsApp → Conversations</strong> tab shows every chat. Pick a contact to read the thread.</P>
        <UL>
          <li><strong>Delivery ticks</strong> — ✓ sent · ✓✓ delivered · blue ✓✓ read · ⚠ failed (hover the ⚠ for the reason).</li>
          <li><strong>● needs reply</strong> badge — the chat was flagged for a human. Use the <strong>Needs reply</strong> filter to show just these, or watch the dashboard&apos;s Needs Reply count.</li>
          <li><strong>⚡ Quick replies</strong> — insert a canned template in one tap.</li>
          <li><strong>🛍 Products</strong> — insert a product name, price and link in one tap.</li>
        </UL>
        <P>Type in the reply box and <strong>Send</strong> to reply as the business.</P>
      </>
    ),
  },
  {
    slug: "whatsapp-broadcasts",
    category: "whatsapp",
    title: "Send a WhatsApp broadcast",
    summary: "Reach past customers with an approved template — build an audience, get it approved, and send.",
    keywords: "broadcast broadcasts campaign template approval audience opt in contacts customers offers reach send bulk marketing",
    updated: "2026-07-17",
    sections: [
      {
        id: "what-broadcasts-do",
        title: "What broadcasts do",
        body: (
          <>
            <P>Broadcasts let you reach past customers on WhatsApp with approved template messages — an offer, a new arrival, or a nudge to come back. You&apos;ll find them under <strong>WhatsApp → Broadcasts</strong>, with two tabs: <strong>Campaigns</strong> and <strong>Templates</strong>.</P>
          </>
        ),
      },
      {
        id: "how-it-works",
        title: "How it works",
        body: (
          <>
            <Steps>
              <Step title="Build your audience">Your opted-in <strong>Customers</strong> are your audience. Import contacts from a CSV or add them by hand, each with opt-in consent.</Step>
              <Step title="Create a template">On the <strong>Templates</strong> tab, design a message and submit it to WhatsApp for approval.</Step>
              <Step title="Send a campaign">On the <strong>Campaigns</strong> tab, pick an approved template and audience, and send — with delivery tracking.</Step>
            </Steps>
          </>
        ),
      },
      {
        id: "opt-in",
        title: "Why opt-in matters",
        body: (
          <>
            <P>Only opted-in contacts receive broadcasts. That keeps your customers happy and your WhatsApp number healthy — so your messages keep getting delivered. Manage who&apos;s opted in from the <strong>Customers</strong> tab.</P>
            <Tip>Broadcasts roll out with WhatsApp AI. Check <strong>Subscriptions</strong> to see what&apos;s included for you.</Tip>
          </>
        ),
      },
    ],
    related: ["the-smart-inbox", "share-link-and-widget", "create-your-whatsapp-bot"],
  },
  {
    slug: "share-link-and-widget",
    category: "whatsapp",
    title: "Share link & website widget",
    summary: "Publish a public chat link or embed your bot on your own site.",
    keywords: "share embed public link widget iframe chat website wa.me",
    updated: "2026-07-04",
    body: (
      <>
        <P>Open <strong>WhatsApp → Configuration</strong> and find the <strong>Share &amp; embed</strong> section. Turn on public chat to get:</P>
        <UL>
          <li>A <strong>shareable link</strong> customers can open in any browser to chat with your bot — no WhatsApp needed.</li>
          <li>An <strong>embeddable widget</strong> you can drop onto your own website.</li>
        </UL>
        <P>The same section builds a <strong>&ldquo;Chat on WhatsApp&rdquo;</strong> link (wa.me) from your number, with a pre-filled opening message — perfect for your Instagram bio, ads and posters.</P>
        <P>Public chat is <strong>off by default</strong> and is rate-limited with a daily cap to prevent abuse. You can turn it off again any time — just remember to <strong>Save changes</strong>.</P>
      </>
    ),
  },
];
