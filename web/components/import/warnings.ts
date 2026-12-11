// Compact labels + tone for the importer's warning codes. The backend supplies
// the full human-readable `message` (shown on hover / in the job banner); these
// are the short chips rendered in the table and summary. Single source for the
// code→label map so the row chips and the job banner never drift.

// Short chip label per warning code (falls back to the raw code if unknown, so a
// new backend code degrades gracefully instead of rendering blank).
const LABELS: Record<string, string> = {
  currency: "Currency",
  variants: "Variants combined",
  truncated: "Description trimmed",
  product_cap: "Some products skipped",
  images: "Image failed",
  price: "No price",
  row_failed: "Save failed",
  row_status: "Not active",
  unkeyed_row: "No stable ID",
  image_budget: "Images skipped",
  other_mode: "In your other mode",
};

export function warningLabel(code: string): string {
  return LABELS[code] ?? code;
}

// "row_failed" and "images" mean data was lost/degraded → louder (red); the rest
// are advisory (amber). Kept here so the palette stays consistent across chips.
export function isBlockingTone(code: string): boolean {
  return code === "row_failed" || code === "images";
}
