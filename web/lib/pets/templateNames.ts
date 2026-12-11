// Owner-facing names for WhatsApp templates. The pet shop samples mirror
// internal/petshop/samples.go (names, variable labels): keep the two in step. Each sample
// also has a Hinglish twin named `<name>_hinglish` with the same variables.

const HINGLISH_SUFFIX = "_hinglish";

/** Sample template name → title, shared with the Message templates page. */
export const PET_SAMPLE_TITLES: Record<string, string> = {
  pet_order_ready: "Order ready",
  pet_appointment_confirmed: "Appointment confirmed",
  pet_grooming_reminder: "Grooming reminder",
  pet_vaccination_due: "Vaccination due",
  pet_refill_reminder: "Refill reminder",
};

const CUSTOMER = "Customer name";
const SHOP = "Shop name";
const PET = "Pet name";
const DAY_TIME = "Day and time";

/** Sample template name → its variable labels, in {{1}}, {{2}}, … order. */
const PET_SAMPLE_VARIABLES: Record<string, string[]> = {
  pet_order_ready: [CUSTOMER, SHOP],
  pet_appointment_confirmed: [CUSTOMER, PET, "Service", SHOP, DAY_TIME],
  pet_grooming_reminder: [CUSTOMER, PET, SHOP, DAY_TIME],
  pet_vaccination_due: [CUSTOMER, SHOP, PET, "Care item", "Date"],
  pet_refill_reminder: [CUSTOMER, PET, "Product", "Purchase date", SHOP],
};

const LANGUAGES: Record<string, string> = {
  en: "English",
  hi: "Hindi",
  mr: "Marathi",
  gu: "Gujarati",
  bn: "Bengali",
  ta: "Tamil",
  te: "Telugu",
  kn: "Kannada",
  ml: "Malayalam",
  pa: "Punjabi",
};

const isHinglish = (name: string) => name.endsWith(HINGLISH_SUFFIX);
const sampleBase = (name: string) => (isHinglish(name) ? name.slice(0, -HINGLISH_SUFFIX.length) : name);

/** "pet_order_ready" → "Order ready"; "pet_order_ready_hinglish" → "Order ready (Hinglish)";
 *  any other name → spaces, no "pet_" prefix, sentence case. */
export function templateTitle(name: string): string {
  const sample = PET_SAMPLE_TITLES[sampleBase(name)];
  if (sample) return isHinglish(name) ? `${sample} (Hinglish)` : sample;
  const words = name.replace(/^pet_/, "").replace(/_+/g, " ").trim();
  return words ? words.charAt(0).toUpperCase() + words.slice(1) : name;
}

/** Field labels for a template's values: the sample's own labels, else "Detail 1", … */
export function variableLabels(name: string, count: number): string[] {
  const known = PET_SAMPLE_VARIABLES[sampleBase(name)];
  return Array.from({ length: count }, (_, i) => known?.[i] ?? `Detail ${i + 1}`);
}

/** "en" / "en_US" → "English"; an unknown code is shown as is. */
export function languageLabel(code: string): string {
  return LANGUAGES[code.split(/[_-]/)[0].toLowerCase()] ?? code;
}
