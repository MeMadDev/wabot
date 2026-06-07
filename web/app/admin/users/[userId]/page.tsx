"use client";

import { useEffect, useState } from "react";
import { useParams } from "next/navigation";
import Link from "next/link";
import { api, type AdminUser, type BotConfig } from "@/lib/api";

const PLANS = ["Free Trial", "Starter", "Growth", "Pro"];

const PLAN_COLORS: Record<string, { bg: string; text: string }> = {
  "Free Trial": { bg: "rgba(100,116,139,0.12)", text: "#94a3b8" },
  Starter:     { bg: "rgba(59,130,246,0.12)",  text: "#60a5fa" },
  Growth:      { bg: "rgba(249,115,22,0.12)",  text: "#f97316" },
  Pro:         { bg: "rgba(139,92,246,0.12)",  text: "#a78bfa" },
};

function fmtDate(iso: string) {
  return new Date(iso).toLocaleString("en-IN", {
    day: "numeric", month: "short", year: "numeric",
    hour: "2-digit", minute: "2-digit",
  });
}

export default function AdminUserDetail() {
  const { userId } = useParams<{ userId: string }>();

  const [users, setUsers] = useState<AdminUser[]>([]);
  const [bots, setBots] = useState<BotConfig[]>([]);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const [plan, setPlan] = useState("Free Trial");
  const [notes, setNotes] = useState("");

  useEffect(() => {
    Promise.all([
      api.adminListUsers().catch(() => ({ users: [] as AdminUser[], total: 0 })),
      api.adminListBots().catch(() => [] as BotConfig[]),
    ]).then(([u, b]) => {
      setUsers(u.users);
      setBots(b);
      const user = u.users.find((x) => x.id === userId);
      if (user) {
        setPlan(user.plan || "Free Trial");
        setNotes(user.notes || "");
      }
      setLoading(false);
    }).catch(() => setLoading(false));
  }, [userId]);

  const user = users.find((u) => u.id === userId);
  const ps = PLAN_COLORS[plan] ?? PLAN_COLORS["Free Trial"];

  const savePlan = async () => {
    setSaving(true);
    setError(null);
    setSaved(false);
    try {
      await api.adminUpdatePlan(userId, plan, notes);
      setSaved(true);
      // update local state
      setUsers((prev) => prev.map((u) => u.id === userId ? { ...u, plan, notes } : u));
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
    <div className="p-8 max-w-3xl mx-auto space-y-6 animate-fade-up">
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
        <InfoRow label="Current plan" value={user.plan} />
      </section>

      {/* Plan management */}
      <section
        className="rounded-2xl p-5 space-y-4"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      >
        <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Plan & access</h2>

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

      {/* Workspace info */}
      {user.workspace_id && (
        <section
          className="rounded-2xl p-5 space-y-2"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
          <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Workspace</h2>
          <p className="text-xs font-mono" style={{ color: "var(--text-muted)" }}>{user.workspace_id}</p>
        </section>
      )}

      {/* All platform bots — the API doesn't return workspace_id in the list yet,
          so per-user filtering is done in a future iteration. Admin sees all bots. */}
      <section
        className="rounded-2xl p-5 space-y-3"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      >
        <div className="flex items-center justify-between">
          <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Platform bots</h2>
          <span className="text-xs px-2.5 py-0.5 rounded-full" style={{ backgroundColor: "rgba(59,130,246,0.10)", color: "#60a5fa" }}>
            {bots.length} total
          </span>
        </div>
        <div className="space-y-2">
          {bots.length === 0 ? (
            <p className="text-sm" style={{ color: "var(--text-muted)" }}>No bots yet.</p>
          ) : bots.map((b) => (
            <div
              key={b.id}
              className="flex items-center justify-between rounded-xl px-4 py-3"
              style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border-soft)" }}
            >
              <div>
                <p className="text-sm font-medium" style={{ color: "var(--text-primary)" }}>{b.name}</p>
                <p className="text-xs mt-0.5 font-mono" style={{ color: "var(--text-muted)" }}>
                  {b.phone_number_id || "No number"}
                </p>
              </div>
              <div className="flex items-center gap-3">
                <span
                  className="text-[11px] font-semibold px-2 py-0.5 rounded-full"
                  style={{
                    backgroundColor: b.disabled ? "rgba(100,116,139,0.12)" : "rgba(16,185,129,0.12)",
                    color: b.disabled ? "#94a3b8" : "#10b981",
                  }}
                >
                  {b.disabled ? "Disabled" : "Active"}
                </span>
                <Link
                  href={`/bots/${b.id}`}
                  className="text-xs font-semibold"
                  style={{ color: "var(--brand)" }}
                >
                  Open →
                </Link>
              </div>
            </div>
          ))}
        </div>
      </section>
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
