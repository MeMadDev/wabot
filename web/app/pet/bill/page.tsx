"use client";

import { useVertical } from "@/components/VerticalProvider";
import EarlyAccess from "@/components/pets/EarlyAccess";
import { PetPageSkeleton } from "@/components/pets/PetToolPage";
import CounterBill from "@/components/pets/bill/CounterBill";

// Counter bill. Not wrapped in PetToolPage: its fade-up transform would become the
// containing block of the fixed send bar on phones.
export default function PetBillPage() {
  const { loading, granted, entitlement } = useVertical();

  if (granted) return <CounterBill />;
  return (
    <div className="mx-auto max-w-5xl p-4 animate-fade-up sm:p-6 lg:p-8">
      {loading ? <PetPageSkeleton /> : <EarlyAccess ended={entitlement === "canceled"} />}
    </div>
  );
}
