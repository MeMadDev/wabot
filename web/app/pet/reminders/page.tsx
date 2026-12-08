"use client";

import PetToolPage, { ComingNext } from "@/components/pets/PetToolPage";

export default function PetReminders() {
  return (
    <PetToolPage eyebrow="Counter" title="Reminders">
      <ComingNext>Refill, grooming and vaccination reminders. They go only to customers who said yes.</ComingNext>
    </PetToolPage>
  );
}
