"use client";

import { Suspense, useCallback, useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { api, type AdminAttentionItem } from "@/lib/api";
import { formatPhone } from "@/lib/customerDisplay";
import { dateIST } from "@/lib/pets/format";
import { PET_VERTICAL } from "@/lib/vertical";
import {
  accessInputFor,
  accessSummary,
  modeChip,
  problemChip,
  UNNAMED_SHOP,
  type AccessKind,
  type AdminChip,
} from "@/lib/adminStatus";
import {
  BUSINESS_QUERY,
  businessHref,
  loadAdminBusinesses,
  searchBusinesses,
  type AdminBusiness,
  type AdminBusinessData,
} from "@/lib/adminSearch";
import Alert from "@/components/Alert";
import StatusBadge from "@/components/StatusBadge";

type StatusFilter = "all" | "live" | "trial" | "not_live" | "trial_ended" | "plan_ended" | "requested" | "attention";
type ModeFilter = "all" | "products" | "pets";
type SortKey = "recent" | "active" | "name";

const STATUS_KIND: Partial<Record<StatusFilter, AccessKind>> = {
  live: "live",
  trial: "trial",
  not_live: "not_live",
  trial_ended: "trial_ended",
  plan_ended: "plan_ended",
};

/** Tile grid per tile count (full literals: Tailwind only builds class names it sees whole). */
const TILE_GRID: Record<number, string> = { 2: "grid-cols-2", 3: "grid-cols-3", 4: "grid-cols-2 sm:grid-cols-4" };

const fieldStyle = { backgroundColor: "var(--bg-card)", color: "var(--text-primary)", border: "1px solid var(--border)" };
const fieldClass = "min-h-11 rounded-xl px-3 text-sm sm:min-h-10";

function relTime(iso?: string | null) {
  if (!iso) return "Never";
  const diff = Date.now() - new Date(iso).getTime();
  const day = 86400000;
  if (diff < 60000) return "just now";
  if (diff < 3600000) return `${Math.floor(diff / 60000)}m ago`;
  if (diff < day) return `${Math.floor(diff / 3600000)}h ago`;
  if (diff < 7 * day) return `${Math.floor(diff / day)}d ago`;
  return dateIST(iso);
}

/** One row with everything the list draws, derived once. */
interface Row {
  b: AdminBusiness;
  access: ReturnType<typeof accessSummary>;
  problem: AdminChip | null;
  mode: AdminChip;
  isPets: boolean;
  lastActive?: string;
  usage?: { used: number; limit: number; blocked: boolean };
}

function toRow(b: AdminBusiness): Row {
  const input = accessInputFor(b.user, b.ws);
  const vertical = b.ws?.vertical ?? b.user.vertical ?? "";
  return {
    b,
    access: accessSummary(input),
    problem: problemChip(input),
    mode: modeChip(vertical),
    isPets: vertical === PET_VERTICAL,
    lastActive: b.ws?.last_active_at || b.user.last_sign_in_at,
    usage: b.ws?.usage,
  };
}

const sortName = (r: Row) => (r.b.name || r.b.user.email).toLowerCase();

export default function AdminBusinesses() {
  const router = useRouter();
  const [data, setData] = useState<AdminBusinessData | null>(null);
  const [error, setError] = useState(false);
  const [attention, setAttention] = useState<AdminAttentionItem[] | null>(null);
  const [search, setSearch] = useState("");
  const [status, setStatus] = useState<StatusFilter>("all");
  const [mode, setMode] = useState<ModeFilter>("all");
  const [sort, setSort] = useState<SortKey>("recent");

  const load = useCallback(() => {
    setError(false);
    setData(null);
    loadAdminBusinesses(0).then(setData).catch(() => setError(true));
    // The "Needs attention" tile and filter show once the attention list loads.
    api
      .adminAttention()
      .then((r) => setAttention(r.items ?? []))
      .catch(() => setAttention(null));
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const loading = !data && !error;
  const allRows = useMemo(() => (data?.businesses ?? []).map(toRow), [data]);
  const attentionOwners = useMemo(() => new Set((attention ?? []).map((a) => a.owner_id)), [attention]);

  const matches = useCallback(
    (r: Row, f: StatusFilter) => {
      if (f === "all") return true;
      if (f === "requested") return !!r.b.user.pet_request_at || !!r.b.request;
      if (f === "attention") return attentionOwners.has(r.b.user.id);
      return r.access.kind === STATUS_KIND[f];
    },
    [attentionOwners],
  );

  const rows = useMemo(() => {
    const found = new Set(searchBusinesses(search, allRows.map((r) => r.b)));
    return allRows
      .filter((r) => found.has(r.b))
      .filter((r) => matches(r, status))
      .filter((r) => mode === "all" || (mode === "pets") === r.isPets)
      .sort((a, b) => {
        if (sort === "name") return sortName(a).localeCompare(sortName(b));
        if (sort === "active") return new Date(b.lastActive ?? 0).getTime() - new Date(a.lastActive ?? 0).getTime();
        return new Date(b.b.user.created_at).getTime() - new Date(a.b.user.created_at).getTime();
      });
  }, [allRows, search, status, mode, sort, matches]);

  const count = (f: StatusFilter) => allRows.filter((r) => matches(r, f)).length;
  const requests = data?.openRequests ?? count("requested");
  const filtered = !!search.trim() || status !== "all" || mode !== "all";
  const clearFilters = () => {
    setSearch("");
    setStatus("all");
    setMode("all");
  };
  const toggle = (f: StatusFilter) => setStatus(status === f ? "all" : f);

  const tiles: { f: StatusFilter; label: string; value: number; tone?: string }[] = [
    { f: "live", label: "Live", value: count("live"), tone: "var(--success)" },
    { f: "trial", label: "On a free trial", value: count("trial"), tone: "var(--info)" },
    ...(attention ? [{ f: "attention" as const, label: "Needs attention", value: attentionOwners.size, tone: attentionOwners.size ? "var(--danger)" : undefined }] : []),
    { f: "requested", label: "Trial requests", value: requests, tone: requests ? "var(--warn)" : undefined },
  ];

  const empty = filtered ? (
    <span>
      No businesses match.{" "}
      <button type="button" onClick={clearFilters} className="font-semibold underline" style={{ color: "var(--brand)" }}>
        Clear filters
      </button>
    </span>
  ) : (
    "No businesses yet. They appear here after they sign up."
  );

  return (
    <div className="mx-auto max-w-7xl space-y-6 p-4 animate-fade-up sm:p-6 lg:p-8">
      <Suspense fallback={null}>
        <QuerySync onQuery={setSearch} />
      </Suspense>
      <div>
        <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Businesses</h1>
        <p className="mt-1 text-sm" style={{ color: "var(--text-muted)" }}>
          {loading ? "Loading…" : error ? " " : `${allRows.length} business${allRows.length !== 1 ? "es" : ""}`}
        </p>
      </div>

      {data && allRows.length > 0 && (
        <div className={`grid gap-3 ${TILE_GRID[tiles.length] ?? TILE_GRID[4]}`}>
          {tiles.map((t) => (
            <button
              key={t.f}
              type="button"
              onClick={() => toggle(t.f)}
              aria-pressed={status === t.f}
              className="min-w-0 rounded-2xl p-3 text-left transition-colors hover:bg-[var(--bg-hover)] sm:p-4"
              style={{ backgroundColor: "var(--bg-card)", border: `1px solid ${status === t.f ? "var(--brand)" : "var(--border)"}` }}
            >
              <p className="text-2xl font-bold" style={{ color: t.value ? (t.tone ?? "var(--text-primary)") : "var(--text-primary)" }}>{t.value}</p>
              <p className="mt-0.5 text-[11px] font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>{t.label}</p>
            </button>
          ))}
        </div>
      )}

      <div className="flex flex-col gap-2 sm:flex-row sm:flex-wrap sm:items-center">
        <input
          type="search"
          aria-label="Search businesses"
          className={`${fieldClass} w-full sm:w-80`}
          style={fieldStyle}
          placeholder="Search business, email or phone"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
        <div className="grid grid-cols-3 gap-2 sm:contents">
          <select aria-label="Status" value={status} onChange={(e) => setStatus(e.target.value as StatusFilter)} className={`${fieldClass} min-w-0`} style={fieldStyle}>
            <option value="all">All statuses</option>
            <option value="live">Live</option>
            <option value="trial">On a free trial</option>
            <option value="not_live">Not live</option>
            <option value="trial_ended">Trial ended</option>
            <option value="plan_ended">Plan ended</option>
            <option value="requested">Requested a free trial</option>
            {attention && <option value="attention">Needs attention</option>}
          </select>
          <select aria-label="Mode" value={mode} onChange={(e) => setMode(e.target.value as ModeFilter)} className={`${fieldClass} min-w-0`} style={fieldStyle}>
            <option value="all">All modes</option>
            <option value="products">Products</option>
            <option value="pets">Pets</option>
          </select>
          <select aria-label="Sort" value={sort} onChange={(e) => setSort(e.target.value as SortKey)} className={`${fieldClass} min-w-0 sm:ml-auto`} style={fieldStyle}>
            <option value="recent">Newest</option>
            <option value="active">Recently active</option>
            <option value="name">Business A–Z</option>
          </select>
        </div>
      </div>

      {error ? (
        <Alert variant="error" title="Couldn't load businesses." action={{ label: "Try again", onClick: load }}>
          The list didn&apos;t load, so nothing is shown. Nothing was changed.
        </Alert>
      ) : (
        <>
          {/* Desktop table */}
          <div className="hidden overflow-hidden rounded-2xl lg:block" style={{ border: "1px solid var(--border)", backgroundColor: "var(--bg-card)" }}>
            <table className="w-full table-fixed text-sm">
              <thead>
                <tr style={{ backgroundColor: "var(--bg-card-alt)", borderBottom: "1px solid var(--border)" }}>
                  <Th className="w-[32%]">Business</Th>
                  <Th className="w-[22%]">Access</Th>
                  <Th className="w-[16%]">WhatsApp number</Th>
                  <Th className="w-[14%]">Messages</Th>
                  <Th className="w-[12%]">Last active</Th>
                  <th className="w-10" aria-hidden />
                </tr>
              </thead>
              <tbody>
                {loading ? (
                  [...Array(5)].map((_, i) => (
                    <tr key={i} style={{ borderBottom: "1px solid var(--border-soft)" }}>
                      <td colSpan={6} className="px-4 py-4"><div className="h-6 animate-pulse rounded" style={{ backgroundColor: "var(--bg-hover)" }} /></td>
                    </tr>
                  ))
                ) : rows.length === 0 ? (
                  <tr><td colSpan={6} className="px-4 py-10 text-center text-sm" style={{ color: "var(--text-muted)" }}>{empty}</td></tr>
                ) : (
                  rows.map((r) => {
                    const href = businessHref(r.b.user.id);
                    return (
                      <tr
                        key={r.b.user.id}
                        onClick={() => router.push(href)}
                        className="cursor-pointer transition-colors hover:bg-[var(--bg-hover)]"
                        style={{ borderBottom: "1px solid var(--border-soft)" }}
                      >
                        <td className="px-4 py-3 align-top">
                          <BusinessName b={r.b} href={href} />
                          <div className="mt-1.5"><StatusBadge tone={r.mode.tone}>{r.mode.label}</StatusBadge></div>
                        </td>
                        <td className="px-4 py-3 align-top">
                          <div className="flex flex-wrap gap-1.5">
                            <StatusBadge tone={r.access.tone}>{r.access.label}</StatusBadge>
                            {r.problem && <StatusBadge tone={r.problem.tone}>{r.problem.label}</StatusBadge>}
                          </div>
                        </td>
                        <td className="px-4 py-3 align-top text-[13px]" style={{ color: r.b.numbers.length ? "var(--text-secondary)" : "var(--text-muted)" }}>
                          <NumberText numbers={r.b.numbers} />
                        </td>
                        <td className="px-4 py-3 align-top"><Usage usage={r.usage} /></td>
                        <td className="px-4 py-3 align-top text-[13px]" style={{ color: "var(--text-secondary)" }} title={r.lastActive ? dateIST(r.lastActive) : "Never"}>
                          {relTime(r.lastActive)}
                        </td>
                        <td className="py-3 pr-4 align-top text-right" style={{ color: "var(--text-muted)" }} aria-hidden><Chevron /></td>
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
                <div key={i} className="h-28 animate-pulse rounded-2xl" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }} />
              ))
            ) : rows.length === 0 ? (
              <p className="rounded-2xl px-4 py-8 text-center text-sm" style={{ color: "var(--text-muted)", backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
                {empty}
              </p>
            ) : (
              rows.map((r) => (
                <Link
                  key={r.b.user.id}
                  href={businessHref(r.b.user.id)}
                  className="block min-h-11 rounded-2xl p-4 transition-colors hover:bg-[var(--bg-hover)]"
                  style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
                >
                  <div className="flex items-start gap-2">
                    <div className="min-w-0 flex-1"><BusinessName b={r.b} /></div>
                    <span className="mt-0.5 shrink-0" style={{ color: "var(--text-muted)" }} aria-hidden><Chevron /></span>
                  </div>
                  <div className="mt-3 flex flex-wrap items-center gap-1.5">
                    <StatusBadge tone={r.access.tone}>{r.access.label}</StatusBadge>
                    {r.problem && <StatusBadge tone={r.problem.tone}>{r.problem.label}</StatusBadge>}
                    <StatusBadge tone={r.mode.tone}>{r.mode.label}</StatusBadge>
                  </div>
                  <p className="mt-3 text-xs" style={{ color: "var(--text-muted)" }}>
                    <NumberText numbers={r.b.numbers} /> · {r.lastActive ? `Seen ${relTime(r.lastActive)}` : "Never logged in"}
                    {r.usage && <> · {fmtCount(r.usage.used)} / {fmtCount(r.usage.limit)} messages</>}
                  </p>
                </Link>
              ))
            )}
          </div>
        </>
      )}
    </div>
  );
}

/** `?q=` (from the shell search's "See all results") fills the search box, also when it changes in place. */
function QuerySync({ onQuery }: { onQuery: (q: string) => void }) {
  const q = useSearchParams().get(BUSINESS_QUERY);
  useEffect(() => {
    if (q !== null) onQuery(q);
  }, [q, onQuery]);
  return null;
}

function Th({ children, className = "" }: { children: React.ReactNode; className?: string }) {
  return (
    <th className={`whitespace-nowrap px-4 py-3 text-left text-xs font-semibold uppercase tracking-wider ${className}`} style={{ color: "var(--text-muted)" }}>
      {children}
    </th>
  );
}

/** Shop name (bold, one line) over the email; no name = the email leads and "Unnamed shop" sits under it. */
function BusinessName({ b, href }: { b: AdminBusiness; href?: string }) {
  const main = b.name || b.user.email;
  const title = href ? (
    <Link href={href} className="block truncate rounded font-semibold" style={{ color: "var(--text-primary)" }} title={main} onClick={(e) => e.stopPropagation()}>
      {main}
    </Link>
  ) : (
    <p className="truncate font-semibold" style={{ color: "var(--text-primary)" }} title={main}>{main}</p>
  );
  return (
    <div className="min-w-0">
      {title}
      {b.name ? (
        <p className="mt-0.5 break-all text-xs" style={{ color: "var(--text-muted)" }}>{b.user.email}</p>
      ) : (
        <p className="mt-0.5 text-xs italic" style={{ color: "var(--text-muted)" }}>{UNNAMED_SHOP}</p>
      )}
    </div>
  );
}

function NumberText({ numbers }: { numbers: string[] }) {
  if (!numbers.length) return <span>No number</span>;
  return (
    <span className="whitespace-nowrap">
      {formatPhone(numbers[0])}
      {numbers.length > 1 && <span style={{ color: "var(--text-muted)" }}> +{numbers.length - 1}</span>}
    </span>
  );
}

const fmtCount = (n: number) => n.toLocaleString("en-IN");

function Usage({ usage }: { usage?: { used: number; limit: number; blocked: boolean } }) {
  if (!usage) return <span style={{ color: "var(--text-muted)" }}>—</span>;
  const share = usage.limit > 0 ? Math.min(1, usage.used / usage.limit) : 0;
  const full = usage.blocked || (usage.limit > 0 && usage.used >= usage.limit);
  return (
    <div>
      <p className="text-[13px] tabular-nums" style={{ color: full ? "var(--danger)" : "var(--text-secondary)" }}>
        {fmtCount(usage.used)} / {fmtCount(usage.limit)}
      </p>
      <div className="mt-1 h-1 overflow-hidden rounded-full" style={{ backgroundColor: "var(--bg-hover)" }}>
        <div className="h-full rounded-full" style={{ width: `${share * 100}%`, backgroundColor: full ? "var(--danger)" : "var(--brand)" }} />
      </div>
    </div>
  );
}

function Chevron() {
  return (
    <svg className="inline h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
      <path strokeLinecap="round" strokeLinejoin="round" d="M9 5l7 7-7 7" />
    </svg>
  );
}
