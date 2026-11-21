"use client";

export type CheckoutItem = {
  sku: string;
  name: string;
  icon: string;
  pricePaise: number;
  period: "monthly" | "quarterly" | "yearly";
  features: string[];
};

// A branded, trustable checkout summary shown BEFORE the Razorpay card sheet opens,
// so the payment flow feels premium and in-brand (Razorpay only handles card entry).
export default function CheckoutModal({
  item,
  busy,
  onPay,
  onClose,
}: {
  item: CheckoutItem | null;
  busy: boolean;
  onPay: () => void;
  onClose: () => void;
}) {
  if (!item) return null;
  const isMonthly = item.period === "monthly";
  const amount = `₹${Math.round(item.pricePaise / 100).toLocaleString("en-IN")}`;
  const term = item.period === "quarterly" ? "3 months" : "1 year";
  const billedLabel = isMonthly ? "billed monthly · auto-renews" : `one payment · ${term}`;

  return (
    <div className="fixed inset-0 z-[100] flex items-center justify-center p-4" role="dialog" aria-modal="true">
      <button aria-label="Close" onClick={onClose} className="absolute inset-0 bg-black/60 backdrop-blur-sm" />
      {/* max-h + overflow-y-auto: scrolls instead of clipping on short phones; overflow-auto
          still clips children to the rounded corners, so the design is unchanged when it fits. */}
      <div className="relative w-full max-w-md max-h-[90dvh] overflow-y-auto rounded-2xl animate-fade-up" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
        {/* Header */}
        <div className="px-6 pt-6 pb-5" style={{ background: "linear-gradient(135deg, rgba(84, 72, 217,0.12), transparent)" }}>
          <div className="flex items-center gap-3">
            <div className="w-11 h-11 rounded-xl grid place-items-center text-2xl" style={{ backgroundColor: "var(--brand-soft)" }}>{item.icon}</div>
            <div>
              <p className="text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--brand)" }}>Go live</p>
              <h2 className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>{item.name}</h2>
            </div>
          </div>
        </div>

        <div className="px-6 pb-6 space-y-4">
          {/* What you get */}
          {item.features.length > 0 && (
            <ul className="space-y-1.5">
              {item.features.map((f) => (
                <li key={f} className="flex items-start gap-2 text-sm" style={{ color: "var(--text-secondary)" }}>
                  <svg className="mt-0.5 h-4 w-4 shrink-0" fill="none" viewBox="0 0 24 24" stroke="#10b981" strokeWidth={2.5}><path strokeLinecap="round" strokeLinejoin="round" d="M5 13l4 4L19 7" /></svg>
                  {f}
                </li>
              ))}
            </ul>
          )}

          {/* Order summary */}
          <div className="rounded-xl p-4 space-y-2" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border-soft)" }}>
            <div className="flex items-center justify-between text-sm">
              <span style={{ color: "var(--text-muted)" }}>{item.name} · {billedLabel}</span>
              <span style={{ color: "var(--text-secondary)" }}>{amount}</span>
            </div>
            <div className="flex items-center justify-between pt-2" style={{ borderTop: "1px solid var(--border-soft)" }}>
              <span className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Total today</span>
              <span className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>
                {amount}
                {isMonthly && <span className="text-xs font-normal" style={{ color: "var(--text-muted)" }}>/mo</span>}
              </span>
            </div>
          </div>

          {/* Pay button */}
          <button
            onClick={onPay}
            disabled={busy}
            className="w-full rounded-xl py-3 text-sm font-semibold text-white transition-all hover:opacity-90 disabled:opacity-60 flex items-center justify-center gap-2"
            style={{ backgroundColor: "var(--brand)" }}
          >
            <svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}><path strokeLinecap="round" strokeLinejoin="round" d="M12 15v2m-6 4h12a2 2 0 002-2v-6a2 2 0 00-2-2H6a2 2 0 00-2 2v6a2 2 0 002 2zm10-10V7a4 4 0 00-8 0v4h8z" /></svg>
            {busy ? "Opening secure checkout…" : `Pay ${amount} securely`}
          </button>

          {/* Trust row */}
          <div className="flex items-center justify-center gap-2 text-xs" style={{ color: "var(--text-muted)" }}>
            <svg className="w-3.5 h-3.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}><path strokeLinecap="round" strokeLinejoin="round" d="M9 12l2 2 4-4m5.618-4.016A11.955 11.955 0 0112 2.944a11.955 11.955 0 01-8.618 3.04A12.02 12.02 0 003 9c0 5.591 3.824 10.29 9 11.622 5.176-1.332 9-6.03 9-11.622 0-1.042-.133-2.052-.382-3.016z" /></svg>
            <span>256-bit secure payment by <strong style={{ color: "var(--text-secondary)" }}>Razorpay</strong></span>
          </div>
          <p className="text-center text-[11px]" style={{ color: "var(--text-muted)" }}>
            UPI · Cards · Net Banking · Wallets{isMonthly ? " · Cancel anytime" : item.period === "quarterly" ? " · 3 months, no auto-renew" : " · One year, no auto-renew"}
          </p>
        </div>
      </div>
    </div>
  );
}
