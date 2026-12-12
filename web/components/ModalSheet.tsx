"use client";

// ModalSheet: the CRM's dialog frame (MOBILE_UI_AUDIT §1.3). A bottom sheet under 640px,
// a centred dialog from sm up, portalled through Modal (Esc, click-outside, scroll lock).
//
//   <ModalSheet
//     title="New campaign"            // one line in the sticky header (truncates); also the dialog's name
//     onClose={close}                 // 44 x 44 close button, Esc, backdrop tap
//     size="md"                       // "md" = max-w-md (default), "lg" = max-w-2xl, "wide" = max-w-5xl
//     footer={<>                      // sticky footer with the safe-area inset
//       <button className="btn btn-ghost">Cancel</button>
//       <button className="btn btn-secondary">Save draft</button>
//       <button className="btn btn-primary">Send now</button>
//     </>}
//   >
//     ...form with visible labels; the body scrolls...
//   </ModalSheet>
//
// Footer actions: pass them in desktop order, PRIMARY LAST. From 640px they sit in a
// right-aligned row; under 640px they stack full width with the primary on top
// (column-reverse). `footerLayout="plain"` renders the footer node as-is instead.
// Header and footer sit on --bg-card with a --border-soft divider (light and dark).

import type { ReactNode } from "react";
import Modal from "@/components/Modal";

export type ModalSheetSize = "md" | "lg" | "wide";

/** The "stack" footer's action row: full width and primary on top under 640px, a right-aligned
 *  row from 640px. Exported for a `footerLayout="plain"` footer that adds content above it. */
export const FOOTER_STACK = "flex flex-col-reverse gap-2 *:w-full sm:flex-row sm:justify-end sm:*:w-auto";

const WIDTH: Record<ModalSheetSize, string> = {
  md: "sm:max-w-md",
  lg: "sm:max-w-2xl",
  wide: "sm:max-w-5xl",
};

export default function ModalSheet({
  title,
  onClose,
  children,
  footer,
  size = "md",
  footerLayout = "stack",
  headerDivider = true,
  bodyClassName = "px-5 py-4",
}: {
  title: string;
  onClose: () => void;
  children: ReactNode;
  footer?: ReactNode;
  size?: ModalSheetSize;
  footerLayout?: "stack" | "plain";
  headerDivider?: boolean;
  bodyClassName?: string;
}) {
  return (
    <Modal
      sheet
      label={title}
      onClose={onClose}
      className={`flex max-h-[92dvh] w-full flex-col overflow-hidden rounded-t-[24px] sm:rounded-[24px] ${WIDTH[size]}`}
      style={{ backgroundColor: "var(--bg-card)" }}
    >
      <div
        className="flex shrink-0 items-center justify-between gap-3 py-2 pl-5 pr-3"
        style={headerDivider ? { borderBottom: "1px solid var(--border-soft)" } : undefined}
      >
        <h2 className="min-w-0 truncate text-lg font-bold" style={{ color: "var(--text-primary)" }}>
          {title}
        </h2>
        <button
          type="button"
          onClick={onClose}
          aria-label="Close"
          className="grid h-11 w-11 shrink-0 place-items-center rounded-full transition-colors hover:bg-(--bg-hover)"
          style={{ color: "var(--text-secondary)" }}
        >
          <svg className="h-5 w-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2} aria-hidden>
            <path strokeLinecap="round" strokeLinejoin="round" d="M6 6l12 12M18 6L6 18" />
          </svg>
        </button>
      </div>
      <div className={`min-h-0 flex-1 overflow-y-auto ${bodyClassName}`}>{children}</div>
      {footer && (
        <div
          className={`shrink-0 px-5 pt-3 ${
            footerLayout === "stack" ? FOOTER_STACK : ""
          }`}
          style={{ borderTop: "1px solid var(--border-soft)", paddingBottom: "max(1rem, env(safe-area-inset-bottom))" }}
        >
          {footer}
        </div>
      )}
    </Modal>
  );
}
