// SmartSeller brand lockup. Uses the OFFICIAL S-mark asset (never recreated —
// brand guidelines §5/§10 "Asset Lock"). Wordmark is Inter Bold in a single
// colour: Dark Slate (#3A4047) on light, reversed white on dark. Never two-tone,
// never green (guidelines §5/§6).
import Link from "next/link";

export function BrandMark({ className = "h-9 w-9" }: { className?: string }) {
  // eslint-disable-next-line @next/next/no-img-element
  return (
    <img
      src="/brand/mark.png"
      alt=""
      aria-hidden
      className={`${className} select-none object-contain`}
      draggable={false}
    />
  );
}

export function Wordmark({ light = false }: { light?: boolean }) {
  return (
    <span
      className="text-xl font-bold"
      style={{ color: light ? "#ffffff" : "var(--slate)", letterSpacing: "-0.02em" }}
    >
      SmartSeller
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
