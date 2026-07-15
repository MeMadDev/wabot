// Marketing — the paid-ads pillar. Not built yet: this is a coming-soon teaser that
// lists the channels we're bringing (Meta Ads, Google Ads, unified Analytics). WhatsApp
// template broadcasts moved to /broadcasts; the unified audience lives under /customers.

function IconMeta() {
  return (
    <svg className="w-5 h-5" fill="currentColor" viewBox="0 0 24 24">
      <path d="M6.9 4C3.7 4 2 6.9 2 10.2c0 3.3 1.7 6.2 4.9 6.2 1.9 0 3.1-1.1 4.4-3.2.6-1 1.2-2.1 1.8-3.2.5.9 1.1 2 1.6 2.9 1.5 2.5 2.7 3.5 4.5 3.5 3 0 4.3-2.9 4.3-6.1C23 6.9 21.3 4 18.1 4c-1.7 0-3 1-4.4 3.2-.5.8-1 1.7-1.5 2.6-.5-.9-1-1.8-1.5-2.6C9.4 5 8.2 4 6.9 4zm.2 2.3c.9 0 1.7.8 2.7 2.4l.6 1c-.4.7-.8 1.5-1.2 2.1-1.1 1.9-1.8 2.5-2.7 2.5-1.5 0-2.3-1.7-2.3-3.8 0-2.2.9-4.2 2.9-4.2zm10.8 0c2 0 2.8 2 2.8 4.1 0 2.1-.7 3.9-2.2 3.9-.9 0-1.5-.6-2.6-2.4l-1.2-2.1.6-1c1-1.7 1.8-2.5 2.6-2.5z" />
    </svg>
  );
}
function IconGoogle() {
  return (
    <svg className="w-5 h-5" viewBox="0 0 24 24">
      <path fill="#4285F4" d="M22.56 12.25c0-.78-.07-1.53-.2-2.25H12v4.26h5.92a5.06 5.06 0 01-2.2 3.32v2.77h3.57c2.08-1.92 3.28-4.74 3.28-8.1z" />
      <path fill="#34A853" d="M12 23c2.97 0 5.46-.98 7.28-2.66l-3.57-2.77c-.98.66-2.23 1.06-3.71 1.06-2.86 0-5.29-1.93-6.15-4.53H2.18v2.84A11 11 0 0012 23z" />
      <path fill="#FBBC05" d="M5.85 14.1a6.6 6.6 0 010-4.2V7.06H2.18a11 11 0 000 9.88l3.67-2.84z" />
      <path fill="#EA4335" d="M12 5.38c1.62 0 3.06.56 4.21 1.64l3.15-3.15A10.5 10.5 0 0012 1a11 11 0 00-9.82 6.06l3.67 2.84C6.71 7.3 9.14 5.38 12 5.38z" />
    </svg>
  );
}
function IconAnalytics() {
  return (
    <svg className="w-5 h-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
      <path strokeLinecap="round" strokeLinejoin="round" d="M9 19v-6m4 6V5m4 14v-9M4 21h16" />
    </svg>
  );
}

const CHANNELS = [
  { icon: <IconMeta />, name: "Meta Ads", desc: "Run Facebook & Instagram campaigns that turn scrollers into customers — set up and optimised for you." },
  { icon: <IconGoogle />, name: "Google Ads", desc: "Show up the moment someone searches for what you sell, with budgets that match your goals." },
  { icon: <IconAnalytics />, name: "Analytics", desc: "One dashboard for what's working across every channel — spend, leads, and sales in one view." },
];

export default function MarketingAds() {
  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-5xl mx-auto animate-fade-up space-y-6">
      <div>
        <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>Ads</p>
        <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Marketing</h1>
        <p className="text-sm mt-1 max-w-2xl" style={{ color: "var(--text-muted)" }}>
          Bring more customers in with paid advertising across Meta and Google, and see the whole picture in one place.
          We&apos;re building this now — it&apos;s coming soon to SmartSeller.
        </p>
      </div>

      <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
        {CHANNELS.map((c) => (
          <div key={c.name} className="rounded-2xl p-5 flex flex-col" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
            <div className="flex items-center justify-between mb-3">
              <span className="grid h-10 w-10 place-items-center rounded-xl" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)", color: "var(--text-secondary)" }}>
                {c.icon}
              </span>
              <span className="text-[10px] font-semibold uppercase tracking-wide px-2 py-0.5 rounded-full" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-muted)" }}>
                Coming soon
              </span>
            </div>
            <h2 className="text-base font-bold" style={{ color: "var(--text-primary)" }}>{c.name}</h2>
            <p className="text-xs mt-1.5 leading-relaxed" style={{ color: "var(--text-muted)" }}>{c.desc}</p>
          </div>
        ))}
      </div>

      <div className="rounded-2xl p-6" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
        <h2 className="text-base font-bold" style={{ color: "var(--text-primary)" }}>While Ads is on the way</h2>
        <p className="text-sm mt-1.5" style={{ color: "var(--text-muted)" }}>
          You can already reach your existing customers for free with WhatsApp broadcasts — send an approved template
          to your opted-in contacts and track delivery. Find it under <span className="font-semibold" style={{ color: "var(--text-secondary)" }}>WhatsApp → Broadcasts</span>.
        </p>
      </div>
    </div>
  );
}
