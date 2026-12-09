"use client";

import { PetCard } from "@/components/pets/ui";
import { IconPawPrint } from "@/components/pets/PetIcons";

// /pet/customers: the list is drawn by the layout. This is the empty detail pane of the
// 1280 master-detail (below 1280 the layout shows only the list).
export default function PetCustomersIndex() {
  return (
    <PetCard className="grid min-h-[240px] place-items-center p-8 text-center">
      <div>
        <IconPawPrint className="mx-auto h-6 w-6" />
        <p className="mt-2 text-[15px]" style={{ color: "var(--text-secondary)" }}>
          Pick a customer to see their pets, reminders and bills.
        </p>
      </div>
    </PetCard>
  );
}
