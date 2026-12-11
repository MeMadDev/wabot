"use client";

import { useState } from "react";
import { api, type Entitlement } from "@/lib/api";
import { isPaid, productState, WHATSAPP_SKU } from "@/lib/adminStatus";
import { refreshAdminBusinesses } from "@/lib/adminSearch";
import { isLiveState, whatsappPlan } from "@/lib/entitlements";
import { ALL_ACCESS, PET_SHOP_SKU, planDisplayName, PRODUCTS } from "@/lib/products";
import StatusBadge from "@/components/StatusBadge";
import { ActionButton, Card, CardTitle, ConfirmRow, LoadError, Skeleton, StatusLine, type Msg } from "../adminUi";

/** Not sold in Phase 1: grants live under a closed disclosure (ADMIN_UX_AUDIT D10). */
const OTHER_PRODUCTS: { sku: string; name: string; icon: string }[] = [
  ...PRODUCTS.filter((p) => p.sku !== WHATSAPP_SKU).map((p) => ({ sku: p.sku as string, name: p.name, icon: p.icon })),
  { sku: "all_access", name: ALL_ACCESS.name, icon: "✨" },
];

type ProductAsk = { sku: string; on: boolean } | null;

export default function AccessCard({
  workspaceId,
  shopName,
  numberText,
  ents,
  failed,
  onRetry,
  onChanged,
}: {
  workspaceId: string;
  shopName: string;
  numberText: string;
  ents: Entitlement[] | null;
  failed: boolean;
  onRetry: () => void;
  onChanged: () => Promise<void>;
}) {
  const [ask, setAsk] = useState<ProductAsk>(null);
  const [busy, setBusy] = useState<string | null>(null);
  const [msg, setMsg] = useState<Msg | null>(null);

  if (failed) return <LoadError text="Couldn't load this shop's products." onRetry={onRetry} />;
  if (!ents) return <Card><Skeleton rows={2} /></Card>;

  const row = (sku: string) => ents.find((e) => e.sku === sku);
  const plan = whatsappPlan(ents);
  const nameOf = (sku: string) => (sku === WHATSAPP_SKU ? "WhatsApp AI" : planDisplayName(sku));

  const run = async (sku: string, on: boolean) => {
    setAsk(null);
    setBusy(sku);
    setMsg(null);
    try {
      // Turning WhatsApp off puts it back to test (what signup gave them), so the owner
      // keeps free test chat and never looks brand-new; other products are removed.
      const state = on ? "active" : sku === WHATSAPP_SKU ? "test" : "";
      await api.adminSetWorkspaceProduct(workspaceId, sku, { state });
      refreshAdminBusinesses();
      await onChanged();
      setMsg({
        ok: true,
        text:
          sku === WHATSAPP_SKU
            ? on
              ? `WhatsApp AI is on for ${shopName}. Turn it off here at any time.`
              : "WhatsApp AI is off. Their data is kept."
            : on
              ? `${nameOf(sku)} is on for ${shopName}. Turn it off here at any time.`
              : `${nameOf(sku)} is off. Their data is kept.`,
      });
    } catch (e) {
      setMsg({ ok: false, text: `${(e as Error).message || "Couldn't reach the server"}. Nothing changed.` });
    } finally {
      setBusy(null);
    }
  };

  const confirmText = (sku: string, on: boolean): string => {
    if (sku === WHATSAPP_SKU) {
      if (on) {
        return `Turn on WhatsApp AI for ${shopName}, free, with no end date? Real customer messages start replying from ${numberText || "their number once connected"}. Meta bills the shop for its own conversations.`;
      }
      const stillCovered = plan.via === PET_SHOP_SKU || plan.via === "all_access";
      return `Turn off WhatsApp AI for ${shopName}? The bot stops replying to customers on ${numberText || "their number"} straight away. Their chats, products and settings are kept.${
        stillCovered ? ` Replies continue while ${planDisplayName(plan.via!)} is on.` : ""
      }`;
    }
    if (on) {
      return `Turn on ${nameOf(sku)} for ${shopName}, free, with no end date? It isn't sold yet, so this is not a launch action.${
        sku === "all_access" ? " All-Access also makes WhatsApp live." : ""
      }`;
    }
    return `Turn off ${nameOf(sku)} for ${shopName}? They lose access to it straight away. Their data is kept.`;
  };

  const productRow = (sku: string, icon: string) => {
    const e = row(sku);
    const st = productState(e);
    const on = isLiveState(e?.state);
    const paid = on && isPaid(e);
    return (
      <div key={sku} className="rounded-xl px-4 py-3" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border-soft)" }}>
        <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
          <div className="flex min-w-0 items-center gap-3">
            <span className="text-lg" aria-hidden>{icon}</span>
            <div className="min-w-0">
              <p className="text-sm font-medium" style={{ color: "var(--text-primary)" }}>{nameOf(sku)}</p>
              <StatusBadge tone={st.tone} className="mt-0.5">{st.label}</StatusBadge>
              {sku === WHATSAPP_SKU && !on && plan.via && (
                <p className="mt-1 text-xs" style={{ color: "var(--text-secondary)" }}>Live through {planDisplayName(plan.via)}.</p>
              )}
            </div>
          </div>
          <div className="flex flex-col items-start gap-1 sm:items-end">
            {on ? (
              <ActionButton
                label="Turn off"
                busyLabel="Turning off…"
                tone="danger"
                busy={busy === sku}
                disabled={busy !== null || paid || (ask?.sku === sku && !ask.on)}
                onClick={() => {
                  setMsg(null);
                  setAsk({ sku, on: false });
                }}
              />
            ) : (
              <ActionButton
                label="Turn on free"
                busyLabel="Turning on…"
                tone="brand"
                busy={busy === sku}
                disabled={busy !== null || (ask?.sku === sku && ask.on)}
                onClick={() => {
                  setMsg(null);
                  setAsk({ sku, on: true });
                }}
              />
            )}
            {paid && <p className="text-xs" style={{ color: "var(--text-muted)" }}>Paid plan. The owner cancels it on Billing.</p>}
          </div>
        </div>
        {ask?.sku === sku && (
          <ConfirmRow
            text={confirmText(sku, ask.on)}
            confirmLabel={ask.on ? "Turn on free" : "Turn off"}
            tone={ask.on ? "brand" : "danger"}
            onConfirm={((on: boolean) => () => void run(sku, on))(ask.on)}
            onCancel={() => setAsk(null)}
          />
        )}
      </div>
    );
  };

  const othersOn = OTHER_PRODUCTS.filter((p) => isLiveState(row(p.sku)?.state)).length;

  return (
    <Card className="space-y-3">
      <CardTitle>Products &amp; access</CardTitle>
      {productRow(WHATSAPP_SKU, PRODUCTS.find((p) => p.sku === WHATSAPP_SKU)?.icon ?? "💬")}
      <details className="group rounded-xl" style={{ border: "1px solid var(--border-soft)" }}>
        <summary className="flex min-h-11 cursor-pointer list-none items-center justify-between gap-2 px-4 text-sm font-medium" style={{ color: "var(--text-secondary)" }}>
          <span>Other products (not sold yet){othersOn > 0 ? ` · ${othersOn} on` : ""}</span>
          <span aria-hidden className="transition-transform group-open:rotate-180">▾</span>
        </summary>
        <div className="space-y-2 px-3 pb-3">{OTHER_PRODUCTS.map((p) => productRow(p.sku, p.icon))}</div>
      </details>
      <StatusLine msg={msg} />
    </Card>
  );
}
