"use client";

import { useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { api, type BotConfig, type AdminWorkspaceDetail } from "@/lib/api";

const selectStyle = { backgroundColor: "var(--bg-card)", color: "var(--text-secondary)", border: "1px solid var(--border)" };

function StatusBadge({ disabled }: { disabled?: boolean }) {
  return (
    <span
      className="rounded-full text-[11px] font-semibold px-2.5 py-0.5 whitespace-nowrap"
      style={{ backgroundColor: disabled ? "rgba(100,116,139,0.12)" : "rgba(16,185,129,0.12)", color: disabled ? "#94a3b8" : "#10b981" }}
    >
      {disabled ? "Disabled" : "Active"}
    </span>
  );
}
function ConnBadge({ connected }: { connected?: boolean }) {
  return (
    <span
      className="rounded-full text-[11px] font-semibold px-2.5 py-0.5 whitespace-nowrap"
      style={{ backgroundColor: connected ? "rgba(16,185,129,0.12)" : "rgba(100,116,139,0.12)", color: connected ? "#10b981" : "#94a3b8" }}
    >
      {connected ? "Token set" : "No token"}
    </span>
  );
}

export default function AdminBots() {
  const [bots, setBots] = useState<BotConfig[]>([]);
  const [workspaces, setWorkspaces] = useState<AdminWorkspaceDetail[]>([]);
  const [loading, setLoading] = useState(true);
  const [search, setSearch] = useState("");
  const [statusFilter, setStatusFilter] = useState("all");
  const [sort, setSort] = useState<"name" | "active" | "connected">("name");
  const [cleaning, setCleaning] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);

  const load = () =>
    Promise.all([
      api.adminListBots().catch(() => [] as BotConfig[]),
      api.adminListWorkspaces().catch(() => ({ workspaces: [] as AdminWorkspaceDetail[], total: 0 })),
    ]).then(([b, w]) => {
      setBots(b);
      setWorkspaces(w.workspaces);
      setLoading(false);
    }).catch(() => setLoading(false));

  useEffect(() => {
    load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  async function cleanupOrphans() {
    if (!confirm(
      `Delete ${orphanCount} orphan workspace${orphanCount !== 1 ? "s" : ""} ` +
      "whose owner account no longer exists? This cascade-removes their bots and all content.",
    )) return;
    setCleaning(true);
    setNotice(null);
    try {
      const res = await api.adminCleanupOrphanWorkspaces();
      setNotice(
        res.workspaces === 0
          ? "No orphan workspaces found."
          : `Removed ${res.workspaces} orphan workspace${res.workspaces !== 1 ? "s" : ""}` +
            (res.bots.length ? ` and ${res.bots.length} bot${res.bots.length !== 1 ? "s" : ""}.` : "."),
      );
      await load();
    } catch (e) {
      setNotice(e instanceof Error ? e.message : "Cleanup failed.");
    } finally {
      setCleaning(false);
    }
  }

  // workspace_id → owner email
  const ownerMap = useMemo(
    () => Object.fromEntries(workspaces.map((w) => [w.id, w.owner_email])),
    [workspaces],
  );
  const ownerFor = (b: BotConfig) => (b.workspace_id ? ownerMap[b.workspace_id] : undefined);

  const rows = useMemo(() => {
    const q = search.trim().toLowerCase();
    return bots
      .filter((b) =>
        !q ||
        b.name.toLowerCase().includes(q) ||
        (b.phone_number_id ?? "").includes(search) ||
        (ownerFor(b) ?? "").toLowerCase().includes(q),
      )
      .filter((b) =>
        statusFilter === "all" ||
        (statusFilter === "active" && !b.disabled) ||
        (statusFilter === "disabled" && b.disabled) ||
        (statusFilter === "connected" && b.whatsapp_connected),
      )
      .sort((a, b) => {
        if (sort === "active") return (a.disabled ? 1 : 0) - (b.disabled ? 1 : 0) || a.name.localeCompare(b.name);
        if (sort === "connected") return (b.whatsapp_connected ? 1 : 0) - (a.whatsapp_connected ? 1 : 0) || a.name.localeCompare(b.name);
        return a.name.localeCompare(b.name);
      });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [bots, ownerMap, search, statusFilter, sort]);

  const active = bots.filter((b) => !b.disabled).length;
  const connected = bots.filter((b) => b.whatsapp_connected).length;
  // Orphans: bots whose workspace owner can't be resolved (owner deleted from auth).
  const orphanCount = bots.filter((b) => !ownerFor(b)).length;

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-7xl mx-auto space-y-6 animate-fade-up">
      {/* Header */}
      <div className="flex items-start justify-between gap-4 flex-wrap">
        <div>
          <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Bots</h1>
          <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>
            {loading ? "Loading…" : `${bots.length} total · ${active} active · ${connected} WhatsApp-connected`}
          </p>
        </div>
        {!loading && orphanCount > 0 && (
          <button
            onClick={cleanupOrphans}
            disabled={cleaning}
            className="text-xs font-semibold rounded-lg px-3 py-2 transition-all disabled:opacity-60"
            style={{ backgroundColor: "rgba(248,113,113,0.10)", color: "#f87171", border: "1px solid rgba(248,113,113,0.2)" }}
          >
            {cleaning ? "Cleaning…" : `Clean up ${orphanCount} orphan${orphanCount !== 1 ? "s" : ""}`}
          </button>
        )}
      </div>

      {notice && (
        <div
          className="rounded-xl px-4 py-3 text-sm"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)", color: "var(--text-secondary)" }}
        >
          {notice}
        </div>
      )}

      {/* Filters */}
      <div className="flex flex-wrap items-center gap-2">
        <input
          className="rounded-xl px-3 py-2.5 text-sm flex-1 min-w-[160px] sm:flex-none sm:w-72 focus:outline-none"
          style={{ backgroundColor: "var(--bg-card)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
          placeholder="Search by name, owner or phone ID…"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
        <select value={statusFilter} onChange={(e) => setStatusFilter(e.target.value)} className="rounded-xl px-3 py-2.5 text-sm focus:outline-none" style={selectStyle}>
          <option value="all">All bots</option>
          <option value="active">Active</option>
          <option value="disabled">Disabled</option>
          <option value="connected">WhatsApp-connected</option>
        </select>
        <select value={sort} onChange={(e) => setSort(e.target.value as typeof sort)} className="rounded-xl px-3 py-2.5 text-sm focus:outline-none sm:ml-auto" style={selectStyle}>
          <option value="name">Name A–Z</option>
          <option value="active">Active first</option>
          <option value="connected">Connected first</option>
        </select>
      </div>

      {/* Desktop table */}
      <div className="hidden lg:block rounded-2xl overflow-hidden" style={{ border: "1px solid var(--border)" }}>
        <table className="w-full text-sm">
          <thead>
            <tr style={{ backgroundColor: "var(--bg-card-alt)", borderBottom: "1px solid var(--border)" }}>
              {["Bot", "Owner", "Status", "Phone number ID", "Connected", ""].map((h) => (
                <th key={h} className="px-4 py-3 text-left text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>{h}</th>
              ))}
            </tr>
          </thead>
          <tbody>
            {loading ? (
              [...Array(5)].map((_, i) => (
                <tr key={i} style={{ borderBottom: "1px solid var(--border-soft)" }}>
                  <td colSpan={6} className="px-4 py-3"><div className="h-5 rounded animate-pulse" style={{ backgroundColor: "var(--bg-hover)" }} /></td>
                </tr>
              ))
            ) : rows.length === 0 ? (
              <tr><td colSpan={6} className="px-4 py-8 text-center text-sm" style={{ color: "var(--text-muted)" }}>{search || statusFilter !== "all" ? "No bots match your filters." : "No bots yet."}</td></tr>
            ) : (
              rows.map((b, i) => (
                <tr key={b.id} style={{ backgroundColor: i % 2 === 0 ? "var(--bg-card)" : "var(--bg-card-alt)", borderBottom: i < rows.length - 1 ? "1px solid var(--border-soft)" : undefined }}>
                  <td className="px-4 py-3">
                    <p className="font-medium" style={{ color: "var(--text-primary)" }}>{b.name}</p>
                    <p className="text-xs font-mono mt-0.5" style={{ color: "var(--text-muted)" }}>{b.id}</p>
                  </td>
                  <td className="px-4 py-3 text-xs" style={{ color: "var(--text-secondary)" }}>{ownerFor(b) ?? "—"}</td>
                  <td className="px-4 py-3"><StatusBadge disabled={b.disabled} /></td>
                  <td className="px-4 py-3 font-mono text-xs" style={{ color: "var(--text-secondary)" }}>{b.phone_number_id || "—"}</td>
                  <td className="px-4 py-3"><ConnBadge connected={b.whatsapp_connected} /></td>
                  <td className="px-4 py-3"><Link href={`/bots/${b.id}`} className="text-xs font-semibold" style={{ color: "var(--brand)" }}>Open →</Link></td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>

      {/* Mobile cards */}
      <div className="space-y-3 lg:hidden">
        {loading ? (
          [...Array(4)].map((_, i) => (
            <div key={i} className="h-24 rounded-2xl animate-pulse" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }} />
          ))
        ) : rows.length === 0 ? (
          <p className="rounded-2xl px-4 py-8 text-center text-sm" style={{ color: "var(--text-muted)", backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
            {search || statusFilter !== "all" ? "No bots match your filters." : "No bots yet."}
          </p>
        ) : (
          rows.map((b) => (
            <Link key={b.id} href={`/bots/${b.id}`} className="block rounded-2xl p-4 transition-all hover:opacity-90" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
              <div className="flex items-start justify-between gap-2">
                <div className="min-w-0">
                  <p className="truncate font-medium" style={{ color: "var(--text-primary)" }}>{b.name}</p>
                  <p className="truncate text-xs mt-0.5" style={{ color: "var(--text-muted)" }}>{ownerFor(b) ?? b.id}</p>
                </div>
                <span className="shrink-0 text-sm" style={{ color: "var(--brand)" }}>→</span>
              </div>
              <div className="mt-3 flex flex-wrap items-center gap-2">
                <StatusBadge disabled={b.disabled} />
                <ConnBadge connected={b.whatsapp_connected} />
                {b.phone_number_id && (
                  <span className="rounded-full px-2.5 py-0.5 text-[11px] font-mono" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)" }}>
                    {b.phone_number_id}
                  </span>
                )}
              </div>
            </Link>
          ))
        )}
      </div>
    </div>
  );
}
