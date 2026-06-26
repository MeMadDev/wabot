// FAQ content — one source of truth shared by the on-page accordion (Faq.tsx) and the
// FAQPage JSON-LD emitted from the (server) layout. Kept in a plain (non-"use client")
// module so the server layout imports the real array, not a client-reference proxy.
export const FAQS: { q: string; a: string }[] = [
  {
    q: "Is it really free to start?",
    a: "Yes — every plan starts with a free 30-day trial and no credit card. You only pay once you're set up and ready to go live.",
  },
  {
    q: "What's the one-time setup fee?",
    a: "A one-time ₹2,000–5,000 covers catalogue setup, training your AI bot on your business, and launching your website. After that it's just your monthly plan.",
  },
  {
    q: "Do I need any tech skills?",
    a: "No. If you can use WhatsApp, you can use SmartSeller. You describe your business and we build the website and the bot for you — no code, no designers.",
  },
  {
    q: "Does the AI reply in Hindi and Hinglish?",
    a: "Yes. Your bot answers customers in Hindi, Hinglish or English — whatever language they message you in.",
  },
  {
    q: "Will my website show up on Google?",
    a: "Yes. Every storefront is SEO-ready and gets its own address (yourshop.smartseller.in), built to rank for your business name and your city.",
  },
  {
    q: "What happens after the free trial?",
    a: "Pick only the products you need, or get the All-Access bundle — see the Pricing section above for current rates. Nothing is charged automatically during the trial; you decide when to go live.",
  },
  {
    q: "Can my staff reply too?",
    a: "Yes. The AI handles enquiries automatically, and you or your staff can step into any conversation from the dashboard whenever you like.",
  },
];
