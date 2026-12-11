import { SUPPORT_EMAIL } from "@/lib/config";

// Meta (WhatsApp) bills each business directly for template messages — broadcasts
// and order updates sent outside a 24-hour chat. The business adds a card / funds
// on its own WhatsApp account; SmartSeller never holds that money.
export const META_BILLING_URL = "https://business.facebook.com/billing_hub/payment_settings/";

/** The calm variant's default line (pet mode): no panel, no amount. */
export const META_FEE_LINE = "WhatsApp (Meta) charges a small fee for each template message. It's paid from your WhatsApp account, not to SmartSeller.";

/** `variant="calm"`: one plain line with the link (pet screens, chat sheets); `text`
 *  replaces that line where a screen needs its own wording. */
export default function MetaBillingNote({ compact = false, variant = "panel", text }: { compact?: boolean; variant?: "panel" | "calm"; text?: React.ReactNode }) {
  if (variant === "calm") {
    return (
      <p className="text-sm" style={{ color: "var(--text-secondary)" }}>
        {text ?? META_FEE_LINE}{" "}
        <a href={META_BILLING_URL} target="_blank" rel="noopener noreferrer" className="font-semibold underline" style={{ color: "var(--link)" }}>
          Add payment in Meta
        </a>
      </p>
    );
  }
  return (
    <div
      className="rounded-xl px-4 py-3 text-xs leading-relaxed"
      style={{ backgroundColor: "var(--brand-soft)", border: "1px solid var(--border)", color: "var(--text-secondary)" }}
    >
      <strong style={{ color: "var(--text-primary)" }}>💳 WhatsApp template fees are paid to Meta.</strong>{" "}
      Broadcasts and order updates sent outside a 24-hour chat are charged by Meta to your own WhatsApp account
      {compact ? "." : " — add a card or funds there before sending, or Meta will block the messages."}{" "}
      <a href={META_BILLING_URL} target="_blank" rel="noopener noreferrer" className="font-semibold underline" style={{ color: "var(--link)" }}>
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
