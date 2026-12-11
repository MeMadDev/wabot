"use client";

import { useState } from "react";
import { api, isWhatsAppConnected, type BotConfig } from "@/lib/api";
import { refreshAdminBusinesses } from "@/lib/adminSearch";
import { botNumber } from "@/lib/botMode";
import { MEERA_BOT_ID } from "@/lib/config";
import { ActionButton, ConfirmRow, type Msg } from "./adminUi";

// SmartSeller's pause on any bot (PUT /api/admin/bots/{id}/disabled sets `admin_paused`), the
// one flow behind /admin/bots and the business page: ask first, then a status line. A refusal
// (409, e.g. Meera) shows the server's own words. The owner's own on/off (`disabled`) is theirs:
// no admin button for it.

/** Pause needs a number to silence; Resume shows whenever SmartSeller paused it. Meera is never
 *  offered (the server answers 409); an owner-off bot gets no Pause. */
export const canPause = (b: BotConfig) =>
  !!b.id && b.id !== MEERA_BOT_ID && (!!b.admin_paused || (isWhatsAppConnected(b) && !b.disabled));

function pauseCopy(b: BotConfig) {
  const on = botNumber(b) || "its number";
  if (b.admin_paused && b.disabled) {
    return {
      button: "Resume (SmartSeller)",
      busy: "Resuming…",
      ask: `Lift SmartSeller's pause on ${b.name}? It still stays off, because the owner turned it off. It replies again once they turn it on.`,
      done: `SmartSeller's pause on ${b.name} is lifted. It stays off until the owner turns it on.`,
    };
  }
  return b.admin_paused
    ? {
        button: "Resume (SmartSeller)",
        busy: "Resuming…",
        ask: `Resume ${b.name}? Customers on ${on} get replies again.`,
        done: `${b.name} is replying again.`,
      }
    : {
        button: "Pause (SmartSeller)",
        busy: "Pausing…",
        ask: `Pause ${b.name}? Customers on ${on} get no replies until you resume. Nothing is deleted.`,
        done: `${b.name} is paused. Customers get no replies until you resume it here.`,
      };
}

export type PauseFlow = ReturnType<typeof usePauseBot>;

/** `onDone` gets the bot as the server saved it (reload the list, or patch a row). */
export function usePauseBot(onDone: (bot: BotConfig) => void | Promise<void>) {
  const [confirmId, setConfirmId] = useState<string | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);
  const [msg, setMsg] = useState<Msg | null>(null);

  const run = async (b: BotConfig) => {
    if (!b.id || !canPause(b)) return;
    const copy = pauseCopy(b);
    setConfirmId(null);
    setBusyId(b.id);
    setMsg(null);
    try {
      const { bot } = await api.adminSetBotDisabled(b.id, !b.admin_paused);
      refreshAdminBusinesses();
      await onDone(bot);
      setMsg({ ok: true, text: copy.done });
    } catch (e) {
      setMsg({ ok: false, text: `${(e as Error).message || "Couldn't reach the server"}. Nothing changed.` });
    } finally {
      setBusyId(null);
    }
  };

  const ask = (b: BotConfig) => {
    setMsg(null);
    setConfirmId(b.id ?? null);
  };

  return { confirmId, busyId, msg, run, ask, cancel: () => setConfirmId(null) };
}

/** The Pause / Resume button; for Meera a line saying why there is none. */
export function PauseButton({ bot, flow }: { bot: BotConfig; flow: PauseFlow }) {
  if (!canPause(bot)) {
    return bot.id === MEERA_BOT_ID ? (
      <p className="text-xs" style={{ color: "var(--text-muted)" }}>Our own sales bot: not paused from here.</p>
    ) : null;
  }
  const copy = pauseCopy(bot);
  return (
    <ActionButton
      label={copy.button}
      busyLabel={copy.busy}
      tone={bot.admin_paused ? "brand" : "danger"}
      busy={flow.busyId === bot.id}
      disabled={flow.busyId !== null || flow.confirmId === bot.id}
      onClick={() => flow.ask(bot)}
    />
  );
}

/** The ask-first row, shown under the bot whose button was tapped. */
export function PauseConfirm({ bot, flow }: { bot: BotConfig; flow: PauseFlow }) {
  if (!canPause(bot) || flow.confirmId !== bot.id) return null;
  const copy = pauseCopy(bot);
  return (
    <ConfirmRow
      text={copy.ask}
      confirmLabel={copy.button}
      tone={bot.admin_paused ? "brand" : "danger"}
      onConfirm={() => void flow.run(bot)}
      onCancel={flow.cancel}
    />
  );
}
