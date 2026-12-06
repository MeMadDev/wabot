// FAQ content — one source of truth shared by the on-page accordion (Faq.tsx) and the
// FAQPage JSON-LD emitted from the (server) layout. Kept in a plain (non-"use client")
// module so the server layout imports the real array, not a client-reference proxy.
// Honest by rule: only describe what the product genuinely does today.
export const FAQS: { q: string; a: string }[] = [
  {
    q: "What exactly is SmartSeller?",
    a: "It's one platform that runs your business growth across five channels: your website, WhatsApp, reviews, Instagram and marketing, all in one place. Website, WhatsApp and reviews are live today; Instagram and marketing are coming soon. SmartSeller handles the repetitive work (answering customers, taking orders, following up) while you stay in control.",
  },
  {
    q: "Is it really free to start?",
    a: "Yes. Build and test everything free, with no credit card. You only pay when you're ready to take a channel live — publish your website, connect WhatsApp, or switch on reviews.",
  },
  {
    q: "Do I need any tech skills?",
    a: "No. If you can use WhatsApp, you can use SmartSeller. You describe your business and we build the website and the bot for you — no code, no designers.",
  },
  {
    q: "Does it reply in Hindi and Hinglish?",
    a: "Yes. Your customers are answered in Hindi, Hinglish or English — whatever language they message you in.",
  },
  {
    q: "Will my website show up on Google?",
    a: "Yes. Every storefront is SEO-ready and gets its own address (yourshop.smartseller.in), built to rank for your business name and your city.",
  },
  {
    q: "How do Google reviews work?",
    a: "You get a scan-to-review QR code for your counter, bills or deliveries. Customers scan it, SmartSeller drafts an honest review that matches their rating and takes them straight to your Google page. Anyone who'd rather tell you privately can send feedback only you see instead.",
  },
  {
    q: "How does pricing work?",
    a: "Start with the channels you need and add more anytime, or get All-Access for everything at one price — see the Pricing section above for current rates. Nothing is charged automatically; you decide when to go live.",
  },
  {
    q: "Can my staff reply too?",
    a: "Yes. SmartSeller handles enquiries automatically, and you or your staff can step into any conversation from the dashboard whenever you like. You're always in control.",
  },
];
