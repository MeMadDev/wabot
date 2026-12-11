"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useVertical } from "@/components/VerticalProvider";
import { api, primaryBot } from "@/lib/api";
import { SETUP_HREF } from "@/lib/config";
import { botHref } from "@/lib/connectWhatsApp";
import { deriveOwned } from "@/lib/entitlements";
import { TRIAL_COPY } from "@/lib/pets/trial";

// Today's WhatsApp card (PET_MODE_PLAN App. B §3.3): chats waiting for a reply + hot leads,
// straight into the inbox; with no bot yet, the way to set one up. Reads the same
// GET /api/stats numbers as the sidebar badges, so the two never disagree.

type State =
  | { kind: "loading" }
  | { kind: "error" }
  | { kind: "no_bot" }
  | { kind: "paused" }
  | { kind: "ready"; botId: string; needsReply: number; hotLeads: number };

export default function WhatsAppCard() {
  const { entitlement, period } = useVertical();
  const [state, setState] = useState<State>({ kind: "loading" });
  // SmartSeller Pets is off: unless the shop has its own WhatsApp plan, the inbox is locked
  // (Sidebar), so this card says replies are paused instead of offering a setup step.
  const petsOff = entitlement === "canceled";

  const load = useCallback(() => {
    setState({ kind: "loading" });
    Promise.all([api.listBots(), api.dashboardStats(), petsOff ? api.myProducts() : null])
      .then(([bots, stats, mine]) => {
        if (mine && !deriveOwned(mine.entitlements).has("whatsapp")) return setState({ kind: "paused" });
        const bot = primaryBot(bots);
        if (!bot?.id) return setState({ kind: "no_bot" });
        setState({ kind: "ready", botId: bot.id, needsReply: stats.needs_reply ?? 0, hotLeads: stats.hot_leads ?? 0 });
      })
      .catch(() => setState({ kind: "error" }));
  }, [petsOff]);

  useEffect(() => {
    load();
  }, [load]);

  return (
    <section
      className="p-5"
      style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)", borderRadius: "var(--radius-card, 1rem)" }}
    >
      <p className="pet-mono" style={{ color: "var(--text-muted)" }}>WhatsApp</p>

      {state.kind === "loading" && (
        <div className="mt-3 space-y-2" aria-busy="true">
          <div className="skeleton-line h-5 w-40" />
          <div className="skeleton-line h-11 w-32" style={{ borderRadius: "9999px" }} />
        </div>
      )}

      {state.kind === "error" && (
        <p className="mt-2 text-sm" style={{ color: "var(--text-secondary)" }}>
          Couldn&apos;t load chats.{" "}
          <button onClick={load} className="font-semibold underline underline-offset-2" style={{ color: "var(--link)" }}>
            Try again
          </button>
        </p>
      )}

      {state.kind === "paused" && (
        <>
          <p className="mt-2 text-[15px]" style={{ color: "var(--text-primary)" }}>
            {TRIAL_COPY.whatsappPaused(period === "trial")}
          </p>
          <CardButton href="/billing">See Billing</CardButton>
        </>
      )}

      {state.kind === "no_bot" && (
        <>
          <p className="mt-2 text-[15px]" style={{ color: "var(--text-primary)" }}>
            Set up WhatsApp so SmartSeller can answer customers.
          </p>
          <CardButton href={SETUP_HREF}>Set up WhatsApp</CardButton>
        </>
      )}

      {state.kind === "ready" && (
        <>
          <p className="pet-display mt-2 text-xl font-bold" style={{ color: "var(--text-primary)" }}>
            {state.needsReply === 0
              ? "No chats need a reply"
              : `${state.needsReply} ${state.needsReply === 1 ? "chat needs" : "chats need"} a reply`}
          </p>
          {state.hotLeads > 0 && (
            <Link
              href={`${botHref(state.botId)}/orders`}
              className="mt-1 inline-flex min-h-[44px] items-center gap-2 text-sm underline-offset-2 hover:underline"
              style={{ color: "var(--danger)" }}
            >
              <span className="h-2 w-2 rounded-full" style={{ backgroundColor: "var(--danger)" }} aria-hidden="true" />
              {state.hotLeads} hot {state.hotLeads === 1 ? "lead" : "leads"} waiting
            </Link>
          )}
          <div>
            <CardButton href={`${botHref(state.botId)}/chats${state.needsReply > 0 ? "?needs=1" : ""}`}>Open inbox</CardButton>
          </div>
        </>
      )}
    </section>
  );
}

function CardButton({ href, children }: { href: string; children: React.ReactNode }) {
  return (
    <Link
      href={href}
      className="mt-4 inline-flex h-11 items-center justify-center rounded-full px-5 text-sm font-semibold transition-colors hover:bg-(--bg-hover)"
      style={{ color: "var(--text-primary)", border: "1px solid var(--border)" }}
    >
      {children}
    </Link>
  );
}
