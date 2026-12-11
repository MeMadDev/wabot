// A SmartSeller admin paused this bot (BotConfig.admin_paused): the server keeps it disabled,
// so the owner sees a status, never an Enable control.

export const ADMIN_PAUSED_LABEL = "Paused by SmartSeller";
export const ADMIN_PAUSED_TEXT = "Paused by SmartSeller — replies are off. Contact support to turn them back on.";

export default function AdminPausedNote({ className = "" }: { className?: string }) {
  return (
    <p
      role="status"
      className={`rounded-xl px-3 py-2.5 text-sm ${className}`}
      style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
    >
      {ADMIN_PAUSED_TEXT}
    </p>
  );
}
