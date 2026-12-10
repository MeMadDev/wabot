"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { BOT_SETTINGS_LABEL } from "@/lib/nav";

// Pet mode: the bot's pages as tabs under the page header. The sidebar keeps one
// "WhatsApp inbox" item so the whole menu fits above the fold; these tabs carry the rest.
export default function PetBotTabs({ botId }: { botId: string }) {
  const pathname = usePathname() || "";
  const base = `/bots/${botId}`;
  const tabs = [
    { href: `${base}/chats`, label: "Conversations" },
    { href: `${base}/orders`, label: "Leads" },
    { href: base, label: "Overview", exact: true },
    { href: `${base}/teach`, label: "Teach your bot" },
    { href: `${base}/settings`, label: BOT_SETTINGS_LABEL.pet_shop },
    { href: `${base}/test`, label: "Test chat" },
  ];
  return (
    <nav aria-label="WhatsApp" className="-mx-4 overflow-x-auto px-4 sm:mx-0 sm:px-0">
      <ul className="flex min-w-max gap-1 border-b" style={{ borderColor: "var(--border)" }}>
        {tabs.map((t) => {
          const on = t.exact ? pathname === t.href : pathname === t.href || pathname.startsWith(t.href + "/");
          return (
            <li key={t.href}>
              <Link
                href={t.href}
                aria-current={on ? "page" : undefined}
                className="-mb-px inline-flex min-h-11 items-center border-b-2 px-3 text-sm font-semibold transition-colors"
                style={{ borderColor: on ? "var(--brand)" : "transparent", color: on ? "var(--text-primary)" : "var(--text-muted)" }}
              >
                {t.label}
              </Link>
            </li>
          );
        })}
      </ul>
    </nav>
  );
}
