// FAQ content — one source of truth shared by the on-page accordion (Faq.tsx) and the
// FAQPage JSON-LD emitted from the (server) layout. Kept in a plain (non-"use client")
// module so the server layout imports the real array, not a client-reference proxy.
// Honest by rule: only describe what the product genuinely does today.
export const FAQS: { q: string; a: string }[] = [
  {
    q: "What exactly is SmartSeller?",
    a: "It's one platform that runs your business growth across five channels: your website, WhatsApp, reviews, Instagram and marketing, all in one place. WhatsApp AI is live today; the website, reviews, Instagram and marketing are coming soon. SmartSeller handles the repetitive work (answering customers, taking orders, following up) while you stay in control.",
  },
  {
    q: "Is it really free to start?",
    a: "Yes. Build and test everything free, with no credit card. You only pay when you're ready to go live on WhatsApp with real customers.",
  },
  {
    q: "Do I need any tech skills?",
    a: "No. If you can use WhatsApp, you can use SmartSeller. You describe your business and we set up your WhatsApp assistant for you — no code, no designers.",
  },
  {
    q: "Does it reply in Hindi and Hinglish?",
    a: "Yes. Your customers are answered in Hindi, Hinglish or English — whatever language they message you in.",
  },
  {
    q: "Will my website show up on Google?",
    a: "The website builder is coming soon. When it launches, every storefront is SEO-ready and gets its own address (yourshop.smartseller.in), built to rank for your business name and your city.",
  },
  {
    q: "How do Google reviews work?",
    a: "Reviews is coming soon. When it launches, you get a scan-to-review QR code for your counter, bills or deliveries. Customers scan it, SmartSeller drafts an honest review that matches their rating and takes them straight to your Google page. Anyone who'd rather tell you privately can send feedback only you see instead.",
  },
  {
    q: "How does pricing work?",
    a: "Start with WhatsApp AI — see the Pricing section above for current rates. Pay monthly with autopay you can cancel anytime, or pay once for 3 months or a year. Building and testing is free; you decide when to go live.",
  },
  {
    q: "Can my staff reply too?",
    a: "Yes. SmartSeller handles enquiries automatically, and you or your staff can step into any conversation from the dashboard whenever you like. You're always in control.",
  },
];
