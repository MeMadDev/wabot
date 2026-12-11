"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import Alert from "@/components/Alert";
import type { PetCustomer } from "@/lib/petApi";
import { activityLabel, displayPhone } from "@/lib/pets/format";
import { activePets, BUCKET_COPY, consentBucket, FILTERS, matchesFilter, type ConsentFilter } from "@/lib/pets/consent";
import { useMedia } from "@/lib/dom";
import { PET_BILL, PET_CUSTOMERS } from "@/lib/pets";
import { IconPlus } from "@/components/nav/NavIcons";
import { IconSearch } from "../PetIcons";
import { PetCard, SpeciesIcon, ToneChip } from "../ui";
import { useCustomers } from "./CustomersContext";

// Customers & pets list (App. B §5.1): search by name, phone or pet name over the ≤200
// rows the API returns, consent filter chips, 72px rows. In the 1280 master-detail the
// selected row is marked and the URL carries the selection.

/** Alpha mask (not a colour): the scrolling chip row fades out over its last 24px. */
const SCROLL_FADE = "linear-gradient(to right, black calc(100% - 24px), transparent)";

/** Pet chips per row, on one line: 3 in a 640–1279px list, 2 in the 420px master-detail
 *  list, 1 on phones. "+N" always shows; a long name truncates before it hides. */
const PET_CHIPS = { roomy: 3, pane: 2, phone: 1 } as const;

/** A pet chip shows the first name, up to 12 characters ("Bruno the Golden Retriever" → "Bruno"). */
const CHIP_NAME_MAX = 12;
function chipName(name: string): string {
  const first = name.trim().split(/\s+/)[0] ?? "";
  return first.length > CHIP_NAME_MAX ? `${first.slice(0, CHIP_NAME_MAX - 1)}…` : first;
}

function matchesSearch(c: PetCustomer, q: string): boolean {
  const t = q.trim().toLowerCase();
  if (!t) return true;
  if (c.name.toLowerCase().includes(t)) return true;
  if (activePets(c.pets).some((p) => p.name.toLowerCase().includes(t))) return true;
  const digits = t.replace(/\D/g, "");
  return digits.length >= 3 && c.phone.includes(digits.replace(/^0+/, ""));
}

/** The initial on the avatar; a paw when the customer has no name yet. */
export function Avatar({ name, size = 40 }: { name: string; size?: number }) {
  const letter = name.trim().charAt(0).toUpperCase();
  return (
    <span
      className="grid shrink-0 place-items-center rounded-full font-bold"
      style={{ width: size, height: size, backgroundColor: "var(--bg-hover)", border: "1px solid var(--border)", color: "var(--text-primary)", fontSize: size * 0.4 }}
      aria-hidden
    >
      {letter || <SpeciesIcon species="" className="h-4 w-4" />}
    </span>
  );
}

function Row({ c, selected, maxChips }: { c: PetCustomer; selected: boolean; maxChips: number }) {
  const pets = activePets(c.pets);
  const bucket = BUCKET_COPY[consentBucket(c)];
  const when = activityLabel(c.last_activity_at);
  return (
    <li>
      <Link
        href={`${PET_CUSTOMERS}/${encodeURIComponent(c.id)}`}
        aria-current={selected ? "page" : undefined}
        className="flex min-h-[72px] items-center gap-3 rounded-2xl px-3 py-2.5 transition-colors hover:bg-(--bg-hover)"
        style={selected ? { backgroundColor: "var(--brand-soft)", boxShadow: "inset 3px 0 0 var(--brand)" } : undefined}
      >
        <Avatar name={c.name} />
        <span className="min-w-0 flex-1">
          <span className="block truncate text-[15px] font-semibold" style={{ color: "var(--text-primary)" }}>
            {c.name || displayPhone(c.phone)}
          </span>
          {c.name && (
            <span className="pet-tabular block truncate text-sm" style={{ color: "var(--text-secondary)" }}>{displayPhone(c.phone)}</span>
          )}
          {pets.length > 0 && (
            <span className="mt-1 flex min-w-0 flex-nowrap gap-1">
              {pets.slice(0, maxChips).map((p) => (
                <span
                  key={p.id}
                  className="inline-flex min-w-0 max-w-[9rem] shrink items-center gap-1 rounded-full px-2 py-0.5 text-xs font-medium"
                  style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)", color: "var(--text-secondary)" }}
                >
                  <SpeciesIcon species={p.species} className="h-3 w-3 shrink-0" />
                  <span className="truncate" title={p.name}>{chipName(p.name)}</span>
                </span>
              ))}
              {pets.length > maxChips && (
                <span
                  className="inline-flex shrink-0 items-center rounded-full px-2 py-0.5 text-xs font-medium"
                  style={{ color: "var(--text-secondary)", border: "1px solid var(--border)" }}
                  aria-label={`and ${pets.length - maxChips} more`}
                >
                  +{pets.length - maxChips}
                </span>
              )}
            </span>
          )}
        </span>
        <span className="flex shrink-0 flex-col items-end gap-1.5">
          <ToneChip tone={bucket.tone}>{bucket.chip}</ToneChip>
          {when && <span className="pet-mono" style={{ color: "var(--text-muted)" }}>{when}</span>}
        </span>
      </Link>
    </li>
  );
}

export default function CustomerList({ selectedId, onAdd, compact }: { selectedId?: string; onAdd: () => void; compact: boolean }) {
  const { state, reload } = useCustomers();
  const [q, setQ] = useState("");
  const [filter, setFilter] = useState<ConsentFilter>("all");
  const sm = useMedia("(min-width: 640px)");
  const maxChips = !compact ? PET_CHIPS.pane : sm ? PET_CHIPS.roomy : PET_CHIPS.phone;

  const all = useMemo(() => (state.kind === "ready" ? state.customers : []), [state]);
  const counts = useMemo(() => {
    const m: Record<ConsentFilter, number> = { all: 0, on: 0, not_asked: 0, out: 0 };
    for (const c of all) for (const f of FILTERS) if (matchesFilter(c, f.key)) m[f.key]++;
    return m;
  }, [all]);
  const shown = useMemo(() => all.filter((c) => matchesFilter(c, filter) && matchesSearch(c, q)), [all, filter, q]);
  // A search with no hit under this chip that would hit under All.
  const elsewhere = filter !== "all" && q.trim() !== "" && shown.length === 0 && all.some((c) => matchesSearch(c, q));
  const filterLabel = FILTERS.find((f) => f.key === filter)?.label ?? "";

  if (state.kind === "error") {
    return (
      <Alert variant="error" action={{ label: "Try again", onClick: reload }}>
        Couldn&apos;t load customers. Try again.
      </Alert>
    );
  }

  if (state.kind === "ready" && all.length === 0) {
    return (
      <PetCard className="p-6">
        <p className="text-[15px]" style={{ color: "var(--text-primary)" }}>No pet parents yet. Your first bill or pet adds them here.</p>
        <div className="mt-4 flex flex-wrap gap-2">
          <Link href={PET_BILL} className="pet-btn-secondary inline-flex h-11 items-center gap-2 rounded-full px-5 text-sm font-semibold">
            <IconPlus className="h-4 w-4" />
            New bill
          </Link>
          <button type="button" onClick={onAdd} className="pet-btn-secondary inline-flex h-11 items-center rounded-full px-5 text-sm font-semibold">
            Add pet parent
          </button>
        </div>
      </PetCard>
    );
  }

  return (
    <PetCard className={`flex min-h-0 flex-col p-3 sm:p-4 ${compact ? "" : "max-h-[calc(100dvh-11rem)]"}`} aria-label="Customers">
      <div className="space-y-3 px-1 pt-1">
        <label className="pet-input flex h-12 items-center gap-2 px-3">
          <IconSearch className="h-4 w-4 shrink-0" />
          <span className="sr-only">Search customers</span>
          <input
            type="search"
            className="h-full min-w-0 flex-1 bg-transparent text-base outline-none"
            placeholder="Name, phone or pet"
            autoComplete="off"
            value={q}
            onChange={(e) => setQ(e.target.value)}
          />
        </label>
        {compact && !sm ? (
          <label className="flex items-center gap-2">
            <span className="shrink-0 text-sm font-semibold" style={{ color: "var(--text-secondary)" }}>Reminders</span>
            <select
              className="pet-input h-11 min-w-0 flex-1 px-3 text-base"
              value={filter}
              onChange={(e) => setFilter(e.target.value as ConsentFilter)}
            >
              {FILTERS.map((f) => (
                <option key={f.key} value={f.key}>
                  {f.label}{state.kind === "ready" ? ` (${counts[f.key]})` : ""}
                </option>
              ))}
            </select>
          </label>
        ) : (
          <div
            className={`-mx-1 flex gap-2 pb-1 pl-1 ${compact ? "overflow-x-auto pr-6" : "flex-wrap pr-1"}`}
            // Phones scroll the chips: the right edge fades so the cut-off chip reads as "more".
            style={compact ? { maskImage: SCROLL_FADE, WebkitMaskImage: SCROLL_FADE } : undefined}
            role="group"
            aria-label="Filter by reminders"
          >
            {FILTERS.map((f) => {
              const on = filter === f.key;
              return (
                <button
                  key={f.key}
                  type="button"
                  aria-pressed={on}
                  onClick={() => setFilter(f.key)}
                  className="inline-flex h-11 shrink-0 items-center gap-1.5 whitespace-nowrap rounded-full px-3.5 text-sm font-semibold"
                  style={
                    on
                      ? { backgroundColor: "var(--slate)", color: "var(--bg-card)", border: "1px solid var(--slate)" }
                      : { backgroundColor: "var(--bg-card)", color: "var(--text-secondary)", border: "1px solid var(--border)" }
                  }
                >
                  {f.label}
                  {state.kind === "ready" && <span className="pet-tabular font-medium opacity-80">{counts[f.key]}</span>}
                </button>
              );
            })}
          </div>
        )}
      </div>

      {state.kind === "loading" ? (
        <ul className="mt-2 space-y-1" aria-busy="true" aria-label="Loading customers">
          {Array.from({ length: 8 }, (_, i) => (
            <li key={i} className="flex h-[72px] items-center gap-3 px-3">
              <span className="skeleton-line h-10 w-10 shrink-0" style={{ borderRadius: "9999px" }} />
              <span className="flex-1 space-y-2">
                <span className="skeleton-line block h-4 w-2/5" />
                <span className="skeleton-line block h-3 w-1/3" />
              </span>
              <span className="skeleton-line h-5 w-20" style={{ borderRadius: "9999px" }} />
            </li>
          ))}
        </ul>
      ) : shown.length === 0 ? (
        <div className="px-3 py-8 text-center text-[15px]" style={{ color: "var(--text-secondary)" }}>
          <p>{elsewhere ? `No one matches "${q.trim()}" in ${filterLabel}.` : q.trim() ? `No one matches "${q.trim()}".` : "No one here yet."}</p>
          {elsewhere && (
            <button type="button" onClick={() => setFilter("all")} className="pet-btn-secondary mt-3 inline-flex h-11 items-center rounded-full px-5 text-sm font-semibold">
              Search all customers
            </button>
          )}
        </div>
      ) : (
        <ul className="mt-2 min-h-0 flex-1 overflow-y-auto" aria-label={`${shown.length} customers`}>
          {shown.map((c) => (
            <Row key={c.id} c={c} selected={c.id === selectedId} maxChips={maxChips} />
          ))}
        </ul>
      )}
    </PetCard>
  );
}
