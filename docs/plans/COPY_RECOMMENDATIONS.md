# COPY_RECOMMENDATIONS.md — titles, descriptions and key copy (current → recommended)

**Status:** 🟡 PROPOSED (2026-11-21) — nothing changed yet; founder picks, then we apply.
**Positioning rule (founder):** SmartSeller is *the assistant that increases your sales*. Do **not** name
WhatsApp (or any channel) in these lines. Keep claims true for Phase 1 (only the sales assistant is
live; Website, Reviews, Instagram, Ads are "coming soon"). Google shows ~55–60 title characters and
~150–155 description characters — the recommended lines fit.

Target search phrases woven in (no channel names): *AI sales assistant*, *small business India*,
*answer customers 24/7*, *more orders / bookings*, *Hindi Hinglish English*.

## 1. Marketing site — smartseller.in (search results + link previews)

| Where | Current | Recommended |
|---|---|---|
| Page title (`site/app/layout.tsx` TITLE) | SmartSeller — Grow Your Business. We'll Handle the Rest. (56) | **SmartSeller — AI Sales Assistant for Small Businesses in India** (60) |
| Meta description (`DESCRIPTION`) | SmartSeller is the Business Growth OS for Indian small businesses — one platform that runs your website, WhatsApp, orders, payments, reviews and marketing for you… (209 — cut off, and lists products that aren't live) | **Turn more enquiries into sales. SmartSeller answers every customer 24/7 in Hindi, Hinglish or English, shares your exact prices and takes orders and bookings.** (153) |
| Link-preview title (Open Graph / Twitter) | same as page title | **SmartSeller — More sales, without more work** |
| Link-preview description | same as meta description | **Your 24/7 AI sales assistant: every customer answered, every lead captured, every order taken. Free to try.** |
| Search data — Organization / SoftwareApplication description (JSON-LD) | same long description (lists website, reviews, marketing) | **SmartSeller is an AI sales assistant for Indian small businesses — it answers customers 24/7, captures leads and takes orders and bookings, so you sell more.** |
| Search data — price (JSON-LD AggregateOffer) | ₹399 – ₹1,999, 6 offers (stale) | Read from the price book: ₹999/month · ₹2,499/3 months · ₹8,999/year (code change, no copy decision) |

## 2. Marketing site — visible copy

| Where | Current | Recommended |
|---|---|---|
| Hero kicker | THE BUSINESS GROWTH OS | **YOUR AI SALES ASSISTANT** |
| Hero headline (H1) | Grow your business. / We'll handle the rest. | Keep the visual slogan, make the H1 searchable: **Sell more. / We'll handle every customer.** (or keep current + add the kicker above as the H1's first line) |
| Hero sub-text | SmartSeller runs it for you — answering every customer, taking every order and booking every appointment on WhatsApp and your website, 24/7 in Hindi, Hinglish or English. | **SmartSeller answers every customer the moment they ask — exact prices, orders and bookings, 24/7 in Hindi, Hinglish or English. You just watch the sales come in.** |
| Hero tagline | More customers. Less work. Smarter decisions. | keep |
| "What SmartSeller does" intro (`Deliverables.tsx`) | …It runs five channels for you — Website, WhatsApp and Reviews live today; Instagram and Marketing next… | **That was SmartSeller selling for you — every question answered, every lead followed up, every order captured, 24/7, like a full sales team without the cost. More channels are coming soon.** |
| Problem section (3 cards) | Messages at 2 AM… / No website that works… / Instagram full of likes… | **Questions at 2 AM go unanswered — that's a lost sale. / Customers ask the price and never hear back. / Leads pile up and nobody follows up.** (all three are Phase 1 problems we solve today) |
| Footer blurb | …The Business Growth OS for Indian businesses: website, WhatsApp, reviews, Instagram and marketing, handled. | **Grow your business. We'll handle the rest. SmartSeller is the AI sales assistant for India's small businesses — every customer answered, every sale captured.** |
| FAQ — "What exactly is SmartSeller?" | …runs your business growth across five channels… Website, WhatsApp and reviews are live today… | **SmartSeller is an AI sales assistant for your business. It answers customers 24/7 in their language, quotes your exact prices from your product list, captures every lead and takes orders and bookings — and you can step in anytime. Website, reviews, Instagram and ads are coming soon.** |
| "Deliver" lifecycle step | Order & delivery updates · Asks for a Google review · Collects private feedback | **Order & booking updates · Follow-ups that bring customers back** (reviews → "coming soon") |
| Footer links About us / Blog / Careers | link to `#` (dead) | Remove until pages exist, or add a real About + Contact page |

## 3. CRM — app.smartseller.in (shared links)

| Page | Current title / description | Recommended |
|---|---|---|
| All CRM pages (default) | SmartSeller — CRM Dashboard / Manage your WhatsApp AI bot, products, orders, and conversations. | **SmartSeller — Your sales dashboard** / **See every customer, lead and order in one place.** |
| Signup | (same default) | **Start free — SmartSeller** / **Set up your AI sales assistant in minutes. Free to try, pay only when you go live.** |
| Login | (same default) | **Log in — SmartSeller** / (CRM pages stay out of search; this is for shared links) |

## 4. Pages to add later (SEO growth, no WhatsApp in the slugs)
`/pricing` · `/ai-sales-assistant` · industry pages `/for/salons`, `/for/hotels`, `/for/boutiques`,
`/for/clinics`, `/for/restaurants`, `/for/home-chefs`, `/for/tuition` · public help center at
`smartseller.in/help` · Hindi/Hinglish versions with `hreflang` · About + Contact.

## 5. Not copy, but required for SEO (founder action)
In Vercel → site project → Domains, make **smartseller.in** the primary domain (www → redirects to it).
Today it's the other way round while every canonical/sitemap tag says `smartseller.in`.
