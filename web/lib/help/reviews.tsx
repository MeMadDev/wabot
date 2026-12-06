// Reviews — help category + articles (DC-S2 content wave 1). Verified against
// web/app/reviews/* (Overview, Connect Google, Feedback). Types + rules:
// lib/help/types.ts; validated at import time by lib/help/validate.ts.

import type { HelpArticle, HelpCategory } from "./types";
import { H, OL, P, Step, Steps, Tip, UL } from "./primitives";

export const category: HelpCategory = {
  slug: "reviews",
  title: "Reviews",
  icon: "⭐",
  description: "Collect Google reviews with a QR code and manage customer feedback.",
};

export const articles: HelpArticle[] = [
  {
    slug: "get-more-google-reviews",
    category: "reviews",
    title: "Get more Google reviews",
    summary: "A QR code invites every customer to review you on Google — or tell you privately if they prefer.",
    keywords: "reviews google reputation qr rating stars feedback collect overview how it works",
    updated: "2026-12-06",
    sections: [
      {
        id: "how-it-works",
        title: "How it works",
        body: (
          <>
            <P>Reviews helps you build your reputation on Google without chasing customers. You put a QR code where customers can see it; they scan, tap a star rating, and SmartSeller does the rest.</P>
            <OL>
              <li>The customer scans your QR (on a receipt, counter card, or at the exit).</li>
              <li>They land on your branded review page and tap a rating.</li>
              <li>Every customer is invited to post on Google, with a suggested review that matches their rating, ready to edit and post.</li>
            </OL>
          </>
        ),
      },
      {
        id: "where-ratings-go",
        title: "Where ratings go",
        body: (
          <>
            <P>The customer decides — never their star rating:</P>
            <UL>
              <li><strong>Post on Google</strong> — offered to every customer, whatever rating they give. Suggested reviews honestly match their stars.</li>
              <li><strong>Tell you privately</strong> — anyone can choose to send private feedback instead. It lands under <strong>Reviews → Feedback</strong>.</li>
            </UL>
            <Tip>Google doesn&apos;t allow sending only happy customers to review you (&ldquo;review gating&rdquo;), so SmartSeller never filters by rating.</Tip>
          </>
        ),
      },
      {
        id: "see-results",
        title: "See your results",
        body: (
          <>
            <P>The <strong>Reviews → Overview</strong> page shows your QR scans, responses, average rating, how many went to Google, and your private feedback — so you can see it working.</P>
            <Tip>To start, connect your Google listing and switch the page on. See <em>Connect Google &amp; go live</em>.</Tip>
          </>
        ),
      },
    ],
  },
  {
    slug: "connect-google-and-go-live",
    category: "reviews",
    title: "Connect Google & go live",
    summary: "Link your Google listing, choose your review language, then switch it on.",
    keywords: "connect google review link place id business profile language settings live",
    updated: "2026-12-06",
    sections: [
      {
        id: "link-your-listing",
        title: "Link your Google listing",
        body: (
          <>
            <P>Open <strong>Reviews → Connect Google</strong>.</P>
            <Steps>
              <Step title="Paste your Google review link">
                Open your Google Business Profile, tap <strong>Ask for reviews</strong>, and copy the short review link. Paste it in. No link? Paste your <strong>Place ID</strong> instead and SmartSeller builds the link for you.
              </Step>
              <Step title="Fetch your details">
                Tap <strong>Fetch details from Google</strong> to check the link and auto-fill your business name and category.
              </Step>
            </Steps>
          </>
        ),
      },
      {
        id: "set-your-options",
        title: "Set your options",
        body: (
          <>
            <UL>
              <li><strong>Review language</strong> — the language SmartSeller writes suggested reviews in, including Hinglish and regional languages.</li>
              <li><strong>About your business</strong> — a few lines (or tap the mic) so suggested reviews sound specific to you.</li>
            </UL>
          </>
        ),
      },
      {
        id: "switch-it-on",
        title: "Switch it on",
        body: (
          <>
            <P>Turn on <strong>Live</strong>, then tap <strong>Save &amp; view my QR</strong> to jump to your QR code. Your review page is now collecting reviews.</P>
            <Tip>Reviews is a channel you can try free and switch on when you&apos;re ready — see <em>Going live &amp; the paywall</em>.</Tip>
          </>
        ),
      },
    ],
    related: ["get-more-google-reviews", "your-review-qr-code", "show-reviews-on-your-website"],
  },
  {
    slug: "your-review-qr-code",
    category: "reviews",
    title: "Your review QR code",
    summary: "Download, print and place your QR so customers can review you in seconds.",
    keywords: "qr code download print place counter receipt table exit copy link poster sticker",
    updated: "2026-12-06",
    body: (
      <>
        <P>Once your review page is live, open <strong>Reviews → Overview</strong> to get your QR.</P>
        <H>Get your QR</H>
        <UL>
          <li>Tap <strong>Download QR (PNG)</strong> to save the image for printing.</li>
          <li>Or tap <strong>Copy review link</strong> to share the page in a message or on social media.</li>
        </UL>
        <H>Where to place it</H>
        <UL>
          <li>On your receipts and bills.</li>
          <li>A small card on the counter or on each table.</li>
          <li>At the exit, with a friendly &ldquo;How did we do? Scan to review!&rdquo;</li>
        </UL>
        <Tip>Print it big enough to scan easily, and keep it somewhere customers naturally pause — like while they pay.</Tip>
      </>
    ),
    related: ["connect-google-and-go-live", "get-more-google-reviews"],
  },
  {
    slug: "private-feedback",
    category: "reviews",
    title: "Private feedback",
    summary: "Customers who prefer to tell you privately reach you here, so you can make things right.",
    keywords: "feedback private low rating unhappy complaint handled contact reopen negative reviews",
    updated: "2026-12-06",
    body: (
      <>
        <P>On your review page, any customer can choose to tell you privately instead of posting on Google — with or without a star rating. Their message lands under <strong>Reviews → Feedback</strong>, on the <strong>Private feedback</strong> tab.</P>
        <H>Acting on it</H>
        <UL>
          <li>Read what they said, and see their contact details if they left them.</li>
          <li>Reach out to make it right.</li>
          <li>Tap <strong>Mark handled</strong> when you&apos;re done — or <strong>Reopen</strong> if you need to come back to it.</li>
        </UL>
        <Tip>Private feedback is only seen by you — it isn&apos;t posted to Google. Every customer is still free to review you on Google too.</Tip>
      </>
    ),
    related: ["get-more-google-reviews", "connect-google-and-go-live"],
  },
  {
    slug: "show-reviews-on-your-website",
    category: "reviews",
    title: "Show reviews on your website",
    summary: "Turn your best 5-star reviews into testimonials on your storefront.",
    keywords: "testimonials show website storefront approve reviews five star display social proof",
    updated: "2026-07-04",
    body: (
      <>
        <P>Your happiest customers can become testimonials on your store.</P>
        <H>Approve your best reviews</H>
        <OL>
          <li>Open <strong>Reviews → Feedback</strong> and go to the <strong>Testimonials</strong> tab.</li>
          <li>Tick <strong>Show on site</strong> for the reviews you want to feature.</li>
        </OL>
        <H>Turn it on for your store</H>
        <P>In <strong>Reviews → Connect Google</strong>, switch on <strong>Show approved reviews on my website</strong>. Your approved 5-star reviews then appear on your storefront as social proof.</P>
        <Tip>Only reviews you approve are shown — you stay in full control of what customers see.</Tip>
      </>
    ),
    related: ["private-feedback", "connect-google-and-go-live"],
  },
];
