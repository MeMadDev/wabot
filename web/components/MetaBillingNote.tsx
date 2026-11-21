import { SUPPORT_EMAIL } from "@/lib/config";

// Meta (WhatsApp) bills each business directly for template messages — broadcasts
// and order updates sent outside a 24-hour chat. The business adds a card / funds
// on its own WhatsApp account; SmartSeller never holds that money.
export const META_BILLING_URL = "https://business.facebook.com/billing_hub/payment_settings/";

export default function MetaBillingNote({ compact = false }: { compact?: boolean }) {
  return (
    <div
      className="rounded-xl px-4 py-3 text-xs leading-relaxed"
      style={{ backgroundColor: "var(--brand-soft)", border: "1px solid var(--border)", color: "var(--text-secondary)" }}
    >
      <strong style={{ color: "var(--text-primary)" }}>💳 WhatsApp template fees are paid to Meta.</strong>{" "}
      Broadcasts and order updates sent outside a 24-hour chat are charged by Meta to your own WhatsApp account
      {compact ? "." : " — add a card or funds there before sending, or Meta will block the messages."}{" "}
      <a href={META_BILLING_URL} target="_blank" rel="noopener noreferrer" className="font-semibold underline" style={{ color: "var(--brand)" }}>
        Add payment in Meta →
      </a>
      {!compact && (
        <>
          {" "}Need help? <a href={`mailto:${SUPPORT_EMAIL}`} className="underline">{SUPPORT_EMAIL}</a>
        </>
      )}
    </div>
  );
}
