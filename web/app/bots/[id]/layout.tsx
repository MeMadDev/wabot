"use client";

import { useEffect, useState } from "react";
import { useParams, usePathname } from "next/navigation";
import Link from "next/link";
import { api } from "@/lib/api";

// Tabs shared by every bot sub-page. `match` decides which tab is active for
// the current pathname (Overview is the bare /bots/[id] route).
const TABS = [
  { label: "Overview", seg: "" },
  { label: "Test chat", seg: "test" },
  { label: "Conversations", seg: "chats" },
  { label: "Orders", seg: "orders" },
  { label: "Products", seg: "products" },
  { label: "Settings", seg: "settings" },
];

export default function BotLayout({ children }: { children: React.ReactNode }) {
  const { id } = useParams<{ id: string }>();
  const pathname = usePathname();
  const [name, setName] = useState<string | null>(null);

  useEffect(() => {
    api.getBot(id).then((b) => setName(b.name)).catch(() => {});
  }, [id]);

  const base = `/bots/${id}`;

  return (
    <div className="space-y-6">
      <div>
        <Link href="/" className="text-sm text-neutral-500 hover:underline">
          ← Back to dashboard
        </Link>
        <h1 className="mt-2 text-2xl font-semibold">{name ?? "Bot"}</h1>
      </div>

      <nav className="flex gap-1 border-b border-neutral-200 text-sm">
        {TABS.map((t) => {
          const href = t.seg ? `${base}/${t.seg}` : base;
          const active = t.seg
            ? pathname === href || pathname.startsWith(`${href}/`)
            : pathname === base;
          return (
            <Link
              key={t.label}
              href={href}
              className={`-mb-px border-b-2 px-4 py-2 font-medium transition ${
                active
                  ? "border-[#25D366] text-neutral-900"
                  : "border-transparent text-neutral-500 hover:text-neutral-800"
              }`}
            >
              {t.label}
            </Link>
          );
        })}
      </nav>

      <div>{children}</div>
    </div>
  );
}
