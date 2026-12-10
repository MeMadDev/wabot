"use client";

import { useEffect, useState } from "react";
import { useParams } from "next/navigation";
import Link from "next/link";
import { api, isWhatsAppConnected, type AdminUser, type AdminWorkspaceDetail, type BillingRecord } from "@/lib/api";
import { planDisplayName, PRODUCTS } from "@/lib/products";

/** Billing history words for the admin (raw kinds and periods stay as a fallback). */
const BILLING_KIND: Record<string, string> = { adjustment: "Admin change", purchase: "Payment", renewal: "Renewal" };
const BILLING_PERIOD: Record<string, string> = { trial: "free trial", monthly: "monthly", quarterly: "3 months", yearly: "yearly" };
import WhatsAppUsageCard from "@/components/admin/WhatsAppUsageCard";
import PetShopAdminCard from "@/components/admin/PetShopAdminCard";
import { botModeLabel, botNumber, isBotLive } from "@/lib/botMode";
import StatusBadge from "@/components/StatusBadge";
import { isLiveState } from "@/lib/entitlements";

// Per-product packaging (PRODUCTS_PLAN P-D7): grant/revoke products per workspace.
const ALL_PRODUCTS: { sku: string; name: string; icon: string }[] = [
  ...PRODUCTS.map((p) => ({ sku: p.sku as string, name: p.name, icon: p.icon })),
  { sku: "all_access", name: "All-Access (everything)", icon: "✨" },
];
const STATE_BADGE: Record<string, { bg: string; text: string; label: string }> = {
  active:   { bg: "rgba(16,185,129,0.12)",  text: "#10b981", label: "Active (live)" },
  test:     { bg: "rgba(59,130,246,0.12)",  text: "#60a5fa", label: "Test" },
  past_due: { bg: "rgba(234,179,8,0.12)",   text: "#eab308", label: "Past due" },
  canceled: { bg: "rgba(100,116,139,0.12)", text: "#94a3b8", label: "Canceled" },
  none:     { bg: "rgba(100,116,139,0.10)", text: "#94a3b8", label: "Not added" },
};

const PLANS = ["Free Trial", "Starter", "Growth", "Pro"];
const PLAN_KEY_MAP: Record<string, string> = {
  "Free Trial": "free_trial",
  Starter: "starter",
  Growth: "growth",
  Pro: "pro",
};
const PLAN_LABEL_MAP: Record<string, string> = {
  free_trial: "Free Trial",
  starter: "Starter",
  growth: "Growth",
  pro: "Pro",
};

const PLAN_COLORS: Record<string, { bg: string; text: string }> = {
  "Free Trial": { bg: "rgba(100,116,139,0.12)", text: "#94a3b8" },
  Starter:      { bg: "rgba(59,130,246,0.12)",  text: "#60a5fa" },
  Growth:       { bg: "rgba(84, 72, 217,0.12)",  text: "#5448d9" },
  Pro:          { bg: "rgba(139,92,246,0.12)",  text: "#a78bfa" },
};

function fmtDate(iso: string) {
  return new Date(iso).toLocaleString("en-IN", {
    day: "numeric", month: "short", year: "numeric",
    hour: "2-digit", minute: "2-digit",
  });
}

// ── Channel pill ─────────────────────────────────────────────────────────────

function ChannelCard({
  icon,
  label,
  status,
  statusLabel,
}: {
  icon: React.ReactNode;
  label: string;
  status: "active" | "inactive" | "not_connected" | "coming_soon" | "premium" | string;
  statusLabel: string;
}) {
  const statusColors: Record<string, { bg: string; text: string }> = {
    active:        { bg: "rgba(16,185,129,0.12)",  text: "#10b981" },
    draft:         { bg: "rgba(234,179,8,0.12)",   text: "#eab308" },
    inactive:      { bg: "rgba(234,179,8,0.12)",   text: "#eab308" },
    not_connected: { bg: "rgba(100,116,139,0.10)", text: "#94a3b8" },
    coming_soon:   { bg: "rgba(59,130,246,0.10)",  text: "#60a5fa" },
    premium:       { bg: "rgba(84, 72, 217,0.10)",  text: "#5448d9" },
  };
  const sc = statusColors[status] ?? statusColors.not_connected;

  return (
    <div
      className="rounded-xl p-4 space-y-3"
      style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border-soft)" }}
    >
      <div className="flex items-center gap-2">
        <div
          className="w-7 h-7 rounded-lg flex items-center justify-center"
          style={{ backgroundColor: "var(--bg-hover)" }}
        >
          {icon}
        </div>
        <p className="text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>
          {label}
        </p>
      </div>
      <span
        className="inline-block text-xs font-semibold px-2.5 py-0.5 rounded-full"
        style={{ backgroundColor: sc.bg, color: sc.text }}
      >
        {statusLabel}
      </span>
    </div>
  );
}

// ── WhatsApp icon ─────────────────────────────────────────────────────────────

const WaIcon = () => (
  <svg className="w-4 h-4" fill="currentColor" viewBox="0 0 24 24" style={{ color: "#10b981" }}>
    <path d="M17.472 14.382c-.297-.149-1.758-.867-2.03-.967-.273-.099-.471-.148-.67.15-.197.297-.767.966-.94 1.164-.173.199-.347.223-.644.075-.297-.15-1.255-.463-2.39-1.475-.883-.788-1.48-1.761-1.653-2.059-.173-.297-.018-.458.13-.606.134-.133.298-.347.446-.52.149-.174.198-.298.298-.497.099-.198.05-.371-.025-.52-.075-.149-.669-1.612-.916-2.207-.242-.579-.487-.5-.669-.51-.173-.008-.371-.01-.57-.01-.198 0-.52.074-.792.372-.272.297-1.04 1.016-1.04 2.479 0 1.462 1.065 2.875 1.213 3.074.149.198 2.096 3.2 5.077 4.487.709.306 1.262.489 1.694.625.712.227 1.36.195 1.871.118.571-.085 1.758-.719 2.006-1.413.248-.694.248-1.289.173-1.413-.074-.124-.272-.198-.57-.347m-5.421 7.403h-.004a9.87 9.87 0 01-5.031-1.378l-.361-.214-3.741.982.998-3.648-.235-.374a9.86 9.86 0 01-1.51-5.26c.001-5.45 4.436-9.884 9.888-9.884 2.64 0 5.122 1.03 6.988 2.898a9.825 9.825 0 012.893 6.994c-.003 5.45-4.437 9.884-9.885 9.884m8.413-18.297A11.815 11.815 0 0012.05 0C5.495 0 .16 5.335.157 11.892c0 2.096.547 4.142 1.588 5.945L.057 24l6.305-1.654a11.882 11.882 0 005.683 1.448h.005c6.554 0 11.89-5.335 11.893-11.893a11.821 11.821 0 00-3.48-8.413z" />
  </svg>
);

const WebIcon = () => (
  <svg className="w-4 h-4 text-blue-400" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
    <path strokeLinecap="round" strokeLinejoin="round" d="M21 12a9 9 0 01-9 9m9-9a9 9 0 00-9-9m9 9H3m9 9a9 9 0 01-9-9m9 9c1.657 0 3-4.03 3-9s-1.343-9-3-9m0 18c-1.657 0-3-4.03-3-9s1.343-9 3-9" />
  </svg>
);

const InstaIcon = () => (
  <svg className="w-4 h-4 text-pink-400" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
    <rect width="20" height="20" x="2" y="2" rx="5" ry="5" strokeLinecap="round" />
    <circle cx="12" cy="12" r="3" />
    <circle cx="17.5" cy="6.5" r="0.5" fill="currentColor" />
  </svg>
);

const MktIcon = () => (
  <svg className="w-4 h-4 text-orange-400" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
    <path strokeLinecap="round" strokeLinejoin="round" d="M11 5.882V19.24a1.76 1.76 0 01-3.417.592l-2.147-6.15M18 13a3 3 0 100-6M5.436 13.683A4.001 4.001 0 017 6h1.832c4.1 0 7.625-1.234 9.168-3v14c-1.543-1.766-5.067-3-9.168-3H7a3.988 3.988 0 01-1.564-.317z" />
  </svg>
);

// ── Page ──────────────────────────────────────────────────────────────────────

export default function AdminUserDetail() {
  const { userId } = useParams<{ userId: string }>();

  const [users, setUsers] = useState<AdminUser[]>([]);
  const [workspace, setWorkspace] = useState<AdminWorkspaceDetail | null>(null);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const [plan, setPlan] = useState("Free Trial");
  const [notes, setNotes] = useState("");

  // Per-product entitlements (sku -> state) for this user's workspace.
  const [ents, setEnts] = useState<Record<string, string>>({});
  const [entBusy, setEntBusy] = useState<string | null>(null);
  const [billing, setBilling] = useState<BillingRecord[]>([]);

  // Danger zone: reset the workspace's content to scratch (type-to-confirm).
  const [resetText, setResetText] = useState("");
  const [resetting, setResetting] = useState(false);
  const [resetMsg, setResetMsg] = useState<{ ok: boolean; text: string } | null>(null);

  useEffect(() => {
    Promise.all([
      api.adminListUsers().catch(() => ({ users: [] as AdminUser[], total: 0 })),
      api.adminListWorkspaces().catch(() => ({ workspaces: [] as AdminWorkspaceDetail[], total: 0 })),
    ]).then(([u, w]) => {
      setUsers(u.users);
      const user = u.users.find((x) => x.id === userId);
      if (user) {
        setPlan(PLAN_LABEL_MAP[user.plan] ?? user.plan ?? "Free Trial");
        setNotes(user.notes || "");
      }
      // Find this user's workspace by owner_id
      const ws = w.workspaces.find((x) => x.owner_id === userId);
      if (ws) setWorkspace(ws);
      setLoading(false);
    }).catch(() => setLoading(false));
  }, [userId]);

  const loadEnts = (wsID: string) =>
    api
      .adminWorkspaceProducts(wsID)
      .then((r) => {
        const m: Record<string, string> = {};
        r.entitlements.forEach((e) => { m[e.sku] = e.state; });
        setEnts(m);
      })
      .catch(() => {/* admin/Postgres only */});

  // Load this workspace's per-product entitlements once we know the workspace id.
  useEffect(() => {
    if (!workspace?.id) return;
    loadEnts(workspace.id);
    api.adminWorkspaceBilling(workspace.id).then((r) => setBilling(r.events)).catch(() => {});
  }, [workspace?.id]);

  const setProduct = async (sku: string, state: string) => {
    if (!workspace?.id) return;
    setEntBusy(sku);
    setError(null);
    try {
      await api.adminSetWorkspaceProduct(workspace.id, sku, { state });
      setEnts((prev) => {
        const next = { ...prev };
        if (!state) delete next[sku];
        else next[sku] = state;
        return next;
      });
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setEntBusy(null);
    }
  };

  const user = users.find((u) => u.id === userId);
  const ps = PLAN_COLORS[plan] ?? PLAN_COLORS["Free Trial"];

  const resetWorkspace = async () => {
    if (!workspace) return;
    setResetting(true);
    setResetMsg(null);
    try {
      await api.adminResetWorkspace(workspace.id);
      setResetText("");
      setResetMsg({ ok: true, text: "Workspace content reset — the owner starts from scratch." });
      setWorkspace({ ...workspace, bots: [], bot_count: 0, active_bot_count: 0 });
    } catch (e) {
      setResetMsg({ ok: false, text: (e as Error).message });
    } finally {
      setResetting(false);
    }
  };

  // WA channel label
  const waStatusLabel = {
    active: "Active",
    inactive: "Inactive",
    not_connected: "Not connected",
  }[workspace?.whatsapp_status ?? "not_connected"] ?? "Not connected";

  const savePlan = async () => {
    setSaving(true);
    setError(null);
    setSaved(false);
    try {
      const planKey = PLAN_KEY_MAP[plan] ?? plan;
      await api.adminUpdatePlan(userId, planKey, notes);
      setSaved(true);
      setUsers((prev) => prev.map((u) => u.id === userId ? { ...u, plan: planKey, notes } : u));
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setSaving(false);
    }
  };

  if (loading) {
    return (
      <div className="p-8">
        <p className="text-sm" style={{ color: "var(--text-muted)" }}>Loading…</p>
      </div>
    );
  }

  if (!user) {
    return (
      <div className="p-8">
        <p className="text-sm" style={{ color: "#f87171" }}>User not found. They may not have signed up yet.</p>
        <Link href="/admin/users" className="text-sm mt-2 inline-block" style={{ color: "var(--brand)" }}>← Back to users</Link>
      </div>
    );
  }

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-3xl mx-auto space-y-6 animate-fade-up">
      {/* Header */}
      <div>
        <Link href="/admin/users" className="text-xs font-medium mb-3 inline-flex items-center gap-1" style={{ color: "var(--text-muted)" }}>
          ← All users
        </Link>
        <div className="flex items-center gap-3 mt-1">
          <div
            className="w-10 h-10 rounded-full flex items-center justify-center text-white font-bold text-sm shrink-0"
            style={{ backgroundColor: "var(--brand)" }}
          >
            {user.email[0].toUpperCase()}
          </div>
          <div>
            <h1 className="text-xl font-bold" style={{ color: "var(--text-primary)" }}>{user.email}</h1>
            <p className="text-xs mt-0.5" style={{ color: "var(--text-muted)" }}>ID: {user.id}</p>
          </div>
          <span
            className="ml-2 text-xs font-semibold px-2.5 py-0.5 rounded-full"
            style={{ backgroundColor: ps.bg, color: ps.text }}
          >
            {plan}
          </span>
        </div>
      </div>

      {/* Info card */}
      <section
        className="rounded-2xl p-5 grid sm:grid-cols-2 gap-4"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      >
        <InfoRow label="Email" value={user.email} />
        <InfoRow label="Signed up" value={fmtDate(user.created_at)} />
        <InfoRow label="Last sign in" value={user.last_sign_in_at ? fmtDate(user.last_sign_in_at) : "Never"} />
        <InfoRow label="Current plan" value={plan} />
      </section>

      {/* Workspace channels */}
      {workspace ? (
        <section
          className="rounded-2xl p-5 space-y-4"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Workspace channels</h2>
            <span className="text-xs font-mono" style={{ color: "var(--text-muted)" }}>
              {workspace.name || "Unnamed workspace"}
            </span>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <ChannelCard
              icon={<WaIcon />}
              label="WhatsApp"
              status={workspace.whatsapp_status}
              statusLabel={waStatusLabel}
            />
            <ChannelCard
              icon={<WebIcon />}
              label="Website"
              status={workspace.website_status}
              statusLabel={{ active: "Live", draft: "Draft", not_connected: "Not set up" }[workspace.website_status] ?? "Not set up"}
            />
            <ChannelCard
              icon={<InstaIcon />}
              label="Instagram"
              status="not_connected"
              statusLabel="Available"
            />
            <ChannelCard
              icon={<MktIcon />}
              label="Marketing"
              status="premium"
              statusLabel="Premium"
            />
          </div>

          <div className="flex gap-4 text-xs pt-1" style={{ color: "var(--text-muted)" }}>
            <span>
              <span className="font-semibold" style={{ color: "var(--text-secondary)" }}>{workspace.bot_count}</span> bot{workspace.bot_count !== 1 ? "s" : ""}
            </span>
            <span>
              <span className="font-semibold" style={{ color: "#10b981" }}>{workspace.active_bot_count}</span> active
            </span>
          </div>
        </section>
      ) : (
        <section
          className="rounded-2xl p-5"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
          <p className="text-sm" style={{ color: "var(--text-muted)" }}>
            No workspace found for this user. Ask them to sign in — a workspace is created automatically on first login.
          </p>
        </section>
      )}

      {/* Products & access (PRODUCTS_PLAN P-D7) — grant/revoke per product */}
      {workspace && (
        <section
          className="rounded-2xl p-5 space-y-4"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Products &amp; access</h2>
            <span className="text-xs" style={{ color: "var(--text-muted)" }}>Grant or revoke per product</span>
          </div>
          <p className="text-xs" style={{ color: "var(--text-muted)" }}>
            <strong style={{ color: "var(--text-secondary)" }}>Grant</strong> sets a product live (active) for this workspace —
            comp a pilot user here. <strong style={{ color: "var(--text-secondary)" }}>Revoke</strong> removes the
            entitlement (they keep free test access). All-Access grants every pillar.
          </p>
          <div className="space-y-2">
            {ALL_PRODUCTS.map((p) => {
              const state = ents[p.sku] ?? "none";
              const sb = STATE_BADGE[state] ?? STATE_BADGE.none;
              const busy = entBusy === p.sku;
              return (
                <div
                  key={p.sku}
                  className="flex items-center justify-between rounded-xl px-4 py-3"
                  style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border-soft)" }}
                >
                  <div className="flex items-center gap-3 min-w-0">
                    <span className="text-lg" aria-hidden>{p.icon}</span>
                    <div className="min-w-0">
                      <p className="text-sm font-medium" style={{ color: "var(--text-primary)" }}>{p.name}</p>
                      <span
                        className="inline-block mt-0.5 text-[11px] font-semibold px-2 py-0.5 rounded-full"
                        style={{ backgroundColor: sb.bg, color: sb.text }}
                      >
                        {sb.label}
                      </span>
                    </div>
                  </div>
                  <div className="flex items-center gap-2 shrink-0">
                    <button
                      onClick={() => setProduct(p.sku, "active")}
                      disabled={busy || state === "active"}
                      className="rounded-lg px-3 py-1.5 text-xs font-semibold transition-all disabled:opacity-40"
                      style={{ backgroundColor: "rgba(16,185,129,0.12)", color: "#10b981" }}
                    >
                      {busy ? "…" : "Grant"}
                    </button>
                    <button
                      onClick={() => setProduct(p.sku, "")}
                      disabled={busy || state === "none"}
                      className="rounded-lg px-3 py-1.5 text-xs font-semibold transition-all disabled:opacity-40"
                      style={{ backgroundColor: "rgba(248,113,113,0.10)", color: "#f87171" }}
                    >
                      Revoke
                    </button>
                  </div>
                </div>
              );
            })}
          </div>
        </section>
      )}

      {/* Pet shop pilot: pet mode (vertical) + pet tools (pet_shop entitlement) */}
      {workspace?.id && (
        <PetShopAdminCard
          workspaceId={workspace.id}
          vertical={workspace.vertical}
          bots={workspace.bots ?? []}
          petState={ents.pet_shop}
          ownWhatsApp={isLiveState(ents.whatsapp) || isLiveState(ents.all_access)}
          onVerticalChange={(v) => setWorkspace((w) => (w ? { ...w, vertical: v } : w))}
          onEntitlementsChange={() => loadEnts(workspace.id)}
        />
      )}

      {/* WhatsApp message allowance — usage + free top-up */}
      {workspace?.id && <WhatsAppUsageCard workspaceId={workspace.id} />}

      {/* Payments (billing ledger) */}
      {workspace && (
        <section
          className="rounded-2xl p-5 space-y-3"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
          <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Payments</h2>
          {billing.length === 0 ? (
            <p className="text-sm" style={{ color: "var(--text-muted)" }}>No payments yet.</p>
          ) : (
            <div className="space-y-2">
              {billing.map((b, i) => (
                <div
                  key={i}
                  className="flex items-center justify-between rounded-xl px-4 py-2.5"
                  style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border-soft)" }}
                >
                  <div className="min-w-0">
                    <p className="text-sm font-medium" style={{ color: "var(--text-primary)" }}>
                      {b.sku === "message_pack" ? "Message pack" : planDisplayName(b.sku)} <span style={{ color: "var(--text-muted)" }}>· {BILLING_KIND[b.kind] ?? b.kind}{b.period ? ` · ${BILLING_PERIOD[b.period] ?? b.period}` : ""}</span>
                    </p>
                    <p className="text-xs mt-0.5" style={{ color: "var(--text-muted)" }}>{fmtDate(b.created_at)}</p>
                  </div>
                  <span className="text-sm font-semibold shrink-0" style={{ color: b.amount_paise > 0 ? "var(--success)" : "var(--text-muted)" }}>
                    {b.amount_paise > 0 ? `₹${Math.round(b.amount_paise / 100).toLocaleString("en-IN")}` : "—"}
                  </span>
                </div>
              ))}
            </div>
          )}
        </section>
      )}

      {/* Plan management (legacy workspaces.plan — superseded by Products & access above) */}
      <section
        className="rounded-2xl p-5 space-y-4"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      >
        <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Plan &amp; access (legacy)</h2>

        <div>
          <label className="block text-xs font-semibold uppercase tracking-wider mb-2" style={{ color: "var(--text-muted)" }}>
            Subscription plan
          </label>
          <div className="flex gap-2 flex-wrap">
            {PLANS.map((p) => {
              const pc = PLAN_COLORS[p] ?? PLAN_COLORS["Free Trial"];
              return (
                <button
                  key={p}
                  onClick={() => { setPlan(p); setSaved(false); }}
                  className="rounded-xl px-3 py-2 text-sm font-semibold transition-all border"
                  style={{
                    backgroundColor: plan === p ? pc.bg : "var(--bg-hover)",
                    color: plan === p ? pc.text : "var(--text-muted)",
                    borderColor: plan === p ? pc.text + "40" : "var(--border)",
                  }}
                >
                  {p}
                </button>
              );
            })}
          </div>
        </div>

        <div>
          <label className="block text-xs font-semibold uppercase tracking-wider mb-2" style={{ color: "var(--text-muted)" }}>
            Admin notes
          </label>
          <textarea
            className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none transition-all"
            style={{ backgroundColor: "var(--bg-app)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
            rows={3}
            value={notes}
            onChange={(e) => { setNotes(e.target.value); setSaved(false); }}
            placeholder="Internal notes about this customer (not shown to user)…"
          />
        </div>

        <div className="flex items-center gap-3">
          <button
            onClick={savePlan}
            disabled={saving}
            className="rounded-xl px-5 py-2.5 text-sm font-semibold text-white transition-all disabled:opacity-50 hover:opacity-90"
            style={{ backgroundColor: "var(--brand)" }}
          >
            {saving ? "Saving…" : "Save changes"}
          </button>
          {saved && <span className="text-sm" style={{ color: "#10b981" }}>Saved ✓</span>}
          {error && <span className="text-sm" style={{ color: "#f87171" }}>{error}</span>}
        </div>
      </section>

      {/* Bots in this workspace */}
      <section
        className="rounded-2xl p-5 space-y-3"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      >
        <div className="flex items-center justify-between">
          <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>
            {workspace ? `Bots in workspace (${workspace.bot_count})` : "Platform bots"}
          </h2>
          {workspace && (
            <Link
              href="/admin/workspaces"
              className="text-xs font-medium"
              style={{ color: "var(--brand)" }}
            >
              View all workspaces →
            </Link>
          )}
        </div>
        <div className="space-y-2">
          {(workspace?.bots ?? []).length === 0 ? (
            <p className="text-sm" style={{ color: "var(--text-muted)" }}>No bots yet.</p>
          ) : (workspace?.bots ?? []).map((b) => {
            const mode = botModeLabel(b);
            const number = isBotLive(b) ? botNumber(b) : "";
            return (
            <div
              key={b.id}
              className="flex flex-wrap items-center justify-between gap-x-3 gap-y-2 rounded-xl px-4 py-3"
              style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border-soft)" }}
            >
              <div className="min-w-0">
                <div className="flex flex-wrap items-center gap-2">
                  <p className="text-sm font-medium" style={{ color: "var(--text-primary)" }}>{b.name}</p>
                  <StatusBadge tone={mode === "Pets" ? "info" : "muted"}>{mode}</StatusBadge>
                </div>
                {number ? (
                  <p className="text-xs mt-0.5" style={{ color: "var(--text-muted)" }}>live on {number}</p>
                ) : (
                  <p className="text-xs mt-0.5 font-mono break-all" style={{ color: "var(--text-muted)" }}>
                    {b.phone_number_id || "No WhatsApp number"}
                  </p>
                )}
              </div>
              <div className="flex items-center gap-3">
                {isWhatsAppConnected(b) && <StatusBadge tone="success">WA connected</StatusBadge>}
                <StatusBadge tone={b.disabled ? "muted" : "success"}>{b.disabled ? "Disabled" : "Active"}</StatusBadge>
                <Link
                  href={`/bots/${b.id}`}
                  className="text-xs font-semibold"
                  style={{ color: "var(--brand)" }}
                >
                  Open →
                </Link>
              </div>
            </div>
            );
          })}
        </div>
      </section>

      {/* Danger zone — reset the workspace to scratch (type-to-confirm) */}
      {workspace && (
        <section
          className="rounded-2xl p-5 space-y-4"
          style={{ backgroundColor: "rgba(248,113,113,0.05)", border: "1px solid rgba(248,113,113,0.25)" }}
        >
          <h2 className="text-sm font-semibold" style={{ color: "#f87171" }}>Danger zone — reset workspace</h2>
          <p className="text-sm" style={{ color: "var(--text-secondary)" }}>
            Permanently deletes this workspace&apos;s <strong>bots, products, website, orders, customers,
            reviews and payment connection</strong> so the owner can start from scratch. Keeps their{" "}
            <strong>login, subscription and billing history</strong>. This cannot be undone.
          </p>
          <div>
            <label className="block text-xs font-semibold uppercase tracking-wider mb-1.5" style={{ color: "var(--text-muted)" }}>
              Type the owner&apos;s email to confirm: <span className="font-mono" style={{ color: "var(--text-secondary)" }}>{user.email}</span>
            </label>
            <input
              value={resetText}
              onChange={(e) => setResetText(e.target.value)}
              placeholder={user.email}
              autoComplete="off"
              className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none"
              style={{ backgroundColor: "var(--bg-app)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
            />
          </div>
          <div className="flex items-center gap-3">
            <button
              onClick={resetWorkspace}
              disabled={resetting || resetText.trim() !== user.email}
              className="rounded-xl px-4 py-2.5 text-sm font-semibold text-white transition-all disabled:opacity-40"
              style={{ backgroundColor: "#dc2626" }}
            >
              {resetting ? "Resetting…" : "Reset workspace to scratch"}
            </button>
            {resetMsg && (
              <span className="text-sm" style={{ color: resetMsg.ok ? "#10b981" : "#f87171" }}>{resetMsg.text}</span>
            )}
          </div>
        </section>
      )}
    </div>
  );
}

function InfoRow({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <p className="text-xs font-semibold uppercase tracking-wider mb-0.5" style={{ color: "var(--text-muted)" }}>{label}</p>
      <p className="text-sm" style={{ color: "var(--text-secondary)" }}>{value}</p>
    </div>
  );
}
