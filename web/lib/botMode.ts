// A bot's mode as the admin sees it (MODE_SEPARATION_PLAN §6). Kept out of lib/vertical.ts,
// which the root layout imports, so the API client stays out of every page's server graph.

import { isWhatsAppConnected, type BotConfig } from "@/lib/api";
import { formatPhone } from "@/lib/customerDisplay";
import { PET_VERTICAL } from "@/lib/vertical";

type ModeBot = Pick<BotConfig, "vertical" | "phone_number_id" | "whatsapp_number" | "disabled" | "admin_paused">;

/** The mode a bot belongs to, as the admin sees it. */
export function botModeLabel(b: ModeBot): "Pets" | "Products" {
  return b.vertical === PET_VERTICAL ? "Pets" : "Products";
}

/** A bot that answers customers: bound to a number, not turned off by its owner and not paused by SmartSeller. */
export function isBotLive(b: ModeBot): boolean {
  return isWhatsAppConnected(b) && !b.disabled && !b.admin_paused;
}

/** A bot's number as "+91 98123 45678"; "" when the number isn't known. */
export function botNumber(b: ModeBot): string {
  return b.whatsapp_number ? formatPhone(b.whatsapp_number) : "";
}

/** One sentence per live bot of the mode being left: it keeps answering customers while hidden.
 *  The number uses non-breaking spaces so it never wraps mid-number. */
export function liveNumberLines(bots: ModeBot[], leaving: string, nowOn: string): string {
  return bots
    .filter((b) => (b.vertical ?? "") === leaving && isBotLive(b))
    .map((b) => `${botNumber(b).replace(/ /g, "\u00a0") || "Its WhatsApp number"} keeps replying to customers while ${nowOn} is on; its chats are hidden from the owner until you switch back.`)
    .join(" ");
}

/** Admin confirms for a mode switch (MODE_SEPARATION_PLAN §6). */
export const MODE_ON_CONFIRM =
  "Switch this workspace to Pets? The owner will see only Pets data. Their Products-mode bot, products, chats and leads are kept and come back if you switch back.";
export const MODE_OFF_CONFIRM =
  "Switch back to Products mode? The owner sees their Products bot, products, chats and leads again. Pets data (bills, customers, pets, the Pets bot) is kept and comes back if you switch to Pets.";
