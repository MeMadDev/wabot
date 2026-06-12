"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { api, type AdminUser, type AdminWorkspaceDetail } from "@/lib/api";

const PLAN_COLORS: Record<string, { bg: string; text: string }> = {
  free_trial:   { bg: "rgba(100,116,139,0.12)", text: "#94a3b8" },
  "Free Trial": { bg: "rgba(100,116,139,0.12)", text: "#94a3b8" },
  starter:      { bg: "rgba(59,130,246,0.12)",  text: "#60a5fa" },
  Starter:      { bg: "rgba(59,130,246,0.12)",  text: "#60a5fa" },
  growth:       { bg: "rgba(249,115,22,0.12)",  text: "#f97316" },
  Growth:       { bg: "rgba(249,115,22,0.12)",  text: "#f97316" },
  pro:          { bg: "rgba(139,92,246,0.12)",  text: "#a78bfa" },
  Pro:          { bg: "rgba(139,92,246,0.12)",  text: "#a78bfa" },
};
const PLAN_LABEL: Record<string, string> = {
  free_trial: "Free Trial",
  starter: "Starter",
  growth: "Growth",
  pro: "Pro",
};

function planStyle(plan: string) {
  return PLAN_COLORS[plan] ?? { bg: "rgba(100,116,139,0.12)", text: "#94a3b8" };
}

const WA_STATUS: Record<string, { bg: string; text: string; dot: string; label: string }> = {
  active:        { bg: "rgba(16,185,129,0.10)",  text: "#10b981", dot: "#10b981", label: "Active" },
  inactive:      { bg: "rgba(234,179,8,0.10)",   text: "#eab308", dot: "#eab308", label: "Inactive" },
  not_connected: { bg: "rgba(100,116,139,0.08)", text: "#64748b", dot: "#64748b", label: "Not connected" },
};

function fmtDate(iso: string) {
  return new Date(iso).toLocaleDateString("en-IN", { day: "numeric", month: "short", year: "numeric" });
}

export default function AdminUsers() {
  const [users, setUsers] = useState<AdminUser[]>([]);
  const [workspaces, setWorkspaces] = useState<AdminWorkspaceDetail[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [search, setSearch] = useState("");

  useEffect(() => {
    Promise.all([
      api.adminListUsers().catch(() => ({ users: [] as AdminUser[], total: 0 })),
      api.adminListWorkspaces().catch(() => ({ workspaces: [] as AdminWorkspaceDetail[], total: 0 })),
    ]).then(([u, w]) => {
      setUsers(u.users);
      setWorkspaces(w.workspaces);
      setLoading(false);
    }).catch(() => setLoading(false));
  }, []);

  // Build a lookup map: owner_id → workspace
  const wsMap = Object.fromEntries(workspaces.map((w) => [w.owner_id, w]));

  const filtered = users.filter(
    (u) => !search || u.email.toLowerCase().includes(search.toLowerCase()),
  );

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-7xl mx-auto space-y-6 animate-fade-up">
      {/* Header */}
      <div className="flex items-start justify-between gap-4 flex-wrap">
        <div>
          <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>
            Platform Admin
          </p>
          <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>All Users</h1>
          <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>
            {loading ? "Loading…" : `${users.length} user${users.length !== 1 ? "s" : ""} · ${workspaces.length} workspace${workspaces.length !== 1 ? "s" : ""}`}
          </p>
        </div>

        <div className="flex w-full flex-wrap items-center gap-2 sm:w-auto">
          <input
            className="rounded-xl px-3 py-2.5 text-sm flex-1 sm:flex-none sm:w-64 focus:outline-none"
            style={{ backgroundColor: "var(--bg-card)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
            placeholder="Search by email…"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
          <Link
            href="/admin/workspaces"
            className="rounded-xl px-4 py-2.5 text-sm font-semibold transition-all hover:opacity-90"
            style={{ backgroundColor: "rgba(249,115,22,0.10)", color: "var(--brand)", border: "1px solid rgba(249,115,22,0.2)" }}
          >
            Workspace view →
          </Link>
        </div>
      </div>

      {error && (
        <div
          className="rounded-xl px-4 py-3 text-sm"
          style={{ backgroundColor: "rgba(248,113,113,0.08)", border: "1px solid rgba(248,113,113,0.2)", color: "#f87171" }}
        >
          {error}
        </div>
      )}

      {/* Table */}
      <div className="rounded-2xl overflow-x-auto" style={{ border: "1px solid var(--border)" }}>
        <table className="w-full min-w-[680px] text-sm">
          <thead>
            <tr style={{ backgroundColor: "var(--bg-card-alt)", borderBottom: "1px solid var(--border)" }}>
              {["Email", "Plan", "WhatsApp", "Bots", "Signed up", "Last seen", ""].map((h) => (
                <th
                  key={h}
                  className="px-4 py-3 text-left text-xs font-semibold uppercase tracking-wider"
                  style={{ color: "var(--text-muted)" }}
                >
                  {h}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {loading ? (
              <tr>
                <td colSpan={7} className="px-4 py-8 text-center text-sm" style={{ color: "var(--text-muted)" }}>
                  Loading users…
                </td>
              </tr>
            ) : filtered.length === 0 ? (
              <tr>
                <td colSpan={7} className="px-4 py-8 text-center text-sm" style={{ color: "var(--text-muted)" }}>
                  {search ? "No users match your search." : "No users yet."}
                </td>
              </tr>
            ) : (
              filtered.map((u, i) => {
                const ps = planStyle(u.plan);
                const ws = wsMap[u.id];
                const waStatus = ws?.whatsapp_status ?? "not_connected";
                const waStyle = WA_STATUS[waStatus] ?? WA_STATUS.not_connected;
                const planLabel = PLAN_LABEL[u.plan] ?? u.plan;

                return (
                  <tr
                    key={u.id}
                    className="transition-colors"
                    style={{
                      backgroundColor: i % 2 === 0 ? "var(--bg-card)" : "var(--bg-card-alt)",
                      borderBottom: i < filtered.length - 1 ? "1px solid var(--border-soft)" : undefined,
                    }}
                  >
                    <td className="px-4 py-3 font-medium" style={{ color: "var(--text-primary)" }}>
                      {u.email}
                    </td>

                    <td className="px-4 py-3">
                      <span
                        className="rounded-full text-[11px] font-semibold px-2.5 py-0.5"
                        style={{ backgroundColor: ps.bg, color: ps.text }}
                      >
                        {planLabel}
                      </span>
                    </td>

                    <td className="px-4 py-3">
                      <span
                        className="inline-flex items-center gap-1.5 rounded-full text-[11px] font-semibold px-2.5 py-0.5"
                        style={{ backgroundColor: waStyle.bg, color: waStyle.text }}
                      >
                        <span className="w-1.5 h-1.5 rounded-full shrink-0" style={{ backgroundColor: waStyle.dot }} />
                        {waStyle.label}
                      </span>
                    </td>

                    <td className="px-4 py-3 text-xs" style={{ color: "var(--text-secondary)" }}>
                      {ws ? (
                        <span>
                          <span className="font-semibold">{ws.bot_count}</span>
                          {ws.active_bot_count > 0 && (
                            <span style={{ color: "#10b981" }}> ({ws.active_bot_count} active)</span>
                          )}
                        </span>
                      ) : "—"}
                    </td>

                    <td className="px-4 py-3 text-xs" style={{ color: "var(--text-secondary)" }}>
                      {fmtDate(u.created_at)}
                    </td>

                    <td className="px-4 py-3 text-xs" style={{ color: "var(--text-secondary)" }}>
                      {u.last_sign_in_at ? fmtDate(u.last_sign_in_at) : "—"}
                    </td>

                    <td className="px-4 py-3">
                      <Link
                        href={`/admin/users/${u.id}`}
                        className="text-xs font-semibold transition-colors"
                        style={{ color: "var(--brand)" }}
                      >
                        Manage →
                      </Link>
                    </td>
                  </tr>
                );
              })
            )}
          </tbody>
        </table>
      </div>
    </div>
  );
}
