"use client";

import { useEffect, useRef } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { BOT_SETTINGS_LABEL } from "@/lib/nav";

// Pet mode: the bot's pages as tabs under the page header. The sidebar keeps one
// "WhatsApp inbox" item so the whole menu fits above the fold; these tabs carry the rest.
// On a phone the row scrolls sideways: the active tab is scrolled into view and the right
// edge fades so the owner can see there is more.
export default function PetBotTabs({ botId }: { botId: string }) {
  const pathname = usePathname() || "";
  const activeRef = useRef<HTMLAnchorElement>(null);
  const base = `/bots/${botId}`;
  const tabs = [
    { href: `${base}/chats`, label: "Conversations" },
    { href: `${base}/orders`, label: "Leads" },
    { href: base, label: "Overview", exact: true },
    { href: `${base}/teach`, label: "Teach your bot" },
    { href: `${base}/settings`, label: BOT_SETTINGS_LABEL.pet_shop },
    { href: `${base}/test`, label: "Test chat" },
  ];

  useEffect(() => {
    const el = activeRef.current;
    const nav = el?.closest("nav");
    if (!el || !nav) return;
    nav.scrollLeft = Math.max(0, el.offsetLeft - (nav.clientWidth - el.offsetWidth) / 2);
  }, [pathname]);

  return (
    <div className="relative -mx-4 sm:mx-0">
      <nav aria-label="WhatsApp" className="overflow-x-auto px-4 [scrollbar-width:none] sm:px-0">
        <ul className="flex min-w-max gap-1 border-b" style={{ borderColor: "var(--border)" }}>
          {tabs.map((t) => {
            const on = t.exact ? pathname === t.href : pathname === t.href || pathname.startsWith(t.href + "/");
            return (
              <li key={t.href}>
                <Link
                  ref={on ? activeRef : undefined}
                  href={t.href}
                  aria-current={on ? "page" : undefined}
                  className="-mb-px inline-flex min-h-11 items-center whitespace-nowrap border-b-2 px-3 text-sm font-semibold transition-colors"
                  style={{ borderColor: on ? "var(--brand)" : "transparent", color: on ? "var(--text-primary)" : "var(--text-muted)" }}
                >
                  {t.label}
                </Link>
              </li>
            );
          })}
        </ul>
      </nav>
      <div
        aria-hidden
        className="pointer-events-none absolute inset-y-0 right-0 w-8 sm:hidden"
        style={{ background: "linear-gradient(to right, transparent, var(--bg-app))" }}
      />
    </div>
  );
}
