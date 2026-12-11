"use client";

import Link from "next/link";
import { useState } from "react";
import { usePathname } from "next/navigation";
import MetaBillingNote from "@/components/MetaBillingNote";
import { useVertical } from "@/components/VerticalProvider";
import { PET_PAGE_WIDTH, PET_TEMPLATES } from "@/lib/pets";

// Broadcasts — the workspace-scoped WhatsApp template broadcast area. Tabs: Campaigns
// (send an approved template to opted-in contacts), Templates (author + submit templates
// for Meta approval), and Order updates (the per-stage order-lifecycle auto-messages).
// Nav lives under the WhatsApp section in Sidebar.tsx.
const TABS = [
  { href: "/broadcasts/campaigns", label: "Campaigns" },
  { href: "/broadcasts/templates", label: "Templates" },
  { href: "/broadcasts/automations", label: "Order updates" },
];
export default function BroadcastsLayout({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  const { isPet } = useVertical();
  const [feeOpen, setFeeOpen] = useState(false);

  return (
    // Pet: pb-28 keeps the floating Setup guide / Ask Meera buttons off the last card (as PetToolPage).
    <div className={`p-4 sm:p-6 lg:p-8 ${isPet ? `${PET_PAGE_WIDTH} pb-28 sm:pb-28 lg:pb-28` : "max-w-5xl"} mx-auto animate-fade-up space-y-6`}>
      {/* Tab bar — mirrors the dark CRM pill-tabs used on the Instagram workspace. Pet mode has
          no tabs: pets get Message templates from their own menu item (PET_MODE_PLAN kept
          broadcast campaigns and order updates out of pets). */}
      {!isPet && (
        <div
          className="flex gap-0.5 rounded-xl p-0.5 w-full sm:w-fit"
          style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}
        >
          {TABS.map((t) => {
            const on = pathname === t.href || pathname.startsWith(t.href + "/");
            return (
              <Link
                key={t.href}
                href={t.href}
                className="flex min-h-11 flex-1 items-center justify-center whitespace-nowrap rounded-lg px-2 py-2 text-[13px] font-semibold transition-all duration-150 sm:min-h-0 sm:flex-none sm:px-4 sm:text-sm"
                style={
                  on
                    ? { backgroundColor: "var(--seg-on-bg)", color: "var(--seg-on-fg)", boxShadow: "var(--seg-on-shadow)" }
                    : { backgroundColor: "transparent", color: "var(--text-muted)" }
                }
              >
                {t.label}
              </Link>
            );
          })}
        </div>
      )}
      {/* Pet: one calm line; the templates page puts it under its own header. */}
      {isPet ? (
        pathname !== PET_TEMPLATES && <MetaBillingNote variant="calm" />
      ) : (
        <>
          {/* Phone: the fee note folds to one line so the page title and its action come first. */}
          <details
            open={feeOpen}
            onToggle={(e) => setFeeOpen(e.currentTarget.open)}
            className="group rounded-xl text-xs sm:hidden"
            style={{ backgroundColor: "var(--brand-soft)", border: "1px solid var(--border)" }}
          >
            <summary
              className="flex min-h-11 cursor-pointer list-none items-center justify-between gap-2 px-4 [&::-webkit-details-marker]:hidden"
              style={{ color: "var(--text-primary)" }}
            >
              <span className="min-w-0 truncate font-semibold">💳 Template fees are paid to Meta</span>
              <span className="shrink-0 font-semibold group-open:hidden" style={{ color: "var(--link)" }}>Details</span>
              <span className="hidden shrink-0 font-semibold group-open:inline" style={{ color: "var(--link)" }}>Hide</span>
            </summary>
            {feeOpen && (
              <div className="px-1 pb-1">
                <MetaBillingNote />
              </div>
            )}
          </details>
          <div className="hidden sm:block">
            <MetaBillingNote />
          </div>
        </>
      )}
      {children}
    </div>
  );
}
