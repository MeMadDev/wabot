// One status pill for plan and account states (Billing, Settings, the admin panel): a
// tone from the theme tokens, so it reads in light, dark and pet mode with no hex.

export type StatusTone = "success" | "info" | "warn" | "danger" | "muted";

export const STATUS_TONE: Record<StatusTone, { bg: string; fg: string }> = {
  success: { bg: "var(--success-soft)", fg: "var(--success)" },
  info: { bg: "var(--info-soft)", fg: "var(--info)" },
  warn: { bg: "var(--warn-soft)", fg: "var(--warn)" },
  danger: { bg: "var(--danger-soft)", fg: "var(--danger)" },
  muted: { bg: "var(--bg-hover)", fg: "var(--text-muted)" },
};

/** A plan's state as a pill (Billing plan cards, Settings → Your products). */
export const PLAN_STATE: Record<string, { label: string; tone: StatusTone }> = {
  active: { label: "Active", tone: "success" },
  test: { label: "Testing — free", tone: "info" },
  past_due: { label: "Renewal due", tone: "warn" },
  canceled: { label: "Canceled", tone: "muted" },
  none: { label: "Not added", tone: "muted" },
};
/** WhatsApp AI while SmartSeller Pets covers it (trial or active). */
export const INCLUDED_STATE = { label: "Included", tone: "success" as StatusTone };
/** Given free by an admin (no payment, no end date). */
export const GRANTED_STATE = { label: "Free (admin-granted)", tone: "info" as StatusTone };

export default function StatusBadge({ tone, children, className = "" }: { tone: StatusTone; children: React.ReactNode; className?: string }) {
  const t = STATUS_TONE[tone];
  return (
    <span
      className={`inline-flex shrink-0 items-center rounded-full px-2.5 py-0.5 text-[11px] font-semibold ${className}`}
      style={{ backgroundColor: t.bg, color: t.fg }}
    >
      {children}
    </span>
  );
}
