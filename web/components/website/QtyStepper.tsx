"use client";

// QtyStepper — the single, prominent quantity control used across the storefront
// (product page + cart drawer). Premium, Shopify-style pill: a framed white track
// with the store's primary colour on the border + glyphs, a bold readable count,
// and clear hover/press feedback — so it's unmistakable on any template (the old
// inline steppers were tiny grey-on-white and easy to miss). The parent owns
// clamping/removal: pass min=1 to stop at one, or min=0 so a "−" at one removes
// the line.
export default function QtyStepper({
  value,
  onChange,
  primary,
  min = 0,
  max,
  size = "md",
  ariaLabel = "Quantity",
}: {
  value: number;
  onChange: (next: number) => void;
  primary: string;
  min?: number;
  max?: number;
  size?: "sm" | "md";
  ariaLabel?: string;
}) {
  const dim = size === "sm" ? "h-8 w-8 text-xl" : "h-10 w-10 text-2xl";
  const canDec = value > min;
  const canInc = max === undefined || value < max;
  const btn =
    "grid place-items-center rounded-full font-semibold leading-none transition-transform " +
    "hover:bg-black/[0.06] active:scale-90 disabled:opacity-30 disabled:hover:bg-transparent " +
    "disabled:cursor-not-allowed";
  return (
    <div
      role="group"
      aria-label={ariaLabel}
      className="inline-flex items-center gap-1 rounded-full border bg-white p-1 shadow-sm"
      style={{ borderColor: `${primary}66` }}
    >
      <button
        type="button"
        onClick={() => canDec && onChange(value - 1)}
        disabled={!canDec}
        aria-label="Decrease quantity"
        className={`${btn} ${dim}`}
        style={{ color: primary }}
      >
        −
      </button>
      <span className="min-w-[2rem] text-center text-base font-bold tabular-nums text-gray-900">
        {value}
      </span>
      <button
        type="button"
        onClick={() => canInc && onChange(value + 1)}
        disabled={!canInc}
        aria-label="Increase quantity"
        className={`${btn} ${dim}`}
        style={{ color: primary }}
      >
        +
      </button>
    </div>
  );
}
