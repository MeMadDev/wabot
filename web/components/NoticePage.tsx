import Link from "next/link";

// A centred full-page notice: an optional icon or eyebrow, a title, one line and up to
// two links (primary first). Used by the 404 page and the coming-soon locks.

export type NoticeLink = { label: string; href: string };

export default function NoticePage({
  icon,
  eyebrow,
  title,
  body,
  actions = [],
}: {
  icon?: React.ReactNode;
  eyebrow?: string;
  title: string;
  body: string;
  actions?: NoticeLink[];
}) {
  return (
    <div className="mx-auto max-w-xl px-4 py-16 text-center">
      {icon && (
        <div className="mx-auto mb-5 grid h-14 w-14 place-items-center rounded-2xl text-2xl" style={{ backgroundColor: "var(--brand-soft)" }} aria-hidden>
          {icon}
        </div>
      )}
      {eyebrow && (
        <p className="mb-2 text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>
          {eyebrow}
        </p>
      )}
      <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>
        {title}
      </h1>
      <p className="mt-2 text-sm" style={{ color: "var(--text-secondary)" }}>
        {body}
      </p>
      {actions.length > 0 && (
        <div className="mt-6 flex flex-wrap justify-center gap-3">
          {actions.map((a, i) => (
            <Link
              key={a.href}
              href={a.href}
              className={`inline-flex min-h-11 items-center rounded-xl px-4 text-sm ${i === 0 ? "font-semibold text-white" : "font-medium"}`}
              style={i === 0 ? { backgroundColor: "var(--brand)" } : { color: "var(--text-secondary)", border: "1px solid var(--border)" }}
            >
              {a.label}
            </Link>
          ))}
        </div>
      )}
    </div>
  );
}
