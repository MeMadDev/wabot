// Prose primitives for help articles (server-safe, token-themed — no client
// hooks, no raw hex; see DOCS_CENTER_DESIGN_SPEC.md §0.2 + §4). Article bodies
// compose these; pages render them on the server (SSG). The assertions below
// run when an article renders, so `npm run build` fails on a limit violation.

import { Children, type ReactNode } from "react";

/** Content-limit guard (spec §7). Throws → surfaces at build time via SSG. */
function assertContent(cond: boolean, message: string): void {
  if (!cond) throw new Error(`help content: ${message}`);
}

/* ── Existing primitives (P/UL/OL/Tip unchanged; H + Code upgraded) ───────── */

export function P({ children }: { children: ReactNode }) {
  return <p className="mb-3 leading-relaxed">{children}</p>;
}

export function UL({ children }: { children: ReactNode }) {
  return <ul className="mb-3 ml-5 list-disc space-y-1.5">{children}</ul>;
}

export function OL({ children }: { children: ReactNode }) {
  return <ol className="mb-3 ml-5 list-decimal space-y-1.5">{children}</ol>;
}

/** In-article H2 — identical style to sectioned articles' section titles so
 *  legacy `body` articles and `sections` articles match (spec §4). */
export function H({ children }: { children: ReactNode }) {
  return (
    <h2
      className="mt-10 mb-3 text-lg font-semibold scroll-mt-20 lg:scroll-mt-8"
      style={{ color: "var(--text-primary)" }}
    >
      {children}
    </h2>
  );
}

export function Code({ children }: { children: ReactNode }) {
  return (
    <code
      className="rounded px-1 text-[0.85em] break-all"
      style={{ backgroundColor: "var(--bg-hover)", color: "var(--brand)" }}
    >
      {children}
    </code>
  );
}

export function Tip({ children }: { children: ReactNode }) {
  return (
    <div
      className="my-4 rounded-xl p-3 text-sm"
      style={{ backgroundColor: "rgba(16,185,129,0.08)", border: "1px solid rgba(16,185,129,0.2)" }}
    >
      <span className="font-semibold" style={{ color: "var(--emerald)" }}>Tip · </span>
      <span>{children}</span>
    </div>
  );
}

/* ── New primitives (spec §4) ─────────────────────────────────────────────── */

/** Amber counterpart to Tip — for destructive/irreversible caveats. */
export function Warning({ children }: { children: ReactNode }) {
  return (
    <div
      className="my-4 rounded-xl p-3 text-sm"
      style={{ backgroundColor: "rgba(245,158,11,0.08)", border: "1px solid rgba(245,158,11,0.25)" }}
    >
      <span className="font-semibold text-amber-500">Warning · </span>
      <span>{children}</span>
    </div>
  );
}

/** Numbered how-to. Usage: <Steps><Step title="Open the editor">…</Step></Steps> */
export function Steps({ children }: { children: ReactNode }) {
  const items = Children.toArray(children);
  assertContent(items.length <= 9, `Steps: max 9 steps per block (got ${items.length})`);
  return (
    <ol className="my-5 list-none p-0">
      {items.map((child, i) => (
        <li key={i} className="group relative grid grid-cols-[24px_1fr] gap-x-3 pb-6 last:pb-0">
          {/* vertical connector from the circle down to the next step */}
          <span
            aria-hidden
            className="absolute left-3 top-7 bottom-0 w-0 group-last:hidden"
            style={{ borderLeft: "1px solid var(--border-soft)" }}
          />
          <span
            className="grid h-6 w-6 place-items-center rounded-full text-xs font-semibold"
            style={{ backgroundColor: "var(--brand-soft)", color: "var(--brand)" }}
          >
            {i + 1}
          </span>
          <div className="min-w-0">{child}</div>
        </li>
      ))}
    </ol>
  );
}

/** One step inside <Steps>. The optional title lines up with the number circle. */
export function Step({ title, children }: { title?: string; children: ReactNode }) {
  return (
    <>
      {title && (
        <div className="text-sm font-medium leading-6" style={{ color: "var(--text-primary)" }}>
          {title}
        </div>
      )}
      <div className={title ? "mt-1" : undefined}>{children}</div>
    </>
  );
}

/** Screenshot slot. Without `src` it renders a styled placeholder frame —
 *  real screenshots land post-review (DOCS_CENTER_PLAN.md, screenshots deferred). */
export function Figure({
  caption,
  src,
  alt,
  ratio = "16/10",
}: {
  caption: string;
  src?: string;
  alt?: string;
  ratio?: string;
}) {
  assertContent(caption.length <= 120, `Figure: caption must be ≤ 120 chars (got ${caption.length})`);
  return (
    <figure className="my-5">
      {src ? (
        // eslint-disable-next-line @next/next/no-img-element -- static docs image, lazy + async
        <img
          src={src}
          alt={alt ?? caption}
          loading="lazy"
          decoding="async"
          className="w-full rounded-xl"
          style={{ border: "1px solid var(--border)" }}
        />
      ) : (
        <div
          className="grid w-full place-items-center rounded-xl"
          style={{
            aspectRatio: ratio,
            backgroundColor: "var(--bg-card-alt)",
            border: "1px dashed var(--border)",
          }}
        >
          <div className="text-center">
            <svg
              className="mx-auto h-5 w-5"
              style={{ color: "var(--text-muted)" }}
              fill="none"
              viewBox="0 0 24 24"
              stroke="currentColor"
              strokeWidth={2}
            >
              <path
                strokeLinecap="round"
                strokeLinejoin="round"
                d="M4 16l4.586-4.586a2 2 0 012.828 0L16 16m-2-2l1.586-1.586a2 2 0 012.828 0L20 14m-6-6h.01M6 20h12a2 2 0 002-2V6a2 2 0 00-2-2H6a2 2 0 00-2 2v12a2 2 0 002 2z"
              />
            </svg>
            <div className="mt-1.5 text-[11px]" style={{ color: "var(--text-muted)" }}>
              Preview coming soon
            </div>
          </div>
        </div>
      )}
      <figcaption className="mt-2 text-left text-xs" style={{ color: "var(--text-muted)" }}>
        {caption}
      </figcaption>
    </figure>
  );
}

/** Small data table. Scrolls inside its own wrapper — never the page. */
export function Table({ head, rows }: { head: string[]; rows: ReactNode[][] }) {
  assertContent(head.length <= 5, `Table: max 5 columns (got ${head.length})`);
  for (const cell of head) {
    assertContent(cell.length <= 24, `Table: header cell "${cell}" must be ≤ 24 chars`);
  }
  for (const row of rows) {
    assertContent(row.length <= 5, `Table: max 5 columns in a row (got ${row.length})`);
  }
  return (
    <div className="my-4 overflow-x-auto rounded-xl" style={{ border: "1px solid var(--border)" }}>
      <table className="w-full text-sm">
        <thead>
          <tr style={{ backgroundColor: "var(--bg-card-alt)" }}>
            {head.map((h) => (
              <th
                key={h}
                className="px-4 py-2.5 text-left text-[11px] font-semibold uppercase tracking-wider"
                style={{ color: "var(--text-muted)" }}
              >
                {h}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((row, i) => (
            <tr key={i} className="border-t" style={{ borderColor: "var(--border-soft)" }}>
              {row.map((cell, j) => (
                <td key={j} className="px-4 py-2.5" style={{ color: "var(--text-secondary)" }}>
                  {cell}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
