// Pet-mode words for WhatsApp templates: the receipt pack's readiness (Message templates →
// Automatic messages, and the Settings status line) and one set of status words for every
// template row on the pet templates screen (PET_CALM_UI_SPEC §2).
import type { TemplateStatus } from "@/lib/api";
import type { PetFeatureState, PetTemplates } from "@/lib/petApi";
import type { ReceiptTone } from "./receipt";

export const RECEIPTS_LABEL = "Counter bill receipts";

export const FEATURE: Record<PetFeatureState, { label: string; tone: ReceiptTone }> = {
  ready: { label: "Ready", tone: "success" },
  waiting_for_approval: { label: "Waiting for WhatsApp approval", tone: "neutral" },
  rejected: { label: "Not approved", tone: "danger" },
  not_submitted: { label: "Not submitted", tone: "warn" },
  not_available: { label: "Coming soon", tone: "neutral" },
};

/** The receipt's readiness from the pack (no data yet reads "not submitted"). */
export function receiptState(data: PetTemplates | null): PetFeatureState {
  return data?.features.receipt ?? "not_submitted";
}

/** An owner template's status in pet words (samples and "Your templates" alike). */
export const PET_TEMPLATE_STATUS: Record<TemplateStatus, { label: string; tone: ReceiptTone }> = {
  draft: { label: "Draft", tone: "neutral" },
  pending: { label: "Waiting for WhatsApp", tone: "warn" },
  approved: { label: "Ready to use", tone: "success" },
  rejected: { label: "Not approved", tone: "danger" },
};
