// Pet mode copy + links (single source, R1). Mirrors site/lib/pets.ts where the two
// apps say the same thing — keep the pilot mailto in step with the landing's PILOT_MAILTO.
import { SUPPORT_EMAIL } from "./config";

export const PETS_BRAND = "Pets"; // the lockup reads "SmartSeller Pets"

const PILOT_SUBJECT = "Pet shop pilot";
const PILOT_BODY = "Shop name:\nCity:\nWhatsApp number:\nAbout how many regular customers:\n";

export const PILOT_MAILTO = `mailto:${SUPPORT_EMAIL}?subject=${encodeURIComponent(PILOT_SUBJECT)}&body=${encodeURIComponent(PILOT_BODY)}`;

export type PetFeatureStatus = "live" | "early" | "later";

export const PET_STATUS_LABEL: Record<PetFeatureStatus, string> = {
  live: "Live today",
  early: "Early access",
  later: "Coming later",
};

/** Where pet mode lives. `/` redirects to PET_HOME in pet mode. */
export const PET_HOME = "/pet";
export const PET_BILL = "/pet/bill";
export const PET_CUSTOMERS = "/pet/customers";
export const PET_REMINDERS = "/pet/reminders";

// ── Shared pet-screen copy (one constant each) ────────────────────────────────
/** Any pet call that never got an answer (offline, timeout). */
export const NETWORK_ERROR = "Couldn't reach SmartSeller. Check your internet and try again.";
/** The dismiss button on every pet confirm sheet. */
export const CANCEL = "Cancel";
/** Trial (`test`) shops: sending and submitting wait for the pilot. */
export const PILOT_STARTS = "You can submit once your pilot starts.";
/** Settings → Appearance in pet mode (light-only, ruling 4). */
export const PET_APPEARANCE_NOTE = "SmartSeller Pets uses the light look so bills and prices stay easy to read at the counter.";
