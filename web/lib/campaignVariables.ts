import type { MarketingTemplate, VariableBinding } from "@/lib/api";

// Campaign variables: one set of rules for the New campaign form, Review & send and the
// template builder. A template has variables in up to three places; the server fills each
// one from the binding the owner chose (internal/marketing/campaign_params.go), and its
// labels here match that file's varLabel so a refusal reads like the form.

export type Slot = "header" | "body" | "url";
export const SLOTS: Slot[] = ["header", "body", "url"];
export type SlotBindings = Record<Slot, VariableBinding[]>;

const VAR_RE = /\{\{\s*(\d+)\s*\}\}/g;

/** The distinct {{n}} numbers in text, ascending. */
export function variableIndices(text: string): number[] {
  const seen = new Set<number>();
  for (const m of text.matchAll(VAR_RE)) seen.add(Number(m[1]));
  return [...seen].sort((a, b) => a - b);
}

function variableCount(text: string): number {
  return variableIndices(text).length;
}

export const isDynamicLink = (b: { type: string; url?: string }) => b.type === "url" && variableCount(b.url ?? "") > 0;

export function templateNeeds(t: MarketingTemplate): Record<Slot, number> {
  return {
    header: t.header_format === "text" ? variableCount(t.header ?? "") : 0,
    body: variableCount(t.body),
    url: (t.buttons ?? []).filter(isDynamicLink).length,
  };
}

/** Mirrors marketing.ErrTwoLinkVariables: a broadcast fills one personalised link. */
export const TWO_LINKS_REASON = "This template has two links with a blank, and a broadcast can fill only one. Pick a different template.";

// The plain-words name of one variable, for row labels.
export function slotLabel(slot: Slot, i: number, total: number): string {
  if (slot === "header") return "Heading at the top";
  if (slot === "url") return "Link in the button";
  return total === 1 ? "Blank in the message" : `Blank ${i + 1} in the message`;
}

// The short marker that stands in for a variable in the form's template preview,
// numbered the same as the rows.
function slotToken(slot: Slot, i: number, total: number): string {
  if (slot === "header") return "[Heading]";
  if (slot === "url") return "[Link]";
  return total === 1 ? "[Blank]" : `[Blank ${i + 1}]`;
}

/** text with every {{n}} of one slot replaced by its marker. */
export function withSlotTokens(text: string, slot: Slot): string {
  const total = variableCount(text);
  return text.replace(VAR_RE, (_, n) => slotToken(slot, Number(n) - 1, total));
}

// About three words either side of variable i in text, with the variable shown as ___
// ("…Valid till ___ in…"). Empty when the variable stands alone.
export function slotContext(text: string, slot: Slot, i: number): string {
  const total = variableCount(text);
  const words = text.split(/\s+/).filter(Boolean);
  const target = new RegExp(`\\{\\{\\s*${i + 1}\\s*\\}\\}`);
  const at = words.findIndex((w) => target.test(w));
  if (at < 0) return "";
  const from = Math.max(0, at - 3);
  const to = Math.min(words.length, at + 4);
  const picked = words.slice(from, to).map((w, k) =>
    from + k === at
      ? w.replace(target, "___").replace(VAR_RE, (_, n) => slotToken(slot, Number(n) - 1, total))
      : w.replace(VAR_RE, (_, n) => slotToken(slot, Number(n) - 1, total)));
  if (picked.length === 1) return "";
  return `${from > 0 ? "…" : ""}${picked.join(" ")}${to < words.length ? "…" : ""}`;
}

// The value the template was approved with, shown only as a hint of what a blank is for.
export function slotSample(t: MarketingTemplate, slot: Slot, i: number): string {
  if (slot === "header") return t.header_sample ?? "";
  if (slot === "url") return (t.buttons ?? []).find(isDynamicLink)?.url_example ?? "";
  return t.variable_samples?.[i] ?? "";
}

// The text a variable sits in, for its context line.
export function slotText(t: MarketingTemplate, slot: Slot): string {
  if (slot === "header") return t.header ?? "";
  if (slot === "url") return (t.buttons ?? []).find(isDynamicLink)?.url ?? "";
  return t.body;
}

// The fallback offered when the owner picks "Contact name": editable, never hidden.
export function nameFallbackSuggestion(language: string): string {
  return language.toLowerCase().startsWith("hi") ? "ji" : "there";
}

// A binding the server will accept for every recipient. Name and field bindings need a
// fallback here (the server would otherwise skip each contact whose value is blank).
export function bindingReady(b: VariableBinding | null | undefined): boolean {
  if (!b) return false;
  const v = (b.value ?? "").trim();
  const fb = (b.fallback ?? "").trim();
  switch (b.kind) {
    case "phone": return true;
    case "literal": return v !== "";
    case "name": return fb !== "";
    case "attribute": return v !== "" && fb !== "";
    default: return false;
  }
}

// What fills a blank, in plain words.
export function describeBinding(b: VariableBinding): string {
  const fb = (b.fallback ?? "").trim();
  const orFallback = fb ? `, or "${fb}" if they have no ${b.kind === "name" ? "name" : b.value || "value"}` : "";
  switch (b.kind) {
    case "name": return `Contact's name${orFallback}`;
    case "phone": return "Contact's phone";
    case "literal": return `"${b.value ?? ""}"`;
    case "attribute": return `Contact's ${b.value || "field"}${orFallback}`;
    default: return "Not chosen";
  }
}
