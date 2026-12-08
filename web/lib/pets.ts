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
