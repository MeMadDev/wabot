export default function Instagram() {
  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-5xl mx-auto animate-fade-up">
      <div className="mb-8">
        <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>Instagram</p>
        <h1 className="text-2xl font-bold text-white">Instagram Automation</h1>
      </div>

      <div
        className="rounded-2xl p-4 sm:p-6 lg:p-8 max-w-2xl"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      >
        {/* Icon */}
        <div
          className="w-14 h-14 rounded-2xl flex items-center justify-center mb-6"
          style={{ background: "linear-gradient(135deg, rgba(139,92,246,0.2), rgba(236,72,153,0.2))" }}
        >
          <svg className="w-7 h-7 text-pink-400" fill="currentColor" viewBox="0 0 24 24">
            <path d="M12 2.163c3.204 0 3.584.012 4.85.07 3.252.148 4.771 1.691 4.919 4.919.058 1.265.069 1.645.069 4.849 0 3.205-.012 3.584-.069 4.849-.149 3.225-1.664 4.771-4.919 4.919-1.266.058-1.644.07-4.85.07-3.204 0-3.584-.012-4.849-.07-3.26-.149-4.771-1.699-4.919-4.92-.058-1.265-.07-1.644-.07-4.849 0-3.204.013-3.583.07-4.849.149-3.227 1.664-4.771 4.919-4.919 1.266-.057 1.645-.069 4.849-.069zM12 0C8.741 0 8.333.014 7.053.072 2.695.272.273 2.69.073 7.052.014 8.333 0 8.741 0 12c0 3.259.014 3.668.072 4.948.2 4.358 2.618 6.78 6.98 6.98C8.333 23.986 8.741 24 12 24c3.259 0 3.668-.014 4.948-.072 4.354-.2 6.782-2.618 6.979-6.98.059-1.28.073-1.689.073-4.948 0-3.259-.014-3.667-.072-4.947-.196-4.354-2.617-6.78-6.979-6.98C15.668.014 15.259 0 12 0zm0 5.838a6.162 6.162 0 100 12.324 6.162 6.162 0 000-12.324zM12 16a4 4 0 110-8 4 4 0 010 8zm6.406-11.845a1.44 1.44 0 100 2.881 1.44 1.44 0 000-2.881z" />
          </svg>
        </div>

        <div className="flex items-center gap-3 mb-4 flex-wrap">
          <h2 className="text-xl font-bold text-white">Turn Instagram followers into customers</h2>
          <span
            className="text-xs font-semibold px-2.5 py-0.5 rounded-full"
            style={{ backgroundColor: "rgba(236,72,153,0.12)", color: "#ec4899" }}
          >
            Coming Q1 2027
          </span>
        </div>

        <p className="text-sm mb-6 leading-relaxed" style={{ color: "var(--text-secondary)" }}>
          Instagram is where Indian customers discover small businesses. But Instagram DMs are a dead end.
          This automation bridges Instagram discovery directly into WhatsApp where the sale happens.
        </p>

        <div className="space-y-3 mb-8">
          {[
            { icon: "💬", label: "Comment 'PRICE' → auto DM with your catalogue link" },
            { icon: "📩", label: "Instagram DM → WhatsApp purchase flow automatically" },
            { icon: "⚡", label: "Auto-reply to every new DM — instantly, 24/7" },
            { icon: "🔄", label: "Catalogue synced from your SmartSeller dashboard" },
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
          <p className="text-white font-medium mb-1">Want early access?</p>
          <p style={{ color: "var(--text-muted)" }}>
            We&apos;re rolling out Instagram automation to our Growth plan customers first.
            Upgrade your plan to get notified when it&apos;s ready.
          </p>
        </div>
      </div>
    </div>
  );
}
