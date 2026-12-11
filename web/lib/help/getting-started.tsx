// Getting started — help category + articles. To add an article, append one
// object to `articles` (curated order = list/prev-next order). Types + rules:
// lib/help/types.ts; validated at import time by lib/help/validate.ts.

import Link from "next/link";
import { APP_HOST, BRAND } from "@/lib/config";
import type { HelpArticle, HelpCategory } from "./types";
import { H, OL, P, Step, Steps, Tip, UL } from "./primitives";
import VideoGuideList from "@/components/onboarding/VideoGuideList";

export const category: HelpCategory = {
  slug: "getting-started",
  title: "Getting started",
  icon: "🚀",
  description: "Set up your workspace and learn your way around.",
};

export const articles: HelpArticle[] = [
  {
    slug: "what-is-smartseller",
    category: "getting-started",
    title: `What is ${BRAND}?`,
    summary: "The channels SmartSeller runs for your business, and how you only pay when you go live.",
    keywords: "overview pillars website whatsapp reviews instagram marketing intro about channels",
    updated: "2026-07-04",
    sections: [
      {
        id: "what-it-does",
        title: "What SmartSeller does for you",
        body: (
          <>
            <P>{BRAND} runs the everyday work of growing your business, so you can stay focused on your customers. You stay in control — SmartSeller does the work, you approve what matters. Pick the channels you need:</P>
            <UL>
              <li><strong>Website &amp; Store</strong> (live) — a smart-built online store with cart, checkout and orders, on your own web address.</li>
              <li><strong>WhatsApp AI</strong> (live) — a 24/7 assistant that answers questions, shares your catalogue, takes orders and books appointments.</li>
              <li><strong>Reviews</strong> (live) — a QR code that invites every customer to review you on Google, or tell you privately if they prefer.</li>
              <li><strong>Instagram</strong> (rolling out) — auto-replies to DMs and comment-to-DM funnels that flow into your inbox.</li>
              <li><strong>Marketing</strong> (coming soon) — paid ads on Meta and Google, with one place to see what&apos;s working.</li>
            </UL>
          </>
        ),
      },
      {
        id: "one-catalogue",
        title: "One catalogue, every channel",
        body: (
          <>
            <P>You set up your products once. Your <strong>website</strong> and your <strong>WhatsApp bot</strong> share the same catalogue, so prices and photos always match — the bot never invents a price.</P>
            <Tip>New here? Read <Link href="/help/your-first-week" style={{ color: "var(--brand)" }}>Your first week</Link> for the exact order to set everything up.</Tip>
          </>
        ),
      },
      {
        id: "how-you-pay",
        title: "How you pay",
        body: (
          <>
            <P>Every channel is <strong>free to try</strong>. Build your store, chat with your bot in Test Chat, and set things up without paying anything.</P>
            <P>You only pay when you <strong>go live</strong> — publishing your website, connecting your real WhatsApp number, or switching on your review QR. Add one channel at a time, or take the <strong>All-Access</strong> bundle for everything at one price. See <Link href="/help/products-and-pricing" style={{ color: "var(--brand)" }}>Products &amp; pricing</Link>.</P>
          </>
        ),
      },
    ],
  },
  {
    slug: "video-guides",
    category: "getting-started",
    title: "Video guides",
    summary: "Short walkthrough videos for every setup step — watch, copy, and you're live in minutes.",
    keywords: "video guides watch tutorial walkthrough demo onboarding setup guide learn how to",
    updated: "2026-07-12",
    body: (
      <>
        <P>Every step of setting up {BRAND} has a short video — around a minute each. Watch one, do the step, move to the next. You can also open these anywhere in the app from the <strong>Setup guide</strong> button or the <strong>▶ Watch how</strong> chips.</P>
        <VideoGuideList />
      </>
    ),
  },
  {
    slug: "your-first-week",
    category: "getting-started",
    title: "Your first week with SmartSeller",
    summary: "The exact order to set up: add products, build your store, create your bot, then go live.",
    keywords: "onboarding first week setup start activation checklist steps order guide begin",
    updated: "2026-07-04",
    sections: [
      {
        id: "the-path",
        title: "The path to going live",
        body: (
          <>
            <P>Do these in order. Each step builds on the last, and you can try everything free before you pay to go live.</P>
            <Steps>
              <Step title="Add your products">
                Open <strong>Products</strong> and add what you sell — name, price, photo and a short description. This one list powers both your website and your WhatsApp bot. See <Link href="/help/manage-your-catalogue" style={{ color: "var(--brand)" }}>Manage your product catalogue</Link>.
              </Step>
              <Step title="Build your website">
                Open <strong>Website</strong> and generate a store from a description or your existing link. Review it, tweak the design, but don&apos;t publish yet. See <Link href="/help/build-your-website" style={{ color: "var(--brand)" }}>Build your website</Link>.
              </Step>
              <Step title="Create your WhatsApp bot">
                Under <strong>WhatsApp</strong>, click <strong>Set up your bot</strong>. Generate it from your website link and SmartSeller drafts the whole thing for you.
              </Step>
              <Step title="Test your bot">
                Open <strong>Test Chat</strong> and message your bot like a customer would. Refine your products and prompt until the answers feel right — nothing is sent to real customers.
              </Step>
              <Step title="Go live">
                When you&apos;re happy, publish your website and connect your real WhatsApp number. This is the point you pay for the channels you switch on. See <Link href="/help/connect-whatsapp" style={{ color: "var(--brand)" }}>Connect your WhatsApp number</Link>.
              </Step>
            </Steps>
          </>
        ),
      },
      {
        id: "then-what",
        title: "Once you're live",
        body: (
          <>
            <P>With the basics running, add the channels that fit your business:</P>
            <UL>
              <li>Switch on <strong>Reviews</strong> and print your QR to start collecting Google reviews.</li>
              <li>Check your <strong>Dashboard</strong> each morning — SmartSeller tells you what needs you today.</li>
            </UL>
            <Tip>You don&apos;t have to do it all in a day. Add one channel, get comfortable, then add the next.</Tip>
          </>
        ),
      },
    ],
  },
  {
    slug: "navigating-the-sidebar",
    category: "getting-started",
    title: "Finding your way around",
    summary: "What each item in the left sidebar does.",
    keywords: "navigation menu sidebar layout sections products orders customers reviews subscriptions",
    updated: "2026-07-04",
    body: (
      <>
        <P>The left sidebar is your main navigation:</P>
        <UL>
          <li><strong>Dashboard</strong> — your morning overview and what needs you today.</li>
          <li><strong>Products</strong> — your shared catalogue (used by both website and WhatsApp).</li>
          <li><strong>Orders</strong> — website orders and bookings with a status stepper.</li>
          <li><strong>Customers</strong> — every customer across your channels, in one place.</li>
          <li><strong>Website</strong> — Overview, Design / Editor and Discounts.</li>
          <li><strong>Reviews</strong> — Overview, Feedback and Connect Google.</li>
          <li><strong>WhatsApp</strong> — Overview, Conversations, Enquiries, Broadcasts, Configuration and Test Chat.</li>
          <li><strong>Instagram</strong> — auto-replies and comment-to-DM funnels (rolling out).</li>
          <li><strong>Marketing</strong> — paid ads on Meta and Google, plus analytics (coming soon).</li>
          <li><strong>Subscriptions</strong> — try any channel free, and pay to go live.</li>
          <li><strong>Settings</strong> and <strong>Help</strong> — your account, business name, and this help center.</li>
        </UL>
        <P>Your email and a sign-out button sit at the very bottom of the sidebar, along with a light/dark theme toggle. A channel you haven&apos;t added yet shows a small lock — click it to see what it does.</P>
      </>
    ),
  },
  {
    slug: "dashboard-overview",
    category: "getting-started",
    title: "Your dashboard at a glance",
    summary: "What the recommendations, daily brief, stats and channel cards are telling you.",
    keywords: "home dashboard stats conversations orders needs reply channels quick actions brief links",
    updated: "2026-07-04",
    sections: [
      {
        id: "the-brief",
        title: "Recommendations & your daily brief",
        body: (
          <>
            <P>After you sign in you land on the <strong>Dashboard</strong>. At the top:</P>
            <UL>
              <li><strong>SmartSeller recommends</strong> — smart suggestions for your next best move, which you approve or dismiss. Nothing happens until you say so. See <Link href="/help/smartseller-recommends" style={{ color: "var(--brand)" }}>SmartSeller recommends</Link>.</li>
              <li><strong>Your daily brief</strong> — yesterday&apos;s and today&apos;s sales, plus a short <strong>What needs you today</strong> list.</li>
            </UL>
          </>
        ),
      },
      {
        id: "your-numbers",
        title: "Your numbers",
        body: (
          <>
            <P>Four stat cards show your totals. Tap any card to jump straight to it:</P>
            <UL>
              <li><strong>Conversations</strong> — total WhatsApp chats across all time.</li>
              <li><strong>Products</strong> — items in your catalogue.</li>
              <li><strong>Orders &amp; Enquiries</strong> — what your storefront and bot captured.</li>
              <li><strong>Needs Reply</strong> — orders and enquiries waiting for you, highlighted in orange.</li>
            </UL>
          </>
        ),
      },
      {
        id: "links-and-channels",
        title: "Your links & channels",
        body: (
          <>
            <UL>
              <li><strong>Your Links</strong> — copy and share your website, your WhatsApp chat link and your bot chat link.</li>
              <li><strong>Quick Actions</strong> — one-tap shortcuts to conversations, products, your prompt and Test Chat.</li>
              <li><strong>Your Channels</strong> — the live status of each channel, so you can see at a glance what&apos;s on.</li>
            </UL>
          </>
        ),
      },
    ],
  },
  {
    slug: "smartseller-recommends",
    category: "getting-started",
    title: "SmartSeller recommends",
    summary: "Smart suggestions for your next move — you always review and approve before anything happens.",
    keywords: "recommendations recommends brief suggestions prepare dismiss approve daily insights winback",
    updated: "2026-07-04",
    body: (
      <>
        <P>At the top of your <strong>Dashboard</strong>, the <strong>SmartSeller recommends</strong> card studies your orders, customers and chats and suggests the next best thing to do — like winning back customers who haven&apos;t bought in a while.</P>
        <H>How it works</H>
        <OL>
          <li>Each suggestion shows a short title and the reason behind it.</li>
          <li>Tap <strong>Prepare</strong> and SmartSeller drafts the message and works out exactly who it should go to.</li>
          <li>Review the draft, edit the wording, then send — or tap <strong>Dismiss</strong> to skip it.</li>
        </OL>
        <P>Tap <strong>↻ Refresh</strong> any time to get a fresh set of suggestions.</P>
        <Tip>You&apos;re always in control — nothing is sent until you review and approve it.</Tip>
      </>
    ),
  },
  {
    slug: "try-free-pay-to-go-live",
    category: "getting-started",
    title: "Try free, pay to go live",
    summary: "How SmartSeller works: set up and test every channel free, and only pay when you go live.",
    keywords: "free trial try test pay go live pricing model channels products entitlement upgrade",
    updated: "2026-07-04",
    body: (
      <>
        <P>Every channel in {BRAND} is <strong>free to try</strong>. You can do all the real work — build your store, add products, chat with your bot in Test Chat, draft your review page — without paying anything.</P>
        <H>What &ldquo;going live&rdquo; means</H>
        <P>Going live is the moment your channel starts reaching real customers:</P>
        <UL>
          <li><strong>Website</strong> — publishing your store to the web.</li>
          <li><strong>WhatsApp</strong> — connecting your real WhatsApp number.</li>
          <li><strong>Reviews</strong> — switching your QR / review page on.</li>
        </UL>
        <P>At that point SmartSeller asks you to activate the channel. Add just the ones you need, or take the <strong>All-Access</strong> bundle for everything at one price. You manage it all under <strong>Subscriptions</strong> — see <Link href="/help/products-and-pricing" style={{ color: "var(--brand)" }}>Products &amp; pricing</Link>.</P>
        <Tip>Testing is always free and unlimited — take your time before you switch anything on.</Tip>
      </>
    ),
  },
  {
    slug: "get-smartseller-on-your-phone",
    category: "getting-started",
    title: "Get SmartSeller on your phone",
    summary: "Add SmartSeller to your home screen and get a ping when a customer needs you.",
    keywords: "phone app mobile install home screen android iphone notifications ping push alert bell quiet hours",
    updated: "2026-12-11",
    sections: [
      {
        id: "android",
        title: "On an Android phone",
        body: (
          <Steps>
            <Step title="Open SmartSeller in Chrome">Go to <strong>{APP_HOST}</strong> and log in.</Step>
            <Step title="Install the app">
              Tap <strong>Install app</strong> when SmartSeller offers it, or tap <strong>⋮</strong> at the top right of Chrome, then <strong>Add to Home screen</strong> or <strong>Install app</strong>. No Play Store needed.
            </Step>
            <Step title="Turn on notifications">
              Open <strong>Settings → Notifications</strong> and tap <strong>Turn on</strong>, then <strong>Allow</strong>. We send a test ping so you can see it works.
            </Step>
          </Steps>
        ),
      },
      {
        id: "iphone",
        title: "On an iPhone",
        body: (
          <>
            <P>An iPhone gets pings only from the Home Screen app, on iOS 16.4 or later.</P>
            <Steps>
              <Step title="Open SmartSeller in Safari">Go to <strong>{APP_HOST}</strong>.</Step>
              <Step title="Add it to your Home Screen">
                Tap <strong>Share</strong> (on iOS 26, tap <strong>More</strong> first), then <strong>Add to Home Screen</strong>. Keep <strong>Open as Web App</strong> on and tap <strong>Add</strong>.
              </Step>
              <Step title="Log in once in the app">Open {BRAND} from your Home Screen and log in. The app keeps its own login.</Step>
              <Step title="Turn on notifications">
                In the app, open <strong>Settings → Notifications</strong>, tap <strong>Turn on</strong>, then <strong>Allow</strong>.
              </Step>
            </Steps>
          </>
        ),
      },
      {
        id: "what-pings-you",
        title: "What pings you",
        body: (
          <>
            <P>Your bot keeps replying either way. By default you get a ping when:</P>
            <UL>
              <li>a customer is waiting for you (the bot couldn&apos;t answer, or they wrote while you&apos;d taken over),</li>
              <li>a new order comes in from a chat,</li>
              <li>a hot lead or a complaint comes in,</li>
              <li>your bot stops replying (at most once a day).</li>
            </UL>
            <P>
              A ping for every customer message is off unless you turn it on. Each switch, what the lock screen shows, and quiet hours (10 pm to 8 am India time to start with, with one summary in the morning) are on <strong>Settings → Notifications</strong>. Everything also lands under the bell at the top of {BRAND}.
            </P>
          </>
        ),
      },
      {
        id: "not-getting-pings",
        title: "Not getting pings?",
        body: (
          <>
            <UL>
              <li>Open <strong>Settings → Notifications</strong> and tap <strong>Send a test notification</strong>. The card tells you if no phone is set up.</li>
              <li>If it says notifications are blocked, allow them for {BRAND} in your phone&apos;s settings, then tap <strong>I&apos;ve turned it on</strong>.</li>
              <li>If this phone shows <strong>Stopped</strong>, tap <strong>Turn on again</strong>.</li>
            </UL>
            <Tip>Signing out stops pings on that phone. Changing your password stops them on every phone; turn them on again after you log back in.</Tip>
          </>
        ),
      },
    ],
    related: ["navigating-the-sidebar", "your-first-week"],
  },
];
