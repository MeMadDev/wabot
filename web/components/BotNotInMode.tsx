"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { api, primaryBot } from "@/lib/api";
import { botHref } from "@/lib/connectWhatsApp";
import { SETUP_HREF } from "@/lib/config";

// /bots/[id]/* answered 404. With code `bot_in_other_mode` the bot is this workspace's,
// kept in the other mode (an old bookmark from before a mode switch); without a code the
// id is unknown. The way out is this mode's own bot, or setup when it has none.
export const BOT_IN_OTHER_MODE = "bot_in_other_mode";

const OTHER_MODE_BODY = "Its chats are kept. SmartSeller switches modes for you on request.";
const COPY = {
  inPets: { title: "This bot belongs to your Products mode", body: OTHER_MODE_BODY },
  inProducts: { title: "This bot belongs to your Pets mode", body: OTHER_MODE_BODY },
  unknown: { title: "We couldn't find this bot", body: "The link may be out of date." },
};

export default function BotNotInMode({ isPet, code }: { isPet: boolean; code?: string }) {
  const copy = code !== BOT_IN_OTHER_MODE ? COPY.unknown : isPet ? COPY.inPets : COPY.inProducts;
  // undefined = still looking; null = this mode has no bot yet (→ setup).
  const [home, setHome] = useState<string | null | undefined>(undefined);
  useEffect(() => {
    let live = true;
    api.listBots()
      .then((bots) => {
        const b = primaryBot(bots);
        if (live) setHome(b?.id ? botHref(b.id) : null);
      })
      .catch(() => { if (live) setHome(null); });
    return () => { live = false; };
  }, []);

  return (
    <div
      role="status"
      className="rounded-2xl p-5 sm:p-6 space-y-4"
      style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
    >
      <div className="space-y-1.5">
        <h2 className="text-base font-semibold" style={{ color: "var(--text-primary)" }}>{copy.title}</h2>
        <p className="text-sm" style={{ color: "var(--text-secondary)" }}>{copy.body}</p>
      </div>
      {home !== undefined && (
        <Link
          href={home ?? SETUP_HREF}
          className="inline-flex min-h-11 items-center justify-center rounded-xl px-5 py-2.5 text-sm font-semibold text-white transition-all hover:opacity-90"
          style={{ backgroundColor: "var(--brand)" }}
        >
          {home ? "Open your WhatsApp bot" : "Set up your bot"}
        </Link>
      )}
    </div>
  );
}
