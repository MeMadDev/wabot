// Pet mode copy + links (single source, R1). Mirrors site/lib/pets.ts where the two
// apps say the same thing — keep the "Talk to us" mailto in step with the landing's
// PILOT_MAILTO. Free-trial copy lives in lib/pets/trial.ts.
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

/** The status story shown on pets signup (mirrors the landing). */
export const PET_STATUS_ROWS: { status: PetFeatureStatus; label?: string; what: string }[] = [
  { status: "live", what: "WhatsApp replies" },
  { status: "early", label: "Free trial", what: "Pet-shop tools" },
  { status: "later", what: "Clinics" },
];

/** Where pet mode lives. `/` redirects to PET_HOME in pet mode. */
export const PET_HOME = "/pet";
/** Every pet-mode page shares this width and left edge (Today, the tools, the shared pages). */
export const PET_PAGE_WIDTH = "max-w-[1200px]";
export const PET_BILL = "/pet/bill";
export const PET_CUSTOMERS = "/pet/customers";
export const PET_REMINDERS = "/pet/reminders";
/** Pet mode's templates screen: the shared /broadcasts/templates page with pet sections. */
export const PET_TEMPLATES = "/broadcasts/templates";
/** Its "Automatic messages" section (receipt submit), the target of every receipt setup link. */
export const PET_AUTO_ANCHOR = "pet-auto";
export const PET_AUTO_HREF = `${PET_TEMPLATES}#${PET_AUTO_ANCHOR}`;

// ── Shared pet-screen copy (one constant each) ────────────────────────────────
/** Any pet call that never got an answer (offline, timeout). */
export const NETWORK_ERROR = "Couldn't reach SmartSeller. Check your internet and try again.";
/** The dismiss button on every pet confirm sheet. */
export const CANCEL = "Cancel";
/** Setup mode (`test`) shops: sending and submitting wait for the free trial. */
export const PILOT_STARTS = "You can submit once your free trial begins.";
/** SmartSeller Pets pricing line (Billing footnote + help). One constant: founder wording
 *  2026-12-10 — Pets is its own product with one price that includes WhatsApp replies. */
export const PET_PRICING_NOTE =
  "SmartSeller Pets will have one price that includes WhatsApp replies. The price isn't published yet. We'll tell you before your trial ends, and nothing is charged without your say-so.";
/** Settings → Appearance in pet mode (light-only, ruling 4). */
export const PET_APPEARANCE_NOTE = "SmartSeller Pets uses the light look so bills and prices stay easy to read at the counter.";

// ── Mode separation (docs/plans/MODE_SEPARATION_PLAN.md §4) ───────────────────
/** /setup in Pets: the wizard's title and the "already set up" line. One bot per mode. */
export const PET_SETUP_TITLE = "Set up your shop's WhatsApp assistant";
export const PET_SETUP_DONE_TITLE = "Your shop's WhatsApp assistant is set up";
