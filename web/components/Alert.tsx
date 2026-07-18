"use client";

import { useState } from "react";
import Link from "next/link";

type Variant = "error" | "warning" | "info" | "success";
type Size = "sm" | "md";

// Each variant maps to a theme-aware token family (defined in globals.css for both
// dark :root and [data-theme="light"]) — accent (icon + border weight), soft fill, border.
const TOKENS: Record<Variant, { accent: string; soft: string; border: string }> = {
  error: { accent: "--danger", soft: "--danger-soft", border: "--danger-border" },
  warning: { accent: "--warn", soft: "--warn-soft", border: "--warn-border" },
  info: { accent: "--info", soft: "--info-soft", border: "--info-border" },
  success: { accent: "--success", soft: "--success-soft", border: "--success-border" },
};

// Lucide stroke glyphs per variant, drawn in a 24×24 viewBox at 16px.
const GLYPHS: Record<Variant, React.ReactNode> = {
  error: (
    <>
      <circle cx="12" cy="12" r="10" />
      <line x1="12" x2="12" y1="8" y2="12" />
      <line x1="12" x2="12.01" y1="16" y2="16" />
    </>
  ),
  warning: (
    <>
      <path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3Z" />
      <path d="M12 9v4" />
      <path d="M12 17h.01" />
    </>
  ),
  info: (
    <>
      <circle cx="12" cy="12" r="10" />
      <path d="M12 16v-4" />
      <path d="M12 8h.01" />
    </>
  ),
  success: (
    <>
      <circle cx="12" cy="12" r="10" />
      <path d="m9 12 2 2 4-4" />
    </>
  ),
};

export default function Alert({
  variant = "info",
  size = "md",
  title,
  children,
  action,
  dismissible = false,
  onDismiss,
  icon,
  role,
  className = "",
}: {
  variant?: Variant;
  size?: Size;
  title?: string;
  children?: React.ReactNode;
  action?: { label: string; href?: string; onClick?: () => void };
  dismissible?: boolean;
  onDismiss?: () => void;
  icon?: React.ReactNode | false;
  role?: "alert" | "status";
  className?: string;
}) {
  const [hidden, setHidden] = useState(false);
  if (hidden) return null;

  const t = TOKENS[variant];
  const sm = size === "sm";
  const resolvedRole = role ?? (variant === "error" || variant === "warning" ? "alert" : "status");
  const ariaLive = resolvedRole === "alert" ? "assertive" : "polite";
  const textSize = sm ? 13 : 14;

  const showIcon = icon !== false;
  const glyph = icon ? (
      icon
    ) : (
      <svg
        width="16"
        height="16"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth={2}
        strokeLinecap="round"
        strokeLinejoin="round"
        aria-hidden
      >
        {GLYPHS[variant]}
      </svg>
    );

  return (
    <div
      role={resolvedRole}
      aria-live={ariaLive}
      className={`flex items-start gap-3 ${sm ? "px-3 py-2 rounded-lg" : "px-4 py-3 rounded-xl"} ${className}`}
      style={{ backgroundColor: `var(${t.soft})`, border: `1px solid var(${t.border})` }}
    >
      {showIcon && (
        <span className="shrink-0 mt-0.5" style={{ color: `var(${t.accent})` }} aria-hidden>
          {glyph}
        </span>
      )}

      <div className="flex-1 min-w-0 break-words" style={{ fontSize: textSize }}>
        {title && (
          <p className="font-semibold" style={{ color: "var(--text-primary)" }}>
            {title}
          </p>
        )}
        {children != null && (
          <div className={title ? "mt-0.5" : ""} style={{ color: "var(--text-secondary)", fontWeight: 400 }}>
            {children}
          </div>
        )}
        {/* py-3 + cancelling negative margins = a ≥44px tap target with the same visual layout */}
        {action &&
          (action.href ? (
            <Link href={action.href} className="-mt-1.5 -mb-3 inline-block py-3 font-semibold leading-5 underline" style={{ color: "var(--brand)" }}>
              {action.label}
            </Link>
          ) : (
            <button type="button" onClick={action.onClick} className="-mt-1.5 -mb-3 inline-block py-3 font-semibold leading-5 underline" style={{ color: "var(--brand)" }}>
              {action.label}
            </button>
          ))}
      </div>

      {dismissible && (
        <button
          type="button"
          aria-label="Dismiss"
          onClick={() => {
            setHidden(true);
            onDismiss?.();
          }}
          className="h-11 w-11 grid place-items-center rounded-lg shrink-0 -my-2 -mr-2 transition-colors text-[var(--text-muted)] hover:text-[var(--text-secondary)] hover:bg-[var(--bg-hover)]"
        >
          <svg
            width="16"
            height="16"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth={2}
            strokeLinecap="round"
            strokeLinejoin="round"
            aria-hidden
          >
            <path d="M18 6 6 18" />
            <path d="m6 6 12 12" />
          </svg>
        </button>
      )}
    </div>
  );
}
