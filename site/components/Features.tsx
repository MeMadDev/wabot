import React from "react";
import Reveal from "@/components/Reveal";

type Feature = {
  id: string;
  badge: string;
  badgeColor: string;
  iconBg: string;
  title: string;
  description: string;
  points: string[];
  icon: React.ReactNode;
};

const features: Feature[] = [
  {
    id: "website",
    badge: "Live Now",
    badgeColor: "bg-emerald-100 text-emerald-700",
    iconBg: "bg-blue-500",
    title: "AI Website Builder",
    description:
      "A real online store, live in minutes. Describe your business (or speak it) and AI builds a beautiful, SEO-ready storefront with your products — on your own address, with cart, checkout, and payments built in.",
    points: [
      "AI builds your whole site — pick a style, describe, done",
      "Add products & services with prices in minutes",
      "Live on yourshop.smartseller.in instantly",
      "SEO-optimised — ranks on Google for your business + city",
      "Real cart, checkout & payments — not just a brochure",
      "Orders flow into your CRM + WhatsApp updates to customers",
    ],
    icon: (
      <svg className="w-6 h-6 text-white" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
        <path strokeLinecap="round" strokeLinejoin="round" d="M9.75 17L9 20l-1 1h8l-1-1-.75-3M3 13h18M5 17h14a2 2 0 002-2V5a2 2 0 00-2-2H5a2 2 0 00-2 2v10a2 2 0 002 2z" />
      </svg>
    ),
  },
  {
    id: "whatsapp",
    badge: "Live Now",
    badgeColor: "bg-emerald-100 text-emerald-700",
    iconBg: "bg-emerald-500",
    title: "WhatsApp AI Automation",
    description:
      "An AI bot that talks to your customers on WhatsApp — taking orders, booking appointments, sharing price lists, and answering enquiries. In Hindi, Hinglish, or English. Around the clock.",
    points: [
      "AI handles enquiries 24/7, even while you sleep",
      "Takes orders and confirms bookings automatically",
      "Shares your product catalog with exact prices",
      "Staff inbox — you step in anytime",
      "Delivery + read receipts (✓✓) per message",
    ],
    icon: (
      <svg className="w-6 h-6 text-white" fill="currentColor" viewBox="0 0 24 24">
        <path d="M17.472 14.382c-.297-.149-1.758-.867-2.03-.967-.273-.099-.471-.148-.67.15-.197.297-.767.966-.94 1.164-.173.199-.347.223-.644.075-.297-.15-1.255-.463-2.39-1.475-.883-.788-1.48-1.761-1.653-2.059-.173-.297-.018-.458.13-.606.134-.133.298-.347.446-.52.149-.174.198-.298.298-.497.099-.198.05-.371-.025-.52-.075-.149-.669-1.612-.916-2.207-.242-.579-.487-.5-.669-.51-.173-.008-.371-.01-.57-.01-.198 0-.52.074-.792.372-.272.297-1.04 1.016-1.04 2.479 0 1.462 1.065 2.875 1.213 3.074.149.198 2.096 3.2 5.077 4.487.709.306 1.262.489 1.694.625.712.227 1.36.195 1.871.118.571-.085 1.758-.719 2.006-1.413.248-.694.248-1.289.173-1.413-.074-.124-.272-.198-.57-.347m-5.421 7.403h-.004a9.87 9.87 0 01-5.031-1.378l-.361-.214-3.741.982.998-3.648-.235-.374a9.86 9.86 0 01-1.51-5.26c.001-5.45 4.436-9.884 9.888-9.884 2.64 0 5.122 1.03 6.988 2.898a9.825 9.825 0 012.893 6.994c-.003 5.45-4.437 9.884-9.885 9.884m8.413-18.297A11.815 11.815 0 0012.05 0C5.495 0 .16 5.335.157 11.892c0 2.096.547 4.142 1.588 5.945L.057 24l6.305-1.654a11.882 11.882 0 005.683 1.448h.005c6.554 0 11.89-5.335 11.893-11.893a11.821 11.821 0 00-3.48-8.413z" />
      </svg>
    ),
  },
  {
    id: "instagram",
    badge: "Coming Q1 2027",
    badgeColor: "bg-pink-100 text-pink-700",
    iconBg: "bg-gradient-to-br from-purple-500 via-pink-500 to-orange-400",
    title: "Instagram Automation",
    description:
      "Turns Instagram followers into WhatsApp conversations. Comment-to-DM funnels, auto-replies, and story links that push enquiries directly into your AI bot to close the sale.",
    points: [
      "Comment 'PRICE' → auto DM with catalog link",
      "Instagram DM → WhatsApp purchase flow",
      "Auto-reply to every new DM — instantly",
      "Catalog synced from your dashboard",
    ],
    icon: (
      <svg className="w-6 h-6 text-white" fill="currentColor" viewBox="0 0 24 24">
        <path d="M12 2.163c3.204 0 3.584.012 4.85.07 3.252.148 4.771 1.691 4.919 4.919.058 1.265.069 1.645.069 4.849 0 3.205-.012 3.584-.069 4.849-.149 3.225-1.664 4.771-4.919 4.919-1.266.058-1.644.07-4.85.07-3.204 0-3.584-.012-4.849-.07-3.26-.149-4.771-1.699-4.919-4.92-.058-1.265-.07-1.644-.07-4.849 0-3.204.013-3.583.07-4.849.149-3.227 1.664-4.771 4.919-4.919 1.266-.057 1.645-.069 4.849-.069zM12 0C8.741 0 8.333.014 7.053.072 2.695.272.273 2.69.073 7.052.014 8.333 0 8.741 0 12c0 3.259.014 3.668.072 4.948.2 4.358 2.618 6.78 6.98 6.98C8.333 23.986 8.741 24 12 24c3.259 0 3.668-.014 4.948-.072 4.354-.2 6.782-2.618 6.979-6.98.059-1.28.073-1.689.073-4.948 0-3.259-.014-3.667-.072-4.947-.196-4.354-2.617-6.78-6.979-6.98C15.668.014 15.259 0 12 0zm0 5.838a6.162 6.162 0 100 12.324 6.162 6.162 0 000-12.324zM12 16a4 4 0 110-8 4 4 0 010 8zm6.406-11.845a1.44 1.44 0 100 2.881 1.44 1.44 0 000-2.881z" />
      </svg>
    ),
  },
  {
    id: "marketing",
    badge: "Premium Add-on",
    badgeColor: "bg-orange-100 text-orange-700",
    iconBg: "bg-orange-500",
    title: "Digital Marketing",
    description:
      "Google Ads, Meta Ads, WhatsApp broadcasts — managed by experts with a data advantage no agency has. All campaign results alongside your bot analytics in one dashboard.",
    points: [
      "Google local search ads (salon near me)",
      "Meta Ads targeted to your ideal customer",
      "WhatsApp broadcast campaigns to your list",
      "All reporting inside your SmartSeller dashboard",
    ],
    icon: (
      <svg className="w-6 h-6 text-white" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
        <path strokeLinecap="round" strokeLinejoin="round" d="M11 5.882V19.24a1.76 1.76 0 01-3.417.592l-2.147-6.15M18 13a3 3 0 100-6M5.436 13.683A4.001 4.001 0 017 6h1.832c4.1 0 7.625-1.234 9.168-3v14c-1.543-1.766-5.067-3-9.168-3H7a3.988 3.988 0 01-1.564-.317z" />
      </svg>
    ),
  },
];

function CheckMark() {
  return (
    <svg className="w-4 h-4 text-orange-500 mt-0.5 shrink-0" fill="currentColor" viewBox="0 0 20 20">
      <path
        fillRule="evenodd"
        d="M16.707 5.293a1 1 0 010 1.414l-8 8a1 1 0 01-1.414 0l-4-4a1 1 0 011.414-1.414L8 12.586l7.293-7.293a1 1 0 011.414 0z"
        clipRule="evenodd"
      />
    </svg>
  );
}

export default function Features() {
  return (
    <section id="features" className="py-24 bg-white">
      <div className="max-w-7xl mx-auto px-6 lg:px-8">
        <Reveal className="text-center mb-16">
          <p className="text-orange-500 font-semibold text-sm tracking-wide uppercase mb-3">
            The Platform
          </p>
          <h2 className="text-3xl lg:text-4xl font-bold text-slate-900 mb-4">
            Four things that grow your business.
            <br />
            <span className="text-orange-500">Nothing else.</span>
          </h2>
          <p className="text-lg text-slate-500 max-w-2xl mx-auto">
            Every feature works together. Your website feeds the bot. The bot closes Instagram
            leads. Marketing brings customers back. One platform, not four tools.
          </p>
        </Reveal>

        <div className="grid grid-cols-1 md:grid-cols-2 gap-8">
          {features.map((f, i) => (
            <Reveal key={f.id} delay={i * 0.08}>
            <div
              className={`h-full border rounded-2xl p-8 hover:shadow-xl transition-all ${
                f.id === "marketing"
                  ? "border-orange-200 bg-orange-50/50 hover:shadow-orange-500/5"
                  : "border-slate-200 hover:border-orange-200 hover:shadow-orange-500/5"
              }`}
            >
              <div className="flex items-start gap-4 mb-6">
                <div className={`w-12 h-12 rounded-xl ${f.iconBg} flex items-center justify-center shrink-0`}>
                  {f.icon}
                </div>
                <div className="flex-1 min-w-0">
                  <div className="flex items-center gap-2 flex-wrap mb-1">
                    <h3 className="text-xl font-semibold text-slate-900">{f.title}</h3>
                    <span className={`text-xs font-medium px-2.5 py-0.5 rounded-full ${f.badgeColor}`}>
                      {f.badge}
                    </span>
                  </div>
                  <p className="text-slate-500 text-sm leading-relaxed">{f.description}</p>
                </div>
              </div>

              <ul className="space-y-2.5">
                {f.points.map((pt) => (
                  <li key={pt} className="flex items-start gap-3 text-sm text-slate-600">
                    <CheckMark />
                    <span>{pt}</span>
                  </li>
                ))}
              </ul>
            </div>
            </Reveal>
          ))}
        </div>
      </div>
    </section>
  );
}
