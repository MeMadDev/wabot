"use client";

import type { AdminWorkspaceDetail, Entitlement } from "@/lib/api";
import { WHATSAPP_SKU } from "@/lib/adminStatus";
import { isLiveState } from "@/lib/entitlements";
import { PET_SHOP_SKU } from "@/lib/products";
import PetShopAdminCard from "../PetShopAdminCard";

/** The Pet shop tab: pet mode and the pet tools, with what the shop's own WhatsApp plan covers. */
export default function PetCard({
  workspace,
  ents,
  setWorkspace,
  onEntitlementsChange,
}: {
  workspace: AdminWorkspaceDetail;
  ents: Entitlement[] | null;
  setWorkspace: React.Dispatch<React.SetStateAction<AdminWorkspaceDetail | null>>;
  onEntitlementsChange: () => Promise<void>;
}) {
  const state = (sku: string) => ents?.find((e) => e.sku === sku)?.state;
  return (
    <PetShopAdminCard
      workspaceId={workspace.id}
      vertical={workspace.vertical}
      bots={workspace.bots ?? []}
      petState={state(PET_SHOP_SKU)}
      ownWhatsApp={isLiveState(state(WHATSAPP_SKU)) || isLiveState(state("all_access"))}
      onVerticalChange={(v) => setWorkspace((w) => (w ? { ...w, vertical: v } : w))}
      onEntitlementsChange={onEntitlementsChange}
    />
  );
}
