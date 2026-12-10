"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import MetaBillingNote from "@/components/MetaBillingNote";
import { useVertical } from "@/components/VerticalProvider";
import { PET_PAGE_WIDTH } from "@/lib/pets";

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

  return (
    <div className={`p-4 sm:p-6 lg:p-8 ${isPet ? PET_PAGE_WIDTH : "max-w-5xl"} mx-auto animate-fade-up space-y-6`}>
      {/* Tab bar — mirrors the dark CRM pill-tabs used on the Instagram workspace. */}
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
              className="flex-1 sm:flex-none rounded-lg px-4 py-2 text-sm font-semibold text-center transition-all duration-150"
              style={
                on
                  ? { backgroundColor: "var(--brand)", color: "#fff", boxShadow: "0 1px 2px rgba(0,0,0,0.15)" }
                  : { backgroundColor: "transparent", color: "var(--text-muted)" }
              }
            >
              {t.label}
            </Link>
          );
        })}
      </div>
      <MetaBillingNote />
      {children}
    </div>
  );
}
