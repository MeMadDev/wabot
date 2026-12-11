"use client";

import { useVertical } from "@/components/VerticalProvider";
import EarlyAccess from "@/components/pets/EarlyAccess";
import PageHeader from "@/components/PageHeader";
import { PET_PAGE_WIDTH } from "@/lib/pets";

// Frame for a pet tool screen: the free-trial (Early access) card until the admin grant, the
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
  wide = true,
  hideHeader = false,
  children,
}: {
  eyebrow?: string;
  title: string;
  /** One line under the title. */
  sub?: React.ReactNode;
  /** Buttons beside the title (they wrap below it on phones). */
  actions?: React.ReactNode;
  /** Up to 1200px (every pet screen, the same left edge as Today); false = 1024px. */
  wide?: boolean;
  /** The page draws its own header (e.g. a detail with a back link). */
  hideHeader?: boolean;
  children: React.ReactNode;
}) {
  const { loading, granted } = useVertical();

  return (
    // pb-28 at every width: the floating Meera / Setup buttons never cover the last card.
    <div className={`mx-auto ${wide ? PET_PAGE_WIDTH : "max-w-5xl"} space-y-6 p-4 pb-28 animate-fade-up sm:p-6 sm:pb-28 lg:p-8 lg:pb-28`}>
      {loading && !granted ? (
        <PetPageSkeleton />
      ) : !granted ? (
        <EarlyAccess />
      ) : (
        <>
          {!hideHeader && (
            <PageHeader eyebrow={eyebrow} title={title} sub={sub} actions={actions} />
          )}
          {children}
        </>
      )}
    </div>
  );
}
