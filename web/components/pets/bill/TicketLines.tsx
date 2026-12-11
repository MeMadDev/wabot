"use client";

import { BILL_LIMITS, paiseLabel, unitPaise, type DraftLine } from "@/lib/pets/bill";
import { IconTrash } from "../PetIcons";
import { unitLabel } from "./BillSheets";

// The lines on the ticket (App. B §4.5): name + "₹3,200 each · Bruno" (tap → line sheet),
// a −/+ stepper (− turns into remove at qty 1) and the line estimate.

export default function TicketLines({
  lines,
  petName,
  onQty,
  onOpen,
}: {
  lines: DraftLine[];
  petName: (l: DraftLine) => string | null;
  onQty: (key: string, qty: number) => void;
  onOpen: (key: string) => void;
}) {
  if (!lines.length) {
    return (
      <p className="rounded-2xl px-4 py-5 text-center text-sm" style={{ backgroundColor: "var(--bg-app)", color: "var(--text-muted)" }}>
        Tap a product to add it to the bill.
      </p>
    );
  }
  return (
    <ul className="divide-y divide-(--border-soft)" aria-label="Bill items">
      {lines.map((l) => {
        const u = unitPaise(l);
        const pet = petName(l);
        return (
          <li key={l.key} className="py-2">
            <div className="flex items-center gap-1">
              <button type="button" onClick={() => onOpen(l.key)} className="min-h-11 min-w-0 flex-1 text-left">
                <span className="line-clamp-2 text-[15px] font-semibold leading-snug" style={{ color: "var(--text-primary)" }}>
                  {l.name}
                  {l.quick && <span className="ml-1.5 text-xs font-medium" style={{ color: "var(--text-muted)" }}>(quick)</span>}
                </span>
              </button>
              <div className="flex shrink-0 items-center">
                <button
                  type="button"
                  onClick={() => onQty(l.key, l.qty - 1)}
                  aria-label={l.qty === 1 ? `Remove ${l.name}` : `One less ${l.name}`}
                  className="grid h-11 w-11 place-items-center rounded-full text-lg hover:bg-(--bg-hover)"
                  style={{ color: l.qty === 1 ? "var(--danger)" : "var(--text-primary)" }}
                >
                  {l.qty === 1 ? <IconTrash className="h-4 w-4" /> : "−"}
                </button>
                <span className="pet-tabular w-7 text-center text-[15px] font-semibold" style={{ color: "var(--text-primary)" }} aria-label={`Quantity ${l.qty}`}>
                  {l.qty}
                </span>
                <button
                  type="button"
                  onClick={() => onQty(l.key, l.qty + 1)}
                  disabled={l.qty >= BILL_LIMITS.qty}
                  aria-label={`One more ${l.name}`}
                  className="grid h-11 w-11 place-items-center rounded-full text-lg hover:bg-(--bg-hover) disabled:opacity-40"
                  style={{ color: "var(--text-primary)" }}
                >
                  +
                </button>
              </div>
              <span className="pet-tabular w-[4.75rem] shrink-0 text-right text-[15px] font-semibold" style={{ color: u == null ? "var(--warn)" : "var(--text-primary)" }}>
                {u == null ? "—" : paiseLabel(u * l.qty)}
              </span>
            </div>
            <button type="button" onClick={() => onOpen(l.key)} className="-mt-1 block min-h-8 max-w-full truncate text-left text-sm" style={{ color: u == null ? "var(--warn)" : "var(--text-secondary)" }}>
              {unitLabel(l)}
              {pet ? ` · ${pet}` : ""}
              <span className="ml-1.5 font-semibold" style={{ color: "var(--text-secondary)" }}>
                {u == null ? "›" : "edit ›"}
              </span>
            </button>
          </li>
        );
      })}
    </ul>
  );
}
