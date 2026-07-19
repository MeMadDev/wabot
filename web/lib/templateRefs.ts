// findMissingTemplateRefs flags template names that the Behaviour prompt tells the bot
// to send but that no template actually defines — a dangling reference the bot can't
// satisfy. It extracts names ONLY from template-referencing constructions (never a raw
// substring scan), so prose like "our hours are 9-5" never trips it. When a construction
// is ambiguous we prefer to miss the ref over nagging on prose.

const QUOTES = "\"'“”‘’"; // straight + smart quotes
const Q = `[${QUOTES}]`;
const INNER = `([^${QUOTES}]+)`; // captured name between quotes
const WORD = `([A-Za-z0-9][A-Za-z0-9_-]*)`; // a single unquoted name token

// STOPWORDS are English function words / generic adjectives that can sit right
// before "template" in ordinary prose ("use the template", "send a template",
// "the same template"). The unquoted constructions would otherwise capture them
// as a template name and cry wolf. No real template is named one of these, so
// dropping them kills the false positives without losing a true reference.
const STOPWORDS = new Set([
  "the", "a", "an", "this", "that", "these", "those", "any", "some", "no",
  "each", "every", "all", "both", "either", "neither", "another", "other",
  "our", "your", "my", "his", "her", "its", "their",
  "same", "right", "correct", "appropriate", "relevant", "custom", "generic",
  "standard", "default", "proper", "suitable", "matching", "related",
  "following", "next", "previous", "first", "last", "main", "new", "old",
  "current", "existing", "above", "below", "after", "before",
]);

// Each pattern captures the referenced name in group 1. Global + case-insensitive.
const PATTERNS: RegExp[] = [
  // "NAME" template
  new RegExp(`${Q}${INNER}${Q}\\s+templates?\\b`, "gi"),
  // template "NAME"
  new RegExp(`\\btemplates?\\s+${Q}${INNER}${Q}`, "gi"),
  // template called/named "NAME" (quoted phrase)
  new RegExp(`\\btemplates?\\s+(?:called|named)\\s+${Q}${INNER}${Q}`, "gi"),
  // template called/named NAME (single unquoted token)
  new RegExp(`\\btemplates?\\s+(?:called|named)\\s+${WORD}`, "gi"),
  // send | use | show (the) NAME template
  new RegExp(`\\b(?:send|use|show)\\s+(?:the\\s+)?${WORD}\\s+templates?\\b`, "gi"),
  // control-JSON {"type":"template","name":"NAME"} — either key order, same object
  new RegExp(`"type"\\s*:\\s*"template"[^{}]*?"name"\\s*:\\s*"([^"]*)"`, "gi"),
  new RegExp(`"name"\\s*:\\s*"([^"]*)"[^{}]*?"type"\\s*:\\s*"template"`, "gi"),
];

export function findMissingTemplateRefs(
  prompt: string,
  templates: { name: string }[],
): string[] {
  if (!prompt) return [];

  const existing = new Set(
    templates.map((t) => (t.name ?? "").trim().toLowerCase()).filter(Boolean),
  );

  // Collect every referenced name with its position, so the final list reads in
  // document order regardless of which construction matched first.
  const hits: { name: string; index: number }[] = [];
  for (const re of PATTERNS) {
    for (const m of prompt.matchAll(re)) {
      const name = (m[1] ?? "").trim();
      // Skip bare function words / generic adjectives (e.g. "use the template") —
      // those are prose, not a named reference.
      if (name && !STOPWORDS.has(name.toLowerCase())) {
        hits.push({ name, index: m.index ?? 0 });
      }
    }
  }
  hits.sort((a, b) => a.index - b.index);

  const seen = new Set<string>();
  const missing: string[] = [];
  for (const { name } of hits) {
    const key = name.toLowerCase();
    if (seen.has(key)) continue; // dedupe by lowercased form, keep first-seen casing
    seen.add(key);
    if (!existing.has(key)) missing.push(name);
  }
  return missing;
}
