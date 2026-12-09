"use client";

import { useParams } from "next/navigation";
import CustomerDetail from "@/components/pets/customers/CustomerDetail";
import { useMedia } from "@/lib/dom";

// /pet/customers/[id] — one pet parent. The layout puts it beside the list from 1280.
export default function PetCustomerPage() {
  const { id } = useParams<{ id: string }>();
  const wide = useMedia("(min-width: 1280px)");
  return <CustomerDetail key={id} id={decodeURIComponent(id)} showBack={!wide} />;
}
