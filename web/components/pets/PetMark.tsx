// SmartSeller Pets brand lockup for the CRM shell. Ported from the landing's
// site/components/pets/BrandMark.tsx (PawSticker + WaggingMascot); web/ and site/ are
// separate apps, so this is a deliberate copy. Colours come from the pet tokens.
import { BRAND } from "@/lib/config";
import { PETS_BRAND } from "@/lib/pets";

export function PawSticker({ className = "h-6 w-6" }: { className?: string }) {
  return (
    <svg viewBox="0 0 32 32" fill="currentColor" className={className} aria-hidden="true" focusable="false">
      <ellipse cx="9.5" cy="11.5" rx="2.6" ry="3.4" transform="rotate(-18 9.5 11.5)" />
      <ellipse cx="16" cy="8.8" rx="2.5" ry="3.5" />
      <ellipse cx="22.5" cy="11.5" rx="2.6" ry="3.4" transform="rotate(18 22.5 11.5)" />
      <path d="M16 14.5c-4.2 0-7.2 3.2-7.2 6.4 0 2.4 1.8 4.1 4.1 4.1 1.3 0 2.1-.5 3.1-.5s1.8.5 3.1.5c2.3 0 4.1-1.7 4.1-4.1 0-3.2-3-6.4-7.2-6.4Z" />
    </svg>
  );
}

/** Coral paw tile with the gold corner dot. Wags on hover only (motion-safe). */
export function PetMark({ className = "h-8 w-8" }: { className?: string }) {
  return (
    <span
      className={`${className} relative flex shrink-0 items-center justify-center overflow-hidden rounded-xl text-white transition-transform duration-200 motion-safe:hover:-rotate-6 motion-safe:hover:scale-105`}
      style={{ backgroundColor: "var(--brand)" }}
      aria-hidden="true"
    >
      <span className="absolute -bottom-1 -right-1 h-3.5 w-3.5 rounded-full" style={{ backgroundColor: "var(--pet-gold)" }} />
      <PawSticker className="relative z-10 h-[58%] w-[58%]" />
    </span>
  );
}

/** "SmartSeller Pets" wordmark for the ink sidebar / top bar. */
export function PetWordmark({ className = "text-base" }: { className?: string }) {
  return (
    <span className={`pet-display truncate font-bold text-white ${className}`}>
      {BRAND} <span style={{ color: "var(--nav-coral-on-ink)" }}>{PETS_BRAND}</span>
    </span>
  );
}
