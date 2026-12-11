"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { api, type AdminTrialRequest, type AdminUser, type AdminWorkspaceDetail } from "@/lib/api";
import { accessInputFor, accessSummary, botStateChips, modeChip, problemChip, shopName, UNNAMED_SHOP, type AdminChip } from "@/lib/adminStatus";
import { buildBusinesses, businessHref, matchBusiness, type BusinessSearchFields } from "@/lib/adminSearch";
import { PET_VERTICAL } from "@/lib/vertical";
import StatusBadge, { STATUS_TONE } from "@/components/StatusBadge";

// Every workspace with its mode, access and channels (ADMIN_UX_AUDIT §3.5). Until the founder
// decides to merge this into Businesses (D2), it reads the same status rules as that list.

const WHATSAPP_CHANNEL: Record<string, AdminChip> = {
  active: { label: "Number connected", tone: "info" },
  inactive: { label: "All bots off", tone: "warn" },
  not_connected: { label: "No number", tone: "muted" },
};
const WEBSITE_CHANNEL: Record<string, AdminChip> = {
  active: { label: "Published", tone: "success" },
  draft: { label: "Draft", tone: "info" },
  not_connected: { label: "Not set up", tone: "muted" },
};
/** Phase 1: Instagram and Marketing aren't sold yet. */
const COMING_SOON: AdminChip = { label: "Coming soon", tone: "muted" };
const MAX_BOT_CHIPS = 4;

const field = { backgroundColor: "var(--bg-card)", color: "var(--text-primary)", border: "1px solid var(--border)" };

function ChannelPill({ label, chip }: { label: string; chip: AdminChip }) {
  const t = STATUS_TONE[chip.tone];
  return (
    <div className="flex min-w-0 items-center gap-2 rounded-xl px-3 py-2" style={{ backgroundColor: "var(--bg-card-alt)", border: "1px solid var(--border-soft)" }}>
      <span className="h-1.5 w-1.5 shrink-0 rounded-full" style={{ backgroundColor: t.fg }} aria-hidden />
      <div className="min-w-0">
        <p className="text-[10px] font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>{label}</p>
        <p className="truncate text-xs font-semibold" style={{ color: t.fg }}>{chip.label}</p>
      </div>
    </div>
  );
}

function fmtDate(iso: string) {
  return new Date(iso).toLocaleDateString("en-IN", { day: "numeric", month: "short", year: "numeric" });
}

export default function AdminWorkspaces() {
  const [workspaces, setWorkspaces] = useState<AdminWorkspaceDetail[] | null>(null);
  const [users, setUsers] = useState<AdminUser[]>([]);
  const [requests, setRequests] = useState<AdminTrialRequest[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState(false);
  const [search, setSearch] = useState("");
  const [modeFilter, setModeFilter] = useState("all");
  const [waFilter, setWaFilter] = useState("all");

  const load = useCallback(() => {
    setLoading(true);
    setError(false);
    Promise.all([
      api.adminListWorkspaces(),
      // Users and requests only sharpen the status and the search; the page works without them.
      api.adminListUsers().then((r) => r.users).catch(() => [] as AdminUser[]),
      api.adminTrialRequests().then((r) => r.requests).catch(() => [] as AdminTrialRequest[]),
    ])
      .then(([w, u, r]) => {
        setWorkspaces(w.workspaces);
        setUsers(u);
        setRequests(r);
      })
      .catch(() => setError(true))
      .finally(() => setLoading(false));
  }, []);
  useEffect(load, [load]);

  const rows = useMemo(() => {
    const list = workspaces ?? [];
    const byOwner = new Map(buildBusinesses(users, list, requests).map((b) => [b.user.id, b]));
    const now = new Date();
    return list.map((ws) => {
      const biz = byOwner.get(ws.owner_id);
      const input = accessInputFor(biz?.user, ws);
      const searchFields: BusinessSearchFields = biz?.search ?? {
        email: ws.owner_email,
        workspaceName: ws.name,
        botNames: ws.bots.map((b) => b.name),
        numbers: [...ws.live_numbers, ...ws.bots.map((b) => b.whatsapp_number ?? "")].filter(Boolean),
      };
      return { ws, access: accessSummary(input, now), live: ws.whatsapp_live, problem: problemChip(input), mode: modeChip(ws.vertical), searchFields };
    });
  }, [workspaces, users, requests]);

  const filtered = rows.filter(({ ws, searchFields }) => {
    if (!matchBusiness(search, searchFields)) return false;
    if (modeFilter !== "all" && (ws.vertical === PET_VERTICAL ? "pets" : "products") !== modeFilter) return false;
    if (waFilter !== "all" && ws.whatsapp_status !== waFilter) return false;
    return true;
  });
  const filtering = !!search.trim() || modeFilter !== "all" || waFilter !== "all";

  const total = workspaces?.length ?? 0;
  const pets = (workspaces ?? []).filter((w) => w.vertical === PET_VERTICAL).length;
  const connected = (workspaces ?? []).filter((w) => w.whatsapp_status !== "not_connected").length;

  return (
    <div className="mx-auto max-w-7xl space-y-6 p-4 sm:p-6 lg:p-8 animate-fade-up">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Workspaces</h1>
          <p className="mt-1 text-sm" style={{ color: "var(--text-muted)" }}>
            {loading && !workspaces
              ? "Loading…"
              : `${total} workspace${total !== 1 ? "s" : ""} · ${pets} in Pets mode · ${connected} with a WhatsApp number`}
          </p>
        </div>

        <div className="flex w-full flex-wrap items-center gap-2 sm:w-auto">
          <input
            type="search"
            aria-label="Search business, email or phone"
            className="min-h-11 w-full rounded-xl px-3 text-sm focus:outline-none sm:w-72"
            style={field}
            placeholder="Search business, email or phone"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
          <select
            aria-label="Mode"
            value={modeFilter}
            onChange={(e) => setModeFilter(e.target.value)}
            className="min-h-11 min-w-0 flex-1 basis-0 rounded-xl px-2 text-sm focus:outline-none sm:flex-none"
            style={field}
          >
            <option value="all">All modes</option>
            <option value="products">Products</option>
            <option value="pets">Pets</option>
          </select>
          <select
            aria-label="WhatsApp number"
            value={waFilter}
            onChange={(e) => setWaFilter(e.target.value)}
            className="min-h-11 min-w-0 flex-1 basis-0 rounded-xl px-2 text-sm focus:outline-none sm:flex-none"
            style={field}
          >
            <option value="all">Any WhatsApp</option>
            <option value="active">{WHATSAPP_CHANNEL.active.label}</option>
            <option value="inactive">{WHATSAPP_CHANNEL.inactive.label}</option>
            <option value="not_connected">{WHATSAPP_CHANNEL.not_connected.label}</option>
          </select>
        </div>
      </div>

      {error ? (
        <div className="flex flex-col gap-2 rounded-xl px-4 py-3 sm:flex-row sm:items-center" style={{ backgroundColor: "var(--danger-soft)", border: "1px solid var(--danger-border)" }}>
          <p className="flex-1 text-sm" style={{ color: "var(--text-primary)" }}>Couldn&apos;t load workspaces.</p>
          <button type="button" onClick={load} className="min-h-11 rounded-lg px-3 text-xs font-semibold sm:min-h-8" style={field}>
            Try again
          </button>
        </div>
      ) : loading && !workspaces ? (
        <div className="space-y-4" aria-busy="true">
          {[0, 1, 2].map((i) => (
            <div key={i} className="h-40 rounded-2xl animate-pulse" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }} />
          ))}
        </div>
      ) : filtered.length === 0 ? (
        <div className="rounded-2xl px-5 py-8 text-center text-sm" style={{ ...field, color: "var(--text-muted)" }}>
          {filtering ? (
            <>
              No workspaces match.{" "}
              <button
                type="button"
                className="font-semibold underline"
                style={{ color: "var(--brand)" }}
                onClick={() => { setSearch(""); setModeFilter("all"); setWaFilter("all"); }}
              >
                Clear filters
              </button>
            </>
          ) : (
            "No workspaces yet. One is made when an owner first logs in."
          )}
        </div>
      ) : (
        <div className="space-y-4">
          {filtered.map(({ ws, access, live, problem, mode }) => (
            <div key={ws.id} className="rounded-2xl p-4 sm:p-5" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
              <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
                <div className="flex min-w-0 items-start gap-3">
                  <div
                    className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full text-sm font-bold text-white"
                    style={{ backgroundColor: "var(--brand)" }}
                    aria-hidden
                  >
                    {(shopName(ws, ws.owner_email) || "?")[0].toUpperCase()}
                  </div>
                  <div className="min-w-0">
                    {shopName(ws, "") ? (
                      <p className="truncate text-sm font-semibold" title={ws.name} style={{ color: "var(--text-primary)" }}>{ws.name}</p>
                    ) : (
                      <p className="text-sm italic" style={{ color: "var(--text-muted)" }}>{UNNAMED_SHOP}</p>
                    )}
                    <p className="mt-0.5 text-xs break-all" style={{ color: "var(--text-muted)" }}>{ws.owner_email}</p>
                    <div className="mt-2 flex flex-wrap items-center gap-1.5">
                      <StatusBadge tone={mode.tone}>{mode.label}</StatusBadge>
                      <StatusBadge tone={access.tone}>{access.label}</StatusBadge>
                      {problem && <StatusBadge tone={problem.tone}>{problem.label}</StatusBadge>}
                    </div>
                  </div>
                </div>

                <div className="flex shrink-0 items-center gap-3">
                  <span className="text-xs" style={{ color: "var(--text-muted)" }}>Since {fmtDate(ws.created_at)}</span>
                  <Link
                    href={businessHref(ws.owner_id)}
                    className="ml-auto inline-flex min-h-11 items-center rounded-lg px-3 text-xs font-semibold sm:ml-0 sm:min-h-8"
                    style={{ backgroundColor: "var(--brand-soft)", color: "var(--text-primary)" }}
                  >
                    Manage →
                  </Link>
                </div>
              </div>

              <div className="mt-4 grid grid-cols-2 gap-2 sm:grid-cols-4">
                <ChannelPill label="WhatsApp" chip={WHATSAPP_CHANNEL[ws.whatsapp_status] ?? WHATSAPP_CHANNEL.not_connected} />
                <ChannelPill label="Website" chip={WEBSITE_CHANNEL[ws.website_status] ?? WEBSITE_CHANNEL.not_connected} />
                <ChannelPill label="Instagram" chip={COMING_SOON} />
                <ChannelPill label="Marketing" chip={COMING_SOON} />
              </div>

              <div className="mt-4 flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
                <p className="text-xs" style={{ color: "var(--text-muted)" }}>
                  <span className="font-semibold" style={{ color: "var(--text-secondary)" }}>{ws.bot_count}</span> bot{ws.bot_count !== 1 ? "s" : ""}
                  {" · "}
                  <span className="font-semibold" style={{ color: "var(--text-secondary)" }}>{ws.active_bot_count}</span> not paused
                </p>
                {ws.bots.length > 0 && (
                  <div className="flex flex-wrap gap-1.5 sm:justify-end">
                    {ws.bots.slice(0, MAX_BOT_CHIPS).map((b) => {
                      const chips = botStateChips(b, live);
                      const st = { tone: chips[0].tone, label: chips.map((c) => c.label).join(" · ") };
                      const t = STATUS_TONE[st.tone];
                      return (
                        <Link
                          key={b.id ?? b.name}
                          href={businessHref(ws.owner_id, "whatsapp")}
                          title={`${b.name}: ${st.label}`}
                          className="inline-flex min-h-11 max-w-full items-center gap-1.5 rounded-lg px-2.5 text-xs font-medium transition-all hover:opacity-80 sm:min-h-7"
                          style={{ backgroundColor: t.bg, color: t.fg }}
                        >
                          <span className="h-1.5 w-1.5 shrink-0 rounded-full" style={{ backgroundColor: t.fg }} aria-hidden />
                          <span className="truncate">{b.name}</span>
                          <span className="shrink-0" style={{ color: "var(--text-muted)" }}>· {st.label}</span>
                        </Link>
                      );
                    })}
                    {ws.bots.length > MAX_BOT_CHIPS && (
                      <Link
                        href={businessHref(ws.owner_id, "whatsapp")}
                        className="inline-flex min-h-11 items-center rounded-lg px-2.5 text-xs sm:min-h-7"
                        style={{ color: "var(--text-muted)", backgroundColor: "var(--bg-hover)" }}
                      >
                        +{ws.bots.length - MAX_BOT_CHIPS} more
                      </Link>
                    )}
                  </div>
                )}
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
