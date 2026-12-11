"use client";

import { useState } from "react";
import type { ApiError } from "@/lib/api";
import { setPetStatus, type Pet, type PetLifeStatus } from "@/lib/petApi";
import { birthdayLabel, petAge } from "@/lib/pets/format";
import { activePets, PET_COPY } from "@/lib/pets/consent";
import { CANCEL, NETWORK_ERROR } from "@/lib/pets";
import { IconMore, IconPencil } from "../PetIcons";
import { PetCard, SheetFrame, SpeciesIcon, ToneChip } from "../ui";
import { AddPetSheet, EditPetSheet, notesOf } from "../PetSheets";

// The customer's pets (App. B §5.2). Active pets are cards, in two columns once the
// section is at least 32rem wide (a container query: two at 768, one in the 1280
// master-detail pane, where two would squeeze the names). Past pets (in memory /
// archived) sit behind "Show past pets (n)". Each card has an edit sheet and a "⋯"
// sheet for the life status: In memory and Archive ask first; Make active is one tap.

const SPECIES_LABEL: Record<string, string> = { dog: "Dog", cat: "Cat", other: "Pet" };

/** Leaving `active` cancels queued reminders about the pet, so it asks first. */
type Leaving = "in_memory" | "archived";

type Sheet = { kind: "add" } | { kind: "edit"; pet: Pet } | { kind: "status"; pet: Pet } | { kind: "confirm"; pet: Pet; to: Leaving } | null;

const CONFIRM: Record<Leaving, { title: (p: string) => string; body: (p: string) => string; yes: string }> = {
  in_memory: { title: PET_COPY.inMemoryTitle, body: PET_COPY.inMemoryBody, yes: PET_COPY.inMemoryConfirm },
  archived: { title: PET_COPY.archiveTitle, body: PET_COPY.archiveBody, yes: PET_COPY.archiveConfirm },
};

function PetCardView({ pet, onEdit, onMore }: { pet: Pet; onEdit: () => void; onMore: () => void }) {
  const past = pet.status !== "active";
  const sub = [pet.breed || SPECIES_LABEL[pet.species] || "", petAge(pet.birthday)].filter(Boolean).join(" · ");
  const bday = birthdayLabel(pet.birthday);
  const notes = notesOf(pet);
  return (
    <li
      className="flex gap-3 rounded-2xl p-4"
      style={{ backgroundColor: past ? "var(--bg-app)" : "var(--bg-card)", border: "1px solid var(--border)" }}
    >
      <span
        className="grid h-11 w-11 shrink-0 place-items-center rounded-xl"
        style={{ backgroundColor: past ? "var(--bg-hover)" : "var(--brand-soft)", color: past ? "var(--text-secondary)" : "var(--brand)" }}
        aria-hidden
      >
        <SpeciesIcon species={pet.species} className="h-5 w-5" />
      </span>
      <div className="min-w-0 flex-1">
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          <h3 className="min-w-0 max-w-full break-words text-base font-bold" style={{ color: past ? "var(--text-secondary)" : "var(--text-primary)" }}>{pet.name}</h3>
          {past && <ToneChip tone="neutral">{PET_COPY.chip[pet.status] ?? pet.status}</ToneChip>}
        </div>
        {sub && <p className="text-sm" style={{ color: "var(--text-secondary)" }}>{sub}</p>}
        {bday && <p className="text-sm" style={{ color: "var(--text-muted)" }}>{bday}</p>}
        {notes && (
          <p className="mt-1 line-clamp-2 text-sm" style={{ color: "var(--text-secondary)" }}>{notes}</p>
        )}
      </div>
      <div className="-mr-2 -mt-2 flex shrink-0 items-start">
        <button type="button" onClick={onEdit} aria-label={`Edit ${pet.name}`} className="grid h-11 w-11 place-items-center rounded-full hover:bg-(--bg-hover)" style={{ color: "var(--text-secondary)" }}>
          <IconPencil className="h-4 w-4" />
        </button>
        <button type="button" onClick={onMore} aria-label={`More for ${pet.name}`} className="grid h-11 w-11 place-items-center rounded-full hover:bg-(--bg-hover)" style={{ color: "var(--text-secondary)" }}>
          <IconMore className="h-5 w-5" />
        </button>
      </div>
    </li>
  );
}

export default function PetsSection({
  customerId,
  pets,
  onPet,
  onStatusChanged,
  onToast,
}: {
  customerId: string;
  pets: Pet[];
  /** A pet was created or changed: replace / add it on the customer. */
  onPet: (p: Pet) => void;
  /** A life-status change may have cancelled queued messages: refetch them. */
  onStatusChanged: () => void;
  onToast: (text: string) => void;
}) {
  const [sheet, setSheet] = useState<Sheet>(null);
  const [showPast, setShowPast] = useState(false);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const active = activePets(pets);
  const past = pets.filter((p) => p.status !== "active");

  const close = () => {
    if (busy) return;
    setSheet(null);
    setErr(null);
  };

  const changeStatus = async (pet: Pet, status: PetLifeStatus) => {
    setBusy(true);
    setErr(null);
    try {
      const r = await setPetStatus(pet.id, status);
      onPet(r.pet);
      setSheet(null);
      onToast(status === "active" ? PET_COPY.activeAgain(pet.name) : PET_COPY.stopped(pet.name, r.reminders_cancelled, status === "archived"));
      onStatusChanged();
    } catch (e) {
      const x = e as ApiError;
      setErr(x.status ? x.message : NETWORK_ERROR);
    } finally {
      setBusy(false);
    }
  };

  const statusOptions = (pet: Pet) =>
    (
      [
        { to: "active" as const, label: PET_COPY.activeAction, help: PET_COPY.activeHelp },
        { to: "in_memory" as const, label: PET_COPY.inMemoryAction, help: PET_COPY.inMemoryHelp },
        { to: "archived" as const, label: PET_COPY.archiveAction, help: PET_COPY.archiveHelp },
      ] satisfies { to: PetLifeStatus; label: string; help: string }[]
    ).filter((o) => o.to !== pet.status);

  return (
    <PetCard className="@container p-5" aria-labelledby="pets-h">
      <div className="flex items-center justify-between gap-3">
        <h2 id="pets-h" className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>Pets</h2>
        <button type="button" onClick={() => setSheet({ kind: "add" })} className="inline-flex min-h-[44px] items-center rounded-full px-3.5 text-sm font-semibold" style={{ color: "var(--brand)", border: "1px dashed var(--input-border)" }}>
          + Pet
        </button>
      </div>

      {active.length === 0 ? (
        <p className="mt-2 text-[15px]" style={{ color: "var(--text-secondary)" }}>
          No pets yet. Add one so bills and reminders can name them.
        </p>
      ) : (
        <ul className="mt-3 grid grid-cols-1 gap-3 @lg:grid-cols-2">
          {active.map((p) => (
            <PetCardView key={p.id} pet={p} onEdit={() => setSheet({ kind: "edit", pet: p })} onMore={() => setSheet({ kind: "status", pet: p })} />
          ))}
        </ul>
      )}

      {past.length > 0 && (
        <>
          <button
            type="button"
            aria-expanded={showPast}
            onClick={() => setShowPast((v) => !v)}
            className="mt-3 inline-flex min-h-[44px] items-center text-sm font-semibold underline underline-offset-2"
            style={{ color: "var(--text-secondary)" }}
          >
            {showPast ? "Hide past pets" : `Show past pets (${past.length})`}
          </button>
          {showPast && (
            <ul className="mt-1 grid grid-cols-1 gap-3 @lg:grid-cols-2">
              {past.map((p) => (
                <PetCardView key={p.id} pet={p} onEdit={() => setSheet({ kind: "edit", pet: p })} onMore={() => setSheet({ kind: "status", pet: p })} />
              ))}
            </ul>
          )}
        </>
      )}

      {sheet?.kind === "add" && (
        <AddPetSheet
          owner={{ customer_id: customerId }}
          onCreated={(p) => {
            onPet(p);
            setSheet(null);
            onToast(PET_COPY.added(p.name));
          }}
          onClose={close}
        />
      )}
      {sheet?.kind === "edit" && (
        <EditPetSheet
          pet={sheet.pet}
          onSaved={(p) => {
            onPet(p);
            setSheet(null);
            onToast(PET_COPY.saved);
          }}
          onClose={close}
        />
      )}
      {sheet?.kind === "status" && (
        <SheetFrame title={sheet.pet.name} onClose={close}>
          <ul className="space-y-2 pb-2 pt-1">
            {statusOptions(sheet.pet).map((o) => (
              <li key={o.to}>
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => (o.to === "active" ? changeStatus(sheet.pet, "active") : setSheet({ kind: "confirm", pet: sheet.pet, to: o.to }))}
                  className="pet-btn-secondary flex min-h-[56px] w-full flex-col items-start justify-center rounded-2xl px-4 py-2 text-left"
                >
                  <span className="text-[15px] font-semibold">{o.label}</span>
                  <span className="text-sm" style={{ color: "var(--text-secondary)" }}>{o.help}</span>
                </button>
              </li>
            ))}
          </ul>
          {err && <p role="alert" className="pb-2 text-sm" style={{ color: "var(--danger)" }}>{err}</p>}
        </SheetFrame>
      )}
      {sheet?.kind === "confirm" && (
        <SheetFrame
          title={CONFIRM[sheet.to].title(sheet.pet.name)}
          onClose={close}
          footer={
            <div className="flex gap-3">
              <button type="button" onClick={close} disabled={busy} className="pet-btn-secondary h-12 flex-1 rounded-full text-sm font-semibold">
                {CANCEL}
              </button>
              <button type="button" onClick={() => changeStatus(sheet.pet, sheet.to)} disabled={busy} className="pet-btn-primary h-12 flex-1 rounded-full text-sm font-semibold">
                {busy ? "Saving…" : CONFIRM[sheet.to].yes}
              </button>
            </div>
          }
        >
          <p className="pt-1 text-[15px]" style={{ color: "var(--text-secondary)" }}>{CONFIRM[sheet.to].body(sheet.pet.name)}</p>
          {err && <p role="alert" className="mt-3 text-sm" style={{ color: "var(--danger)" }}>{err}</p>}
        </SheetFrame>
      )}
    </PetCard>
  );
}
