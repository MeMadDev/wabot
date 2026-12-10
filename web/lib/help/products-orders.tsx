// Products & orders — help category + articles. To add an article, append one
// object to `articles` (curated order = list/prev-next order). Types + rules:
// lib/help/types.ts; validated at import time by lib/help/validate.ts.

import type { HelpArticle, HelpCategory } from "./types";
import { H, P, Tip, UL } from "./primitives";

export const category: HelpCategory = {
  slug: "products-orders",
  title: "Products & orders",
  icon: "📦",
  description: "Your catalogue, checkout and order inbox.",
};

export const articles: HelpArticle[] = [
  {
    slug: "manage-your-catalogue",
    category: "products-orders",
    title: "Manage your product catalogue",
    summary: "Add your products once; your WhatsApp assistant quotes their exact prices.",
    keywords: "products catalogue add edit price image description shared services",
    updated: "2026-12-10",
    body: (
      <>
        <P>Open <strong>Products</strong> in the sidebar. This is your single shared catalogue:</P>
        <UL>
          <li>Your <strong>WhatsApp bot</strong> quotes these exact prices and photos — it never invents prices or images.</li>
          <li>When the <strong>website builder</strong> launches (coming soon), your storefront sells these same items.</li>
        </UL>
        <P>For each item add a name, price, category, image, an optional product link, and a short description (SmartSeller uses the description to recommend the best fit). <strong>Edit</strong> or <strong>Delete</strong> inline.</P>
        <Tip>Generating a bot or website from a link auto-fills this list, so you may not have to start from scratch.</Tip>
      </>
    ),
  },
  {
    slug: "orders-checkout-payments",
    category: "products-orders",
    title: "Your orders inbox",
    summary: "How website orders come in, and how to move each one from placed to delivered.",
    keywords: "orders checkout cart confirm status stepper bookings delivered shipped inbox payment",
    updated: "2026-07-04",
    sections: [
      {
        id: "how-orders-come-in",
        title: "How an order comes in",
        body: (
          <>
            <P>Your storefront takes real orders and bookings — not just WhatsApp clicks. A customer adds items to a cart, checks out, pays, and gets a confirmation on screen.</P>
            <P>The order total is calculated and confirmed on our servers, so it can&apos;t be tampered with. Every order then lands in your <strong>Orders</strong> inbox.</P>
          </>
        ),
      },
      {
        id: "the-inbox",
        title: "Your Orders inbox",
        body: (
          <>
            <P>Open <strong>Orders</strong> in the sidebar to see every order and booking from your website. Each one moves through a clear status:</P>
            <UL>
              <li><strong>Pending → Confirmed → Packed → Shipped → Delivered</strong> — advance it as you fulfil the order.</li>
              <li>Filter by <strong>status</strong>, <strong>payment</strong>, category or date to find what you need.</li>
            </UL>
          </>
        ),
      },
      {
        id: "keeping-customers-updated",
        title: "Keeping customers updated",
        body: (
          <>
            <P>As you move an order along, the customer can get a WhatsApp status update automatically — so they always know where their order is, without you typing a message.</P>
            <Tip>Orders and enquiries your <em>bot</em> captures in chat live in a separate inbox — see <em>Bot orders &amp; enquiries</em>.</Tip>
          </>
        ),
      },
    ],
  },
  {
    slug: "bot-orders-and-enquiries",
    category: "products-orders",
    title: "Bot orders & enquiries",
    summary: "Orders and questions your WhatsApp bot captures in chat, ready for you to act on.",
    keywords: "enquiries bot orders whatsapp chat captured handled new leads notify inbox reply",
    updated: "2026-07-04",
    body: (
      <>
        <P>When your bot spots an order or a question in a WhatsApp chat, it files it under <strong>WhatsApp → Enquiries</strong> so nothing slips through.</P>
        <H>Working through them</H>
        <UL>
          <li>Filter by <strong>New</strong> or <strong>Handled</strong>, and by <strong>Orders</strong> or <strong>Enquiries</strong>.</li>
          <li>Open the chat to read the full conversation and reply as the business.</li>
          <li>Tap <strong>Mark handled</strong> once you&apos;ve dealt with it.</li>
        </UL>
        <P>Anything still waiting shows up in your <strong>Needs Reply</strong> count on the Dashboard, so you always know what&apos;s outstanding.</P>
        <Tip>Website orders are different — those live in the <strong>Orders</strong> inbox in the sidebar.</Tip>
      </>
    ),
  },
];
