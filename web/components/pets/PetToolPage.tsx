"use client";

import { useVertical } from "@/components/VerticalProvider";
import EarlyAccess from "@/components/pets/EarlyAccess";

// Frame for a pet tool screen: the Early access card until the admin pilot grant, the
// page once granted. app/pet/layout.tsx has already sent non-pet workspaces away.

export function PetPageSkeleton() {
  return (
    <div className="space-y-4" aria-busy="true" aria-label="Loading">
      <div className="skeleton-line h-4 w-28" />
      <div className="skeleton-line h-8 w-56" />
      <div className="skeleton-line h-40 w-full" style={{ borderRadius: "var(--radius-card, 1rem)" }} />
    </div>
  );
}

/** The "Coming in the next update" body used by the S1 stubs. */
export function ComingNext({ children }: { children?: React.ReactNode }) {
  return (
    <div
      className="p-6 text-[15px]"
      style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)", borderRadius: "var(--radius-card, 1rem)", color: "var(--text-secondary)" }}
    >
      <p className="pet-mono" style={{ color: "var(--text-muted)" }}>Coming in the next update</p>
      {children && <p className="mt-2">{children}</p>}
    </div>
  );
}

export default function PetToolPage({
  eyebrow,
  title,
  children,
}: {
  eyebrow?: string;
  title: string;
  children: React.ReactNode;
}) {
  const { loading, granted, entitlement } = useVertical();

  return (
    <div className="mx-auto max-w-5xl space-y-6 p-4 animate-fade-up sm:p-6 lg:p-8">
      {loading && !granted ? (
        <PetPageSkeleton />
      ) : !granted ? (
        <EarlyAccess ended={entitlement === "canceled"} />
      ) : (
        <>
          <header>
            {eyebrow && <p className="pet-mono" style={{ color: "var(--text-muted)" }}>{eyebrow}</p>}
            <h1 className="mt-1 text-2xl font-bold sm:text-[28px] lg:text-[32px]" style={{ color: "var(--text-primary)" }}>{title}</h1>
          </header>
          {children}
        </>
      )}
    </div>
  );
}
