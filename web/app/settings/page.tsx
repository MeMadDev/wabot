"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { supabase } from "@/lib/supabase";
import { api, type Workspace, type ProductPrice } from "@/lib/api";
import { PRODUCTS } from "@/lib/products";

const STATE_BADGE: Record<string, { label: string; bg: string; text: string }> = {
  active: { label: "Live", bg: "rgba(16,185,129,0.12)", text: "#10b981" },
  past_due: { label: "Renewal due", bg: "rgba(234,179,8,0.12)", text: "#eab308" },
  test: { label: "Testing — free", bg: "rgba(59,130,246,0.12)", text: "#60a5fa" },
  canceled: { label: "Canceled", bg: "rgba(100,116,139,0.12)", text: "#94a3b8" },
};

function rupees(paise?: number) {
  return paise == null ? "—" : `₹${Math.round(paise / 100).toLocaleString("en-IN")}`;
}

export default function Settings() {
  const [email, setEmail] = useState<string | null>(null);
  const [workspace, setWorkspace] = useState<Workspace | null>(null);
  const [prices, setPrices] = useState<Record<string, ProductPrice>>({});
  const [ents, setEnts] = useState<Record<string, string>>({});
  const [newPassword, setNewPassword] = useState("");
  const [saving, setSaving] = useState(false);
  const [msg, setMsg] = useState<{ type: "ok" | "err"; text: string } | null>(null);
  // Editable business / workspace name.
  const [wsName, setWsName] = useState("");
  const [wsSaving, setWsSaving] = useState(false);
  const [wsMsg, setWsMsg] = useState<{ type: "ok" | "err"; text: string } | null>(null);

  useEffect(() => {
    supabase.auth.getSession().then(({ data }) => {
      setEmail(data.session?.user?.email ?? null);
    });
    api.getWorkspace().then((w) => { setWorkspace(w); setWsName(w.name || ""); }).catch(() => {/* not logged in or file mode */});
    // Prices come from the admin-managed price book (never hardcoded).
    api.listProductPrices().then((r) => {
      const m: Record<string, ProductPrice> = {};
      r.products.forEach((x) => (m[x.sku] = x));
      setPrices(m);
    }).catch(() => {});
    api.myProducts().then((r) => {
      const m: Record<string, string> = {};
      r.entitlements.forEach((e) => (m[e.sku] = e.state));
      setEnts(m);
    }).catch(() => {});
  }, []);

  const allAccessActive = ents["all_access"] === "active" || ents["all_access"] === "past_due";

  const saveWorkspaceName = async (e: React.FormEvent) => {
    e.preventDefault();
    const name = wsName.trim();
    if (!name) { setWsMsg({ type: "err", text: "Business name can't be empty." }); return; }
    if (name === (workspace?.name ?? "")) { setWsMsg({ type: "ok", text: "No changes." }); return; }
    setWsSaving(true); setWsMsg(null);
    try {
      const updated = await api.updateWorkspace(name);
      setWorkspace(updated);
      setWsName(updated.name);
      setWsMsg({ type: "ok", text: "Business name updated." });
    } catch (err) {
      setWsMsg({ type: "err", text: (err as Error).message });
    } finally { setWsSaving(false); }
  };

  const changePassword = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!newPassword || newPassword.length < 8) {
      setMsg({ type: "err", text: "Password must be at least 8 characters." });
      return;
    }
    setSaving(true);
    setMsg(null);
    const { error } = await supabase.auth.updateUser({ password: newPassword });
    setSaving(false);
    if (error) {
      setMsg({ type: "err", text: error.message });
    } else {
      setMsg({ type: "ok", text: "Password updated." });
      setNewPassword("");
    }
  };

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-2xl mx-auto space-y-8 animate-fade-up">
      {/* Header */}
      <div>
        <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>
          Account
        </p>
        <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Settings</h1>
        <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>
          Manage your account and subscription.
        </p>
      </div>

      {/* Business / workspace name */}
      <section
        className="rounded-2xl p-5 space-y-4"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      >
        <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Business name</h2>
        <p className="text-xs" style={{ color: "var(--text-muted)" }}>
          Shown across your dashboard and used as the default name for your website and bot. Changing it
          here is safe — your existing website address and bot links don&apos;t change.
        </p>
        <form onSubmit={saveWorkspaceName} className="space-y-3">
          <input
            type="text"
            className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none transition-all"
            style={{ backgroundColor: "var(--bg-app)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
            value={wsName}
            onChange={(e) => setWsName(e.target.value)}
            placeholder="e.g. Glow Family Salon"
            autoComplete="organization"
          />
          {wsMsg && (
            <p
              className="text-sm rounded-xl px-3 py-2"
              style={{
                color: wsMsg.type === "ok" ? "#10b981" : "#f87171",
                backgroundColor: wsMsg.type === "ok" ? "rgba(16,185,129,0.08)" : "rgba(248,113,113,0.08)",
                border: `1px solid ${wsMsg.type === "ok" ? "rgba(16,185,129,0.2)" : "rgba(248,113,113,0.2)"}`,
              }}
            >
              {wsMsg.text}
            </p>
          )}
          <button
            type="submit"
            disabled={wsSaving || !wsName.trim()}
            className="rounded-xl px-4 py-2.5 text-sm font-semibold text-white transition-all disabled:opacity-50 hover:opacity-90"
            style={{ backgroundColor: "var(--brand)" }}
          >
            {wsSaving ? "Saving…" : "Save name"}
          </button>
        </form>
      </section>

      {/* Account info */}
      <section
        className="rounded-2xl p-5 space-y-4"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      >
        <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Account</h2>

        <div>
          <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>Email</p>
          <p
            className="rounded-xl px-3 py-2.5 text-sm"
            style={{ backgroundColor: "var(--bg-app)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
          >
            {email ?? "—"}
          </p>
          <p className="text-xs mt-1" style={{ color: "var(--text-muted)" }}>Your login email cannot be changed here.</p>
        </div>

        <form onSubmit={changePassword} className="space-y-3">
          <div>
            <label
              className="block text-xs font-semibold uppercase tracking-wider mb-1.5"
              style={{ color: "var(--text-muted)" }}
            >
              New password
            </label>
            <input
              type="password"
              autoComplete="new-password"
              className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none transition-all"
              style={{ backgroundColor: "var(--bg-app)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
              value={newPassword}
              onChange={(e) => setNewPassword(e.target.value)}
              placeholder="At least 8 characters"
            />
          </div>

          {msg && (
            <p
              className="text-sm rounded-xl px-3 py-2"
              style={{
                color: msg.type === "ok" ? "#10b981" : "#f87171",
                backgroundColor: msg.type === "ok" ? "rgba(16,185,129,0.08)" : "rgba(248,113,113,0.08)",
                border: `1px solid ${msg.type === "ok" ? "rgba(16,185,129,0.2)" : "rgba(248,113,113,0.2)"}`,
              }}
            >
              {msg.text}
            </p>
          )}

          <button
            type="submit"
            disabled={saving || !newPassword}
            className="rounded-xl px-4 py-2.5 text-sm font-semibold text-white transition-all disabled:opacity-50 hover:opacity-90"
            style={{ backgroundColor: "var(--brand)" }}
          >
            {saving ? "Saving…" : "Update password"}
          </button>
        </form>
      </section>

      {/* Subscription */}
      <section
        className="rounded-2xl p-5 space-y-4"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      >
        <div className="flex items-center justify-between">
          <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Your products</h2>
          <Link href="/billing" className="text-xs font-semibold" style={{ color: "var(--brand)" }}>
            Manage in Subscriptions →
          </Link>
        </div>

        <p className="text-xs" style={{ color: "var(--text-muted)" }}>
          Try any product free — pay only when you go live. Prices below are live.
        </p>

        <div className="space-y-3">
          {PRODUCTS.map((p) => {
            const soon = (prices[p.sku]?.status ?? p.status) === "coming_soon";
            const state = allAccessActive ? "active" : ents[p.sku];
            const badge = state ? STATE_BADGE[state] : undefined;
            return (
              <div
                key={p.sku}
                className="flex items-center justify-between rounded-xl px-4 py-3"
                style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border-soft)" }}
              >
                <div className="flex items-center gap-3 min-w-0">
                  <span className="text-lg" aria-hidden>{p.icon}</span>
                  <div className="min-w-0">
                    <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{p.name}</p>
                    <p className="text-xs truncate" style={{ color: "var(--text-muted)" }}>{p.tagline}</p>
                  </div>
                </div>
                <div className="flex items-center gap-3 shrink-0">
                  {badge && (
                    <span className="text-[11px] font-semibold px-2 py-0.5 rounded-full" style={{ backgroundColor: badge.bg, color: badge.text }}>
                      {badge.label}
                    </span>
                  )}
                  <span className="text-sm font-semibold" style={{ color: "var(--text-secondary)" }}>
                    {soon ? "Coming soon" : `${rupees(prices[p.sku]?.monthly_paise)}/mo`}
                  </span>
                </div>
              </div>
            );
          })}
        </div>
      </section>
    </div>
  );
}
