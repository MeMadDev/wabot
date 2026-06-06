export default function Website() {
  return (
    <div className="p-8 max-w-5xl mx-auto animate-fade-up">
      <div className="mb-8">
        <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>Website</p>
        <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Website Builder</h1>
      </div>

      <div
        className="rounded-2xl p-8 max-w-2xl"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      >
        {/* Icon */}
        <div
          className="w-14 h-14 rounded-2xl flex items-center justify-center mb-6"
          style={{ backgroundColor: "rgba(59,130,246,0.12)" }}
        >
          <svg className="w-7 h-7 text-blue-400" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
            <path strokeLinecap="round" strokeLinejoin="round" d="M21 12a9 9 0 01-9 9m9-9a9 9 0 00-9-9m9 9H3m9 9a9 9 0 01-9-9m9 9c1.657 0 3-4.03 3-9s-1.343-9-3-9m0 18c-1.657 0-3-4.03-3-9s1.343-9 3-9m-9 9a9 9 0 019-9" />
          </svg>
        </div>

        <div className="flex items-center gap-3 mb-4 flex-wrap">
          <h2 className="text-xl font-bold" style={{ color: "var(--text-primary)" }}>Your online store, live in minutes</h2>
          <span
            className="text-xs font-semibold px-2.5 py-0.5 rounded-full"
            style={{ backgroundColor: "rgba(59,130,246,0.12)", color: "#60a5fa" }}
          >
            Coming Q3 2026
          </span>
        </div>

        <p className="text-sm mb-6 leading-relaxed" style={{ color: "var(--text-secondary)" }}>
          Your storefront is the face of your business online. We&apos;re building a no-code website
          builder with pre-built templates for salons, boutiques, home chefs, and more — live on your
          own subdomain, SEO-optimised, and connected to your WhatsApp AI bot so customers can
          browse and buy seamlessly.
        </p>

        <div className="space-y-3 mb-8">
          {[
            { icon: "🎨", label: "Pre-built templates for salons, boutiques, clinics, and home chefs" },
            { icon: "🌐", label: "Live on yourshop.onlinedukan.in — no domain needed to start" },
            { icon: "🔍", label: "SEO-optimised so Google can find your business" },
            { icon: "🤖", label: "Connected to your WhatsApp AI bot — orders flow right in" },
            { icon: "📦", label: "Product catalogue synced from your OnlineDukan dashboard" },
          ].map((f) => (
            <div key={f.label} className="flex items-start gap-3">
              <span className="text-lg shrink-0">{f.icon}</span>
              <span className="text-sm" style={{ color: "var(--text-secondary)" }}>{f.label}</span>
            </div>
          ))}
        </div>

        <div
          className="rounded-xl p-4 text-sm"
          style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border-soft)" }}
        >
          <p className="font-medium mb-1" style={{ color: "var(--text-primary)" }}>Want early access?</p>
          <p style={{ color: "var(--text-muted)" }}>
            We&apos;re rolling out the Website Builder to our Growth plan customers first.
            Write to us at{" "}
            <a
              href="mailto:hello@onlinedukan.in"
              style={{ color: "var(--brand)" }}
            >
              hello@onlinedukan.in
            </a>{" "}
            to get on the waitlist.
          </p>
        </div>
      </div>
    </div>
  );
}
