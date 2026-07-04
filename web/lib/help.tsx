// Single source of truth for the Help Center content (categories + articles).
// Both the /help landing and /help/[slug] article pages read from here. Keep
// article bodies server-safe (no client hooks) so article pages can render on
// the server. See TEAM.md R1 (single source) + R3 (reuse before rebuild).

import type { ReactNode } from "react";
import { BRAND, ROOT_DOMAIN, WEBHOOK_URL } from "@/lib/config";

export type HelpCategory = {
  slug: string;
  title: string;
  icon: string; // emoji
  description: string;
};

export type HelpArticle = {
  slug: string;
  category: string; // HelpCategory.slug
  title: string;
  summary: string;
  keywords: string; // extra search terms (title + summary are always searched)
  body: ReactNode;
};

/* ── Prose primitives (server-safe, token-themed) ─────────────────────────── */
function P({ children }: { children: ReactNode }) {
  return <p className="mb-3 leading-relaxed">{children}</p>;
}
function UL({ children }: { children: ReactNode }) {
  return <ul className="mb-3 ml-5 list-disc space-y-1.5">{children}</ul>;
}
function OL({ children }: { children: ReactNode }) {
  return <ol className="mb-3 ml-5 list-decimal space-y-1.5">{children}</ol>;
}
function H({ children }: { children: ReactNode }) {
  return (
    <h2 className="mt-6 mb-2 text-base font-semibold" style={{ color: "var(--text-primary)" }}>
      {children}
    </h2>
  );
}
function Code({ children }: { children: ReactNode }) {
  return (
    <code className="rounded px-1 text-[0.85em]" style={{ backgroundColor: "var(--bg-hover)", color: "var(--brand)" }}>
      {children}
    </code>
  );
}
function Tip({ children }: { children: ReactNode }) {
  return (
    <div
      className="my-4 rounded-xl p-3 text-sm"
      style={{ backgroundColor: "rgba(16,185,129,0.08)", border: "1px solid rgba(16,185,129,0.2)" }}
    >
      <span className="font-semibold" style={{ color: "var(--emerald)" }}>Tip · </span>
      <span>{children}</span>
    </div>
  );
}

/* ── Categories ───────────────────────────────────────────────────────────── */
export const CATEGORIES: HelpCategory[] = [
  { slug: "getting-started", title: "Getting started", icon: "🚀", description: "Set up your workspace and learn your way around." },
  { slug: "website", title: "Website & storefront", icon: "🛍", description: "Build, customise and publish your online store." },
  { slug: "whatsapp", title: "WhatsApp AI", icon: "💬", description: "Create, test and connect your WhatsApp assistant." },
  { slug: "products-orders", title: "Products & orders", icon: "📦", description: "Your catalogue, checkout, payments and order inbox." },
  { slug: "account", title: "Account & sharing", icon: "⚙️", description: "Your plan, public links and embeddable widget." },
  { slug: "troubleshooting", title: "Troubleshooting", icon: "🛠", description: "Fixes for the most common issues." },
];

/* ── Articles ─────────────────────────────────────────────────────────────── */
export const ARTICLES: HelpArticle[] = [
  /* Getting started */
  {
    slug: "what-is-smartseller",
    category: "getting-started",
    title: `What is ${BRAND}?`,
    summary: "One subscription, four channels to grow your business.",
    keywords: "overview pillars website whatsapp instagram marketing intro about",
    body: (
      <>
        <P>{BRAND} is an all-in-one growth platform for small businesses. One subscription gives you everything you need to sell online and talk to customers — managed from a single dashboard.</P>
        <H>Your four channels</H>
        <UL>
          <li><strong>Website</strong> (live) — an AI-built storefront with cart, checkout, sandbox payments and orders, on your own web address.</li>
          <li><strong>WhatsApp AI</strong> (live) — a 24/7 assistant that answers questions, shares your catalogue, takes orders and books appointments.</li>
          <li><strong>Instagram</strong> (available) — comment-to-DM funnels and auto-replies that flow into WhatsApp.</li>
          <li><strong>Marketing</strong> (premium add-on) — Google Ads, Meta Ads and WhatsApp broadcasts.</li>
        </UL>
        <P>Your website and WhatsApp bot share <strong>one product catalogue</strong>, so you set up your products once and both channels stay in sync.</P>
        <Tip>New here? Start with <em>Add your products</em>, then build your website and create your bot.</Tip>
      </>
    ),
  },
  {
    slug: "dashboard-overview",
    category: "getting-started",
    title: "Your dashboard at a glance",
    summary: "What the stats, channel cards and quick actions mean.",
    keywords: "home stats conversations orders needs reply channels quick actions",
    body: (
      <>
        <P>After you sign in you land on the <strong>Dashboard</strong>. At a glance:</P>
        <UL>
          <li><strong>Conversations</strong> — total WhatsApp chats across all time.</li>
          <li><strong>Orders &amp; Enquiries</strong> — what your bot and storefront captured.</li>
          <li><strong>Needs Reply</strong> — chats waiting for a human, highlighted in orange.</li>
          <li><strong>Your chat link</strong> — copy and share it; customers can chat with your AI bot from any browser, no WhatsApp required.</li>
          <li><strong>Quick actions</strong> — one-tap shortcuts to view conversations, manage products, edit your prompt, or test your bot.</li>
          <li><strong>Your channels</strong> — the live status of each of the four channels.</li>
        </UL>
      </>
    ),
  },
  {
    slug: "navigating-the-sidebar",
    category: "getting-started",
    title: "Finding your way around",
    summary: "What each item in the left sidebar does.",
    keywords: "navigation menu sidebar layout sections",
    body: (
      <>
        <P>The left sidebar is your main navigation:</P>
        <UL>
          <li><strong>Dashboard</strong> — the overview above.</li>
          <li><strong>Products</strong> — your shared catalogue (used by both website and WhatsApp).</li>
          <li><strong>Orders</strong> — website orders and bookings with a status stepper.</li>
          <li><strong>Website</strong> — Overview, Design / Editor, and Discounts.</li>
          <li><strong>WhatsApp</strong> — Overview, Conversations, Orders &amp; Enquiries, AI Prompt &amp; Templates, and Test Chat.</li>
          <li><strong>Instagram</strong> — comment-to-DM funnels and auto-replies that flow into WhatsApp (unlock it to go live).</li>
          <li><strong>Marketing</strong> — a locked preview of what&apos;s coming (Google Ads, Meta Ads and broadcasts).</li>
          <li><strong>Settings</strong> and <strong>Help</strong> — account, plan, and this help center.</li>
        </UL>
        <P>Your email and a sign-out button sit at the very bottom of the sidebar, along with a light/dark theme toggle.</P>
      </>
    ),
  },

  /* Website & storefront */
  {
    slug: "build-your-website",
    category: "website",
    title: "Build your website with AI",
    summary: "Generate a full storefront from a description or a link.",
    keywords: "create generate store new site builder ai voice",
    body: (
      <>
        <P>Open <strong>Website → Overview</strong> and create your store. Two ways to start:</P>
        <UL>
          <li><strong>Generate with AI</strong> — describe your business (or speak it with the 🎤 voice button) and we draft the copy, sections, theme and colours for you.</li>
          <li><strong>From a link</strong> — paste your existing website or shop URL; we read it and draft the store and product catalogue automatically.</li>
        </UL>
        <P>You can review and change everything before publishing — nothing goes live until you press <strong>Publish</strong>.</P>
        <Tip>The AI writes your store content only — never code — so generating and editing is fast and predictable.</Tip>
      </>
    ),
  },
  {
    slug: "customise-your-storefront",
    category: "website",
    title: "Customise your storefront",
    summary: "Edit sections, colours and content with a live preview.",
    keywords: "edit editor design theme sections preview customise colours",
    body: (
      <>
        <P>Go to <strong>Website → Design / Editor</strong> to fine-tune your store. You get a live preview beside the editor, so you see every change instantly.</P>
        <UL>
          <li><strong>Sections</strong> — edit your hero, about, products, and contact content.</li>
          <li><strong>Theme</strong> — pick from preset colour themes to match your brand.</li>
          <li><strong>Products</strong> — your storefront sells items from your shared catalogue (see <em>Manage your product catalogue</em>).</li>
        </UL>
        <P>Press <strong>Publish</strong> to push your changes live. Edits are saved as you go; only publishing updates the public store.</P>
      </>
    ),
  },
  {
    slug: "publish-and-your-store-address",
    category: "website",
    title: "Publish & your store address",
    summary: "Your storefront goes live on its own web address.",
    keywords: "publish subdomain url address slug live seo share",
    body: (
      <>
        <P>When you publish, your storefront goes live at its own address under <Code>{ROOT_DOMAIN}</Code> — for example <Code>yourshop.{ROOT_DOMAIN}</Code>. You can copy and share this link anywhere.</P>
        <P>Search-engine basics (page titles, descriptions, sitemap) and a branded share card for social media are built in automatically, so your store looks right when shared.</P>
        <Tip>The same link appears as <strong>Your store URL</strong> on the Website overview and on your Dashboard.</Tip>
      </>
    ),
  },
  {
    slug: "create-discount-codes",
    category: "website",
    title: "Create discount codes",
    summary: "Offer coupons customers apply at checkout.",
    keywords: "discount coupon code promo offer percentage flat sale",
    body: (
      <>
        <P>Open <strong>Website → Discounts</strong> to create coupon codes for your storefront.</P>
        <UL>
          <li>Choose a <strong>percentage</strong> (e.g. 10% off) or a <strong>flat</strong> amount off.</li>
          <li>Set optional limits, such as how many times a code can be used.</li>
        </UL>
        <P>Customers enter the code at checkout and the discount is applied to their order total automatically.</P>
      </>
    ),
  },

  /* WhatsApp AI */
  {
    slug: "create-your-whatsapp-bot",
    category: "whatsapp",
    title: "Create your WhatsApp bot",
    summary: "Generate a bot from a link, or build it manually.",
    keywords: "new bot setup create generate link manual prompt",
    body: (
      <>
        <P>Under <strong>WhatsApp</strong>, click <strong>Set up your bot</strong>. Two ways to build:</P>
        <UL>
          <li><strong>Generate from a link (recommended)</strong> — paste your website/shop URL. We read it and draft the bot name, behaviour prompt, quick-reply templates and products. Works for both shops and service businesses.</li>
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
    body: (
      <>
        <P>Open the <strong>Test Chat</strong> tab and message your bot like a customer. It runs the <strong>real engine</strong> — templates, AI replies and product recommendations — so what you see is what customers get.</P>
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
    summary: "Go live on your own number via Meta.",
    keywords: "connect whatsapp meta phone number id access token webhook live",
    body: (
      <>
        <P>Each bot answers exactly <strong>one</strong> WhatsApp number. In <strong>WhatsApp → AI Prompt &amp; Templates → Connect WhatsApp</strong>:</P>
        <OL>
          <li>Paste the <strong>Phone number ID</strong> (from Meta for Developers → your app → WhatsApp → API Setup).</li>
          <li>Paste the <strong>access token</strong>. It&apos;s stored encrypted and write-only — once saved it shows &ldquo;Token connected ✓&rdquo; and is never shown back.</li>
          <li>In Meta: set the webhook URL to <Code>{WEBHOOK_URL}</Code>, subscribe to <strong>messages</strong>, and put the app in <strong>Live</strong> mode.</li>
        </OL>
        <P>Until connected, the bot shows a &ldquo;WhatsApp not connected&rdquo; badge — keep using Test Chat freely.</P>
        <Tip>One number = one bot. To move a number to another bot, set it on the new bot and clear it on the old one.</Tip>
      </>
    ),
  },
  {
    slug: "prompt-and-templates",
    category: "whatsapp",
    title: "AI prompt & templates",
    summary: "Shape how your bot talks and add instant canned replies.",
    keywords: "prompt behaviour templates greeting menu pricing tone language",
    body: (
      <>
        <P>In <strong>WhatsApp → AI Prompt &amp; Templates</strong> you control how your bot behaves:</P>
        <UL>
          <li><strong>Behaviour prompt</strong> — describe how the AI should talk and what it should do (tone, language, taking orders, when to hand over to a human). Think of it like training a new staff member.</li>
          <li><strong>Templates</strong> — instant, fixed replies matched <em>before</em> the AI runs, perfect for greetings, menus and pricing. Each template has a short description the AI uses to pick the right one.</li>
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
    body: (
      <>
        <P>The <strong>WhatsApp → Conversations</strong> tab shows every chat. Pick a contact to read the thread.</P>
        <UL>
          <li><strong>Delivery ticks</strong> — ✓ sent · ✓✓ delivered · blue ✓✓ read · ⚠ failed (hover the ⚠ for the reason).</li>
          <li><strong>● needs reply</strong> badge — the bot flagged this chat for a human; it sorts to the top.</li>
          <li><strong>⚡ Quick replies</strong> — insert a canned template in one tap.</li>
          <li><strong>🛍 Products</strong> — insert a product name, price and link in one tap.</li>
        </UL>
        <P>Type in the reply box and <strong>Send</strong> to reply as the business.</P>
      </>
    ),
  },

  /* Products & orders */
  {
    slug: "manage-your-catalogue",
    category: "products-orders",
    title: "Manage your product catalogue",
    summary: "One catalogue powers both your website and your bot.",
    keywords: "products catalogue add edit price image description shared services",
    body: (
      <>
        <P>Open <strong>Products</strong> in the sidebar. This is your single shared catalogue:</P>
        <UL>
          <li>Your <strong>website storefront</strong> sells these exact items.</li>
          <li>Your <strong>WhatsApp bot</strong> quotes these exact prices and photos — it never invents prices or images.</li>
        </UL>
        <P>For each item add a name, price, category, image, an optional product link, and a short description (the AI uses the description to recommend the best fit). <strong>Edit</strong> or <strong>Delete</strong> inline.</P>
        <Tip>Generating a bot or website from a link auto-fills this list, so you may not have to start from scratch.</Tip>
      </>
    ),
  },
  {
    slug: "orders-checkout-payments",
    category: "products-orders",
    title: "Orders, checkout & payments",
    summary: "How storefront orders and sandbox payments work.",
    keywords: "orders checkout payment cart confirm sandbox razorpay status stepper bookings",
    body: (
      <>
        <P>Your storefront takes real orders and bookings — not just WhatsApp clicks. Customers add items to a cart, check out, pay, and get a confirmation.</P>
        <UL>
          <li>Payments currently run in a <strong>sandbox</strong> (test) mode so you can try the full flow safely. Real payments (Razorpay) are coming.</li>
          <li>Order amounts are calculated and confirmed on our servers, so totals can&apos;t be tampered with.</li>
        </UL>
        <P>Every order appears in the <strong>Orders</strong> inbox with a status stepper. As you move an order along, the customer can get a WhatsApp status update.</P>
        <P>Orders and enquiries your <em>bot</em> captures in chat are filed under <strong>WhatsApp → Orders &amp; Enquiries</strong> — open the chat or mark it handled.</P>
      </>
    ),
  },

  /* Account & sharing */
  {
    slug: "your-plan-and-subscription",
    category: "account",
    title: "Your plan & subscription",
    summary: "See and manage your plan in Settings.",
    keywords: "plan subscription billing pricing settings workspace upgrade",
    body: (
      <>
        <P>Open <strong>Settings</strong> to see your current plan and account details. Everything you create lives in your own private <strong>workspace</strong> — you only ever see and manage your own data.</P>
        <P>Need to upgrade, change your plan, or have a billing question? Contact support and we&apos;ll help you sort it out.</P>
      </>
    ),
  },
  {
    slug: "share-link-and-widget",
    category: "account",
    title: "Share link & website widget",
    summary: "Publish a public chat link or embed it on your site.",
    keywords: "share embed public link widget iframe chat website",
    body: (
      <>
        <P>On <strong>Settings → Share &amp; embed</strong> you can turn on public chat to get:</P>
        <UL>
          <li>A <strong>shareable link</strong> customers can open in any browser to chat with your bot — no WhatsApp needed.</li>
          <li>An <strong>embeddable widget</strong> you can drop onto your own website.</li>
        </UL>
        <P>Public chat is <strong>off by default</strong> and is rate-limited with a daily cap to prevent abuse. You can turn it off again any time.</P>
      </>
    ),
  },

  /* Troubleshooting */
  {
    slug: "bot-not-replying",
    category: "troubleshooting",
    title: "My bot isn't replying on WhatsApp",
    summary: "The checklist for messages that don't get a reply.",
    keywords: "no reply not working whatsapp messages not delivered down silent",
    body: (
      <>
        <P>Run through this checklist:</P>
        <UL>
          <li>The bot is set to <strong>Active</strong> (not disabled).</li>
          <li>The <strong>Phone number ID</strong> matches the number in Meta, and a valid <strong>access token</strong> is connected.</li>
          <li>The Meta app is in <strong>Live</strong> mode (not Development).</li>
          <li>The webhook is subscribed to <strong>messages</strong>.</li>
        </UL>
        <P>If all of those look right and it still doesn&apos;t reply, try a message in <strong>Test Chat</strong> — if that works, the issue is with the WhatsApp/Meta connection rather than the bot itself.</P>
      </>
    ),
  },
  {
    slug: "image-didnt-send",
    category: "troubleshooting",
    title: "An image didn't send",
    summary: "Why a product image may arrive as text instead.",
    keywords: "image photo not delivered failed broken url catalogue picture",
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
    body: (
      <>
        <P>After a period of inactivity our server goes to sleep to save resources, and the first request <strong>cold-starts</strong> it, which can take around 30–60 seconds.</P>
        <P>WhatsApp automatically retries during this time, so the reply still arrives — and we de-duplicate the retries, so the customer won&apos;t get repeated answers. Follow-up messages are fast.</P>
      </>
    ),
  },
  {
    slug: "wrong-or-old-answers",
    category: "troubleshooting",
    title: "The bot gives wrong or old answers",
    summary: "How to correct the bot's behaviour.",
    keywords: "wrong incorrect outdated old answer hallucination fix tune prompt",
    body: (
      <>
        <P>The bot&apos;s answers come from two places you control:</P>
        <UL>
          <li>The <strong>behaviour prompt</strong> — how it talks and what it does.</li>
          <li>Your <strong>templates</strong> — the fixed replies matched before the AI runs.</li>
        </UL>
        <P>Refine both in <strong>WhatsApp → AI Prompt &amp; Templates</strong>, press <strong>Save changes</strong>, then confirm the new behaviour in <strong>Test Chat</strong> before customers see it. If the bot quoted a wrong price, fix it in <strong>Products</strong> — the bot always uses the catalogue.</P>
      </>
    ),
  },
];

/* ── Lookup helpers ───────────────────────────────────────────────────────── */
export function getCategory(slug: string): HelpCategory | undefined {
  return CATEGORIES.find((c) => c.slug === slug);
}

export function getArticle(slug: string): HelpArticle | undefined {
  return ARTICLES.find((a) => a.slug === slug);
}

export function articlesInCategory(slug: string): HelpArticle[] {
  return ARTICLES.filter((a) => a.category === slug);
}

/** A few high-value starting points shown on the landing page. */
export const POPULAR_SLUGS = [
  "create-your-whatsapp-bot",
  "build-your-website",
  "connect-whatsapp",
  "manage-your-catalogue",
  "bot-not-replying",
];
