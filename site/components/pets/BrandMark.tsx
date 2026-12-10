import { STATUS_LABEL, type PetStatus } from "@/lib/pets";

export function PawSticker({ className = "h-6 w-6 text-pet-coral" }: { className?: string }) {
  return (
    <svg viewBox="0 0 32 32" fill="currentColor" className={className} aria-hidden="true" focusable="false">
      <ellipse cx="9.5" cy="11.5" rx="2.6" ry="3.4" transform="rotate(-18 9.5 11.5)" />
      <ellipse cx="16" cy="8.8" rx="2.5" ry="3.5" />
      <ellipse cx="22.5" cy="11.5" rx="2.6" ry="3.4" transform="rotate(18 22.5 11.5)" />
      <path d="M16 14.5c-4.2 0-7.2 3.2-7.2 6.4 0 2.4 1.8 4.1 4.1 4.1 1.3 0 2.1-.5 3.1-.5s1.8.5 3.1.5c2.3 0 4.1-1.7 4.1-4.1 0-3.2-3-6.4-7.2-6.4Z" />
    </svg>
  );
}

/** Coral paw tile used as the SmartSeller Pets mark. */
export function WaggingMascot({ className = "h-9 w-9" }: { className?: string }) {
  return (
    <span
      className={`${className} relative flex items-center justify-center overflow-hidden rounded-2xl bg-pet-coral-deep text-white shadow-sm transition-transform duration-200 motion-safe:hover:-rotate-6 motion-safe:hover:scale-105`}
      aria-hidden="true"
    >
      <span className="absolute -right-1 -bottom-1 h-4 w-4 rounded-full bg-pet-gold" />
      <PawSticker className="relative z-10 h-[58%] w-[58%] text-white" />
    </span>
  );
}

const STATUS_TEXT: Record<PetStatus, string> = {
  live: "text-pet-green-deep",
  early: "text-pet-amber",
  next: "text-pet-amber",
  later: "text-pet-ink-muted",
};

const STATUS_DOT: Record<PetStatus, string> = {
  live: "bg-pet-green",
  early: "bg-pet-amber",
  next: "bg-pet-amber",
  later: "bg-pet-ink-muted",
};

export type PillSurface = "light" | "dark" | "gold";

/** Dot + label status marker: live "Live today" · early "Early access" · next "Coming next" · later "Coming later". */
export function StatusPill({
  status,
  label,
  className = "",
  surface = "light",
  plain = false,
}: {
  status: PetStatus;
  label?: string;
  className?: string;
  /** The card colour behind the pill: dark (ink/coral) switches to light text and a gold
   *  dot; gold keeps the status dot but uses ink text (amber on gold fails AA). */
  surface?: PillSurface;
  /** Sentence-case label (e.g. the hero's status row) instead of the uppercase tag. */
  plain?: boolean;
}) {
  const onDark = surface === "dark";
  const text = onDark ? (status === "live" ? "text-pet-mint" : "text-white") : surface === "gold" ? "text-pet-ink" : STATUS_TEXT[status];
  return (
    <span
      className={`inline-flex items-center gap-2 font-pet-mono text-[11px] font-bold ${plain ? "tracking-normal" : "tracking-[0.12em] uppercase"} ${text} ${className}`}
    >
      <span className="relative flex h-2 w-2 shrink-0">
        {status === "live" && (
          <span className="absolute inline-flex h-full w-full rounded-full bg-pet-green opacity-70 motion-safe:animate-ping" />
        )}
        <span
          className={`relative inline-flex h-2 w-2 rounded-full ${onDark && status !== "live" ? "bg-pet-gold" : STATUS_DOT[status]}`}
        />
      </span>
      <span>{label ?? STATUS_LABEL[status]}</span>
    </span>
  );
}
