"use client";

// MissingTemplateRefsCallout — an inline amber advisory shown inside the Templates
// section when the Behaviour prompt names a template that no longer exists. Advisory
// only (never blocks Publish); returns null when there is nothing to warn about.

function Chip({ children }: { children: React.ReactNode }) {
  return (
    <code
      className="rounded-md px-1.5 py-0.5 font-mono text-xs break-words"
      style={{
        backgroundColor: "var(--bg-card)",
        border: "1px solid var(--warn-border)",
        overflowWrap: "anywhere",
      }}
    >
      {children}
    </code>
  );
}

function MoreChip({ count }: { count: number }) {
  return (
    <span
      className="rounded-md px-1.5 py-0.5 text-xs"
      style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--warn-border)", color: "var(--text-secondary)" }}
    >
      +{count} more
    </span>
  );
}

const btnCls = "min-h-11 text-xs font-semibold hover:underline underline-offset-2";
const btnStyle = { color: "var(--brand)", backgroundColor: "transparent" };

export default function MissingTemplateRefsCallout({
  missing,
  onEditInstructions,
  onReadd,
}: {
  missing: string[];
  onEditInstructions: () => void;
  onReadd: (name: string) => void;
}) {
  if (missing.length === 0) return null;

  const one = missing.length === 1;
  const shown = missing.slice(0, 6);
  const overflow = missing.length - shown.length;

  return (
    <div
      role="status"
      aria-live="polite"
      className="flex gap-3 rounded-xl p-4"
      style={{ backgroundColor: "var(--warn-soft)", border: "1px solid var(--warn-border)" }}
    >
      <svg
        aria-hidden
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth={2}
        strokeLinecap="round"
        strokeLinejoin="round"
        className="h-4 w-4 flex-shrink-0 mt-0.5"
        style={{ color: "var(--warn)" }}
      >
        <path d="M10.29 3.86 1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0Z" />
        <line x1="12" y1="9" x2="12" y2="13" />
        <line x1="12" y1="17" x2="12.01" y2="17" />
      </svg>

      <div className="min-w-0">
        <p className="text-sm font-semibold" style={{ color: "var(--warn)" }}>
          {one
            ? "Your instructions mention a template that no longer exists"
            : "Your instructions mention templates that no longer exist"}
        </p>

        {one ? (
          <p className="text-sm mt-1" style={{ color: "var(--text-secondary)" }}>
            Your bot&apos;s instructions (the Behaviour prompt above) tell it to send the{" "}
            <Chip>{missing[0]}</Chip> template, but no template has that name anymore — so your
            bot may not reply when a customer triggers it. Fix it by re-adding a template named{" "}
            <Chip>{missing[0]}</Chip> below, or editing your instructions to remove the mention.
          </p>
        ) : (
          <div className="text-sm mt-1" style={{ color: "var(--text-secondary)" }}>
            <p>
              Your bot&apos;s instructions (the Behaviour prompt above) tell it to send these
              templates, but no template has these names anymore — so your bot may not reply when a
              customer triggers them:
            </p>
            <div className="mt-2 flex flex-wrap gap-1.5">
              {shown.map((n) => (
                <Chip key={n.toLowerCase()}>{n}</Chip>
              ))}
              {overflow > 0 && <MoreChip count={overflow} />}
            </div>
            <p className="mt-2">
              Fix it by re-adding the missing templates below, or editing your instructions to
              remove the mentions.
            </p>
          </div>
        )}

        <div className="flex flex-wrap gap-2 mt-3">
          <button type="button" onClick={onEditInstructions} className={btnCls} style={btnStyle}>
            Edit instructions
          </button>
          {one && (
            <button type="button" onClick={() => onReadd(missing[0])} className={btnCls} style={btnStyle}>
              Re-add &ldquo;{missing[0]}&rdquo;
            </button>
          )}
        </div>
      </div>
    </div>
  );
}
