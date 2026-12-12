// Shared helpers for displaying a contact identifier across the CRM (chats list,
// thread header, Leads/orders list). A single source so every screen agrees on
// what a "web:<uuid>" / "ig:<igsid>" / raw WhatsApp id looks like once formatted.

// The channels a customer was seen on (CustomerSummary.channels / CustomerProfile.channels),
// as the server names them: internal/bot/profiles.go knownChannels.
const CHANNEL_LABEL: Record<string, string> = {
  whatsapp: "WhatsApp",
  instagram: "Instagram",
  website: "Website",
  marketing: "Marketing",
  reviews: "Reviews",
};

/** A channel's label; an unknown key shows as sent. */
export function channelLabel(channel: string): string {
  return CHANNEL_LABEL[channel] ?? channel;
}

// Three kinds of contact, distinguished by the wa_id prefix: WhatsApp users (the
// bare digit id), web-widget visitors ("web:<uuid>") and Instagram DMs
// ("ig:<id>"). Mirrors the chats page's original isWeb/isInstagram checks —
// kept here as the single definition so every screen agrees.
export function isWebId(waId: string): boolean {
  return waId.startsWith("web:");
}
export function isInstagramId(waId: string): boolean {
  return waId.startsWith("ig:");
}

// formatPhone renders a normalized WhatsApp digit id ("919876543210") as
// "+91 98765 43210". ONLY call this on a real WhatsApp number — a web/ig id
// passed through here would strip its prefix during digit-extraction and come
// out looking like a genuine dialable phone number (e.g.
// formatPhone("ig:17841405822304914") => "+17841405822304914"), which is
// indistinguishable from a real one and wastes staff time trying to call it.
// Callers should always go through contactPrimaryLabel, which routes non-phone
// ids away from this function.
export function formatPhone(raw: string): string {
  const digits = (raw ?? "").replace(/\D/g, "");
  if (!digits) return raw;
  if (digits.length === 12 && digits.startsWith("91")) {
    const local = digits.slice(2);
    return `+91 ${local.slice(0, 5)} ${local.slice(5)}`;
  }
  if (digits.length === 10) {
    return `+91 ${digits.slice(0, 5)} ${digits.slice(5)}`;
  }
  return `+${digits}`;
}

// identifierLabel is the channel-appropriate fallback when there's no saved
// name: a real WhatsApp number formats as a phone number; web/Instagram ids
// get a human label instead of being run through formatPhone.
export function identifierLabel(waId: string): string {
  if (isWebId(waId)) return `Web visitor · ${waId.slice(4, 10)}`;
  if (isInstagramId(waId)) return `Instagram · ${waId.slice(3)}`;
  return formatPhone(waId);
}

// maskedPhone keeps only the last 4 digits ("Customer •••• 3210") — for glanceable
// surfaces (dashboard activity feed) where a full number is noise and over-shares.
// Same shape as the backend's maskPhone (internal/httpapi/assistant.go).
export function maskedPhone(raw: string): string {
  const d = (raw ?? "").replace(/\D/g, "");
  return d.length >= 4 ? `Customer •••• ${d.slice(-4)}` : "Customer";
}

// contactShortLabel: the saved name, else a channel label (web/ig) or a masked phone.
export function contactShortLabel(waId: string, name?: string): string {
  const n = (name ?? "").trim();
  if (n) return n;
  if (isWebId(waId)) return "Web chat visitor";
  if (isInstagramId(waId)) return "Instagram DM";
  return maskedPhone(waId);
}

// contactPrimaryLabel is what every screen should show for "who is this":
// the saved name if we have one, else the channel-appropriate identifier —
// never a raw web:/ig: id fabricated to look like a phone number.
export function contactPrimaryLabel(waId: string, name?: string): string {
  const n = (name ?? "").trim();
  if (n) return n;
  return identifierLabel(waId);
}
