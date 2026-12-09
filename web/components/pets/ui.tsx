"use client";

// Small building blocks shared by the pet screens (Today, Counter bill, pet settings):
// the card surface, the bottom sheet frame (Modal `sheet`), the receipt chip and the
// receipt reason line. Copy for receipts lives in lib/pets/receipt.ts only.

import Link from "next/link";
import Modal from "@/components/Modal";
import type { BillReceipt, PetSpecies } from "@/lib/petApi";
import { receiptChip, receiptReason, type ReceiptTone, type ReasonCopy } from "@/lib/pets/receipt";
import { IconAlert, IconCat, IconCheckDouble, IconClock, IconDog, IconPawPrint, IconX } from "./PetIcons";

export const CARD_STYLE: React.CSSProperties = {
  backgroundColor: "var(--bg-card)",
  border: "1px solid var(--border)",
  borderRadius: "var(--radius-card, 1rem)",
};

export function PetCard({ className = "", children, ...rest }: React.HTMLAttributes<HTMLElement> & { className?: string }) {
  return (
    <section className={className} style={CARD_STYLE} {...rest}>
      {children}
    </section>
  );
}

/** A bottom sheet under 640px, a centred dialog from sm up. */
export function SheetFrame({
  title,
  onClose,
  children,
  footer,
}: {
  title: string;
  onClose: () => void;
  children: React.ReactNode;
  footer?: React.ReactNode;
}) {
  return (
    <Modal
      sheet
      label={title}
      onClose={onClose}
      className="flex w-full max-h-[92dvh] flex-col overflow-hidden rounded-t-[24px] sm:max-w-md sm:rounded-[24px]"
      style={{ backgroundColor: "var(--bg-card)" }}
    >
      <div className="flex items-center justify-between gap-3 px-5 pt-4 pb-2">
        <h2 className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>{title}</h2>
        <button
          type="button"
          onClick={onClose}
          aria-label="Close"
          className="-mr-2 grid h-11 w-11 place-items-center rounded-full transition-colors hover:bg-(--bg-hover)"
          style={{ color: "var(--text-secondary)" }}
        >
          <IconX className="h-5 w-5" />
        </button>
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto px-5 pb-4">{children}</div>
      {footer && (
        <div className="px-5 pt-3" style={{ borderTop: "1px solid var(--border-soft)", paddingBottom: "max(1rem, env(safe-area-inset-bottom))" }}>
          {footer}
        </div>
      )}
    </Modal>
  );
}

const TONE: Record<ReceiptTone, { bg: string; fg: string; bd: string }> = {
  neutral: { bg: "var(--bg-hover)", fg: "var(--text-secondary)", bd: "var(--border)" },
  success: { bg: "var(--success-soft)", fg: "var(--success)", bd: "var(--success-border)" },
  warn: { bg: "var(--warn-soft)", fg: "var(--warn)", bd: "var(--warn-border)" },
  danger: { bg: "var(--danger-soft)", fg: "var(--danger)", bd: "var(--danger-border)" },
};

export function ToneChip({ tone, icon, children }: { tone: ReceiptTone; icon?: React.ReactNode; children: React.ReactNode }) {
  const t = TONE[tone];
  return (
    <span
      className="inline-flex items-center gap-1 whitespace-nowrap rounded-full px-2 py-0.5 text-xs font-semibold"
      style={{ backgroundColor: t.bg, color: t.fg, border: `1px solid ${t.bd}` }}
    >
      {icon}
      {children}
    </span>
  );
}

/** Receipt status chip: icon + word, never colour alone. A voided bill reads "Undone". */
export function ReceiptChip({ receipt, billStatus }: { receipt?: BillReceipt; billStatus?: string }) {
  if (billStatus === "cancelled") return <ToneChip tone="neutral" icon={<IconX className="h-3 w-3" />}>Undone</ToneChip>;
  if (!receipt) return null;
  const c = receiptChip(receipt.status);
  const icon =
    receipt.status === "sent" ? (
      <IconCheckDouble className="h-3.5 w-3.5" />
    ) : receipt.status === "queued" || receipt.status === "sending" || receipt.status === "delayed" ? (
      <IconClock className="h-3 w-3" />
    ) : (
      <IconAlert className="h-3 w-3" />
    );
  return (
    <ToneChip tone={c.tone} icon={icon}>
      <span className="sr-only">Receipt: </span>
      {c.label}
    </ToneChip>
  );
}

/** The fix link for a reason (Settings, Billing, Setup), or a button when the action is local. */
export function ReasonAction({ reason, onFocusPhone }: { reason: ReasonCopy; onFocusPhone?: () => void }) {
  const a = reason.action;
  if (!a) return null;
  const cls = "inline-flex min-h-[44px] items-center text-sm font-semibold underline underline-offset-2";
  if ("href" in a) {
    return (
      <Link href={a.href} className={cls} style={{ color: "var(--brand)" }}>
        {a.label}
      </Link>
    );
  }
  if (!onFocusPhone) return null;
  return (
    <button type="button" onClick={onFocusPhone} className={cls} style={{ color: "var(--brand)" }}>
      {a.label}
    </button>
  );
}

/** Reason copy + its action for a receipt that isn't on its way. Renders nothing otherwise. */
export function ReceiptReason({ receipt, billStatus, onFocusPhone }: { receipt?: BillReceipt; billStatus?: string; onFocusPhone?: () => void }) {
  const r = receiptReason(receipt, billStatus);
  if (!r) return null;
  return (
    <div className="text-sm" style={{ color: "var(--text-secondary)" }}>
      <p>{r.copy}</p>
      <ReasonAction reason={r} onFocusPhone={onFocusPhone} />
    </div>
  );
}

export function SpeciesIcon({ species, className = "h-4 w-4" }: { species: PetSpecies | string; className?: string }) {
  if (species === "dog") return <IconDog className={className} />;
  if (species === "cat") return <IconCat className={className} />;
  return <IconPawPrint className={className} />;
}
