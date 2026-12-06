// Billing & your plan — help category + articles. To add an article, append
// one object to `articles` (curated order = list/prev-next order). Types +
// rules: lib/help/types.ts; validated at import time by lib/help/validate.ts.
// Note: your-plan-and-subscription moved here from the dissolved "account"
// category (DOCS_CENTER_PLAN.md IA) — slug preserved, content truth-passed.

import type { HelpArticle, HelpCategory } from "./types";
import { H, P, Table, Tip, UL, Warning } from "./primitives";

export const category: HelpCategory = {
  slug: "billing",
  title: "Billing & your plan",
  icon: "💳",
  description: "Your plan, subscription and billing details.",
};

export const articles: HelpArticle[] = [
  {
    slug: "products-and-pricing",
    category: "billing",
    title: "Products & pricing",
    summary: "Add channels one at a time, or take All-Access for everything at one price.",
    keywords: "pricing price plan cost products channels all access monthly yearly rupees 99 1200",
    updated: "2026-07-04",
    sections: [
      {
        id: "what-you-can-add",
        title: "What you can add",
        body: (
          <>
            <P>Open <strong>Subscriptions</strong> in the sidebar to see every channel SmartSeller can run for you:</P>
            <UL>
              <li><strong>Website + Store</strong> — a smart-built online store.</li>
              <li><strong>WhatsApp AI</strong> — a 24/7 assistant on your number.</li>
              <li><strong>Reviews</strong> — collect Google reviews with a QR.</li>
              <li><strong>Instagram</strong> — auto-reply DMs and comment funnels.</li>
              <li><strong>Marketing</strong> — paid ads on Meta &amp; Google (coming soon).</li>
            </UL>
          </>
        ),
      },
      {
        id: "what-it-costs",
        title: "What it costs",
        body: (
          <>
            <P><strong>WhatsApp AI</strong> is live today, with three plans:</P>
            <Table
              head={["Plan", "How you pay"]}
              rows={[
                ["Monthly", "Every month, auto-renews — cancel anytime"],
                ["3 months", "One payment for 3 months — cheaper per month"],
                ["Yearly", "One payment for 12 months — the lowest price per month"],
              ]}
            />
            <P>Every plan includes 10,000 WhatsApp messages a month; you can add more at any time. Website, Reviews, Instagram, Ads and All-Access are coming soon.</P>
            <Tip>The current prices — including the per-month price and how much you save on 3 months or a year — are always on the <strong>Subscriptions</strong> page. Switch plans with the toggle at the top.</Tip>
          </>
        ),
      },
      {
        id: "free-to-try",
        title: "Free to try first",
        body: (
          <>
            <P>You never pay to set up. Build and test any channel for free, and only pay when you go live. See <em>Going live &amp; the paywall</em> for what happens when you switch a channel on.</P>
          </>
        ),
      },
    ],
    related: ["going-live-and-the-paywall", "buy-renew-and-lapses", "try-free-pay-to-go-live"],
  },
  {
    slug: "going-live-and-the-paywall",
    category: "billing",
    title: "Going live & the paywall",
    summary: "What happens when you publish, connect or switch a channel on for real customers.",
    keywords: "go live paywall publish connect activate pay checkout razorpay upgrade start",
    updated: "2026-07-04",
    body: (
      <>
        <P>Setting up is free. The moment you do something that reaches real customers — publishing your website, connecting your WhatsApp number, or switching on your review QR — SmartSeller asks you to activate that channel.</P>
        <H>What you&apos;ll see</H>
        <UL>
          <li>A go-live prompt appears with what the channel includes and its price.</li>
          <li>Confirm, and a secure <strong>Razorpay</strong> checkout opens. Pay by card, UPI, netbanking or wallet.</li>
          <li>As soon as payment succeeds, your channel is live — no waiting, no support ticket.</li>
        </UL>
        <P>You can also go to <strong>Subscriptions</strong> yourself and tap <strong>Go live</strong> (or <strong>Start free</strong> first) on any channel.</P>
        <Tip>Stuck on the paywall when you didn&apos;t expect it? See <em>I can&apos;t go live / it&apos;s asking me to pay</em> in Troubleshooting.</Tip>
      </>
    ),
    related: ["products-and-pricing", "buy-renew-and-lapses", "cant-go-live-paywall"],
  },
  {
    slug: "buy-renew-and-lapses",
    category: "billing",
    title: "Buy, renew & lapses",
    summary: "How subscriptions renew, what a renewal-due channel means, and how to bring one back.",
    keywords: "renew renewal lapse expire past due cancel billing period monthly yearly reactivate",
    updated: "2026-07-04",
    sections: [
      {
        id: "buying",
        title: "Buying a channel",
        body: (
          <>
            <P>When you go live, you pick <strong>Monthly</strong> or <strong>Yearly</strong> and pay through Razorpay. Your channel turns to <strong>Live</strong>, and <strong>Subscriptions</strong> shows the date it&apos;s active until.</P>
          </>
        ),
      },
      {
        id: "renewing",
        title: "Renewing",
        body: (
          <>
            <P>A live channel stays on until its renewal date. When a renewal is due, the channel is marked <strong>Renewal due</strong> and you&apos;ll see a reminder banner — just renew from <strong>Subscriptions</strong> to keep it running.</P>
          </>
        ),
      },
      {
        id: "lapses",
        title: "If a channel lapses",
        body: (
          <>
            <Warning>If a channel isn&apos;t renewed, it pauses — your published store or live bot stops serving customers until you reactivate it.</Warning>
            <P>Nothing is deleted. Your products, website and settings are safe. Renew the channel from <strong>Subscriptions</strong> and everything comes straight back.</P>
          </>
        ),
      },
    ],
    related: ["products-and-pricing", "going-live-and-the-paywall", "your-plan-and-subscription"],
  },
  {
    slug: "your-plan-and-subscription",
    category: "billing",
    title: "Your plan & workspace",
    summary: "See what you're on, manage it yourself, and understand your private workspace.",
    keywords: "plan subscription workspace manage upgrade downgrade cancel settings private data",
    updated: "2026-07-04",
    body: (
      <>
        <P>You manage everything yourself — no need to email anyone to change your plan.</P>
        <UL>
          <li>Open <strong>Subscriptions</strong> to see each channel&apos;s status, go live, renew, or take All-Access.</li>
          <li>Open <strong>Settings</strong> for a quick summary of your products and their prices.</li>
        </UL>
        <H>Your workspace</H>
        <P>Everything you create lives in your own private <strong>workspace</strong> — your products, website, chats and customers. You only ever see and manage your own data; no one else can see it.</P>
        <Tip>Still have a billing question? Use <strong>Contact support</strong> at the bottom of any help page and we&apos;ll sort it out.</Tip>
      </>
    ),
    related: ["products-and-pricing", "going-live-and-the-paywall", "account-basics"],
  },
  {
    slug: "account-basics",
    category: "billing",
    title: "Account basics",
    summary: "Change your business name, reset your password by email, and find your login email.",
    keywords: "account settings password reset forgot email business name change login profile workspace",
    updated: "2026-12-06",
    body: (
      <>
        <P>Open <strong>Settings</strong> to manage your account:</P>
        <UL>
          <li><strong>Business name</strong> — shown across your dashboard and used as the default name for your website and bot. Changing it is safe: your website address and bot links stay the same. Tap <strong>Save name</strong>.</li>
          <li><strong>Email</strong> — your login email is shown here. It can&apos;t be changed on this screen.</li>
          <li><strong>Password</strong> — tap <strong>Send password reset email</strong>. We email a secure link to your login email; open it and set a new password (at least 8 characters). The link works once and expires after about an hour, and changing your password signs you out on every device.</li>
          <li><strong>Forgot your password?</strong> — on the sign-in page, tap <strong>Forgot password?</strong>, enter your login email and follow the link we send you.</li>
        </UL>
        <Tip>Signed in on a shared device? Use the sign-out button at the bottom of the sidebar when you&apos;re done.</Tip>
      </>
    ),
    related: ["your-plan-and-subscription"],
  },
];
