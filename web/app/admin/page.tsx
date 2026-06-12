"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { api, type BotConfig, type DashboardStats, type AdminWorkspaceDetail } from "@/lib/api";

function StatCard({
  label,
  value,
  icon,
  href,
}: {
  label: string;
  value: number | string | undefined;
  icon: React.ReactNode;
  href?: string;
}) {
  const inner = (
    <div
      className="rounded-2xl p-5 flex items-start justify-between gap-3 transition-all hover:opacity-90"
      style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
    >
      <div>
        <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>{label}</p>
        <p className="text-3xl font-bold" style={{ color: "var(--text-primary)" }}>
          {value ?? "—"}
        </p>
      </div>
      <div
        className="w-10 h-10 rounded-xl flex items-center justify-center shrink-0"
        style={{ backgroundColor: "var(--bg-hover)" }}
      >
        {icon}
      </div>
    </div>
  );
  return href ? <Link href={href}>{inner}</Link> : inner;
}

export default function AdminOverview() {
  const [stats, setStats] = useState<DashboardStats | null>(null);
  const [bots, setBots] = useState<BotConfig[]>([]);
  const [userCount, setUserCount] = useState<number | null>(null);
  const [workspaces, setWorkspaces] = useState<AdminWorkspaceDetail[]>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    Promise.all([
      api.dashboardStats().catch(() => null),
      api.adminListBots().catch(() => [] as BotConfig[]),
      api.adminListUsers().catch(() => null),
      api.adminListWorkspaces().catch(() => null),
    ]).then(([s, b, u, w]) => {
      setStats(s);
      setBots(b);
      if (u) setUserCount(u.total);
      if (w) setWorkspaces(w.workspaces);
      setLoading(false);
    });
  }, []);

  const activeBots = bots.filter((b) => !b.disabled).length;
  const waActiveCount = workspaces.filter((w) => w.whatsapp_status === "active").length;

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-5xl mx-auto space-y-8 animate-fade-up">
      {/* Header */}
      <div className="flex items-center gap-3">
        <div
          className="w-10 h-10 rounded-xl flex items-center justify-center shrink-0"
          style={{ backgroundColor: "rgba(249,115,22,0.12)" }}
        >
          <svg className="w-5 h-5 text-orange-400" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
            <path strokeLinecap="round" strokeLinejoin="round" d="M9 12l2 2 4-4m5.618-4.016A11.955 11.955 0 0112 2.944a11.955 11.955 0 01-8.618 3.04A12.02 12.02 0 003 9c0 5.591 3.824 10.29 9 11.622 5.176-1.332 9-6.03 9-11.622 0-1.042-.133-2.052-.382-3.016z" />
          </svg>
        </div>
        <div>
          <p className="text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Platform Admin</p>
          <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Overview</h1>
        </div>
        <span
          className="ml-2 text-xs font-semibold px-2.5 py-1 rounded-full"
          style={{ backgroundColor: "rgba(249,115,22,0.12)", color: "var(--brand)" }}
        >
          Admin
        </span>
      </div>

      {/* Stats */}
      <div className="grid grid-cols-2 lg:grid-cols-4 gap-4">
        <StatCard
          label="Total Users"
          value={userCount ?? "—"}
          href="/admin/users"
          icon={
            <svg className="w-5 h-5 text-blue-400" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
              <path strokeLinecap="round" strokeLinejoin="round" d="M17 20h5v-2a3 3 0 00-5.356-1.857M17 20H7m10 0v-2c0-.656-.126-1.283-.356-1.857M7 20H2v-2a3 3 0 015.356-1.857M7 20v-2c0-.656.126-1.283.356-1.857m0 0a5.002 5.002 0 019.288 0M15 7a3 3 0 11-6 0 3 3 0 016 0z" />
            </svg>
          }
        />
        <StatCard
          label="Workspaces"
          value={workspaces.length || "—"}
          href="/admin/workspaces"
          icon={
            <svg className="w-5 h-5 text-orange-400" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
              <path strokeLinecap="round" strokeLinejoin="round" d="M19 11H5m14 0a2 2 0 012 2v6a2 2 0 01-2 2H5a2 2 0 01-2-2v-6a2 2 0 012-2m14 0V9a2 2 0 00-2-2M5 11V9a2 2 0 012-2m0 0V5a2 2 0 012-2h6a2 2 0 012 2v2M7 7h10" />
            </svg>
          }
        />
        <StatCard
          label="WA Active"
          value={waActiveCount}
          href="/admin/workspaces"
          icon={
            <svg className="w-5 h-5 text-emerald-400" fill="currentColor" viewBox="0 0 24 24">
              <path d="M17.472 14.382c-.297-.149-1.758-.867-2.03-.967-.273-.099-.471-.148-.67.15-.197.297-.767.966-.94 1.164-.173.199-.347.223-.644.075-.297-.15-1.255-.463-2.39-1.475-.883-.788-1.48-1.761-1.653-2.059-.173-.297-.018-.458.13-.606.134-.133.298-.347.446-.52.149-.174.198-.298.298-.497.099-.198.05-.371-.025-.52-.075-.149-.669-1.612-.916-2.207-.242-.579-.487-.5-.669-.51-.173-.008-.371-.01-.57-.01-.198 0-.52.074-.792.372-.272.297-1.04 1.016-1.04 2.479 0 1.462 1.065 2.875 1.213 3.074.149.198 2.096 3.2 5.077 4.487.709.306 1.262.489 1.694.625.712.227 1.36.195 1.871.118.571-.085 1.758-.719 2.006-1.413.248-.694.248-1.289.173-1.413-.074-.124-.272-.198-.57-.347m-5.421 7.403h-.004a9.87 9.87 0 01-5.031-1.378l-.361-.214-3.741.982.998-3.648-.235-.374a9.86 9.86 0 01-1.51-5.26c.001-5.45 4.436-9.884 9.888-9.884 2.64 0 5.122 1.03 6.988 2.898a9.825 9.825 0 012.893 6.994c-.003 5.45-4.437 9.884-9.885 9.884m8.413-18.297A11.815 11.815 0 0012.05 0C5.495 0 .16 5.335.157 11.892c0 2.096.547 4.142 1.588 5.945L.057 24l6.305-1.654a11.882 11.882 0 005.683 1.448h.005c6.554 0 11.89-5.335 11.893-11.893a11.821 11.821 0 00-3.48-8.413z" />
            </svg>
          }
        />
        <StatCard
          label="Conversations"
          value={stats?.conversations}
          icon={
            <svg className="w-5 h-5 text-purple-400" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
              <path strokeLinecap="round" strokeLinejoin="round" d="M8 12h.01M12 12h.01M16 12h.01M21 12c0 4.418-4.03 8-9 8a9.863 9.863 0 01-4.255-.949L3 20l1.395-3.72C3.512 15.042 3 13.574 3 12c0-4.418 4.03-8 9-8s9 3.582 9 8z" />
            </svg>
          }
        />
      </div>

      {/* Quick links */}
      <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
        <Link
          href="/admin/users"
          className="rounded-2xl p-5 flex items-center gap-4 transition-all hover:opacity-90"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
          <div className="w-12 h-12 rounded-xl flex items-center justify-center shrink-0" style={{ backgroundColor: "rgba(59,130,246,0.12)" }}>
            <svg className="w-6 h-6 text-blue-400" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
              <path strokeLinecap="round" strokeLinejoin="round" d="M17 20h5v-2a3 3 0 00-5.356-1.857M17 20H7m10 0v-2c0-.656-.126-1.283-.356-1.857M7 20H2v-2a3 3 0 015.356-1.857M7 20v-2c0-.656.126-1.283.356-1.857m0 0a5.002 5.002 0 019.288 0M15 7a3 3 0 11-6 0 3 3 0 016 0z" />
            </svg>
          </div>
          <div className="flex-1">
            <p className="font-semibold text-sm" style={{ color: "var(--text-primary)" }}>Users</p>
            <p className="text-xs mt-0.5" style={{ color: "var(--text-muted)" }}>Plans, notes, sign-in history</p>
          </div>
          <span style={{ color: "var(--brand)" }}>→</span>
        </Link>

        <Link
          href="/admin/workspaces"
          className="rounded-2xl p-5 flex items-center gap-4 transition-all hover:opacity-90"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
          <div className="w-12 h-12 rounded-xl flex items-center justify-center shrink-0" style={{ backgroundColor: "rgba(249,115,22,0.12)" }}>
            <svg className="w-6 h-6 text-orange-400" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
              <path strokeLinecap="round" strokeLinejoin="round" d="M19 11H5m14 0a2 2 0 012 2v6a2 2 0 01-2 2H5a2 2 0 01-2-2v-6a2 2 0 012-2m14 0V9a2 2 0 00-2-2M5 11V9a2 2 0 012-2m0 0V5a2 2 0 012-2h6a2 2 0 012 2v2M7 7h10" />
            </svg>
          </div>
          <div className="flex-1">
            <p className="font-semibold text-sm" style={{ color: "var(--text-primary)" }}>Workspaces</p>
            <p className="text-xs mt-0.5" style={{ color: "var(--text-muted)" }}>Channel status, bots, subscriptions</p>
          </div>
          <span style={{ color: "var(--brand)" }}>→</span>
        </Link>

        <Link
          href="/admin/bots"
          className="rounded-2xl p-5 flex items-center gap-4 transition-all hover:opacity-90"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
          <div className="w-12 h-12 rounded-xl flex items-center justify-center shrink-0" style={{ backgroundColor: "rgba(16,185,129,0.12)" }}>
            <svg className="w-6 h-6 text-emerald-400" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
              <path strokeLinecap="round" strokeLinejoin="round" d="M19 11H5m14 0a2 2 0 012 2v6a2 2 0 01-2 2H5a2 2 0 01-2-2v-6a2 2 0 012-2m14 0V9a2 2 0 00-2-2M5 11V9a2 2 0 012-2m0 0V5a2 2 0 012-2h6a2 2 0 012 2v2M7 7h10" />
            </svg>
          </div>
          <div className="flex-1">
            <p className="font-semibold text-sm" style={{ color: "var(--text-primary)" }}>All Bots</p>
            <p className="text-xs mt-0.5" style={{ color: "var(--text-muted)" }}>Every bot across all workspaces</p>
          </div>
          <span style={{ color: "var(--brand)" }}>→</span>
        </Link>
      </div>

      {/* All bots table */}
      <section>
        <div className="flex items-center justify-between mb-4">
          <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>All bots on platform</h2>
          <Link href="/admin/bots" className="text-xs font-medium" style={{ color: "var(--brand)" }}>View all →</Link>
        </div>
        <div
          className="rounded-2xl overflow-x-auto"
          style={{ border: "1px solid var(--border)" }}
        >
          {loading ? (
            <p className="p-5 text-sm" style={{ color: "var(--text-muted)" }}>Loading…</p>
          ) : bots.length === 0 ? (
            <p className="p-5 text-sm" style={{ color: "var(--text-muted)" }}>No bots yet.</p>
          ) : (
            <table className="w-full min-w-[560px] text-sm">
              <thead>
                <tr style={{ borderBottom: "1px solid var(--border)", backgroundColor: "var(--bg-card-alt)" }}>
                  {["Bot name", "Status", "Phone ID", "Actions"].map((h) => (
                    <th key={h} className="px-4 py-3 text-left text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>{h}</th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {bots.slice(0, 10).map((b, i) => (
                  <tr
                    key={b.id}
                    style={{
                      backgroundColor: i % 2 === 0 ? "var(--bg-card)" : "var(--bg-card-alt)",
                      borderBottom: i < bots.length - 1 ? "1px solid var(--border-soft)" : undefined,
                    }}
                  >
                    <td className="px-4 py-3 font-medium" style={{ color: "var(--text-primary)" }}>{b.name}</td>
                    <td className="px-4 py-3">
                      <span
                        className="rounded-full text-[11px] font-semibold px-2.5 py-0.5"
                        style={{
                          backgroundColor: b.disabled ? "rgba(100,116,139,0.12)" : "rgba(16,185,129,0.12)",
                          color: b.disabled ? "#94a3b8" : "#10b981",
                        }}
                      >
                        {b.disabled ? "Disabled" : "Active"}
                      </span>
                    </td>
                    <td className="px-4 py-3 font-mono text-xs" style={{ color: "var(--text-muted)" }}>
                      {b.phone_number_id || "—"}
                    </td>
                    <td className="px-4 py-3">
                      <Link
                        href={`/bots/${b.id}`}
                        className="text-xs font-medium transition-colors"
                        style={{ color: "var(--brand)" }}
                      >
                        Open →
                      </Link>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
      </section>
    </div>
  );
}
