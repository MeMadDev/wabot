"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { api, type BotConfig } from "@/lib/api";

export default function AdminBots() {
  const [bots, setBots] = useState<BotConfig[]>([]);
  const [loading, setLoading] = useState(true);
  const [search, setSearch] = useState("");

  useEffect(() => {
    api.adminListBots()
      .then((b) => { setBots(b); setLoading(false); })
      .catch(() => setLoading(false));
  }, []);

  const filtered = bots.filter(
    (b) =>
      !search ||
      b.name.toLowerCase().includes(search.toLowerCase()) ||
      (b.phone_number_id ?? "").includes(search)
  );

  const active = bots.filter((b) => !b.disabled).length;

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-6xl mx-auto space-y-6 animate-fade-up">
      {/* Header */}
      <div className="flex items-start justify-between gap-4 flex-wrap">
        <div>
          <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>Platform Admin</p>
          <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>All Bots</h1>
          <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>
            {loading ? "Loading…" : `${bots.length} total · ${active} active`}
          </p>
        </div>
        <input
          className="rounded-xl px-3 py-2.5 text-sm w-full sm:w-64 focus:outline-none"
          style={{ backgroundColor: "var(--bg-card)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
          placeholder="Search by name or phone ID…"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
      </div>

      {/* Table */}
      <div className="rounded-2xl overflow-x-auto" style={{ border: "1px solid var(--border)" }}>
        <table className="w-full min-w-[560px] text-sm">
          <thead>
            <tr style={{ backgroundColor: "var(--bg-card-alt)", borderBottom: "1px solid var(--border)" }}>
              {["Bot name", "Status", "Phone number ID", "Connected", "Actions"].map((h) => (
                <th key={h} className="px-4 py-3 text-left text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>
                  {h}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {loading ? (
              <tr><td colSpan={5} className="px-4 py-8 text-center text-sm" style={{ color: "var(--text-muted)" }}>Loading…</td></tr>
            ) : filtered.length === 0 ? (
              <tr><td colSpan={5} className="px-4 py-8 text-center text-sm" style={{ color: "var(--text-muted)" }}>{search ? "No bots match." : "No bots yet."}</td></tr>
            ) : (
              filtered.map((b, i) => (
                <tr
                  key={b.id}
                  style={{
                    backgroundColor: i % 2 === 0 ? "var(--bg-card)" : "var(--bg-card-alt)",
                    borderBottom: i < filtered.length - 1 ? "1px solid var(--border-soft)" : undefined,
                  }}
                >
                  <td className="px-4 py-3">
                    <p className="font-medium" style={{ color: "var(--text-primary)" }}>{b.name}</p>
                    <p className="text-xs font-mono mt-0.5" style={{ color: "var(--text-muted)" }}>{b.id}</p>
                  </td>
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
                  <td className="px-4 py-3 font-mono text-xs" style={{ color: "var(--text-secondary)" }}>
                    {b.phone_number_id || "—"}
                  </td>
                  <td className="px-4 py-3">
                    <span
                      className="rounded-full text-[11px] font-semibold px-2.5 py-0.5"
                      style={{
                        backgroundColor: b.whatsapp_connected ? "rgba(16,185,129,0.12)" : "rgba(100,116,139,0.12)",
                        color: b.whatsapp_connected ? "#10b981" : "#94a3b8",
                      }}
                    >
                      {b.whatsapp_connected ? "Token set" : "No token"}
                    </span>
                  </td>
                  <td className="px-4 py-3">
                    <Link
                      href={`/bots/${b.id}`}
                      className="text-xs font-semibold transition-colors"
                      style={{ color: "var(--brand)" }}
                    >
                      Open →
                    </Link>
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>
    </div>
  );
}
