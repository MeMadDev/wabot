"use client";

/** The business page's tabs: arrow keys move between them; panels use `panel-{tab}` ids. */
export default function TabBar<T extends string>({
  tabs,
  active,
  labels,
  onChange,
}: {
  tabs: T[];
  active: T;
  labels: Record<T, string>;
  onChange: (t: T) => void;
}) {
  return (
    <div
      role="tablist"
      aria-label="Business sections"
      className="-mx-4 mt-3 flex gap-1 overflow-x-auto px-4 sm:mx-0 sm:px-0"
      style={{ borderBottom: "1px solid var(--border)" }}
      onKeyDown={(e) => {
        if (e.key !== "ArrowRight" && e.key !== "ArrowLeft") return;
        const i = tabs.indexOf(active);
        const next = tabs[(i + (e.key === "ArrowRight" ? 1 : tabs.length - 1)) % tabs.length];
        onChange(next);
        document.getElementById(`tab-${next}`)?.focus();
      }}
    >
      {tabs.map((t) => {
        const on = t === active;
        return (
          <button
            key={t}
            id={`tab-${t}`}
            type="button"
            role="tab"
            aria-selected={on}
            aria-controls={`panel-${t}`}
            tabIndex={on ? 0 : -1}
            onClick={() => onChange(t)}
            className="min-h-11 shrink-0 whitespace-nowrap px-3 text-sm font-semibold -mb-px"
            style={{ color: on ? "var(--text-primary)" : "var(--text-muted)", borderBottom: `2px solid ${on ? "var(--brand)" : "transparent"}` }}
          >
            {labels[t]}
          </button>
        );
      })}
    </div>
  );
}
