"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { api, type AdminWorkspaceDetail } from "@/lib/api";

// ── Plan styling ──────────────────────────────────────────────────────────────

const PLAN_COLORS: Record<string, { bg: string; text: string }> = {
  free_trial: { bg: "rgba(100,116,139,0.12)", text: "#94a3b8" },
  starter:    { bg: "rgba(59,130,246,0.12)",  text: "#60a5fa" },
  growth:     { bg: "rgba(84, 72, 217,0.12)",  text: "#5448d9" },
  pro:        { bg: "rgba(139,92,246,0.12)",  text: "#a78bfa" },
};
const PLAN_LABELS: Record<string, string> = {
  free_trial: "Free Trial",
  starter: "Starter",
  growth: "Growth",
  pro: "Pro",
};

function planStyle(plan: string) {
  return PLAN_COLORS[plan] ?? { bg: "rgba(100,116,139,0.12)", text: "#94a3b8" };
}

// ── Channel status pill ───────────────────────────────────────────────────────

function ChannelPill({
  label,
  status,
}: {
  label: string;
  status: "active" | "inactive" | "not_connected" | "coming_soon" | "premium" | string;
}) {
  const styles: Record<string, { bg: string; dot: string; text: string; label: string }> = {
    active:        { bg: "rgba(16,185,129,0.12)",   dot: "#10b981", text: "#10b981", label: "Active" },
    draft:         { bg: "rgba(234,179,8,0.12)",    dot: "#eab308", text: "#eab308", label: "Draft" },
    inactive:      { bg: "rgba(234,179,8,0.12)",    dot: "#eab308", text: "#eab308", label: "Inactive" },
    not_connected: { bg: "rgba(100,116,139,0.10)",  dot: "#64748b", text: "#64748b", label: "Not connected" },
    coming_soon:   { bg: "rgba(59,130,246,0.10)",   dot: "#3b82f6", text: "#60a5fa", label: "Coming soon" },
    premium:       { bg: "rgba(84, 72, 217,0.10)",   dot: "#5448d9", text: "#5448d9", label: "Premium" },
  };
  const s = styles[status] ?? styles.not_connected;
  return (
    <div
      className="flex items-center gap-2 rounded-xl px-3 py-2"
      style={{ backgroundColor: s.bg }}
    >
      <div className="w-1.5 h-1.5 rounded-full shrink-0" style={{ backgroundColor: s.dot }} />
      <div className="min-w-0">
        <p className="text-[10px] font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>
          {label}
        </p>
        <p className="text-xs font-semibold" style={{ color: s.text }}>{s.label}</p>
      </div>
    </div>
  );
}

// ── Main page ─────────────────────────────────────────────────────────────────

function fmtDate(iso: string) {
  return new Date(iso).toLocaleDateString("en-IN", { day: "numeric", month: "short", year: "numeric" });
}

export default function AdminWorkspaces() {
  const [workspaces, setWorkspaces] = useState<AdminWorkspaceDetail[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [search, setSearch] = useState("");
  const [planFilter, setPlanFilter] = useState("all");
  const [waFilter, setWaFilter] = useState("all");

  useEffect(() => {
    api
      .adminListWorkspaces()
      .then((r) => {
        setWorkspaces(r.workspaces);
        setTotal(r.total);
        setLoading(false);
      })
      .catch((e) => {
        setError(e.message);
        setLoading(false);
      });
  }, []);

  const filtered = workspaces.filter((w) => {
    if (search && !w.owner_email.toLowerCase().includes(search.toLowerCase())) return false;
    if (planFilter !== "all" && w.plan !== planFilter) return false;
    if (waFilter !== "all" && w.whatsapp_status !== waFilter) return false;
    return true;
  });

  // Summary counts
  const waActive = workspaces.filter((w) => w.whatsapp_status === "active").length;
  const waConnected = workspaces.filter((w) => w.whatsapp_status !== "not_connected").length;

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-7xl mx-auto space-y-6 animate-fade-up">
      {/* Header */}
      <div className="flex items-start justify-between gap-4 flex-wrap">
        <div>
          <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>
            Workspaces
          </h1>
          <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>
            {loading
              ? "Loading…"
              : `${total} workspace${total !== 1 ? "s" : ""} · ${waActive} WhatsApp active · ${waConnected} connected`}
          </p>
        </div>

        {/* Filters */}
        <div className="flex w-full items-center gap-2 flex-wrap sm:w-auto">
          <input
            className="rounded-xl px-3 py-2.5 text-sm flex-1 min-w-[160px] sm:flex-none sm:w-52 focus:outline-none"
            style={{ backgroundColor: "var(--bg-card)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
            placeholder="Search by email…"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
          <select
            value={planFilter}
            onChange={(e) => setPlanFilter(e.target.value)}
            className="rounded-xl px-3 py-2.5 text-sm focus:outline-none"
            style={{ backgroundColor: "var(--bg-card)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
          >
            <option value="all">All plans</option>
            <option value="free_trial">Free Trial</option>
            <option value="starter">Starter</option>
            <option value="growth">Growth</option>
            <option value="pro">Pro</option>
          </select>
          <select
            value={waFilter}
            onChange={(e) => setWaFilter(e.target.value)}
            className="rounded-xl px-3 py-2.5 text-sm focus:outline-none"
            style={{ backgroundColor: "var(--bg-card)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
          >
            <option value="all">All WhatsApp</option>
            <option value="active">Active</option>
            <option value="inactive">Inactive</option>
            <option value="not_connected">Not connected</option>
          </select>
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

      {/* Workspace cards */}
      {loading ? (
        <p className="text-sm py-8 text-center" style={{ color: "var(--text-muted)" }}>Loading workspaces…</p>
      ) : filtered.length === 0 ? (
        <p className="text-sm py-8 text-center" style={{ color: "var(--text-muted)" }}>
          No workspaces match your filters.
        </p>
      ) : (
        <div className="space-y-4">
          {filtered.map((ws) => {
            const pc = planStyle(ws.plan);
            return (
              <div
                key={ws.id}
                className="rounded-2xl p-5"
                style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
              >
                {/* Top row: owner + plan + date + action */}
                <div className="flex items-start justify-between gap-4 flex-wrap">
                  <div className="flex items-center gap-3 min-w-0">
                    <div
                      className="w-9 h-9 rounded-full flex items-center justify-center text-white font-bold text-sm shrink-0"
                      style={{ backgroundColor: "var(--brand)" }}
                    >
                      {ws.owner_email[0].toUpperCase()}
                    </div>
                    <div className="min-w-0">
                      <p className="text-sm font-semibold truncate" style={{ color: "var(--text-primary)" }}>
                        {ws.owner_email}
                      </p>
                      <p className="text-xs font-mono mt-0.5 truncate" style={{ color: "var(--text-muted)" }}>
                        {ws.name || "Unnamed workspace"}
                      </p>
                    </div>
                  </div>

                  <div className="flex items-center gap-3 shrink-0">
                    <span
                      className="text-xs font-semibold px-2.5 py-0.5 rounded-full"
                      style={{ backgroundColor: pc.bg, color: pc.text }}
                    >
                      {PLAN_LABELS[ws.plan] ?? ws.plan}
                    </span>
                    <span className="text-xs" style={{ color: "var(--text-muted)" }}>
                      Since {fmtDate(ws.created_at)}
                    </span>
                    <Link
                      href={`/admin/users/${ws.owner_id}`}
                      className="text-xs font-semibold rounded-lg px-3 py-1.5 transition-all"
                      style={{ backgroundColor: "rgba(84, 72, 217,0.10)", color: "var(--brand)" }}
                    >
                      Manage →
                    </Link>
                  </div>
                </div>

                {/* Channel grid */}
                <div className="mt-4 grid grid-cols-2 sm:grid-cols-4 gap-2">
                  <ChannelPill label="WhatsApp" status={ws.whatsapp_status} />
                  <ChannelPill label="Website" status={ws.website_status} />
                  <ChannelPill label="Instagram" status={ws.instagram_status} />
                  <ChannelPill label="Marketing" status={ws.marketing_status} />
                </div>

                {/* Bots row */}
                <div className="mt-4 flex items-center justify-between">
                  <div className="flex items-center gap-4 text-xs" style={{ color: "var(--text-muted)" }}>
                    <span>
                      <span className="font-semibold" style={{ color: "var(--text-secondary)" }}>{ws.bot_count}</span>{" "}
                      bot{ws.bot_count !== 1 ? "s" : ""}
                    </span>
                    <span>
                      <span className="font-semibold" style={{ color: "#10b981" }}>{ws.active_bot_count}</span>{" "}
                      active
                    </span>
                  </div>

                  {/* Bot chips */}
                  {ws.bots.length > 0 && (
                    <div className="flex flex-wrap gap-1.5 justify-end">
                      {ws.bots.slice(0, 4).map((b) => (
                        <Link
                          key={b.id}
                          href={`/bots/${b.id}`}
                          className="inline-flex items-center gap-1.5 rounded-lg px-2.5 py-1 text-xs font-medium transition-all hover:opacity-80"
                          style={{
                            backgroundColor: b.disabled ? "rgba(100,116,139,0.10)" : "rgba(16,185,129,0.10)",
                            color: b.disabled ? "#94a3b8" : "#10b981",
                            border: `1px solid ${b.disabled ? "rgba(100,116,139,0.15)" : "rgba(16,185,129,0.15)"}`,
                          }}
                        >
                          <span
                            className="w-1.5 h-1.5 rounded-full shrink-0"
                            style={{ backgroundColor: b.disabled ? "#64748b" : "#10b981" }}
                          />
                          {b.name}
                          {b.phone_number_id && (
                            <span style={{ color: "var(--text-muted)" }}>· WA</span>
                          )}
                        </Link>
                      ))}
                      {ws.bots.length > 4 && (
                        <span className="text-xs px-2 py-1 rounded-lg" style={{ color: "var(--text-muted)", backgroundColor: "var(--bg-hover)" }}>
                          +{ws.bots.length - 4} more
                        </span>
                      )}
                    </div>
                  )}
                </div>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}
