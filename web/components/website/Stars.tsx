// Stars renders a 0–5 star rating. Read-only by default; pass onSelect to make it
// an input (the review form). `value` may be fractional for an average display.
export default function Stars({
  value,
  size = 14,
  onSelect,
  className,
}: {
  value: number;
  size?: number;
  onSelect?: (n: number) => void;
  className?: string;
}) {
  const interactive = !!onSelect;
  return (
    <span className={`inline-flex items-center ${className ?? ""}`} style={{ gap: 1 }}>
      {[1, 2, 3, 4, 5].map((i) => {
        const filled = value >= i - 0.25; // round half-up for display
        const star = (
          <svg width={size} height={size} viewBox="0 0 20 20" fill={filled ? "#f59e0b" : "none"} stroke="#f59e0b" strokeWidth="1.4" aria-hidden="true">
            <path d="M10 1.5l2.6 5.3 5.9.9-4.3 4.1 1 5.8L10 14.9 4.8 17.6l1-5.8L1.5 7.7l5.9-.9z" strokeLinejoin="round" />
          </svg>
        );
        return interactive ? (
          <button key={i} type="button" onClick={() => onSelect!(i)} aria-label={`${i} star${i > 1 ? "s" : ""}`} className="leading-none">
            {star}
          </button>
        ) : (
          <span key={i} className="leading-none">{star}</span>
        );
      })}
    </span>
  );
}
