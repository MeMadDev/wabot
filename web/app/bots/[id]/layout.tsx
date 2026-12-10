"use client";

import { useEffect, useState } from "react";
import { useParams } from "next/navigation";
import PageHeader from "@/components/PageHeader";
import PetBotTabs from "@/components/pets/PetBotTabs";
import { useVertical } from "@/components/VerticalProvider";
import { api } from "@/lib/api";
import { PET_PAGE_WIDTH } from "@/lib/pets";

// Bot workspace layout: the page header. Navigation is the sidebar's WhatsApp group;
// pet mode shows the bot's pages as tabs here instead (PetBotTabs).
export default function BotLayout({ children }: { children: React.ReactNode }) {
  const { id } = useParams<{ id: string }>();
  const { isPet } = useVertical();
  const [name, setName] = useState<string | null>(null);

  useEffect(() => {
    api.getBot(id).then((b) => setName(b.name)).catch(() => {});
  }, [id]);

  return (
    <div className={`p-4 sm:p-6 lg:p-8 ${isPet ? PET_PAGE_WIDTH : "max-w-5xl"} mx-auto space-y-6 animate-fade-up`}>
      <PageHeader eyebrow={isPet ? "WhatsApp" : "WhatsApp AI"} title={name ?? "Your Bot"} />
      {isPet && <PetBotTabs botId={id} />}
      {children}
    </div>
  );
}
