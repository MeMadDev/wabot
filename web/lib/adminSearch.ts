// Find a business in the admin panel by shop name, email or WhatsApp number
// (ADMIN_UX_AUDIT §3.1). Client-side: 100 businesses are cheap to scan on every key.

import { api, type AdminTrialRequest, type AdminUser, type AdminWorkspaceDetail } from "@/lib/api";
import { shopName } from "@/lib/adminStatus";

/** What one business can be found by. */
export interface BusinessSearchFields {
  email?: string;
  workspaceName?: string;
  botNames?: string[];
  numbers?: string[];
  requestShop?: string;
  requestPhone?: string;
}

const LOCAL_DIGITS = 10;
const digitsOf = (s: string) => s.replace(/\D/g, "");

/** The query's digits, without a leading 91 when it is a full number (10+ digits). */
function queryDigits(q: string): string {
  const d = digitsOf(q);
  return d.length >= LOCAL_DIGITS && d.startsWith("91") ? d.slice(2) : d;
}

/** True when `q` is a contains-match on any text field, or (a query with no letters) its
 *  digits sit inside any number's last 10 digits. An empty query matches everything. */
export function matchBusiness(q: string, f: BusinessSearchFields): boolean {
  const text = q.trim().toLowerCase();
  if (!text) return true;
  const texts = [f.email, f.workspaceName, f.requestShop, ...(f.botNames ?? [])];
  if (texts.some((t) => !!t && t.toLowerCase().includes(text))) return true;
  if (/[a-z]/.test(text)) return false;
  const d = queryDigits(text);
  if (!d) return false;
  const numbers = [...(f.numbers ?? []), f.requestPhone ?? ""];
  return numbers.some((n) => {
    const local = digitsOf(n).slice(-LOCAL_DIGITS);
    return !!local && local.includes(d);
  });
}

/** One business row: the owner, their workspace (if any) and an open trial request (if any). */
export interface AdminBusiness {
  user: AdminUser;
  ws: AdminWorkspaceDetail | null;
  request: AdminTrialRequest | null;
  /** The workspace name, else the trial request's shop name, else "". */
  name: string;
  /** Every WhatsApp number on the business, digits, no duplicates. */
  numbers: string[];
  search: BusinessSearchFields;
}

/** Joins the three admin reads into one row per account. */
export function buildBusinesses(
  users: AdminUser[],
  workspaces: AdminWorkspaceDetail[],
  requests: AdminTrialRequest[] = [],
): AdminBusiness[] {
  const wsByOwner = new Map(workspaces.map((w) => [w.owner_id, w]));
  const reqByOwner = new Map(requests.map((r) => [r.owner_id, r]));
  return users.map((user) => {
    const ws = wsByOwner.get(user.id) ?? null;
    const request = reqByOwner.get(user.id) ?? null;
    const numbers = [
      ...new Set(
        [
          ...(ws?.live_numbers ?? []),
          ...(ws?.bound_numbers ?? []).map((n) => n.whatsapp_number),
          ...(ws?.bots ?? []).map((b) => b.whatsapp_number ?? ""),
        ].map(digitsOf).filter(Boolean),
      ),
    ];
    const name = shopName(ws, request?.shop_name?.trim() || "");
    return {
      user,
      ws,
      request,
      name,
      numbers,
      search: {
        email: user.email,
        workspaceName: ws?.name,
        botNames: (ws?.bots ?? []).map((b) => b.name),
        numbers,
        requestShop: request?.shop_name,
        requestPhone: request?.whatsapp_phone,
      },
    };
  });
}

export function searchBusinesses(q: string, list: AdminBusiness[]): AdminBusiness[] {
  return list.filter((b) => matchBusiness(q, b.search));
}

/** The query-string key the Businesses list reads on load (`/admin/users?q=…`). */
export const BUSINESS_QUERY = "q";
export const BUSINESSES_HREF = "/admin/users";
export const businessHref = (userId: string, tab = "") =>
  `${BUSINESSES_HREF}/${encodeURIComponent(userId)}${tab ? `#${tab}` : ""}`;
export const businessesSearchHref = (q: string) =>
  q.trim() ? `${BUSINESSES_HREF}?${BUSINESS_QUERY}=${encodeURIComponent(q.trim())}` : BUSINESSES_HREF;

/** The three admin reads behind the Businesses list and the shell search, joined. */
export interface AdminBusinessData {
  businesses: AdminBusiness[];
  workspaceCount: number;
  /** The server's open trial-request count; null when that read failed. */
  openRequests: number | null;
  at: number;
}

/** Shell search reuses a read this fresh; older data is read again (on focus, on open). */
export const BUSINESS_CACHE_MS = 60_000;
let cached: AdminBusinessData | null = null;
let inflight: Promise<AdminBusinessData> | null = null;

/** Reads users + workspaces (both required) and open trial requests (optional), shared by
 *  every admin screen for the session. `maxAgeMs` 0 forces a fresh read. */
export function loadAdminBusinesses(maxAgeMs = BUSINESS_CACHE_MS): Promise<AdminBusinessData> {
  if (cached && Date.now() - cached.at < maxAgeMs) return Promise.resolve(cached);
  if (inflight) return inflight;
  inflight = Promise.all([
    api.adminListUsers(),
    api.adminListWorkspaces(),
    api.adminTrialRequests().catch(() => null),
  ])
    .then(([u, w, r]) => {
      cached = {
        businesses: buildBusinesses(u.users ?? [], w.workspaces ?? [], r?.requests ?? []),
        workspaceCount: (w.workspaces ?? []).length,
        openRequests: r ? (r.open_count ?? 0) : null,
        at: Date.now(),
      };
      return cached;
    })
    .finally(() => {
      inflight = null;
    });
  return inflight;
}

/** After any admin change: read the businesses again so the shell search isn't 60 s stale. */
export function refreshAdminBusinesses(): void {
  loadAdminBusinesses(0).catch(() => undefined);
}
