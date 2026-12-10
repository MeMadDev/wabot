"use client";

import { useId, useState } from "react";
import { inputToPaise, paiseToRupees } from "@/lib/money";
import { BILL_LIMITS, cleanName, LIMIT_COPY, lineKey, paiseLabel, unitPaise, type DraftLine } from "@/lib/pets/bill";
import { Field, FIELD_INPUT, FIELD_LABEL, SheetFrame, SpeciesIcon } from "../ui";

// The counter bill's line sheets (App. B §4.5): edit a line, add a quick item. The
// "+ Pet" sheet lives in ../PetSheets (shared with Customers & pets). Bottom sheets
// under 640px (Modal `sheet`).

function QtyStepper({ id, qty, onChange }: { id: string; qty: number; onChange: (n: number) => void }) {
  const set = (n: number) => onChange(Math.min(BILL_LIMITS.qty, Math.max(1, n || 1)));
  return (
    <div className="flex items-center gap-2">
      <button type="button" aria-label="One less" onClick={() => set(qty - 1)} disabled={qty <= 1} className="pet-btn-secondary grid h-12 w-12 place-items-center rounded-full text-xl">−</button>
      <input
        id={id}
        inputMode="numeric"
        className="pet-input pet-tabular h-12 w-20 text-center text-base"
        value={qty}
        onChange={(e) => set(parseInt(e.target.value.replace(/\D/g, ""), 10))}
      />
      <button type="button" aria-label="One more" onClick={() => set(qty + 1)} disabled={qty >= BILL_LIMITS.qty} className="pet-btn-secondary grid h-12 w-12 place-items-center rounded-full text-xl">+</button>
    </div>
  );
}

const COMMA_HELP = "Use . for paise, e.g. 199.50";

/** A ₹ field accepts digits and one "." (2 decimals). A comma is kept as typed and
 *  makes the field invalid until it's removed: "199,50" must never become ₹19,950,
 *  whether it was pasted or typed key by key, and whatever the comma meant. */
function usePriceField(initial: string) {
  const [price, setPrice] = useState(initial);
  const onChange = (raw: string) => {
    const t = raw.replace(/[^\d.,]/g, "");
    const dot = t.indexOf(".");
    setPrice(t.includes(",") || dot < 0 ? t : t.slice(0, dot + 1) + t.slice(dot + 1).replace(/\./g, "").slice(0, 2));
  };
  return { price, onChange, commaHelp: price.includes(",") ? COMMA_HELP : null };
}

/** The error for a ₹ field, or null when it's valid. Empty is an error (every line
 *  edited here needs a price); a zero price is allowed only when `allowFree`. */
function priceError(raw: string, allowFree: boolean): string | null {
  if (!raw.trim()) return "Enter a price.";
  if (raw.includes(",")) return COMMA_HELP;
  const p = inputToPaise(raw);
  if (isNaN(p)) return "Enter an amount like 450 or 450.50.";
  if (p === 0 && !allowFree) return "Add a price for this quick item — quick items can't be free.";
  if (p > BILL_LIMITS.maxUnitPaise) return LIMIT_COPY.maxPrice;
  return null;
}

type PetPick = { id: string; name: string; species: string };

export function LineSheet({
  line,
  pets,
  onSave,
  onRemove,
  onClose,
}: {
  line: DraftLine;
  pets: PetPick[];
  onSave: (l: DraftLine) => void;
  onRemove: () => void;
  onClose: () => void;
}) {
  const id = useId();
  const current = unitPaise(line);
  const [qty, setQty] = useState(line.qty);
  const { price, onChange: onPrice, commaHelp } = usePriceField(current == null ? "" : paiseToRupees(current));
  const [pet, setPet] = useState<string>(line.pet === undefined ? "__bill" : line.pet ?? "__none");
  const [tried, setTried] = useState(false);
  const err = priceError(price, !line.quick);
  const parsed = inputToPaise(price);

  const save = () => {
    setTried(true);
    if (err) return;
    const p = parsed;
    const override = line.quick ? p : p === line.catalogPaise ? undefined : p;
    onSave({ ...line, qty, overridePaise: override, pet: pet === "__bill" ? undefined : pet === "__none" ? null : pet });
  };

  return (
    <SheetFrame
      title={line.name}
      onClose={onClose}
      footer={
        <div className="flex gap-3">
          <button type="button" onClick={onRemove} className="pet-btn-secondary h-12 rounded-full px-5 text-sm font-semibold" style={{ color: "var(--danger)" }}>
            Remove
          </button>
          <button type="button" onClick={save} className="pet-btn-primary h-12 flex-1 rounded-full text-sm font-semibold">
            Done
          </button>
        </div>
      }
    >
      <div className="space-y-5 pt-2">
        <Field label="Quantity" htmlFor={`${id}-q`}>
          <QtyStepper id={`${id}-q`} qty={qty} onChange={setQty} />
        </Field>
        <Field
          label="Price for this bill"
          htmlFor={`${id}-p`}
          error={tried ? err : null}
          help={
            commaHelp ??
            (line.quick
              ? "The price of this quick item."
              : `Changes this bill only. Your product price stays the same.${!err && parsed === 0 ? " Shows as Free." : ""}`)
          }
        >
          <div className="pet-input flex h-12 items-center gap-1 px-3">
            <span aria-hidden style={{ color: "var(--text-muted)" }}>₹</span>
            <input
              id={`${id}-p`}
              inputMode="decimal"
              autoFocus={current == null}
              className="h-full w-full bg-transparent text-base outline-none"
              placeholder={line.catalogPaise == null && !line.quick ? "Set price" : "Price"}
              value={price}
              onChange={(e) => onPrice(e.target.value)}
            />
          </div>
        </Field>
        {pets.length > 0 && (
          <fieldset className="space-y-1.5">
            <legend className={FIELD_LABEL} style={{ color: "var(--text-primary)" }}>For which pet</legend>
            <div className="flex flex-wrap gap-2 pt-1.5">
              {[{ id: "__bill", name: "Same as bill", species: "" }, { id: "__none", name: "None", species: "" }, ...pets].map((p) => (
                <button
                  key={p.id}
                  type="button"
                  role="radio"
                  aria-checked={pet === p.id}
                  onClick={() => setPet(p.id)}
                  className="inline-flex min-h-[44px] items-center gap-1.5 rounded-full px-4 text-sm font-medium"
                  style={
                    pet === p.id
                      ? { backgroundColor: "var(--brand-soft)", color: "var(--text-primary)", border: "2px solid var(--brand)" }
                      : { backgroundColor: "var(--bg-card)", color: "var(--text-secondary)", border: "1px solid var(--border)" }
                  }
                >
                  {p.species && <SpeciesIcon species={p.species} />}
                  {p.name}
                </button>
              ))}
            </div>
          </fieldset>
        )}
      </div>
    </SheetFrame>
  );
}

export function QuickItemSheet({ onAdd, onClose }: { onAdd: (l: DraftLine) => void; onClose: () => void }) {
  const id = useId();
  const [name, setName] = useState("");
  const { price, onChange: onPrice, commaHelp } = usePriceField("");
  const [qty, setQty] = useState(1);
  const [tried, setTried] = useState(false);
  const nameErr = name.trim() ? null : "Give the item a name.";
  const pErr = priceError(price, false);

  const add = () => {
    setTried(true);
    if (nameErr || pErr) return;
    onAdd({ key: lineKey(), name: name.trim(), qty, catalogPaise: null, overridePaise: inputToPaise(price), quick: true });
  };

  return (
    <SheetFrame
      title="Quick item"
      onClose={onClose}
      footer={
        <>
          <button type="button" onClick={add} className="pet-btn-primary h-12 w-full rounded-full text-sm font-semibold">
            Add to bill
          </button>
          <p className="mt-2 text-center text-xs" style={{ color: "var(--text-muted)" }}>Saved to your Products for next time.</p>
        </>
      }
    >
      <form
        className="space-y-5 pt-2"
        onSubmit={(e) => {
          e.preventDefault();
          add();
        }}
      >
        <Field label="Name" htmlFor={`${id}-n`} error={tried ? nameErr : null}>
          <input id={`${id}-n`} autoFocus className={FIELD_INPUT} maxLength={BILL_LIMITS.name} placeholder="e.g. Chew toy" value={name} onChange={(e) => setName(cleanName(e.target.value))} />
        </Field>
        <Field label="Price" htmlFor={`${id}-p`} error={tried ? pErr : null} help={commaHelp ?? undefined}>
          <div className="pet-input flex h-12 items-center gap-1 px-3">
            <span aria-hidden style={{ color: "var(--text-muted)" }}>₹</span>
            <input id={`${id}-p`} inputMode="decimal" className="h-full w-full bg-transparent text-base outline-none" placeholder="e.g. 450" value={price} onChange={(e) => onPrice(e.target.value)} />
          </div>
        </Field>
        <Field label="Quantity" htmlFor={`${id}-q`}>
          <QtyStepper id={`${id}-q`} qty={qty} onChange={setQty} />
        </Field>
        <button type="submit" hidden />
      </form>
    </SheetFrame>
  );
}

/** "₹450 each", "Free", or "Set price" — the client estimate before Send. */
export function unitLabel(l: DraftLine): string {
  const u = unitPaise(l);
  const t = paiseLabel(u);
  return u ? `${t} each` : t;
}
