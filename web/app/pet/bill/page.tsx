"use client";

import PetToolPage, { ComingNext } from "@/components/pets/PetToolPage";

export default function PetBill() {
  return (
    <PetToolPage eyebrow="Counter" title="Counter bill">
      <ComingNext>Bill a customer at the counter and send the receipt on WhatsApp.</ComingNext>
    </PetToolPage>
  );
}
