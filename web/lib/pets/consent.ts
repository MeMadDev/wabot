// The ONE copy map for Customers & pets and Reminders (PET_MODE_PLAN App. B §5 + §6): the
// consent status line by source, the four buckets the list filters and the Reminders
// tiles count, every result of "Ask on WhatsApp" / "They said yes at the counter" /
// "Turn off", scheduled-message labels and the pet life-status copy.
// Codes come from docs/reference/PET_API.md (consent + errors).
import type { ApiError } from "@/lib/api";
import type { Pet, PetCustomer, RemindersConsent } from "@/lib/petApi";
import { CANCEL, NETWORK_ERROR } from "@/lib/pets";
import { dayMonth } from "./format";
import { CONNECT_WHATSAPP, type ReceiptTone } from "./receipt";

/** A customer's active pets (the bill picker, list chips, Reminders rows). In-memory and
 *  archived pets stay on the detail only. */
export function activePets(pets: Pet[] | undefined): Pet[] {
  return (pets ?? []).filter((p) => p.status === "active");
}

/** They stopped reminders themselves (a tap or STOP): only their own tap turns them back
 *  on, so staff never get Ask / counter-yes (ruling 7). */
export function stoppedByCustomer(r: RemindersConsent | undefined): boolean {
  return r?.status === "revoked" && (r.source === "customer_tap" || r.source === "stop_keyword");
}

type ConsentFacts = Pick<PetCustomer, "reminders" | "whatsapp_opted_out">;

/** Staff may note a yes heard at the counter: not already on, not stopped by the customer
 *  (ruling 7), and not opted out of WhatsApp (no reminder could reach them). The counter
 *  bill's consent row and the customer's consent card both use this. */
export function canNoteCounterYes(c: ConsentFacts): boolean {
  return c.reminders?.status !== "granted" && !stoppedByCustomer(c.reminders) && !c.whatsapp_opted_out;
}

/** "Ask on WhatsApp" is offered on the same terms as the counter yes. */
export function canAsk(c: ConsentFacts): boolean {
  return canNoteCounterYes(c);
}

/** One bucket per customer, so the four Reminders tiles add up to everyone.
 *  Opted out of WhatsApp wins: no reminder reaches them whatever the consent says. */
export type ConsentBucket = "on" | "not_asked" | "stopped" | "wa_out";

export function consentBucket(c: ConsentFacts): ConsentBucket {
  if (c.whatsapp_opted_out) return "wa_out";
  if (c.reminders?.status === "granted") return "on";
  if (c.reminders?.status === "revoked") return "stopped";
  return "not_asked";
}

export type ConsentTone = ReceiptTone;

/** Row chip (Customers & pets list) and tile label (Reminders) per bucket. */
export const BUCKET_COPY: Record<ConsentBucket, { chip: string; tile: string; tone: ConsentTone }> = {
  on: { chip: "Reminders on", tile: "Said yes", tone: "success" },
  not_asked: { chip: "Not asked", tile: "Not asked yet", tone: "neutral" },
  stopped: { chip: "Reminders off", tile: "Reminders off", tone: "warn" },
  wa_out: { chip: "No WhatsApp", tile: "Opted out of WhatsApp", tone: "danger" },
};

/** List filter chips (§5.1). "Reminders off" = reminders off or no WhatsApp. */
export type ConsentFilter = "all" | "on" | "not_asked" | "out";

export const FILTERS: { key: ConsentFilter; label: string }[] = [
  { key: "all", label: "All" },
  { key: "on", label: "Reminders on" },
  { key: "not_asked", label: "Not asked" },
  { key: "out", label: "Reminders off" },
];

export function matchesFilter(c: PetCustomer, f: ConsentFilter): boolean {
  if (f === "all") return true;
  const b = consentBucket(c);
  return f === "out" ? b === "stopped" || b === "wa_out" : b === f;
}

/** The consent card's status line, by source (§5.2). */
export function consentStatusLine(c: ConsentFacts): { text: string; on: boolean } {
  if (c.whatsapp_opted_out) return { on: false, text: "Can't be asked — no WhatsApp" };
  const r = c.reminders;
  const on = dayMonth(r?.captured_at);
  const at = on ? ` on ${on}` : "";
  if (r?.status === "granted") {
    if (r.source === "customer_tap") return { on: true, text: `On — they tapped "Yes, remind me"${at}` };
    if (r.source === "counter_verbal") return { on: true, text: `On — you noted a yes at the counter${at}` };
    if (r.source === "customer_start") return { on: true, text: `On — they texted START${at}` };
    return { on: true, text: `On${on ? ` since ${on}` : ""}` };
  }
  if (r?.status === "revoked") {
    // A tap can be "No thanks" or "Stop reminders": both are their own no.
    if (r.source === "customer_tap") return { on: false, text: `Off — they said no on WhatsApp${at}` };
    if (r.source === "stop_keyword") return { on: false, text: `Off — they typed STOP${at}` };
    if (r.source === "owner") return { on: false, text: `Off — you turned them off${at}` };
    return { on: false, text: `Off${on ? ` since ${on}` : ""}` };
  }
  return { on: false, text: "Not asked yet" };
}

export const CONSENT_COPY = {
  title: "Reminders",
  help: "Reminders go only to customers who said yes. They can stop any time with one tap.",
  locked: "They stopped reminders themselves. Only they can turn them back on.",
  waOut: "They've stopped WhatsApp messages from your shop, so no reminders or receipts go to them.",
  badgeWaOut: "Opted out of WhatsApp",
  badgeRemindersOff: "Opted out of reminders",
  /** The owner turned them off (not the customer's own choice). */
  badgeRemindersOffOwner: "Reminders off",
  ask: "Ask on WhatsApp",
  asking: "Sending…",
  askedToday: "Already asked today — try tomorrow",
  /** WhatsApp refused the question and today's slot is used. */
  askTomorrow: "Ask again tomorrow",
  counterYes: "They said yes at the counter",
  counterYesTitle: "They said yes at the counter?",
  counterYesBody: (who: string) => `Only note this if ${who} told you just now that they want WhatsApp reminders. They can stop any time with one tap.`,
  counterYesConfirm: "Yes, they said yes",
  counterYesDone: "Reminders on.",
  turnOff: "Turn off reminders",
  turnOffTitle: "Turn off reminders?",
  turnOffBody: (who: string) => `We'll stop sending reminders to ${who} and cancel any that are queued. Receipts still go.`,
  turnOffConfirm: "Turn off",
  turnedOff: (n: number) => (n > 0 ? `Reminders off. ${n} queued ${n === 1 ? "reminder" : "reminders"} cancelled.` : "Reminders off."),
  cancel: CANCEL,
  rateLimited: "You've already asked them today. You can ask again tomorrow.",
  /** Reminder messages aren't built yet: what saying yes does today. */
  comingSoon: "Reminder messages are coming soon. For now this records their yes, so they get reminders from the day they start.",
  /** Ask on WhatsApp needs the shop's own number. */
  askNeedsNumber: "Connect your WhatsApp number to ask on WhatsApp.",
  unavailable: "Not available right now.",
} as const;

export type ConsentResult = { tone: "success" | "info" | "error"; text: string; action?: { label: string; href: string } | typeof CONNECT_WHATSAPP };

/** The one send_blocked line that changes the card: WhatsApp refused the question and the
 *  day's slot is kept, so Ask is done for today. Every other send_blocked line — including
 *  "Couldn't reach WhatsApp…", whose slot is given back — is shown as-is, Ask still on. */
const SEND_BLOCKED_REFUSED = "WhatsApp didn't accept the message";

/** What the card says after Ask on WhatsApp / a consent PUT (§5.2 table).
 *  `rateLimited` = disable Ask for the day (the button says so — no alert);
 *  `askClosed` = disable Ask for the day, alert shown;
 *  `revealCounter` = make "They said yes at the counter" the primary action. */
export function consentResult(e: ApiError | null): ConsentResult & { rateLimited?: boolean; askClosed?: boolean; revealCounter?: boolean } {
  if (!e) return { tone: "success", text: "Question sent. Their answer will show here." };
  if (!e.status) return { tone: "error", text: NETWORK_ERROR };
  switch (e.code) {
    case "outside_window":
      return {
        tone: "info",
        revealCounter: true,
        text: "They haven't messaged you in the last 24 hours, so WhatsApp won't let us ask. Ask at the counter instead.",
      };
    case "opted_out":
      return { tone: "error", text: "They've stopped WhatsApp messages from your shop." };
    case "whatsapp_not_connected":
      return { tone: "error", text: "Connect your Pets WhatsApp number first.", action: CONNECT_WHATSAPP };
    case "send_blocked":
      // The server's line is safe to show as-is (the WhatsApp plan's own message).
      if (e.message.startsWith(SEND_BLOCKED_REFUSED)) return { tone: "error", text: e.message, askClosed: true, revealCounter: true };
      return { tone: "error", text: e.message };
    case "rate_limited":
      return { tone: "info", rateLimited: true, text: CONSENT_COPY.rateLimited };
    case "pet_shop_not_live":
      return { tone: "info", text: "Asking on WhatsApp starts once your pet tools are switched on." };
    case "consent_locked":
      return { tone: "error", text: CONSENT_COPY.locked };
    case "unavailable":
      return { tone: "error", text: CONSENT_COPY.unavailable };
  }
  if (e.status === 429) return { tone: "info", rateLimited: true, text: CONSENT_COPY.rateLimited };
  if (e.status === 503) return { tone: "error", text: CONSENT_COPY.unavailable };
  return { tone: "error", text: e.message || NETWORK_ERROR };
}

/** Kinds of scheduled WhatsApp messages (the pack's purposes). */
export const SCHEDULED_KIND: Record<string, string> = {
  refill_due: "Refill reminder",
  grooming_confirmed: "Grooming booking",
  grooming_day_before: "Grooming, day before",
  grooming_due: "Grooming reminder",
  care_due: "Care reminder",
};

export const SCHEDULED_STATUS: Record<string, { label: string; tone: ConsentTone }> = {
  pending: { label: "Scheduled", tone: "neutral" },
  deferred: { label: "Waiting", tone: "neutral" },
  sending: { label: "Sending", tone: "neutral" },
  sent: { label: "Sent", tone: "success" },
  failed: { label: "Didn't go out", tone: "danger" },
  cancelled: { label: "Cancelled", tone: "neutral" },
};

const reminders = (n: number) => `${n} ${n === 1 ? "reminder" : "reminders"}`;

/** Pet life-status copy on the customer detail (§5.2). */
export const PET_COPY = {
  inMemoryAction: "Mark as in memory",
  inMemoryHelp: "Stops every reminder about them. Their history stays.",
  archiveAction: "Archive",
  archiveHelp: "For a pet that's moved away or isn't yours to remind about.",
  activeAction: "Make active",
  activeHelp: "Shows them on bills and reminders again.",
  inMemoryTitle: (pet: string) => `Mark ${pet} as in memory?`,
  inMemoryBody: (pet: string) => `We'll stop every reminder about ${pet}. Their history stays.`,
  inMemoryConfirm: "Yes, mark in memory",
  archiveTitle: (pet: string) => `Archive ${pet}?`,
  archiveBody: (pet: string) => `We'll stop reminders about ${pet} and move them to past pets. You can make them active again any time.`,
  archiveConfirm: "Yes, archive",
  /** The toast after leaving `active` (cancelled = queued messages about the pet). */
  stopped: (pet: string, n: number, archived: boolean) =>
    n > 0 ? `Stopped ${reminders(n)}` : archived ? `${pet} archived.` : `${pet} marked as in memory.`,
  activeAgain: (pet: string) => `${pet} is active again.`,
  saved: "Saved.",
  added: (pet: string) => `${pet} added.`,
  chip: { in_memory: "In memory", archived: "Archived" } as Record<string, string>,
} as const;
