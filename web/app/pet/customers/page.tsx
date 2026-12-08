"use client";

import Link from "next/link";
import PetToolPage, { ComingNext } from "@/components/pets/PetToolPage";

export default function PetCustomers() {
  return (
    <PetToolPage eyebrow="Counter" title="Customers & pets">
      <ComingNext>Your customers and their pets, with who said yes to reminders.</ComingNext>
      <Link href="/customers" className="inline-block text-sm font-semibold underline underline-offset-2" style={{ color: "var(--brand)" }}>
        All WhatsApp contacts
      </Link>
    </PetToolPage>
  );
}
