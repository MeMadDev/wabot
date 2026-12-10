"use client";

import { useVertical } from "@/components/VerticalProvider";

// The one page header for CRM screens: eyebrow, title, an optional line under it and
// actions beside it (they wrap below on phones). Pet mode uses the pet scale (mono
// eyebrow, display h1 up to 32px) so Today, the pet tools and the shared pages match;
// the standard CRM keeps its scale.

export default function PageHeader({
  eyebrow,
  title,
  sub,
  actions,
}: {
  eyebrow: React.ReactNode;
  title: React.ReactNode;
  sub?: React.ReactNode;
  actions?: React.ReactNode;
}) {
  const { isPet } = useVertical();
  return (
    <header className="flex flex-wrap items-end justify-between gap-x-4 gap-y-3">
      <div className="min-w-0">
        <p
          className={isPet ? "pet-mono" : "mb-1 text-xs font-semibold uppercase tracking-wider"}
          style={{ color: "var(--text-muted)" }}
        >
          {eyebrow}
        </p>
        <h1
          className={isPet ? "mt-1 text-2xl font-bold sm:text-[28px] lg:text-[32px]" : "text-2xl font-bold"}
          style={{ color: "var(--text-primary)" }}
        >
          {title}
        </h1>
        {sub && (
          <p className={isPet ? "mt-1 text-[15px]" : "mt-1 text-sm"} style={{ color: isPet ? "var(--text-secondary)" : "var(--text-muted)" }}>
            {sub}
          </p>
        )}
      </div>
      {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
    </header>
  );
}
