"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { api, type AdminUser } from "@/lib/api";

const PLAN_COLORS: Record<string, { bg: string; text: string }> = {
  "Free Trial": { bg: "rgba(100,116,139,0.12)", text: "#94a3b8" },
  Starter:     { bg: "rgba(59,130,246,0.12)",  text: "#60a5fa" },
  Growth:      { bg: "rgba(249,115,22,0.12)",  text: "#f97316" },
  Pro:         { bg: "rgba(139,92,246,0.12)",  text: "#a78bfa" },
};

function planStyle(plan: string) {
  return PLAN_COLORS[plan] ?? { bg: "rgba(100,116,139,0.12)", text: "#94a3b8" };
}

function fmtDate(iso: string) {
  return new Date(iso).toLocaleDateString("en-IN", { day: "numeric", month: "short", year: "numeric" });
}

export default function AdminUsers() {
  const [users, setUsers] = useState<AdminUser[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [search, setSearch] = useState("");

  useEffect(() => {
    api.adminListUsers()
      .then((r) => { setUsers(r.users); setLoading(false); })
      .catch((e) => { setError(e.message); setLoading(false); });
  }, []);

  const filtered = users.filter(
    (u) => !search || u.email.toLowerCase().includes(search.toLowerCase())
  );

  return (
    <div className="p-8 max-w-6xl mx-auto space-y-6 animate-fade-up">
      {/* Header */}
      <div className="flex items-start justify-between gap-4 flex-wrap">
        <div>
          <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>Platform Admin</p>
          <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>All Users</h1>
          <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>
            {loading ? "Loading…" : `${users.length} registered user${users.length !== 1 ? "s" : ""}`}
          </p>
        </div>
        <input
          className="rounded-xl px-3 py-2.5 text-sm w-64 focus:outline-none"
          style={{ backgroundColor: "var(--bg-card)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
          placeholder="Search by email…"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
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
      <div className="rounded-2xl overflow-hidden" style={{ border: "1px solid var(--border)" }}>
        <table className="w-full text-sm">
          <thead>
            <tr style={{ backgroundColor: "var(--bg-card-alt)", borderBottom: "1px solid var(--border)" }}>
              {["Email", "Plan", "Signed up", "Last seen", "Notes", "Actions"].map((h) => (
                <th key={h} className="px-4 py-3 text-left text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>
                  {h}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {loading ? (
              <tr>
                <td colSpan={6} className="px-4 py-8 text-center text-sm" style={{ color: "var(--text-muted)" }}>
                  Loading users…
                </td>
              </tr>
            ) : filtered.length === 0 ? (
              <tr>
                <td colSpan={6} className="px-4 py-8 text-center text-sm" style={{ color: "var(--text-muted)" }}>
                  {search ? "No users match your search." : "No users yet."}
                </td>
              </tr>
            ) : (
              filtered.map((u, i) => {
                const ps = planStyle(u.plan);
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
                        {u.plan}
                      </span>
                    </td>
                    <td className="px-4 py-3 text-xs" style={{ color: "var(--text-secondary)" }}>
                      {fmtDate(u.created_at)}
                    </td>
                    <td className="px-4 py-3 text-xs" style={{ color: "var(--text-secondary)" }}>
                      {u.last_sign_in_at ? fmtDate(u.last_sign_in_at) : "—"}
                    </td>
                    <td className="px-4 py-3 text-xs max-w-[160px] truncate" style={{ color: "var(--text-muted)" }}>
                      {u.notes || "—"}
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
