"use client";

import { motion } from "framer-motion";
import { FEATURES_HEADING, type FeatureIcon, type SlideFeature } from "@/lib/pets";
import { PawSticker, StatusPill, type PillSurface } from "./BrandMark";
import { Icon } from "./Icons";

type Look = { card: string; icon: string; chip: string; chipOn: string; surface: PillSurface };

export const LOOKS: Record<string, Look> = {
  whatsapp: {
    card: "border-pet-ink bg-pet-ink text-white",
    icon: "bg-pet-green-deep text-white",
    chip: "bg-pet-green-deep text-white",
    chipOn: "bg-pet-mint text-pet-green-ink",
    surface: "dark",
  },
  profiles: {
    card: "border-pet-ink bg-pet-gold text-pet-ink",
    icon: "bg-pet-ink text-white",
    chip: "bg-white text-pet-ink",
    chipOn: "bg-pet-ink text-pet-gold",
    surface: "gold",
  },
  bill: {
    card: "border-pet-ink bg-white text-pet-ink",
    icon: "bg-pet-coral-deep text-white",
    chip: "border border-pet-line-warm bg-pet-soft text-pet-ink",
    chipOn: "border border-pet-green-deep bg-pet-green-deep text-white",
    surface: "light",
  },
  refill: {
    card: "border-pet-ink bg-pet-coral-deep text-white",
    icon: "bg-pet-ink text-pet-gold",
    chip: "bg-white text-pet-ink",
    chipOn: "bg-pet-gold text-pet-ink",
    surface: "dark",
  },
  care: {
    card: "border-pet-green-deep bg-pet-green-soft text-pet-ink",
    icon: "bg-pet-green-deep text-white",
    chip: "border border-pet-green-line bg-white text-pet-green-deep",
    chipOn: "border border-pet-green-deep bg-pet-green-deep text-white",
    surface: "light",
  },
  clinic: {
    card: "border-pet-violet bg-pet-lilac text-pet-ink",
    icon: "bg-pet-violet text-white",
    chip: "border border-pet-violet-line bg-white text-pet-violet",
    chipOn: "border border-pet-violet bg-pet-violet text-white",
    surface: "light",
  },
};

export function FeatureGlyph({ icon, className }: { icon: FeatureIcon; className: string }) {
  if (icon === "paw") return <PawSticker className={className} />;
  return <Icon name={icon} className={className} />;
}

/** One feature card in the slider: opens the details modal; the chip is a tiny demo toggle. */
export function FeatureCard({
  card,
  isActive,
  on,
  reduceMotion,
  tilt,
  onOpen,
  onToggle,
}: {
  card: SlideFeature;
  isActive: boolean;
  on: boolean;
  reduceMotion: boolean;
  tilt: number;
  onOpen: () => void;
  onToggle: (e: React.MouseEvent) => void;
}) {
  const look = LOOKS[card.id];
  const dark = look.surface === "dark";
  return (
    <motion.div
      role="button"
      tabIndex={0}
      aria-label={`${card.title}: read details`}
      onClick={onOpen}
      onKeyDown={(e) => {
        if (e.key === "Enter" || e.key === " ") {
          e.preventDefault();
          onOpen();
        }
      }}
      whileHover={reduceMotion ? undefined : { y: -5, rotate: tilt }}
      whileTap={reduceMotion ? undefined : { scale: 0.98 }}
      animate={reduceMotion ? undefined : { scale: isActive ? 1 : 0.97, opacity: isActive ? 1 : 0.9 }}
      transition={{ type: "spring", stiffness: 320, damping: 24 }}
      className={`relative flex w-full shrink-0 snap-center cursor-pointer flex-col justify-between gap-4 overflow-hidden rounded-[24px] border-2 px-7 py-4 text-left transition-shadow focus:outline-none focus-visible:ring-4 focus-visible:ring-pet-coral-deep/40 sm:w-[272px] sm:snap-start sm:p-5 lg:w-[calc((100%-32px)/3)] ${look.card} ${
        isActive ? "pet-shadow-card" : "shadow-xs"
      }`}
    >
      <div>
        <div className="mb-3.5 flex items-center justify-between gap-2">
          <div className={`flex h-10 w-10 items-center justify-center rounded-xl ${look.icon}`}>
            <FeatureGlyph icon={card.icon} className="h-5 w-5" />
          </div>
          <StatusPill status={card.status} surface={look.surface} />
        </div>
        <h3 className="mb-1 text-lg leading-snug font-extrabold">{card.title}</h3>
        <p className={`text-xs leading-relaxed sm:text-[13px] ${dark ? "text-white" : "text-pet-ink-muted"}`}>
          {card.summary}
        </p>
      </div>
      <div className="space-y-2">
        <button
          type="button"
          onClick={onToggle}
          aria-pressed={on}
          className={`flex min-h-[44px] w-full cursor-pointer items-center justify-between gap-2 rounded-xl px-3 text-[11px] font-bold transition-colors ${
            on ? look.chipOn : look.chip
          }`}
        >
          <span className="truncate">{on ? card.toggledState : card.defaultState}</span>
          <Icon name="check" className={`h-3.5 w-3.5 shrink-0 ${on ? "opacity-100" : "opacity-45"}`} />
        </button>
        <span className={`block text-[11px] font-bold ${dark ? "text-white/90" : "text-pet-ink/80"}`}>
          {FEATURES_HEADING.readMore}
        </span>
      </div>
    </motion.div>
  );
}
