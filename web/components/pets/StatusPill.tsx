// Status pill + the three-row status story (Live today / Free trial / Coming later).
// Port of the landing's StatusPill (site/components/pets/BrandMark.tsx); colours come from
// the pet tokens. Used by pets signup and Billing in pet mode.
import { PET_STATUS_LABEL, PET_STATUS_ROWS, type PetFeatureStatus } from "@/lib/pets";

const DOT: Record<PetFeatureStatus, string> = {
  live: "var(--live-green)",
  early: "var(--warn)",
  later: "var(--text-muted)",
};
const TEXT: Record<PetFeatureStatus, string> = {
  live: "var(--success)",
  early: "var(--warn)",
  later: "var(--text-muted)",
};

export function StatusPill({ status, label }: { status: PetFeatureStatus; label?: string }) {
  return (
    <span className="inline-flex items-center gap-2 pet-mono" style={{ color: TEXT[status] }}>
      <span className="h-2 w-2 shrink-0 rounded-full" style={{ backgroundColor: DOT[status] }} aria-hidden="true" />
      {label ?? PET_STATUS_LABEL[status]}
    </span>
  );
}

/** What's live, what starts with a free trial, what comes later — one row each. */
export function PetStatusRows({ className = "" }: { className?: string }) {
  return (
    <ul className={`space-y-2.5 ${className}`}>
      {PET_STATUS_ROWS.map((r) => (
        <li key={r.status} className="flex flex-wrap items-center gap-x-2 gap-y-1 text-sm sm:grid sm:grid-cols-[10rem_1fr]">
          <StatusPill status={r.status} label={r.label} />
          <span style={{ color: "var(--text-primary)" }}>{r.what}</span>
        </li>
      ))}
    </ul>
  );
}
