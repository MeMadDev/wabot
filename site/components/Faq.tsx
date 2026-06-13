import Reveal from "@/components/Reveal";

// FAQS is exported so the layout can also emit FAQPage JSON-LD (SEO) from the same
// source — one source of truth for the on-page FAQ and the structured data.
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
    a: "Choose a plan that fits — ₹999, ₹2,499 or ₹4,999 a month. Nothing is charged automatically during the trial; you decide when to continue.",
  },
  {
    q: "Can my staff reply too?",
    a: "Yes. The AI handles enquiries automatically, and you or your staff can step into any conversation from the dashboard whenever you like.",
  },
];

export default function Faq() {
  return (
    <section id="faq" className="py-20 bg-white">
      <div className="max-w-5xl mx-auto px-6 lg:px-8">
        <Reveal className="text-center mb-10">
          <p className="text-orange-500 font-semibold text-sm tracking-wide uppercase mb-3">FAQ</p>
          <h2 className="text-3xl lg:text-4xl font-bold text-slate-900">Questions, answered</h2>
        </Reveal>
        {/* Compact 2-column grid so the section stays tight. */}
        <div className="grid md:grid-cols-2 gap-x-8 gap-y-5">
          {FAQS.map((f, i) => (
            <Reveal key={f.q} delay={(i % 2) * 0.05}>
              <div>
                <h3 className="font-semibold text-slate-900 text-sm">{f.q}</h3>
                <p className="mt-1.5 text-slate-600 text-sm leading-relaxed">{f.a}</p>
              </div>
            </Reveal>
          ))}
        </div>
      </div>
    </section>
  );
}
