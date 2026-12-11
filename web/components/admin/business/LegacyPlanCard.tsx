"use client";

import { useState } from "react";
import { api, type AdminUser } from "@/lib/api";
import { refreshAdminBusinesses } from "@/lib/adminSearch";
import { ADMIN_BUTTON, ADMIN_INPUT_STYLE, StatusLine, type Msg } from "../adminUi";

/** Legacy workspaces.plan values: plays no part in go-live (ADMIN_UX_AUDIT D1). */
const LEGACY_PLANS: { key: string; label: string }[] = [
  { key: "free_trial", label: "Free Trial" },
  { key: "starter", label: "Starter" },
  { key: "growth", label: "Growth" },
  { key: "pro", label: "Pro" },
];

export default function LegacyPlanCard({ user, onSaved }: { user: AdminUser; onSaved: (u: AdminUser) => void }) {
  const [plan, setPlan] = useState(user.plan || "free_trial");
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<Msg | null>(null);
  const save = async () => {
    setBusy(true);
    setMsg(null);
    try {
      await api.adminUpdatePlan(user.id, plan, user.notes || "");
      refreshAdminBusinesses();
      onSaved({ ...user, plan });
      setMsg({ ok: true, text: "Old plan field saved. It doesn't change go-live or access." });
    } catch (e) {
      setMsg({ ok: false, text: `${(e as Error).message || "Couldn't reach the server"}. Nothing changed.` });
    } finally {
      setBusy(false);
    }
  };
  const known = LEGACY_PLANS.some((p) => p.key === plan);
  return (
    <details className="group rounded-2xl" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      <summary className="flex min-h-11 cursor-pointer list-none items-center justify-between gap-2 px-5 text-sm font-semibold" style={{ color: "var(--text-secondary)" }}>
        <span>Old plan field (not used for go-live)</span>
        <span aria-hidden className="transition-transform group-open:rotate-180">▾</span>
      </summary>
      <div className="space-y-3 px-5 pb-5">
        <p className="text-xs" style={{ color: "var(--text-muted)" }}>
          The legacy plan label from before per-product access. Go-live and access are set on the Access tab.
        </p>
        <div className="flex flex-wrap items-center gap-2">
          <label className="sr-only" htmlFor="legacy-plan">Old plan field</label>
          <select id="legacy-plan" value={plan} onChange={(e) => { setPlan(e.target.value); setMsg(null); }} className="min-h-11 rounded-lg px-3 text-sm sm:min-h-8" style={ADMIN_INPUT_STYLE}>
            {!known && <option value={plan}>{plan || "—"}</option>}
            {LEGACY_PLANS.map((p) => <option key={p.key} value={p.key}>{p.label}</option>)}
          </select>
          <button
            type="button"
            onClick={() => void save()}
            disabled={busy || plan === user.plan}
            className={`${ADMIN_BUTTON} disabled:opacity-40 disabled:cursor-not-allowed`}
            style={{ backgroundColor: "var(--brand-soft)", color: "var(--text-primary)" }}
          >
            {busy ? "Saving…" : "Save"}
          </button>
        </div>
        <StatusLine msg={msg} />
      </div>
    </details>
  );
}
