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

export default function PetToolPage({
  eyebrow,
  title,
  sub,
  actions,
  wide = false,
  hideHeader = false,
  children,
}: {
  eyebrow?: string;
  title: string;
  /** One line under the title. */
  sub?: React.ReactNode;
  /** Buttons beside the title (they wrap below it on phones). */
  actions?: React.ReactNode;
  /** Master-detail screens: up to 1200px instead of 1024px. */
  wide?: boolean;
  /** The page draws its own header (e.g. a detail with a back link). */
  hideHeader?: boolean;
  children: React.ReactNode;
}) {
  const { loading, granted, entitlement } = useVertical();

  return (
    // pb-28 below lg: the floating Meera / Setup buttons never cover the last card.
    <div className={`mx-auto ${wide ? "max-w-[1200px]" : "max-w-5xl"} space-y-6 p-4 pb-28 animate-fade-up sm:p-6 sm:pb-28 lg:p-8`}>
      {loading && !granted ? (
        <PetPageSkeleton />
      ) : !granted ? (
        <EarlyAccess ended={entitlement === "canceled"} />
      ) : (
        <>
          {!hideHeader && (
            <header className="flex flex-wrap items-end justify-between gap-x-4 gap-y-3">
              <div className="min-w-0">
                {eyebrow && <p className="pet-mono" style={{ color: "var(--text-muted)" }}>{eyebrow}</p>}
                <h1 className="mt-1 text-2xl font-bold sm:text-[28px] lg:text-[32px]" style={{ color: "var(--text-primary)" }}>{title}</h1>
                {sub && <p className="mt-1 text-[15px]" style={{ color: "var(--text-secondary)" }}>{sub}</p>}
              </div>
              {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
            </header>
          )}
          {children}
        </>
      )}
    </div>
  );
}
