"use client";

import Link from "next/link";
import { useVertical } from "@/components/VerticalProvider";
import EarlyAccess from "@/components/pets/EarlyAccess";
import WhatsAppCard from "@/components/pets/WhatsAppCard";
import { ComingNext, PetPageSkeleton } from "@/components/pets/PetToolPage";
import { IconPlus } from "@/components/nav/NavIcons";
import { PET_BILL } from "@/lib/pets";

// Today — pet mode's home (PET_MODE_PLAN App. B §3). S1: the frame + the WhatsApp card;
// the bills, totals and receipts land with S2.

function todayEyebrow(): string {
  const d = new Intl.DateTimeFormat("en-IN", { timeZone: "Asia/Kolkata", weekday: "short", day: "numeric", month: "short" }).format(new Date());
  return `Today · ${d.replace(",", "")}`;
}

export default function PetToday() {
  const { loading, granted, entitlement } = useVertical();

  return (
    <div className="mx-auto max-w-[1200px] space-y-6 p-4 animate-fade-up sm:p-6 lg:p-8">
      {loading && !granted ? (
        <PetPageSkeleton />
      ) : !granted ? (
        <div className="grid gap-6 lg:grid-cols-12">
          <div className="lg:col-span-8">
            <EarlyAccess ended={entitlement === "canceled"} />
          </div>
          <div className="lg:col-span-4">
            <WhatsAppCard />
          </div>
        </div>
      ) : (
        <>
          <header className="flex items-end justify-between gap-4">
            <div>
              <p className="pet-mono" style={{ color: "var(--text-muted)" }}>{todayEyebrow()}</p>
              <h1 className="mt-1 text-2xl font-bold sm:text-[28px] lg:text-[32px]" style={{ color: "var(--text-primary)" }}>Today</h1>
            </div>
            <Link
              href={PET_BILL}
              className="pet-btn-primary hidden h-11 shrink-0 items-center gap-2 rounded-full px-5 text-sm font-semibold lg:inline-flex"
            >
              <IconPlus className="w-4 h-4" />
              New bill
            </Link>
          </header>
          <div className="grid gap-6 lg:grid-cols-12">
            <div className="lg:col-span-8">
              <ComingNext>Today&apos;s bills, sales and receipts will show here.</ComingNext>
            </div>
            <div className="lg:col-span-4">
              <WhatsAppCard />
            </div>
          </div>
        </>
      )}
    </div>
  );
}
