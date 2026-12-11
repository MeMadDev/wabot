"use client";

import type { BotConfig } from "@/lib/api";
import { botStateChips, modeChip } from "@/lib/adminStatus";
import { botNumber } from "@/lib/botMode";
import StatusBadge from "@/components/StatusBadge";
import { Card, CardTitle, StatusLine } from "../adminUi";
import { PauseButton, PauseConfirm, usePauseBot } from "../PauseBot";

/** The shop's bots with mode, state and number; pause or resume each one (asks first). */
export default function BotsCard({
  bots,
  workspaceLive,
  onBotChange,
}: {
  bots: BotConfig[];
  workspaceLive: boolean;
  /** The bot as the server saved it after a pause or resume. */
  onBotChange: (bot: BotConfig) => void;
}) {
  const pause = usePauseBot(onBotChange);

  return (
    <Card className="space-y-3">
      <CardTitle aside={<span className="text-xs" style={{ color: "var(--text-muted)" }}>{bots.length} {bots.length === 1 ? "bot" : "bots"}</span>}>Bots</CardTitle>
      {bots.length === 0 ? (
        <p className="text-sm" style={{ color: "var(--text-muted)" }}>No bots yet. The owner creates one in setup.</p>
      ) : (
        <ul className="space-y-2">
          {bots.map((b) => {
            const m = modeChip(b.vertical);
            const states = botStateChips(b, workspaceLive);
            const number = botNumber(b);
            return (
              <li key={b.id} className="rounded-xl px-4 py-3" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border-soft)" }}>
                <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
                  <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-2">
                      <p className="min-w-0 truncate text-sm font-medium" title={b.name} style={{ color: "var(--text-primary)" }}>{b.name}</p>
                      <StatusBadge tone={m.tone}>{m.label}</StatusBadge>
                    </div>
                    <p className="mt-1 flex flex-wrap items-center gap-1.5 text-xs" style={{ color: "var(--text-muted)" }}>
                      {states.map((c) => <StatusBadge key={c.label} tone={c.tone}>{c.label}</StatusBadge>)}
                      {number && <span>· {number}</span>}
                    </p>
                  </div>
                  <PauseButton bot={b} flow={pause} />
                </div>
                <PauseConfirm bot={b} flow={pause} />
              </li>
            );
          })}
        </ul>
      )}
      <StatusLine msg={pause.msg} />
    </Card>
  );
}
