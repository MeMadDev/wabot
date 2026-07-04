// Website & storefront — help category + articles. To add an article, append
// one object to `articles` (curated order = list/prev-next order). Types +
// rules: lib/help/types.ts; validated at import time by lib/help/validate.ts.

import { ROOT_DOMAIN } from "@/lib/config";
import type { HelpArticle, HelpCategory } from "./types";
import { Code, P, Tip, UL } from "./primitives";

export const category: HelpCategory = {
  slug: "website",
  title: "Website & storefront",
  icon: "🛍",
  description: "Build, customise and publish your online store.",
};

export const articles: HelpArticle[] = [
  {
    slug: "build-your-website",
    category: "website",
    title: "Build your website with AI",
    summary: "Generate a full storefront from a description or a link.",
    keywords: "create generate store new site builder ai voice",
    updated: "2026-07-04",
    body: (
      <>
        <P>Open <strong>Website → Overview</strong> and create your store. Two ways to start:</P>
        <UL>
          <li><strong>Generate with AI</strong> — describe your business (or speak it with the 🎤 voice button) and SmartSeller drafts the copy, sections, theme and colours for you.</li>
          <li><strong>From a link</strong> — paste your existing website or shop URL; SmartSeller reads it and drafts the store and product catalogue automatically.</li>
        </UL>
        <P>You can review and change everything before publishing — nothing goes live until you press <strong>Publish</strong>.</P>
        <Tip>SmartSeller writes your store content only — never code — so generating and editing is fast and predictable.</Tip>
      </>
    ),
  },
  {
    slug: "customise-your-storefront",
    category: "website",
    title: "Customise your storefront",
    summary: "Edit sections, colours and content with a live preview.",
    keywords: "edit editor design theme sections preview customise colours",
    updated: "2026-07-04",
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
    updated: "2026-07-04",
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
    updated: "2026-07-04",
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
];
