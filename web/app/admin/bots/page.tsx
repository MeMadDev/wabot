"use client";

import { Fragment, useCallback, useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { api, isWhatsAppConnected, type BotConfig, type AdminWorkspaceDetail } from "@/lib/api";
import { ADMIN_PAUSED_LABEL, botReplies, botStateChips, modeChip, OWNER_OFF_LABEL, shopName, UNNAMED_SHOP } from "@/lib/adminStatus";
import { businessHref, matchBusiness, refreshAdminBusinesses } from "@/lib/adminSearch";
import { botNumber } from "@/lib/botMode";
import { PET_VERTICAL } from "@/lib/vertical";
import StatusBadge from "@/components/StatusBadge";
import { StatusLine } from "@/components/admin/adminUi";
import { canPause, PauseButton, PauseConfirm, usePauseBot } from "@/components/admin/PauseBot";

// Every bot on the platform with its mode, owner and state (ADMIN_UX_AUDIT §3.5). A bot is
// managed from its business page: /bots/{id} is scoped to the admin's own workspace.

const field = { backgroundColor: "var(--bg-card)", color: "var(--text-primary)", border: "1px solid var(--border)" };

type StatusFilter = "all" | "replying" | "paused" | "owner_off" | "connected" | "no_number";
type ModeFilter = "all" | "products" | "pets";

function TokenBadge({ connected }: { connected?: boolean }) {
  return <StatusBadge tone={connected ? "success" : "muted"}>{connected ? "Token set" : "No token"}</StatusBadge>;
}

function Owner({ ws }: { ws?: AdminWorkspaceDetail }) {
  if (!ws?.owner_email) return <span className="text-xs" style={{ color: "var(--text-muted)" }}>No owner</span>;
  return (
    <Link href={businessHref(ws.owner_id)} className="block min-w-0 hover:underline" title={ws.name || ws.owner_email}>
      <span className="block truncate text-sm font-medium" style={{ color: "var(--text-primary)" }}>
        {shopName(ws, "") || <span className="italic" style={{ color: "var(--text-muted)" }}>{UNNAMED_SHOP}</span>}
      </span>
      <span className="block text-xs break-all" style={{ color: "var(--text-muted)" }}>{ws.owner_email}</span>
    </Link>
  );
}

export default function AdminBots() {
  const [bots, setBots] = useState<BotConfig[]>([]);
  const [workspaces, setWorkspaces] = useState<AdminWorkspaceDetail[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState(false);
  const [search, setSearch] = useState("");
  const [statusFilter, setStatusFilter] = useState<StatusFilter>("all");
  const [modeFilter, setModeFilter] = useState<ModeFilter>("all");
  const [sort, setSort] = useState<"name" | "active" | "connected">("name");
  const [cleaning, setCleaning] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);

  const load = useCallback(() => {
    setError(false);
    return Promise.all([api.adminListBots(), api.adminListWorkspaces()])
      .then(([b, w]) => {
        setBots(b);
        setWorkspaces(w.workspaces);
      })
      .catch(() => setError(true))
      .finally(() => setLoading(false));
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const pause = usePauseBot(() => load());

  const wsById = useMemo(() => new Map(workspaces.map((w) => [w.id, w])), [workspaces]);
  const wsFor = (b: BotConfig) => (b.workspace_id ? wsById.get(b.workspace_id) : undefined);

  const rows = useMemo(() => {
    const q = search.trim();
    return bots
      .map((b) => {
        const ws = b.workspace_id ? wsById.get(b.workspace_id) : undefined;
        return { b, ws, states: botStateChips(b, ws?.whatsapp_live), mode: modeChip(b.vertical) };
      })
      .filter(({ b, ws }) =>
        matchBusiness(q, {
          email: ws?.owner_email,
          workspaceName: ws?.name,
          botNames: [b.name],
          numbers: b.whatsapp_number ? [b.whatsapp_number] : [],
        }) || (!!q && (b.phone_number_id ?? "").includes(q)),
      )
      .filter(({ b }) =>
        statusFilter === "all" ||
        (statusFilter === "replying" && botReplies(b)) ||
        (statusFilter === "paused" && !!b.admin_paused) ||
        (statusFilter === "owner_off" && !!b.disabled) ||
        (statusFilter === "connected" && isWhatsAppConnected(b)) ||
        (statusFilter === "no_number" && !isWhatsAppConnected(b)),
      )
      .filter(({ b }) => modeFilter === "all" || (b.vertical === PET_VERTICAL ? "pets" : "products") === modeFilter)
      .sort(({ b: a }, { b }) => {
        if (sort === "active") return (botReplies(a) ? 0 : 1) - (botReplies(b) ? 0 : 1) || a.name.localeCompare(b.name);
        if (sort === "connected") return (b.whatsapp_connected ? 1 : 0) - (a.whatsapp_connected ? 1 : 0) || a.name.localeCompare(b.name);
        return a.name.localeCompare(b.name);
      });
  }, [bots, wsById, search, statusFilter, modeFilter, sort]);

  const paused = bots.filter((b) => b.admin_paused).length;
  const ownerOff = bots.filter((b) => b.disabled).length;
  const connected = bots.filter(isWhatsAppConnected).length;
  // Orphans: bots whose workspace owner can't be resolved (owner deleted from auth).
  const orphanCount = bots.filter((b) => !wsFor(b)?.owner_email).length;
  const filtering = !!search.trim() || statusFilter !== "all" || modeFilter !== "all";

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
      refreshAdminBusinesses();
      await load();
    } catch (e) {
      setNotice(e instanceof Error ? e.message : "Cleanup failed.");
    } finally {
      setCleaning(false);
    }
  }

  const clearFilters = () => { setSearch(""); setStatusFilter("all"); setModeFilter("all"); };
  const emptyText = filtering ? (
    <>
      No bots match.{" "}
      <button type="button" className="font-semibold underline" style={{ color: "var(--brand)" }} onClick={clearFilters}>Clear filters</button>
    </>
  ) : (
    "No bots yet. A bot is made when an owner sets up WhatsApp."
  );

  return (
    <div className="mx-auto max-w-7xl space-y-6 p-4 sm:p-6 lg:p-8 animate-fade-up">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Bots</h1>
          <p className="mt-1 text-sm" style={{ color: "var(--text-muted)" }}>
            {loading ? "Loading…" : `${bots.length} total · ${connected} with a WhatsApp number · ${paused} paused by SmartSeller · ${ownerOff} off by the owner`}
          </p>
        </div>
        {!loading && orphanCount > 0 && (
          <button
            onClick={cleanupOrphans}
            disabled={cleaning}
            className="min-h-11 rounded-lg px-3 text-xs font-semibold transition-all disabled:opacity-60 sm:min-h-9"
            style={{ backgroundColor: "var(--danger-soft)", color: "var(--danger)", border: "1px solid var(--danger-border)" }}
          >
            {cleaning ? "Cleaning…" : `Clean up ${orphanCount} orphan${orphanCount !== 1 ? "s" : ""}`}
          </button>
        )}
      </div>

      {notice && (
        <p role="status" className="rounded-xl px-4 py-3 text-sm" style={{ ...field, color: "var(--text-secondary)" }}>{notice}</p>
      )}

      <StatusLine msg={pause.msg} />

      {error && (
        <div className="flex flex-col gap-2 rounded-xl px-4 py-3 sm:flex-row sm:items-center" style={{ backgroundColor: "var(--danger-soft)", border: "1px solid var(--danger-border)" }}>
          <p className="flex-1 text-sm" style={{ color: "var(--text-primary)" }}>Couldn&apos;t load bots.</p>
          <button type="button" onClick={() => { setLoading(true); load(); }} className="min-h-11 rounded-lg px-3 text-xs font-semibold sm:min-h-8" style={field}>
            Try again
          </button>
        </div>
      )}

      <div className="flex flex-wrap items-center gap-2">
        <input
          type="search"
          aria-label="Search bot, business, email or number"
          className="min-h-11 w-full rounded-xl px-3 text-sm focus:outline-none sm:w-80"
          style={field}
          placeholder="Search bot, business, email or number"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
        <select aria-label="Mode" value={modeFilter} onChange={(e) => setModeFilter(e.target.value as ModeFilter)} className="min-h-11 min-w-0 flex-1 basis-0 rounded-xl px-2 text-sm focus:outline-none sm:flex-none" style={field}>
          <option value="all">All modes</option>
          <option value="products">Products</option>
          <option value="pets">Pets</option>
        </select>
        <select aria-label="State" value={statusFilter} onChange={(e) => setStatusFilter(e.target.value as StatusFilter)} className="min-h-11 min-w-0 flex-1 basis-0 rounded-xl px-2 text-sm focus:outline-none sm:flex-none" style={field}>
          <option value="all">Any state</option>
          <option value="replying">Number connected, on</option>
          <option value="paused">{ADMIN_PAUSED_LABEL}</option>
          <option value="owner_off">{OWNER_OFF_LABEL}</option>
          <option value="connected">Has a number</option>
          <option value="no_number">No number</option>
        </select>
        <select aria-label="Sort" value={sort} onChange={(e) => setSort(e.target.value as typeof sort)} className="min-h-11 min-w-0 flex-1 basis-0 rounded-xl px-2 text-sm focus:outline-none sm:ml-auto sm:flex-none" style={field}>
          <option value="name">Name A–Z</option>
          <option value="active">Replying first</option>
          <option value="connected">Token set first</option>
        </select>
      </div>

      {/* Desktop table */}
      <div className="hidden overflow-hidden rounded-2xl lg:block" style={{ border: "1px solid var(--border)" }}>
        <table className="w-full table-fixed text-sm">
          <colgroup>
            <col className="w-[20%]" />
            <col className="w-[9%]" />
            <col className="w-[23%]" />
            <col className="w-[16%]" />
            <col className="w-[14%]" />
            <col className="w-[18%]" />
          </colgroup>
          <thead>
            <tr style={{ backgroundColor: "var(--bg-card-alt)", borderBottom: "1px solid var(--border)" }}>
              {["Bot", "Mode", "Owner", "State", "WhatsApp number", ""].map((h, i) => (
                <th key={i} className="px-4 py-3 text-left text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>{h}</th>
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
              <tr><td colSpan={6} className="px-4 py-8 text-center text-sm" style={{ color: "var(--text-muted)" }}>{emptyText}</td></tr>
            ) : (
              rows.map(({ b, ws, states, mode }, i) => (
                <Fragment key={b.id ?? `${b.name}-${i}`}>
                <tr style={{ backgroundColor: i % 2 === 0 ? "var(--bg-card)" : "var(--bg-card-alt)", borderBottom: i < rows.length - 1 ? "1px solid var(--border-soft)" : undefined }}>
                  <td className="px-4 py-3">
                    <p className="truncate font-medium" title={b.name} style={{ color: "var(--text-primary)" }}>{b.name}</p>
                    <p className="mt-0.5 truncate text-xs font-mono" title={b.id} style={{ color: "var(--text-muted)" }}>{b.id}</p>
                  </td>
                  <td className="px-4 py-3"><StatusBadge tone={mode.tone}>{mode.label}</StatusBadge></td>
                  <td className="px-4 py-3"><Owner ws={ws} /></td>
                  <td className="px-4 py-3">
                    <div className="flex flex-wrap gap-1.5">
                      {states.map((c) => <StatusBadge key={c.label} tone={c.tone}>{c.label}</StatusBadge>)}
                      <TokenBadge connected={b.whatsapp_connected} />
                    </div>
                  </td>
                  <td className="px-4 py-3">
                    <p className="text-xs" style={{ color: "var(--text-secondary)" }}>{botNumber(b) || "—"}</p>
                    {b.phone_number_id && (
                      <p className="mt-0.5 truncate text-[11px] font-mono" title={`Phone number ID ${b.phone_number_id}`} style={{ color: "var(--text-muted)" }}>ID {b.phone_number_id}</p>
                    )}
                  </td>
                  <td className="px-4 py-3">
                    <div className="flex items-center justify-end gap-3">
                      <PauseButton bot={b} flow={pause} />
                      {ws?.owner_email && (
                        <Link href={businessHref(ws.owner_id, "whatsapp")} className="whitespace-nowrap text-xs font-semibold" style={{ color: "var(--brand)" }}>Manage →</Link>
                      )}
                    </div>
                  </td>
                </tr>
                {pause.confirmId === b.id && (
                  <tr style={{ borderBottom: "1px solid var(--border-soft)" }}>
                    <td colSpan={6} className="px-4 pb-3"><PauseConfirm bot={b} flow={pause} /></td>
                  </tr>
                )}
                </Fragment>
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
          <p className="rounded-2xl px-4 py-8 text-center text-sm" style={{ ...field, color: "var(--text-muted)" }}>{emptyText}</p>
        ) : (
          rows.map(({ b, ws, states, mode }, i) => {
            const body = (
              <>
                <div className="flex items-start justify-between gap-2">
                  <div className="min-w-0">
                    <p className="truncate font-medium" title={b.name} style={{ color: "var(--text-primary)" }}>{b.name}</p>
                    <p className="mt-0.5 truncate text-xs" style={{ color: "var(--text-muted)" }}>
                      {ws?.owner_email ? shopName(ws, ws.owner_email) : "No owner"}
                    </p>
                  </div>
                  {ws?.owner_email && <span className="shrink-0 text-sm" style={{ color: "var(--brand)" }} aria-hidden>→</span>}
                </div>
                <div className="mt-3 flex flex-wrap items-center gap-2">
                  <StatusBadge tone={mode.tone}>{mode.label}</StatusBadge>
                  {states.map((c) => <StatusBadge key={c.label} tone={c.tone}>{c.label}</StatusBadge>)}
                  <TokenBadge connected={b.whatsapp_connected} />
                </div>
                {botNumber(b) && <p className="mt-2 text-xs" style={{ color: "var(--text-secondary)" }}>{botNumber(b)}</p>}
              </>
            );
            return (
              <div key={b.id ?? `${b.name}-${i}`} className="rounded-2xl p-4" style={field}>
                {ws?.owner_email ? (
                  <Link href={businessHref(ws.owner_id, "whatsapp")} aria-label={`Manage ${b.name}`} className="block hover:opacity-90">
                    {body}
                  </Link>
                ) : (
                  body
                )}
                {canPause(b) && (
                  <div className="mt-3 grid grid-cols-1 gap-2 [&>button]:w-full">
                    <PauseButton bot={b} flow={pause} />
                    <PauseConfirm bot={b} flow={pause} />
                  </div>
                )}
              </div>
            );
          })
        )}
      </div>
    </div>
  );
}
