// Shared presentational primitives for the marketing site. Keeping these in one
// place keeps the visual language consistent across every section (eyebrow label,
// section heading rhythm, container width). Server components — no client JS.
import type { ReactNode } from "react";

export function Container({
  children,
  className = "",
}: {
  children: ReactNode;
  className?: string;
}) {
  return <div className={`container-px ${className}`}>{children}</div>;
}

/** Small uppercase, letter-spaced label that sits above every section heading. */
export function Eyebrow({
  children,
  tone = "brand",
  className = "",
}: {
  children: ReactNode;
  tone?: "brand" | "light";
  className?: string;
}) {
  const color = tone === "light" ? "text-orange-400" : "text-orange-600";
  return <p className={`eyebrow ${color} ${className}`}>{children}</p>;
}

/**
 * The centered section header (eyebrow + title + optional sub) used by most
 * sections. `dark` flips the colors for the dark bands.
 */
export function SectionHeading({
  eyebrow,
  title,
  sub,
  dark = false,
  align = "center",
  className = "",
}: {
  eyebrow?: string;
  title: ReactNode;
  sub?: ReactNode;
  dark?: boolean;
  align?: "center" | "left";
  className?: string;
}) {
  const alignment =
    align === "center" ? "text-center items-center mx-auto" : "text-left items-start";
  return (
    <div className={`flex flex-col ${alignment} max-w-2xl ${align === "center" ? "mx-auto" : ""} ${className}`}>
      {eyebrow && (
        <Eyebrow tone={dark ? "light" : "brand"} className="mb-4">
          {eyebrow}
        </Eyebrow>
      )}
      <h2
        className={`text-3xl font-bold leading-[1.12] sm:text-4xl lg:text-[2.75rem] ${
          dark ? "text-white" : "text-slate-900"
        }`}
      >
        {title}
      </h2>
      {sub && (
        <p
          className={`mt-4 text-lg leading-relaxed ${
            dark ? "text-slate-400" : "text-slate-500"
          }`}
        >
          {sub}
        </p>
      )}
    </div>
  );
}
