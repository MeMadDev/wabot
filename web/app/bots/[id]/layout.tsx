"use client";

import { useEffect, useState } from "react";
import { useParams } from "next/navigation";
import PageHeader from "@/components/PageHeader";
import BotNotInMode from "@/components/BotNotInMode";
import PetBotTabs from "@/components/pets/PetBotTabs";
import { useVertical } from "@/components/VerticalProvider";
import { api, type ApiError } from "@/lib/api";
import { PET_PAGE_WIDTH } from "@/lib/pets";

// Bot workspace layout: the page header. Navigation is the sidebar's WhatsApp group;
// pet mode shows the bot's pages as tabs here instead (PetBotTabs). A bot the active
// mode can't open answers 404 (code bot_in_other_mode for the other mode's bot, none
// for an unknown id): the pages are replaced by one calm state, not a raw "bot not found".
export default function BotLayout({ children }: { children: React.ReactNode }) {
  const { id } = useParams<{ id: string }>();
  const { isPet, vertical } = useVertical();
  const [name, setName] = useState<string | null>(null);
  // The 404 code when this mode can't open the bot ("" = no code); null = it can.
  const [notInMode, setNotInMode] = useState<string | null>(null);

  useEffect(() => {
    let live = true;
    setNotInMode(null);
    setName(null);
    api.getBot(id)
      .then((b) => { if (live) setName(b.name); })
      .catch((e: ApiError) => { if (live && e.status === 404) setNotInMode(e.code ?? ""); });
    return () => { live = false; };
  }, [id, vertical]);

  return (
    <div className={`p-4 sm:p-6 lg:p-8 ${isPet ? PET_PAGE_WIDTH : "max-w-5xl"} mx-auto space-y-6 animate-fade-up`}>
      <PageHeader eyebrow={isPet ? "WhatsApp" : "WhatsApp AI"} title={name ?? "Your Bot"} />
      {notInMode !== null ? (
        <BotNotInMode isPet={isPet} code={notInMode} />
      ) : (
        <>
          {isPet && <PetBotTabs botId={id} />}
          {children}
        </>
      )}
    </div>
  );
}
