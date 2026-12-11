"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { useParams } from "next/navigation";
import Link from "next/link";
import {
  api,
  isWhatsAppConnected,
  type AdminAttentionItem,
  type AdminUser,
  type AdminWorkspaceDetail,
  type AdminWorkspacePet,
  type BillingRecord,
  type BotConfig,
  type Entitlement,
  type WhatsAppUsage,
} from "@/lib/api";
import { PET_SHOP_SKU } from "@/lib/products";
import WhatsAppUsageCard from "@/components/admin/WhatsAppUsageCard";
import NotificationsCard from "@/components/admin/NotificationsCard";
import { PetWeekSummary } from "@/components/admin/PetPilotHealth";
import { ActionButton, Card, CopyId, LoadError, Skeleton } from "@/components/admin/adminUi";
import AccessCard from "@/components/admin/business/AccessCard";
import AttentionCard from "@/components/admin/business/AttentionCard";
import BotsCard from "@/components/admin/business/BotsCard";
import DangerZone from "@/components/admin/business/DangerZone";
import LegacyPlanCard from "@/components/admin/business/LegacyPlanCard";
import NotesCard from "@/components/admin/business/NotesCard";
import PaymentsCard from "@/components/admin/business/PaymentsCard";
import PetCard from "@/components/admin/business/PetCard";
import SummaryFacts from "@/components/admin/business/SummaryFacts";
import TabBar from "@/components/admin/business/TabBar";
import { botNumber } from "@/lib/botMode";
import { formatPhone } from "@/lib/customerDisplay";
import StatusBadge from "@/components/StatusBadge";
import { whatsappLive } from "@/lib/entitlements";
import { accessSummary, modeChip, problemChip, shopName as shopNameOf, toAdminEntitlements, UNNAMED_SHOP } from "@/lib/adminStatus";
import { dateIST } from "@/lib/pets/format";
import { agoLabel, attentionRows, sortAttention, type AttentionRow } from "@/components/admin/AttentionList";
import { PET_VERTICAL } from "@/lib/vertical";
import { refundsOwed, refundsOwedLabel } from "@/lib/billingLedger";

// Admin: one business (ADMIN_UX_AUDIT §3.4). A summary header that answers "what state is
// this shop in?", then tabs. Every action a customer feels asks first (ConfirmRow) and
// ends in a role="status" line. The cards live in components/admin/business/.

type Tab = "overview" | "access" | "whatsapp" | "pet-shop" | "payments" | "notes";
const TAB_LABEL: Record<Tab, string> = {
  overview: "Overview",
  access: "Access",
  whatsapp: "WhatsApp",
  "pet-shop": "Pet shop",
  payments: "Payments",
  notes: "Notes",
};

// ── Page ──────────────────────────────────────────────────────────────────────

export default function AdminBusinessPage() {
  const { userId } = useParams<{ userId: string }>();

  const [load, setLoad] = useState<"loading" | "error" | "ok">("loading");
  const [user, setUser] = useState<AdminUser | null>(null);
  const [workspace, setWorkspace] = useState<AdminWorkspaceDetail | null>(null);

  const [ents, setEnts] = useState<Entitlement[] | null>(null);
  const [entsFailed, setEntsFailed] = useState(false);
  const [usage, setUsage] = useState<WhatsAppUsage | null>(null);
  const [usageFailed, setUsageFailed] = useState(false);
  const [billing, setBilling] = useState<BillingRecord[] | null>(null);
  const [billingFailed, setBillingFailed] = useState(false);
  const [pet, setPet] = useState<AdminWorkspacePet | null>(null);
  /** This shop's rows from GET /api/admin/attention; null = loading. */
  const [items, setItems] = useState<AdminAttentionItem[] | null>(null);
  const [itemsFailed, setItemsFailed] = useState(false);

  const [tab, setTabState] = useState<Tab>("overview");
  const [topUpAsk, setTopUpAsk] = useState<number | null>(null);
  const [petReveal, setPetReveal] = useState(false);

  const loadBase = useCallback(() => {
    setLoad("loading");
    Promise.all([api.adminListUsers(), api.adminListWorkspaces()])
      .then(([u, w]) => {
        setUser(u.users.find((x) => x.id === userId) ?? null);
        setWorkspace(w.workspaces.find((x) => x.owner_id === userId) ?? null);
        setLoad("ok");
      })
      .catch(() => setLoad("error"));
  }, [userId]);

  useEffect(() => {
    loadBase();
  }, [loadBase]);

  const loadAttention = useCallback(() => {
    setItemsFailed(false);
    api
      .adminAttention()
      .then((r) => setItems((r.items ?? []).filter((i) => i.owner_id === userId)))
      .catch(() => setItemsFailed(true));
  }, [userId]);

  useEffect(() => {
    loadAttention();
  }, [loadAttention]);

  const wsID = workspace?.id;

  const loadEnts = useCallback(async () => {
    if (!wsID) return;
    try {
      const r = await api.adminWorkspaceProducts(wsID);
      setEnts(r.entitlements);
      setEntsFailed(false);
    } catch {
      setEntsFailed(true);
    }
  }, [wsID]);

  const loadUsage = useCallback(() => {
    if (!wsID) return;
    setUsageFailed(false);
    api.adminWorkspaceUsage(wsID).then(setUsage).catch(() => setUsageFailed(true));
  }, [wsID]);

  const loadBilling = useCallback(() => {
    if (!wsID) return;
    setBillingFailed(false);
    api.adminWorkspaceBilling(wsID).then((r) => setBilling(r.events)).catch(() => setBillingFailed(true));
  }, [wsID]);

  useEffect(() => {
    if (!wsID) return;
    void loadEnts();
    loadUsage();
    loadBilling();
  }, [wsID, loadEnts, loadUsage, loadBilling]);

  // ── Derived state ──────────────────────────────────────────────────────────
  const shop = shopNameOf(workspace, "");
  const shopName = shop || user?.email || UNNAMED_SHOP;
  const vertical = workspace?.vertical ?? user?.vertical ?? "";
  const bots = useMemo(() => workspace?.bots ?? [], [workspace?.bots]);
  const row = (sku: string) => ents?.find((e) => e.sku === sku);
  // This shop's own reads are fresher than the list's: usage, then its plan rows.
  const waLive = usage ? usage.live : ents ? whatsappLive(ents) : !!workspace?.whatsapp_live;
  const petRow = row(PET_SHOP_SKU);
  const petRelevant =
    vertical === PET_VERTICAL || !!petRow || !!user?.pet_request_at || user?.signup_vertical === PET_VERTICAL || !!user?.pet_tools;

  useEffect(() => {
    if (!wsID || !petRelevant) return;
    api.adminWorkspacePet(wsID).then(setPet).catch(() => setPet(null));
  }, [wsID, petRelevant]);

  const numbers = useMemo(() => {
    const fromBots = bots.filter(isWhatsAppConnected).map(botNumber).filter(Boolean);
    const fromB1 = (workspace?.live_numbers ?? []).map(formatPhone);
    return [...new Set([...fromB1, ...fromBots])];
  }, [bots, workspace?.live_numbers]);
  const numberText = numbers.join(" and ");

  const chipInput = {
    vertical,
    entitlements: ents ? toAdminEntitlements(ents) : (workspace?.entitlements ?? []),
    whatsappLive: waLive,
    usage: usage ?? workspace?.usage,
    bots,
  };
  const access = accessSummary(chipInput);
  const problem = problemChip(chipInput);
  const mode = modeChip(vertical);
  const owed = refundsOwed(billing);

  const tabs: Tab[] = useMemo(
    () => (["overview", "access", "whatsapp", ...(petRelevant ? ["pet-shop" as Tab] : []), "payments", "notes"] as Tab[]),
    [petRelevant],
  );

  // The tab lives in the URL hash (#access) so Today rows can deep-link.
  useEffect(() => {
    const read = () => {
      const h = window.location.hash.replace("#", "") as Tab;
      if (h in TAB_LABEL) setTabState(h);
    };
    read();
    window.addEventListener("hashchange", read);
    return () => window.removeEventListener("hashchange", read);
  }, []);
  const activeTab: Tab = tabs.includes(tab) ? tab : tab === "pet-shop" ? "access" : "overview";
  const setTab = (t: Tab) => {
    setTabState(t);
    window.history.replaceState(null, "", `#${t}`);
  };

  /** After any access change (product, trial, pet tools): the chips read plan rows, usage and the queue. */
  const reloadAccess = async () => {
    await loadEnts();
    loadUsage();
    loadAttention();
  };
  const attention = useMemo(() => (items ? sortAttention(attentionRows(items, workspace ? [workspace] : [])) : []), [items, workspace]);
  const setBot = (bot: BotConfig) =>
    setWorkspace((w) => (w ? { ...w, bots: w.bots.map((x) => (x.id === bot.id ? { ...x, ...bot } : x)) } : w));
  const openRow = (r: AttentionRow) => {
    const a = r.action;
    const href = a.kind === "link" ? a.href : r.href;
    const hash = href.includes("#") ? (href.split("#")[1] as Tab) : "overview";
    if (a.kind === "add_messages") setTopUpAsk(a.messages);
    const target: Tab = a.kind === "add_messages" ? "whatsapp" : a.kind === "start_trial" ? "pet-shop" : hash in TAB_LABEL ? hash : "overview";
    if (target === "pet-shop" && !petRelevant) {
      setPetReveal(true);
      setTab("access");
    } else setTab(target);
  };

  const attentionCard = <AttentionCard rows={attention} failed={itemsFailed} onRetry={loadAttention} onOpen={openRow} />;

  // ── Render ─────────────────────────────────────────────────────────────────
  if (load === "loading") {
    return (
      <div className="p-4 sm:p-6 lg:p-8 max-w-4xl mx-auto space-y-4">
        <div className="h-8 w-64 rounded-lg animate-pulse" style={{ backgroundColor: "var(--bg-hover)" }} />
        <Skeleton rows={4} />
      </div>
    );
  }
  if (load === "error") {
    return (
      <div className="p-4 sm:p-6 lg:p-8 max-w-4xl mx-auto space-y-3">
        <BackLink />
        <LoadError text="Couldn't load this business." onRetry={loadBase} />
      </div>
    );
  }
  if (!user) {
    return (
      <div className="p-4 sm:p-6 lg:p-8 max-w-4xl mx-auto space-y-3">
        <BackLink />
        <p className="text-sm" style={{ color: "var(--text-secondary)" }}>No business with this ID. They may not have signed up yet.</p>
      </div>
    );
  }

  const lastActive = workspace?.last_active_at || user.last_sign_in_at;

  return (
    <div className="max-w-4xl mx-auto animate-fade-up">
      {/* Summary header: sticky from lg so the state stays in view while acting. */}
      <header className="px-4 pt-4 sm:px-6 sm:pt-6 lg:px-8 lg:sticky lg:top-0 lg:z-10" style={{ backgroundColor: "var(--bg-app)" }}>
        <BackLink />
        <div className="mt-2 flex items-start gap-3">
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-2">
              <h1
                className={`min-w-0 max-w-full truncate text-xl font-bold ${shop ? "" : "italic"}`}
                title={shop || UNNAMED_SHOP}
                style={{ color: shop ? "var(--text-primary)" : "var(--text-muted)" }}
              >
                {shop || UNNAMED_SHOP}
              </h1>
              {workspace && <StatusBadge tone={mode.tone}>{mode.label}</StatusBadge>}
              {workspace && <StatusBadge tone={access.tone}>{access.label}</StatusBadge>}
              {problem && <StatusBadge tone={problem.tone}>{problem.label}</StatusBadge>}
              {owed > 0 && (
                <button type="button" onClick={() => setTab("payments")} className="rounded-full" aria-label={`${refundsOwedLabel(owed)}: open Payments`}>
                  <StatusBadge tone="warn">{refundsOwedLabel(owed)}</StatusBadge>
                </button>
              )}
            </div>
            <p className="mt-1 text-[13px] leading-relaxed" style={{ color: "var(--text-muted)" }}>
              <span className="break-all">{user.email}</span>
              {numberText && <> · <span className="whitespace-nowrap">{numberText}</span></>}
              {" · "}<span className="whitespace-nowrap">Joined {dateIST(user.created_at)}</span>
              {" · "}<span className="whitespace-nowrap">{lastActive ? `Last active ${agoLabel(lastActive)}` : "Never logged in"}</span>
            </p>
          </div>
          <CopyId id={user.id} />
        </div>

        {workspace && <SummaryFacts user={user} ents={ents} entsFailed={entsFailed} usage={usage} usageFailed={usageFailed} />}

        {workspace && <TabBar tabs={tabs} active={activeTab} labels={TAB_LABEL} onChange={setTab} />}
      </header>

      <div className="space-y-4 p-4 sm:p-6 lg:p-8 lg:pt-5">
        {!workspace ? (
          <>
            {attentionCard}
            <Card>
              <p className="text-sm" style={{ color: "var(--text-secondary)" }}>
                No workspace yet. It is created the first time they sign in, then access, messages and the pet shop controls show up here.
              </p>
            </Card>
            <NotesCard user={user} onSaved={(u) => setUser(u)} />
          </>
        ) : (
          <div role="tabpanel" id={`panel-${activeTab}`} aria-labelledby={`tab-${activeTab}`} className="space-y-4">
            {activeTab === "overview" && (
              <>
                {attentionCard}
                <BotsCard workspaceLive={waLive} bots={bots} onBotChange={setBot} />
                {pet && petRelevant && (
                  <Card>
                    <PetWeekSummary health={pet} />
                  </Card>
                )}
              </>
            )}

            {activeTab === "access" && (
              <>
                <AccessCard
                  workspaceId={workspace.id}
                  shopName={shopName}
                  numberText={numberText}
                  ents={ents}
                  failed={entsFailed}
                  onRetry={() => void loadEnts()}
                  onChanged={async () => {
                    await reloadAccess();
                    loadBilling();
                  }}
                />
                {!petRelevant && (
                  <Card className="space-y-3">
                    <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
                      <div className="min-w-0">
                        <p className="text-sm font-medium" style={{ color: "var(--text-primary)" }}>Pet shop: not set up</p>
                        <p className="text-xs" style={{ color: "var(--text-muted)" }}>Pet mode and the pet tools trial for a pet shop.</p>
                      </div>
                      {!petReveal && (
                        <ActionButton label="Set up as a pet shop…" busyLabel="" tone="brand" busy={false} disabled={false} onClick={() => setPetReveal(true)} />
                      )}
                    </div>
                    {petReveal && <PetCard workspace={workspace} ents={ents} setWorkspace={setWorkspace} onEntitlementsChange={reloadAccess} />}
                  </Card>
                )}
              </>
            )}

            {activeTab === "whatsapp" && (
              <>
                {usage ? (
                  <WhatsAppUsageCard
                    key={topUpAsk ?? "none"}
                    workspaceId={workspace.id}
                    shopName={shopName}
                    usage={usage}
                    onUsage={(u) => {
                      setUsage(u);
                      setTopUpAsk(null);
                    }}
                    ask={topUpAsk}
                  />
                ) : usageFailed ? (
                  <LoadError text="Couldn't load this month's messages." onRetry={loadUsage} />
                ) : (
                  <Skeleton rows={2} />
                )}
                <NotificationsCard workspaceId={workspace.id} ownerEmail={user.email} />
                <BotsCard workspaceLive={waLive} bots={bots} onBotChange={setBot} />
              </>
            )}

            {activeTab === "pet-shop" && <PetCard workspace={workspace} ents={ents} setWorkspace={setWorkspace} onEntitlementsChange={reloadAccess} />}

            {activeTab === "payments" && <PaymentsCard billing={billing} failed={billingFailed} onRetry={loadBilling} />}

            {activeTab === "notes" && (
              <>
                <NotesCard user={user} onSaved={(u) => setUser(u)} />
                <LegacyPlanCard user={user} onSaved={(u) => setUser(u)} />
                <DangerZone
                  email={user.email}
                  workspaceId={workspace.id}
                  onReset={() => setWorkspace({ ...workspace, bots: [], bot_count: 0, active_bot_count: 0 })}
                />
              </>
            )}
          </div>
        )}
      </div>
    </div>
  );
}

function BackLink() {
  return (
    <Link href="/admin/users" className="inline-flex min-h-11 items-center gap-1 text-xs font-medium sm:min-h-0" style={{ color: "var(--text-muted)" }}>
      ← All businesses
    </Link>
  );
}
