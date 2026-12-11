"use client";

import { useState } from "react";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import PetToolPage from "@/components/pets/PetToolPage";
import CustomerList from "@/components/pets/customers/CustomerList";
import { CustomersProvider, useCustomers } from "@/components/pets/customers/CustomersContext";
import { AddParentSheet } from "@/components/pets/PetSheets";
import { IconPlus } from "@/components/nav/NavIcons";
import { useMedia } from "@/lib/dom";
import { localDigits } from "@/lib/pets/format";
import { PET_CUSTOMERS } from "@/lib/pets";

// Customers & pets (PET_MODE_PLAN App. B §5). Below 1280: the list at /pet/customers and
// the detail on its own route. From 1280: master-detail — the list (420px) stays mounted
// beside the detail pane and each row is a link, so the URL carries the selection.
export default function CustomersLayout({ children }: { children: React.ReactNode }) {
  return (
    <CustomersProvider>
      <CustomersShell>{children}</CustomersShell>
    </CustomersProvider>
  );
}

function CustomersShell({ children }: { children: React.ReactNode }) {
  const wide = useMedia("(min-width: 1280px)");
  const params = useParams<{ id?: string }>();
  const id = typeof params?.id === "string" ? decodeURIComponent(params.id) : undefined;
  const router = useRouter();
  const { state, reload } = useCustomers();
  const [adding, setAdding] = useState(false);
  const showList = wide || !id;

  const existingName = (local: string) => {
    if (state.kind !== "ready") return undefined;
    const c = state.customers.find((x) => localDigits(x.phone) === local);
    return c ? c.name || null : undefined;
  };

  return (
    <PetToolPage
      eyebrow="Counter"
      title="Customers & pets"
      wide
      hideHeader={!showList}
      actions={
        <>
          {/* A customer open beside the list has its own primary action: this one steps back. */}
          <button type="button" onClick={() => setAdding(true)} className={`${wide && id ? "pet-btn-secondary" : "pet-btn-primary"} inline-flex h-11 items-center gap-2 rounded-full px-5 text-sm font-semibold`}>
            <IconPlus className="h-4 w-4" />
            Add pet parent
          </button>
          <Link href="/customers" className="pet-btn-secondary inline-flex h-11 items-center rounded-full px-5 text-sm font-semibold">
            All WhatsApp contacts
          </Link>
        </>
      }
    >
      {wide ? (
        <div className="grid grid-cols-[420px_minmax(0,1fr)] items-start gap-6">
          <div className="sticky top-6">
            <CustomerList selectedId={id} onAdd={() => setAdding(true)} compact={false} />
          </div>
          <div className="min-w-0">{children}</div>
        </div>
      ) : showList ? (
        <CustomerList onAdd={() => setAdding(true)} compact />
      ) : (
        children
      )}
      {adding && (
        <AddParentSheet
          existingName={existingName}
          onClose={() => setAdding(false)}
          onCreated={(pet) => {
            setAdding(false);
            reload();
            router.push(`${PET_CUSTOMERS}/${encodeURIComponent(pet.customer_profile_id)}`);
          }}
        />
      )}
    </PetToolPage>
  );
}
