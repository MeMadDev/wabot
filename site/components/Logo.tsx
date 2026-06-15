// SmartSeller brand mark + wordmark. A custom monogram (storefront "spark") rather
// than the WhatsApp glyph — the product is a 4-pillar platform, not just WhatsApp.
import Link from "next/link";

export function BrandMark({ className = "h-9 w-9" }: { className?: string }) {
  return (
    <span
      className={`relative inline-flex items-center justify-center rounded-xl ${className}`}
      style={{
        backgroundImage: "linear-gradient(145deg, #fb923c 0%, #f97316 55%, #ea580c 100%)",
        boxShadow: "0 6px 16px -6px rgba(249,115,22,0.6), inset 0 1px 0 rgba(255,255,255,0.35)",
      }}
      aria-hidden
    >
      {/* Upward growth spark / storefront arrow */}
      <svg viewBox="0 0 24 24" fill="none" className="h-1/2 w-1/2 text-white">
        <path
          d="M4 14.5 10 8l4 4 6-7"
          stroke="currentColor"
          strokeWidth="2.2"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
        <path
          d="M15.5 5H20v4.5"
          stroke="currentColor"
          strokeWidth="2.2"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
      </svg>
    </span>
  );
}

export function Wordmark({ light = false }: { light?: boolean }) {
  return (
    <span className={`text-xl font-bold tracking-tight ${light ? "text-white" : "text-slate-900"}`}>
      Smart<span className="text-orange-500">Seller</span>
    </span>
  );
}

export default function Logo({
  light = false,
  href = "/",
}: {
  light?: boolean;
  href?: string;
}) {
  return (
    <Link href={href} className="flex items-center gap-2.5">
      <BrandMark className="h-8 w-8" />
      <Wordmark light={light} />
    </Link>
  );
}
