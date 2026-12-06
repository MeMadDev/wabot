import Link from "next/link";

// Connections is LOCKED for Phase 1 (WhatsApp-only launch, founder 2026-12-06).
// The page code stays in place; this layout shows a coming-soon notice instead of
// rendering it, so a typed URL or an old link can't reach the half-launched hub.
// To unlock: delete this file (and the `locked` prop on the Sidebar item).
export default function ConnectorLayout({ children: _children }: { children: React.ReactNode }) {
  void _children;
  return (
    <div className="mx-auto max-w-xl py-16 text-center">
      <div
        className="mx-auto grid h-14 w-14 place-items-center rounded-2xl text-2xl"
        style={{ backgroundColor: "var(--brand-soft)" }}
        aria-hidden
      >
        🔒
      </div>
      <h1 className="mt-5 text-xl font-bold" style={{ color: "var(--text-primary)" }}>
        Connections — coming soon
      </h1>
      <p className="mt-2 text-sm" style={{ color: "var(--text-secondary)" }}>
        Linking an external store or a courier will be available soon. Right now SmartSeller
        runs your WhatsApp AI — set it up and start answering customers.
      </p>
      <div className="mt-6 flex flex-wrap justify-center gap-3">
        <Link
          href="/"
          className="inline-flex min-h-11 items-center rounded-xl px-4 text-sm font-semibold text-white"
          style={{ backgroundColor: "var(--brand)" }}
        >
          Go to dashboard
        </Link>
        <Link
          href="/billing"
          className="inline-flex min-h-11 items-center rounded-xl px-4 text-sm font-medium"
          style={{ color: "var(--text-secondary)", border: "1px solid var(--border)" }}
        >
          See plans
        </Link>
      </div>
    </div>
  );
}
