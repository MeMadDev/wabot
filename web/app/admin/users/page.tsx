"use client";

import { useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { api, type AdminUser, type AdminWorkspaceDetail } from "@/lib/api";
import { dateIST } from "@/lib/pets/format";
import { PET_VERTICAL } from "@/lib/vertical";
import StatusBadge, { type StatusTone } from "@/components/StatusBadge";

const PLAN_COLORS: Record<string, { bg: string; text: string }> = {
  free_trial: { bg: "rgba(100,116,139,0.12)", text: "#94a3b8" },
  starter:    { bg: "rgba(59,130,246,0.12)",  text: "#60a5fa" },
  growth:     { bg: "rgba(84, 72, 217,0.12)",  text: "#5448d9" },
  pro:        { bg: "rgba(139,92,246,0.12)",  text: "#a78bfa" },
};
// free_trial is the legacy workspaces.plan default — not a SmartSeller Pets trial.
const PLAN_LABEL: Record<string, string> = {
  free_trial: "No paid plan",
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
function relTime(iso?: string | null) {
  if (!iso) return "Never";
  const diff = Date.now() - new Date(iso).getTime();
  const day = 86400000;
  if (diff < 0) return "just now";
  if (diff < 3600000) return `${Math.max(1, Math.floor(diff / 60000))}m ago`;
  if (diff < day) return `${Math.floor(diff / 3600000)}h ago`;
  if (diff < 7 * day) return `${Math.floor(diff / day)}d ago`;
  return fmtDate(iso);
}

type PetTone = StatusTone;
const PET_TOOLS_CHIP: Record<string, { label: string; tone: PetTone }> = {
  test:     { label: "Pet · setup only", tone: "info" },
  active:   { label: "Pet · active",     tone: "success" },
  past_due: { label: "Pet · past due",   tone: "warn" },
  canceled: { label: "Pet · ended",      tone: "muted" },
};

const hasPetRequest = (u: AdminUser) => !!u.pet_request_at;
const isPetShop = (u: AdminUser) =>
  u.vertical === PET_VERTICAL || u.signup_vertical === PET_VERTICAL || !!u.pet_tools || hasPetRequest(u);
/** Waiting on us: an open free-trial request, or a pet shop (or pets-site signup) with no pet tools yet. */
const isPetWaiting = (u: AdminUser) =>
  hasPetRequest(u) || ((u.vertical === PET_VERTICAL || u.signup_vertical === PET_VERTICAL) && !u.pet_tools);

function petChip(u: AdminUser): { label: string; tone: PetTone } | null {
  if (!isPetShop(u)) return null;
  const liveTrial = !!u.pet_trial_ends_at && (u.pet_tools === "active" || u.pet_tools === "past_due");
  if (liveTrial) return { label: `Pet · trial till ${dateIST(u.pet_trial_ends_at)}`, tone: "info" };
  if (hasPetRequest(u)) return { label: "Pet · requested trial", tone: "warn" };
  if (u.pet_trial_ends_at && u.pet_tools === "canceled") return { label: "Pet · trial ended", tone: "muted" };
  if (u.pet_tools) return PET_TOOLS_CHIP[u.pet_tools] ?? { label: `Pet · ${u.pet_tools}`, tone: "muted" };
  if (u.vertical === PET_VERTICAL) return { label: "Pet · waiting", tone: "warn" };
  return u.workspace_id
    ? { label: "Pet signup · pet mode off", tone: "muted" }
    : { label: "Pet signup · not logged in yet", tone: "muted" };
}

function PetChip({ user }: { user: AdminUser }) {
  const c = petChip(user);
  if (!c) return null;
  return <StatusBadge tone={c.tone} className="whitespace-nowrap">{c.label}</StatusBadge>;
}

const selectStyle = { backgroundColor: "var(--bg-card)", color: "var(--text-secondary)", border: "1px solid var(--border)" };

function PlanBadge({ plan }: { plan: string }) {
  const ps = planStyle(plan);
  return (
    <span className="rounded-full text-[11px] font-semibold px-2.5 py-0.5 whitespace-nowrap" style={{ backgroundColor: ps.bg, color: ps.text }}>
      {PLAN_LABEL[plan] ?? plan}
    </span>
  );
}
function WaBadge({ status }: { status: string }) {
  const s = WA_STATUS[status] ?? WA_STATUS.not_connected;
  return (
    <span className="inline-flex items-center gap-1.5 rounded-full text-[11px] font-semibold px-2.5 py-0.5 whitespace-nowrap" style={{ backgroundColor: s.bg, color: s.text }}>
      <span className="w-1.5 h-1.5 rounded-full shrink-0" style={{ backgroundColor: s.dot }} />
      {s.label}
    </span>
  );
}
function Avatar({ email }: { email: string }) {
  return (
    <div className="grid h-8 w-8 place-items-center rounded-full text-xs font-bold text-white shrink-0" style={{ backgroundColor: "var(--brand)" }}>
      {email[0]?.toUpperCase() ?? "?"}
    </div>
  );
}

export default function AdminUsers() {
  const [users, setUsers] = useState<AdminUser[]>([]);
  const [workspaces, setWorkspaces] = useState<AdminWorkspaceDetail[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [search, setSearch] = useState("");
  const [planFilter, setPlanFilter] = useState("all");
  const [waFilter, setWaFilter] = useState("all");
  const [petFilter, setPetFilter] = useState<"all" | "pet" | "waiting" | "requested">("all");
  const [openRequests, setOpenRequests] = useState<number | null>(null);
  const [sort, setSort] = useState<"recent" | "active" | "email">("recent");

  useEffect(() => {
    Promise.all([
      api.adminListUsers().catch(() => ({ users: [] as AdminUser[], total: 0 })),
      api.adminListWorkspaces().catch(() => ({ workspaces: [] as AdminWorkspaceDetail[], total: 0 })),
    ]).then(([u, w]) => {
      setUsers(u.users);
      setWorkspaces(w.workspaces);
      setLoading(false);
    }).catch((e) => { setError(e?.message ?? "Failed to load"); setLoading(false); });
    api.adminTrialRequests().then((r) => setOpenRequests(r.open_count ?? 0)).catch(() => {});
  }, []);

  const wsMap = useMemo(() => Object.fromEntries(workspaces.map((w) => [w.owner_id, w])), [workspaces]);

  const waStatusFor = (u: AdminUser) => wsMap[u.id]?.whatsapp_status ?? "not_connected";

  const rows = useMemo(() => {
    const q = search.trim().toLowerCase();
    return users
      .filter((u) => !q || u.email.toLowerCase().includes(q))
      .filter((u) => planFilter === "all" || u.plan === planFilter)
      .filter((u) => waFilter === "all" || waStatusFor(u) === waFilter)
      .filter((u) => petFilter === "all" || (petFilter === "pet" ? isPetShop(u) : petFilter === "requested" ? hasPetRequest(u) : isPetWaiting(u)))
      .sort((a, b) => {
        if (sort === "email") return a.email.localeCompare(b.email);
        if (sort === "active") {
          return new Date(b.last_sign_in_at ?? 0).getTime() - new Date(a.last_sign_in_at ?? 0).getTime();
        }
        return new Date(b.created_at).getTime() - new Date(a.created_at).getTime();
      });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [users, wsMap, search, planFilter, waFilter, petFilter, sort]);

  // Summary segments
  const paid = users.filter((u) => u.plan && u.plan !== "free_trial").length;
  const waActive = users.filter((u) => waStatusFor(u) === "active").length;
  const petWaiting = users.filter(isPetWaiting).length;
  // The server's open_count is the number; the list's own rows cover a failed read.
  const petRequests = openRequests ?? users.filter(hasPetRequest).length;
  const filtered = !!search || planFilter !== "all" || waFilter !== "all" || petFilter !== "all";

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-7xl mx-auto space-y-6 animate-fade-up">
      {/* Header */}
      <div className="flex items-start justify-between gap-4 flex-wrap">
        <div>
          <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Users</h1>
          <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>
            {loading ? "Loading…" : `${users.length} user${users.length !== 1 ? "s" : ""} · ${workspaces.length} workspace${workspaces.length !== 1 ? "s" : ""}`}
          </p>
        </div>
      </div>

      {/* Summary chips */}
      {!loading && users.length > 0 && (
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
          <Stat label="Total users" value={users.length} />
          <Stat label="Paid plans" value={paid} accent="#a78bfa" />
          <Stat label="WhatsApp active" value={waActive} accent="#10b981" />
          <Stat
            label="Pet trial requests"
            value={petRequests}
            accent={petRequests > 0 ? "var(--warn)" : undefined}
            active={petFilter === "requested"}
            onClick={() => setPetFilter(petFilter === "requested" ? "all" : "requested")}
          />
        </div>
      )}

      {/* Filters */}
      <div className="flex flex-wrap items-center gap-2">
        <input
          className="rounded-xl px-3 py-2.5 text-sm flex-1 min-w-[160px] sm:flex-none sm:w-64 focus:outline-none"
          style={{ backgroundColor: "var(--bg-card)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
          placeholder="Search by email…"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
        <select value={planFilter} onChange={(e) => setPlanFilter(e.target.value)} className="rounded-xl px-3 py-2.5 text-sm focus:outline-none" style={selectStyle}>
          <option value="all">All plans</option>
          <option value="free_trial">No paid plan</option>
          <option value="starter">Starter</option>
          <option value="growth">Growth</option>
          <option value="pro">Pro</option>
        </select>
        <select value={waFilter} onChange={(e) => setWaFilter(e.target.value)} className="rounded-xl px-3 py-2.5 text-sm focus:outline-none" style={selectStyle}>
          <option value="all">All WhatsApp</option>
          <option value="active">Active</option>
          <option value="inactive">Inactive</option>
          <option value="not_connected">Not connected</option>
        </select>
        <select aria-label="Pet shop" value={petFilter} onChange={(e) => setPetFilter(e.target.value as typeof petFilter)} className="rounded-xl px-3 py-2.5 text-sm focus:outline-none" style={selectStyle}>
          <option value="all">All businesses</option>
          <option value="pet">Pet shops</option>
          <option value="requested">Requested a free trial ({petRequests})</option>
          <option value="waiting">Waiting on us ({petWaiting})</option>
        </select>
        <select value={sort} onChange={(e) => setSort(e.target.value as typeof sort)} className="rounded-xl px-3 py-2.5 text-sm focus:outline-none sm:ml-auto" style={selectStyle}>
          <option value="recent">Newest first</option>
          <option value="active">Recently active</option>
          <option value="email">Email A–Z</option>
        </select>
      </div>

      {error && (
        <div className="rounded-xl px-4 py-3 text-sm" style={{ backgroundColor: "rgba(248,113,113,0.08)", border: "1px solid rgba(248,113,113,0.2)", color: "#f87171" }}>
          {error}
        </div>
      )}

      {/* Desktop table */}
      <div className="hidden lg:block rounded-2xl overflow-hidden" style={{ border: "1px solid var(--border)" }}>
        <table className="w-full text-sm">
          <thead>
            <tr style={{ backgroundColor: "var(--bg-card-alt)", borderBottom: "1px solid var(--border)" }}>
              {["User", "Plan", "WhatsApp", "Bots", "Signed up", "Last seen", ""].map((h) => (
                <th key={h} className="px-4 py-3 text-left text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>{h}</th>
              ))}
            </tr>
          </thead>
          <tbody>
            {loading ? (
              [...Array(5)].map((_, i) => (
                <tr key={i} style={{ borderBottom: "1px solid var(--border-soft)" }}>
                  <td colSpan={7} className="px-4 py-3"><div className="h-5 rounded animate-pulse" style={{ backgroundColor: "var(--bg-hover)" }} /></td>
                </tr>
              ))
            ) : rows.length === 0 ? (
              <tr><td colSpan={7} className="px-4 py-8 text-center text-sm" style={{ color: "var(--text-muted)" }}>{filtered ? "No users match your filters." : "No users yet."}</td></tr>
            ) : (
              rows.map((u, i) => {
                const ws = wsMap[u.id];
                return (
                  <tr key={u.id} style={{ backgroundColor: i % 2 === 0 ? "var(--bg-card)" : "var(--bg-card-alt)", borderBottom: i < rows.length - 1 ? "1px solid var(--border-soft)" : undefined }}>
                    <td className="px-4 py-3">
                      <div className="flex items-center gap-2.5">
                        <Avatar email={u.email} />
                        <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
                          <span className="font-medium" style={{ color: "var(--text-primary)" }}>{u.email}</span>
                          <PetChip user={u} />
                        </div>
                      </div>
                    </td>
                    <td className="px-4 py-3"><PlanBadge plan={u.plan} /></td>
                    <td className="px-4 py-3"><WaBadge status={waStatusFor(u)} /></td>
                    <td className="px-4 py-3 text-xs" style={{ color: "var(--text-secondary)" }}>
                      {ws ? (<span><span className="font-semibold">{ws.bot_count}</span>{ws.active_bot_count > 0 && <span style={{ color: "#10b981" }}> ({ws.active_bot_count} active)</span>}</span>) : "—"}
                    </td>
                    <td className="px-4 py-3 text-xs" style={{ color: "var(--text-secondary)" }}>{fmtDate(u.created_at)}</td>
                    <td className="px-4 py-3 text-xs" style={{ color: "var(--text-secondary)" }} title={u.last_sign_in_at ? fmtDate(u.last_sign_in_at) : "Never"}>{relTime(u.last_sign_in_at)}</td>
                    <td className="px-4 py-3"><Link href={`/admin/users/${u.id}`} className="text-xs font-semibold" style={{ color: "var(--brand)" }}>Manage →</Link></td>
                  </tr>
                );
              })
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
            {filtered ? "No users match your filters." : "No users yet."}
          </p>
        ) : (
          rows.map((u) => {
            const ws = wsMap[u.id];
            return (
              <Link key={u.id} href={`/admin/users/${u.id}`} className="block rounded-2xl p-4 transition-all hover:opacity-90" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
                <div className="flex items-center gap-2.5">
                  <Avatar email={u.email} />
                  <span className="min-w-0 flex-1 truncate font-medium" style={{ color: "var(--text-primary)" }}>{u.email}</span>
                  <span className="shrink-0 text-sm" style={{ color: "var(--brand)" }}>→</span>
                </div>
                <div className="mt-3 flex flex-wrap items-center gap-2">
                  <PlanBadge plan={u.plan} />
                  <WaBadge status={waStatusFor(u)} />
                  <PetChip user={u} />
                  <span className="rounded-full px-2.5 py-0.5 text-[11px] font-medium" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)" }}>
                    {ws?.bot_count ?? 0} bot{(ws?.bot_count ?? 0) !== 1 ? "s" : ""}
                  </span>
                </div>
                <div className="mt-3 flex items-center justify-between text-[11px]" style={{ color: "var(--text-muted)" }}>
                  <span>Joined {fmtDate(u.created_at)}</span>
                  <span>Seen {relTime(u.last_sign_in_at)}</span>
                </div>
              </Link>
            );
          })
        )}
      </div>
    </div>
  );
}

function Stat({ label, value, accent, active, onClick }: { label: string; value: number; accent?: string; active?: boolean; onClick?: () => void }) {
  const body = (
    <>
      <p className="text-2xl font-bold" style={{ color: accent ?? "var(--text-primary)" }}>{value}</p>
      <p className="text-[11px] font-semibold uppercase tracking-wider mt-0.5" style={{ color: "var(--text-muted)" }}>{label}</p>
    </>
  );
  const style = { backgroundColor: "var(--bg-card)", border: `1px solid ${active ? "var(--brand)" : "var(--border)"}` };
  if (!onClick) return <div className="rounded-2xl p-4" style={style}>{body}</div>;
  return (
    <button type="button" onClick={onClick} aria-pressed={!!active} className="rounded-2xl p-4 text-left transition-all hover:opacity-90" style={style}>
      {body}
    </button>
  );
}
