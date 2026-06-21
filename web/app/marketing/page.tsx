import { SUPPORT_EMAIL } from "@/lib/config";

export default function Marketing() {
  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-5xl mx-auto animate-fade-up">
      <div className="mb-8">
        <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>Marketing</p>
        <h1 className="text-2xl font-bold text-white">Digital Marketing</h1>
      </div>

      <div
        className="rounded-2xl p-4 sm:p-6 lg:p-8 max-w-2xl"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      >
        {/* Icon */}
        <div
          className="w-14 h-14 rounded-2xl flex items-center justify-center mb-6"
          style={{ backgroundColor: "rgba(84, 72, 217,0.12)" }}
        >
          <svg className="w-7 h-7 text-orange-400" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
            <path strokeLinecap="round" strokeLinejoin="round" d="M11 5.882V19.24a1.76 1.76 0 01-3.417.592l-2.147-6.15M18 13a3 3 0 100-6M5.436 13.683A4.001 4.001 0 017 6h1.832c4.1 0 7.625-1.234 9.168-3v14c-1.543-1.766-5.067-3-9.168-3H7a3.988 3.988 0 01-1.564-.317z" />
          </svg>
        </div>

        <div className="flex items-center gap-3 mb-4 flex-wrap">
          <h2 className="text-xl font-bold text-white">Google Ads · Meta Ads · Broadcasts</h2>
          <span
            className="text-xs font-semibold px-2.5 py-0.5 rounded-full"
            style={{ backgroundColor: "rgba(84, 72, 217,0.12)", color: "var(--brand)" }}
          >
            Premium Add-on
          </span>
        </div>

        <p className="text-sm mb-6 leading-relaxed" style={{ color: "var(--text-secondary)" }}>
          Google and Meta Ads managed by experts — with a data advantage no agency has.
          Because your platform already tracks your conversations, orders, and products, we know what actually
          converts for your business and can target ads better than any generic agency.
        </p>

        <div className="space-y-3 mb-8">
          {[
            { icon: "🔍", label: "Google local search ads — 'salon near me', 'boutique in [city]'" },
            { icon: "📣", label: "Meta Ads targeted to your ideal customer profile" },
            { icon: "📲", label: "WhatsApp broadcast campaigns to your customer list" },
            { icon: "📊", label: "All campaign reporting inside your SmartSeller dashboard" },
          ].map((f) => (
            <div key={f.label} className="flex items-start gap-3">
              <span className="text-lg shrink-0">{f.icon}</span>
              <span className="text-sm" style={{ color: "var(--text-secondary)" }}>{f.label}</span>
            </div>
          ))}
        </div>

        <div
          className="rounded-xl p-4 mb-4"
          style={{ backgroundColor: "rgba(84, 72, 217,0.08)", border: "1px solid rgba(84, 72, 217,0.2)" }}
        >
          <p className="text-sm font-semibold text-orange-300 mb-1">Why this works better than a generic agency</p>
          <p className="text-sm" style={{ color: "var(--text-secondary)" }}>
            Your platform data — conversations, orders, popular products — gives us an unfair advantage.
            We know which messages convert for businesses like yours. That means lower cost-per-lead and better results.
          </p>
        </div>

        <a
          href={`mailto:${SUPPORT_EMAIL}`}
          className="inline-flex items-center gap-2 px-6 py-3 rounded-xl text-sm font-semibold text-white transition-all hover:opacity-90"
          style={{ backgroundColor: "var(--brand)" }}
        >
          Get in touch →
        </a>
        <p className="text-xs mt-3" style={{ color: "var(--text-muted)" }}>
          Available as an add-on from ₹5,000/month + ad spend. We&apos;ll set up a free strategy call first.
        </p>
      </div>
    </div>
  );
}
