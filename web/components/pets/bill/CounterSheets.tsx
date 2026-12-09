"use client";

import Link from "next/link";
import type { Bill, Pet } from "@/lib/petApi";
import type { DraftLine } from "@/lib/pets/bill";
import BillSheet from "../BillSheet";
import { SheetFrame } from "../ui";
import { AddPetSheet, type PetOwner } from "../PetSheets";
import { LineSheet, QuickItemSheet } from "./BillSheets";

// The counter bill's sheets, one at a time: edit a line, quick item, add a pet, the
// "edit anyway?" confirm for an unknown send, and a session bill's read-only view.

export type Sheet = { kind: "line"; key: string } | { kind: "quick" } | { kind: "pet" } | { kind: "edit-confirm" } | { kind: "bill"; bill: Bill } | null;

export default function CounterSheets({
  sheet,
  onClose,
  lines,
  pets,
  owner,
  sessionBills,
  onSaveLine,
  onRemoveLine,
  onAddQuick,
  onPetCreated,
  onEditAnyway,
}: {
  sheet: Sheet;
  onClose: () => void;
  lines: DraftLine[];
  pets: Pet[];
  owner: PetOwner;
  sessionBills: Bill[];
  onSaveLine: (l: DraftLine) => void;
  onRemoveLine: (key: string) => void;
  onAddQuick: (l: DraftLine) => void;
  onPetCreated: (p: Pet) => void;
  onEditAnyway: () => void;
}) {
  if (!sheet) return null;
  switch (sheet.kind) {
    case "line": {
      const line = lines.find((l) => l.key === sheet.key);
      return line ? (
        <LineSheet
          line={line}
          pets={pets.map((p) => ({ id: p.id, name: p.name, species: p.species }))}
          onSave={onSaveLine}
          onRemove={() => onRemoveLine(line.key)}
          onClose={onClose}
        />
      ) : null;
    }
    case "quick":
      return <QuickItemSheet onAdd={onAddQuick} onClose={onClose} />;
    case "pet":
      return <AddPetSheet owner={owner} onCreated={onPetCreated} onClose={onClose} />;
    case "edit-confirm":
      return (
        <SheetFrame
          title="Edit this bill?"
          onClose={onClose}
          footer={
            <div className="flex gap-3">
              <Link href="/pet" className="pet-btn-secondary flex h-12 flex-1 items-center justify-center rounded-full text-sm font-semibold">
                Check Today
              </Link>
              <button type="button" onClick={onEditAnyway} className="pet-btn-primary h-12 flex-1 rounded-full text-sm font-semibold">
                Edit anyway
              </button>
            </div>
          }
        >
          <p className="pt-1 text-[15px]" style={{ color: "var(--text-secondary)" }}>
            If the first try went through, editing makes a second bill. Check Today first.
          </p>
        </SheetFrame>
      );
    case "bill":
      return <BillSheet bill={sessionBills.find((b) => b.id === sheet.bill.id) ?? sheet.bill} onClose={onClose} />;
  }
}
