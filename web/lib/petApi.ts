// Typed client for the pet shop API (/api/pet/*). Contract: docs/reference/PET_API.md.
// Kept out of lib/api.ts on purpose (PET_MODE_PLAN S1); shares its authed req() helper.
import { req } from "./api";

/** The workspace's pet_shop entitlement state ("" = none). */
export type PetEntitlement = "" | "test" | "active" | "past_due" | "canceled";

/** GET /api/pet/status — answers for every workspace. */
export interface PetStatus {
  /** "pet_shop" = pet mode (the look + nav); "" = the standard CRM. */
  vertical: string;
  /** Pet mode is on (same fact as vertical === "pet_shop"). */
  enabled: boolean;
  entitlement: PetEntitlement;
  /** Sends possible (entitlement active / past_due; a live WhatsApp plan is still needed per send). */
  live: boolean;
  /** POST /api/pet/activate would turn pet mode on (vertical is ""). */
  can_activate: boolean;
  /** Admin pilot grant (test / active / past_due): the pet tools are usable. */
  granted: boolean;
}

export function getPetStatus(): Promise<PetStatus> {
  return req<PetStatus>("/api/pet/status");
}
