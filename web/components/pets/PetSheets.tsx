"use client";

import { useId, useState } from "react";
import type { ApiError } from "@/lib/api";
import { createPet, updatePet, type Pet, type PetSpecies } from "@/lib/petApi";
import { BILL_LIMITS } from "@/lib/pets/bill";
import { groupPhone, isIndianMobile, localDigits, todayISO } from "@/lib/pets/format";
import { NETWORK_ERROR } from "@/lib/pets";
import { Field, FIELD_INPUT, FIELD_LABEL, SheetFrame, SpeciesIcon } from "./ui";

// The pet form and its three sheets (App. B §4.4 "+ Pet", §5.1 "Add pet parent", §5.2
// edit): one set of fields — name, species, breed, birthday (+ notes when editing).
// Bottom sheets under 640px (Modal `sheet`). Limits mirror PET_API (App. B §10).

/** Notes live in `attrs.notes` (≤ 500 characters). */
export const NOTES_MAX = 500;

const SPECIES: { v: PetSpecies; label: string }[] = [
  { v: "dog", label: "Dog" },
  { v: "cat", label: "Cat" },
  { v: "other", label: "Other" },
];

/** Who a new pet belongs to: a known customer, or a new one created with the pet. */
export type PetOwner = { customer_id: string } | { phone: string; customer_name?: string };

type PetDraft = { name: string; species: PetSpecies; breed: string; birthday: string; notes: string };

function errText(e: unknown): string {
  const x = e as ApiError;
  return x.status ? x.message : NETWORK_ERROR;
}

/** The pet fields. `notes` shows only when `withNotes`. */
function PetFields({
  draft,
  onChange,
  nameErr,
  withNotes = false,
  autoFocusName = true,
}: {
  draft: PetDraft;
  onChange: (d: PetDraft) => void;
  nameErr: string | null;
  withNotes?: boolean;
  autoFocusName?: boolean;
}) {
  const id = useId();
  const set = (patch: Partial<PetDraft>) => onChange({ ...draft, ...patch });
  return (
    <>
      <Field label="Name" htmlFor={`${id}-n`} error={nameErr}>
        <input id={`${id}-n`} autoFocus={autoFocusName} className={FIELD_INPUT} maxLength={BILL_LIMITS.name} placeholder="e.g. Bruno" value={draft.name} onChange={(e) => set({ name: e.target.value.slice(0, BILL_LIMITS.name) })} />
      </Field>
      <fieldset>
        <legend className={FIELD_LABEL} style={{ color: "var(--text-primary)" }}>Species</legend>
        <div className="pet-seg mt-1.5 grid grid-cols-3" role="radiogroup">
          {SPECIES.map((s) => (
            <button
              key={s.v}
              type="button"
              role="radio"
              aria-checked={draft.species === s.v}
              onClick={() => set({ species: s.v })}
              className="inline-flex h-11 items-center justify-center gap-1.5 rounded-full text-sm font-semibold"
              style={{ color: draft.species === s.v ? "var(--text-primary)" : "var(--text-secondary)" }}
            >
              <SpeciesIcon species={s.v} />
              {s.label}
            </button>
          ))}
        </div>
      </fieldset>
      <Field label="Breed (optional)" htmlFor={`${id}-b`}>
        <input id={`${id}-b`} className={FIELD_INPUT} maxLength={BILL_LIMITS.name} placeholder="e.g. Indie" value={draft.breed} onChange={(e) => set({ breed: e.target.value.slice(0, BILL_LIMITS.name) })} />
      </Field>
      <Field label="Birthday (optional)" htmlFor={`${id}-d`}>
        <input id={`${id}-d`} type="date" max={todayISO()} className={FIELD_INPUT} value={draft.birthday} onChange={(e) => set({ birthday: e.target.value })} />
      </Field>
      {withNotes && (
        <Field label="Notes (optional)" htmlFor={`${id}-x`} help={`${draft.notes.length}/${NOTES_MAX} · e.g. food brand, allergies, grooming likes`}>
          <textarea
            id={`${id}-x`}
            rows={3}
            className="pet-input w-full px-3 py-2.5 text-base"
            maxLength={NOTES_MAX}
            value={draft.notes}
            onChange={(e) => set({ notes: e.target.value.slice(0, NOTES_MAX) })}
          />
        </Field>
      )}
    </>
  );
}

const EMPTY: PetDraft = { name: "", species: "dog", breed: "", birthday: "", notes: "" };

function SaveButton({ busy, onClick, label }: { busy: boolean; onClick: () => void; label: string }) {
  return (
    <button type="button" onClick={onClick} disabled={busy} className="pet-btn-primary h-12 w-full rounded-full text-sm font-semibold">
      {busy ? "Saving…" : label}
    </button>
  );
}

function FormError({ err }: { err: string | null }) {
  return err ? (
    <p role="alert" className="text-sm" style={{ color: "var(--danger)" }}>{err}</p>
  ) : null;
}

/** "+ Pet": for a known customer by id, else creates the customer with the phone. */
export function AddPetSheet({ owner, onCreated, onClose }: { owner: PetOwner; onCreated: (p: Pet) => void; onClose: () => void }) {
  const [draft, setDraft] = useState<PetDraft>(EMPTY);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const [tried, setTried] = useState(false);
  const nameErr = draft.name.trim() ? null : "Give the pet a name.";

  const save = async () => {
    setTried(true);
    if (nameErr || busy) return;
    setBusy(true);
    setErr(null);
    try {
      onCreated(await createPet({ ...owner, name: draft.name.trim(), species: draft.species, breed: draft.breed.trim(), birthday: draft.birthday }));
    } catch (e) {
      setErr(errText(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <SheetFrame title="Add a pet" onClose={onClose} footer={<SaveButton busy={busy} onClick={save} label="Save pet" />}>
      <form
        className="space-y-5 pt-2"
        onSubmit={(e) => {
          e.preventDefault();
          save();
        }}
      >
        <PetFields draft={draft} onChange={setDraft} nameErr={tried ? nameErr : null} />
        <FormError err={err} />
        <button type="submit" hidden />
      </form>
    </SheetFrame>
  );
}

/** "Add pet parent" (§5.1): phone, name and their first pet in one POST /pets. An
 *  existing number gets the pet added to them (their name is never overwritten). */
export function AddParentSheet({
  existingName,
  onCreated,
  onClose,
}: {
  /** The name on file when this number is already a customer (null = new, undefined = not one of ours). */
  existingName: (local: string) => string | null | undefined;
  onCreated: (p: Pet) => void;
  onClose: () => void;
}) {
  const id = useId();
  const [phoneText, setPhoneText] = useState("");
  const phone = localDigits(phoneText);
  const [name, setName] = useState("");
  const [draft, setDraft] = useState<PetDraft>(EMPTY);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const [tried, setTried] = useState(false);

  const phoneErr = phone.length === 10 ? null : "Enter their 10-digit WhatsApp number.";
  const nameErr = draft.name.trim() ? null : "Give the pet a name.";
  const known = phone.length === 10 ? existingName(phone) : undefined;

  const save = async () => {
    setTried(true);
    if (phoneErr || nameErr || busy) return;
    setBusy(true);
    setErr(null);
    try {
      onCreated(
        await createPet({
          phone: `+91 ${phone}`,
          customer_name: name.trim() || undefined,
          name: draft.name.trim(),
          species: draft.species,
          breed: draft.breed.trim(),
          birthday: draft.birthday,
        }),
      );
    } catch (e) {
      setErr(errText(e));
    } finally {
      setBusy(false);
    }
  };

  const phoneHelp =
    known !== undefined
      ? `Already a customer${known ? `: ${known}` : ""}. The pet will be added to them.`
      : phone.length === 10 && !isIndianMobile(phone)
        ? "Receipts and reminders go only to Indian mobiles (starting 6–9)."
        : undefined;

  return (
    <SheetFrame title="Add pet parent" onClose={onClose} footer={<SaveButton busy={busy} onClick={save} label="Save" />}>
      <form
        className="space-y-5 pt-2"
        onSubmit={(e) => {
          e.preventDefault();
          save();
        }}
      >
        <Field label="WhatsApp number" htmlFor={`${id}-p`} error={tried ? phoneErr : null} help={phoneHelp}>
          <div className="pet-input flex h-12 items-center gap-2 px-3">
            <span className="pet-tabular font-semibold" style={{ color: "var(--text-muted)" }} aria-hidden>+91</span>
            <input
              id={`${id}-p`}
              type="tel"
              inputMode="numeric"
              autoComplete="off"
              autoFocus
              className="pet-tabular h-full min-w-0 flex-1 bg-transparent text-base outline-none"
              placeholder="98200 12345"
              maxLength={20}
              value={isIndianMobile(phone) ? groupPhone(phone) : phoneText}
              onChange={(e) => setPhoneText(e.target.value)}
            />
          </div>
        </Field>
        {known === undefined && (
          <Field label="Their name (optional)" htmlFor={`${id}-c`}>
            <input id={`${id}-c`} className={FIELD_INPUT} maxLength={BILL_LIMITS.name} placeholder="e.g. Asha" autoComplete="off" value={name} onChange={(e) => setName(e.target.value.slice(0, BILL_LIMITS.name))} />
          </Field>
        )}
        <div className="pt-1" style={{ borderTop: "1px solid var(--border-soft)" }}>
          <p className="pet-mono pt-4" style={{ color: "var(--text-muted)" }}>First pet</p>
        </div>
        <PetFields draft={draft} onChange={setDraft} nameErr={tried ? nameErr : null} autoFocusName={false} />
        <FormError err={err} />
        <button type="submit" hidden />
      </form>
    </SheetFrame>
  );
}

export function notesOf(p: Pet): string {
  const n = p.attrs?.notes;
  return typeof n === "string" ? n : "";
}

/** Edit a pet (§5.2). PUT replaces every field, so the whole pet goes back — every
 *  existing `attrs` key kept, `notes` set (or dropped when cleared). */
export function EditPetSheet({ pet, onSaved, onClose }: { pet: Pet; onSaved: (p: Pet) => void; onClose: () => void }) {
  const [draft, setDraft] = useState<PetDraft>({ name: pet.name, species: pet.species, breed: pet.breed, birthday: pet.birthday, notes: notesOf(pet) });
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const [tried, setTried] = useState(false);
  const nameErr = draft.name.trim() ? null : "Give the pet a name.";

  const save = async () => {
    setTried(true);
    if (nameErr || busy) return;
    setBusy(true);
    setErr(null);
    const attrs: Record<string, unknown> = { ...(pet.attrs ?? {}) };
    const notes = draft.notes.trim();
    if (notes) attrs.notes = notes;
    else delete attrs.notes;
    try {
      onSaved(await updatePet(pet.id, { name: draft.name.trim(), species: draft.species, breed: draft.breed.trim(), birthday: draft.birthday, attrs }));
    } catch (e) {
      setErr(errText(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <SheetFrame title={`Edit ${pet.name}`} onClose={onClose} footer={<SaveButton busy={busy} onClick={save} label="Save changes" />}>
      <form
        className="space-y-5 pt-2"
        onSubmit={(e) => {
          e.preventDefault();
          save();
        }}
      >
        <PetFields draft={draft} onChange={setDraft} nameErr={tried ? nameErr : null} withNotes autoFocusName={false} />
        <FormError err={err} />
        <button type="submit" hidden />
      </form>
    </SheetFrame>
  );
}

