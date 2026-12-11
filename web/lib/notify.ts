// Owner push notification events: one list for the owner's settings card and the admin card.

import type { NotifyEvent } from "@/lib/api";

/** In the order the settings card lists them. `label` + `desc` = the owner's switch, `short` = admin and lists. */
export const NOTIFY_EVENTS: { key: NotifyEvent; label: string; short: string; desc: string }[] = [
  { key: "waiting", label: "A customer is waiting for you", short: "Waiting", desc: "The bot couldn't answer, they sent a photo or voice note, or they wrote while you'd taken over the chat." },
  { key: "order", label: "New order from a chat", short: "Order", desc: "Someone placed an order on WhatsApp." },
  { key: "hot_lead", label: "Hot lead", short: "Hot lead", desc: "Someone is ready to buy." },
  { key: "complaint", label: "Complaint", short: "Complaint", desc: "A customer is unhappy." },
  { key: "bot_stopped", label: "Your bot stopped replying", short: "Bot stopped", desc: "Messages used up or plan not live. At most once a day." },
  { key: "every_message", label: "Every customer message", short: "Every message", desc: "A ping for each new message. Most shops keep this off." },
];

/** Short label for every notifications.event, including the server-made rows. */
export const EVENT_LABEL: Record<string, string> = {
  ...Object.fromEntries(NOTIFY_EVENTS.map((e) => [e.key, e.short])),
  summary: "Summary",
  overflow: "More waiting",
  test: "Test",
};

/** Mirrors MaxFailures in internal/notify/store.go: this many failed sends in a row stop a device. */
export const MAX_FAILURES = 3;
