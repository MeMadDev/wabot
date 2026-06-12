"use client";

import { useEffect, useState } from "react";
import { useParams } from "next/navigation";
import { api } from "@/lib/api";

// Bot workspace layout — just provides page title context.
// Navigation is handled by the sidebar (Sidebar.tsx).
export default function BotLayout({ children }: { children: React.ReactNode }) {
  const { id } = useParams<{ id: string }>();
  const [name, setName] = useState<string | null>(null);

  useEffect(() => {
    api.getBot(id).then((b) => setName(b.name)).catch(() => {});
  }, [id]);

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-5xl mx-auto space-y-6 animate-fade-up">
      {/* Page header */}
      <div>
        <p className="text-xs font-medium uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>
          WhatsApp AI
        </p>
        <h1 className="text-2xl font-bold text-white">{name ?? "Your Bot"}</h1>
      </div>
      {children}
    </div>
  );
}
