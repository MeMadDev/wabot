"use client";

import { useEffect, useState } from "react";
import { supabase } from "@/lib/supabase";
import { api, type Workspace } from "@/lib/api";

const PLAN_LABELS: Record<string, string> = {
  free_trial: "Free Trial",
  starter: "Starter",
  growth: "Growth",
  pro: "Pro",
};

export default function Settings() {
  const [email, setEmail] = useState<string | null>(null);
  const [workspace, setWorkspace] = useState<Workspace | null>(null);
  const [newPassword, setNewPassword] = useState("");
  const [saving, setSaving] = useState(false);
  const [msg, setMsg] = useState<{ type: "ok" | "err"; text: string } | null>(null);

  useEffect(() => {
    supabase.auth.getSession().then(({ data }) => {
      setEmail(data.session?.user?.email ?? null);
    });
    api.getWorkspace().then(setWorkspace).catch(() => {/* not logged in or file mode */});
  }, []);

  const planLabel = workspace
    ? (PLAN_LABELS[workspace.plan] ?? workspace.plan)
    : "Free Trial";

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
          <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Subscription</h2>
          <span
            className="text-xs font-semibold px-2.5 py-0.5 rounded-full"
            style={{ backgroundColor: "rgba(249,115,22,0.12)", color: "var(--brand)" }}
          >
            {planLabel}
          </span>
        </div>

        <div className="space-y-3">
          {[
            { plan: "Starter", price: "₹999/mo", features: "1 WhatsApp bot, 500 messages/day, Basic AI" },
            { plan: "Growth", price: "₹2,499/mo", features: "3 bots, 2,000 messages/day, Instagram automation" },
            { plan: "Pro", price: "₹4,999/mo", features: "Unlimited bots, Digital marketing suite, Priority support" },
          ].map((p) => (
            <div
              key={p.plan}
              className="flex items-center justify-between rounded-xl px-4 py-3"
              style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border-soft)" }}
            >
              <div>
                <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{p.plan}</p>
                <p className="text-xs" style={{ color: "var(--text-muted)" }}>{p.features}</p>
              </div>
              <span className="text-sm font-semibold" style={{ color: "var(--text-secondary)" }}>{p.price}</span>
            </div>
          ))}
        </div>

        <div
          className="rounded-xl p-4 text-sm"
          style={{ backgroundColor: "rgba(249,115,22,0.06)", border: "1px solid rgba(249,115,22,0.15)" }}
        >
          <p className="font-semibold mb-1" style={{ color: "var(--brand)" }}>Billing coming soon</p>
          <p style={{ color: "var(--text-secondary)" }}>
            Paid plans with Razorpay billing are launching soon. Write to us at{" "}
            <a href="mailto:hello@onlinedukan.in" style={{ color: "var(--brand)" }}>
              hello@onlinedukan.in
            </a>{" "}
            to discuss your plan.
          </p>
        </div>
      </section>
    </div>
  );
}
