// "Solutions by business type" on the main site (components/Solutions.tsx). One
// SmartSeller, set up per vertical. Pet shops link out to pets.smartseller.in;
// clinics are coming later. See docs/plans/PETS_LANDING_SPEC.md §5.
import { PETS_URL, SUPPORT_MAILTO } from "./config";
import { tryHref } from "./products";

/** "soon" is what "Every business" shows if WhatsApp isn't live in the price book —
 *  the same "Coming soon" Deliverables uses for a product that isn't live. */
export type SolutionStatus = "live" | "soon" | "early" | "later";

export type Solution = {
  id: "every" | "pets" | "clinics";
  title: string;
  /** "live" is confirmed against the price book's `whatsapp` status at runtime. */
  status: SolutionStatus;
  body: string;
  cta: { label: string; href: string; style: "button" | "link" };
};

export const SOLUTIONS_HEADING = {
  eyebrow: "Solutions",
  title: "Made for how you run your business.",
  sub: "One SmartSeller. Set up for your kind of business.",
};

// "Live now" here vs "Live today" on pets.smartseller.in (lib/pets.ts): different surfaces, intentionally.
export const SOLUTION_STATUS_LABEL: Record<SolutionStatus, string> = {
  live: "Live now",
  soon: "Coming soon",
  early: "Early access",
  later: "Coming later",
};

const CLINIC_MAILTO = `${SUPPORT_MAILTO}?subject=${encodeURIComponent("Clinic early interest")}`;

export const SOLUTIONS: Solution[] = [
  {
    id: "every",
    title: "Every business",
    status: "live",
    body: "Salons, boutiques, home chefs, coaching classes and more. SmartSeller answers your customers on WhatsApp 24/7, with your exact prices.",
    cta: { label: "Try Free", href: tryHref("whatsapp"), style: "button" },
  },
  {
    id: "pets",
    title: "Pet shops",
    status: "early",
    body: "Pet profiles, bills on WhatsApp, and food, grooming and vaccination reminders your customers ask for.",
    cta: { label: "Visit SmartSeller Pets →", href: PETS_URL, style: "button" },
  },
  {
    id: "clinics",
    title: "Vet clinics",
    status: "later",
    body: "Appointment reminders and vet-approved reports on WhatsApp.",
    cta: { label: "Tell us you run a clinic →", href: CLINIC_MAILTO, style: "link" },
  },
];
