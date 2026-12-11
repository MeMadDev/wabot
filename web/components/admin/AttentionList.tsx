"use client";

import { useState } from "react";
import Link from "next/link";
import { api, type AdminAttentionItem, type AdminWorkspaceDetail } from "@/lib/api";
import { ADMIN_PAUSED_LABEL, OWNER_OFF_LABEL, shopName, trialDaysLeft, UNNAMED_SHOP } from "@/lib/adminStatus";
import { businessHref, refreshAdminBusinesses } from "@/lib/adminSearch";
import { liveNumberLines, MODE_ON_CONFIRM } from "@/lib/botMode";
import { formatPhone } from "@/lib/customerDisplay";
import { dateIST, dateAfterDaysIST, daysLeftLabel } from "@/lib/pets/format";
import { PET_VERTICAL } from "@/lib/vertical";
import StatusBadge, { type StatusTone } from "@/components/StatusBadge";
import { ConfirmRow, TRIAL_DAYS } from "./adminUi";

// The admin "Needs you" queue (ADMIN_UX_AUDIT §3.2): one row per thing a business needs from
// the operator today, grouped by urgency, each with one action. The server decides what is on
// it (GET /api/admin/attention, B2); this file only words each kind and runs its action.

export type AttentionGroup = "now" | "soon" | "fyi";

export const ATTENTION_GROUPS: { id: AttentionGroup; label: string; tone: StatusTone }[] = [
  { id: "now", label: "Now", tone: "danger" },
  { id: "soon", label: "Soon", tone: "warn" },
  { id: "fyi", label: "FYI", tone: "muted" },
];

export type AttentionAction =
  | { kind: "link"; label: string; href: string }
  | { kind: "start_trial"; workspaceId: string; inPets: boolean; liveLines: string }
  | { kind: "add_messages"; workspaceId: string; messages: number };

export interface AttentionRow {
  key: string;
  group: AttentionGroup;
  business: string;
  /** The business page; the whole row links here. */
  href: string;
  reason: string;
  detail: string;
  quote?: string;
  /** When it happened (RFC 3339), shown as "2 h ago". */
  at?: string;
  action: AttentionAction;
}

/** Rows past this many sit behind "Show all {n}". */
export const ATTENTION_PAGE = 50;
/** One tap from the "Limit reached" row adds this many free messages. */
export const QUICK_TOP_UP = 1000;

const DAY_MS = 86_400_000;
const GROUP_ORDER: Record<AttentionGroup, number> = { now: 0, soon: 1, fyi: 2 };

const open = (ownerId: string, tab?: string): AttentionAction => ({ kind: "link", label: "Open", href: businessHref(ownerId, tab) });

function daysSince(iso: string | undefined, now: number): number | null {
  if (!iso) return null;
  const t = Date.parse(iso);
  return isNaN(t) ? null : Math.floor((now - t) / DAY_MS);
}

/** "just now", "5 min ago", "2 h ago", "3 days ago"; "" for a bad timestamp. */
export function agoLabel(iso?: string, now: number = Date.now()): string {
  if (!iso) return "";
  const t = Date.parse(iso);
  if (isNaN(t)) return "";
  const min = Math.max(0, Math.round((now - t) / 60_000));
  if (min < 1) return "just now";
  if (min < 60) return `${min} min ago`;
  const h = Math.round(min / 60);
  if (h < 24) return `${h} h ago`;
  const d = Math.round(h / 24);
  return `${d} ${d === 1 ? "day" : "days"} ago`;
}

const daysAgo = (n: number) => (n <= 0 ? "today" : `${n} ${n === 1 ? "day" : "days"} ago`);

const num = (n?: number) => (n ?? 0).toLocaleString("en-IN");

type B2Make = (i: AdminAttentionItem, ctx: { wsById: Map<string, AdminWorkspaceDetail>; now: number }) =>
  Pick<AttentionRow, "reason" | "detail" | "action" | "href"> & Partial<Pick<AttentionRow, "quote" | "at">>;

const numberOf = (i: AdminAttentionItem) => (i.whatsapp_number ? formatPhone(i.whatsapp_number) : "its number");
const isPetSku = (i: AdminAttentionItem) => (i.vertical ?? "") === PET_VERTICAL || (i.sku ?? "").startsWith("pet");

/** Row text and action per B2 kind. A kind not listed here is skipped. */
const B2_ROWS: Record<string, B2Make> = {
  trial_request: (i, { wsById }) => {
    const ws = i.workspace_id ? wsById.get(i.workspace_id) : undefined;
    return {
      reason: "Trial request",
      detail: `${i.shop_name || i.business}${i.city ? `, ${i.city}` : ""} asked for a free trial`,
      quote: i.note?.trim() || undefined,
      href: businessHref(i.owner_id, "pet-shop"),
      action: i.workspace_id
        ? { kind: "start_trial", workspaceId: i.workspace_id, inPets: (i.vertical ?? "") === PET_VERTICAL, liveLines: ws ? liveNumberLines(ws.bots, "", "Pets") : "" }
        : open(i.owner_id, "pet-shop"),
    };
  },
  limit_reached: (i) => ({
    reason: "Limit reached",
    detail: `Message limit reached (${num(i.used)} of ${num(i.limit)}). The bot stopped replying.`,
    href: businessHref(i.owner_id, "whatsapp"),
    action: i.workspace_id ? { kind: "add_messages", workspaceId: i.workspace_id, messages: QUICK_TOP_UP } : open(i.owner_id, "whatsapp"),
  }),
  number_not_live: (i) => ({
    reason: "Number connected, not live",
    detail: `${i.bot_name ? `${i.bot_name} on ` : ""}${numberOf(i)} is connected but WhatsApp isn't live, so customers get no replies.`,
    href: businessHref(i.owner_id, "access"),
    action: open(i.owner_id, "access"),
  }),
  sends_failing: (i) => ({
    reason: "Sends failing",
    detail: `${num(i.failed)} WhatsApp messages failed in the last 24 hours${i.top_reason ? ` · mostly ${i.top_reason}` : ""}`,
    href: businessHref(i.owner_id, "whatsapp"),
    action: open(i.owner_id, "whatsapp"),
  }),
  trial_ending: (i, { now }) => {
    const left = trialDaysLeft(i.ends_at, i.days_left, new Date(now));
    return {
      reason: "Trial ending",
      detail: `Free trial ends ${dateIST(i.ends_at) || "soon"}${left != null ? ` (${daysLeftLabel(left)})` : ""}`,
      href: businessHref(i.owner_id, "pet-shop"),
      action: { kind: "link", label: "Extend…", href: businessHref(i.owner_id, "pet-shop") },
      at: undefined,
    };
  },
  usage_high: (i) => ({
    reason: i.limit ? `${Math.floor(((i.used ?? 0) / i.limit) * 100)}% of messages used` : "Messages running low",
    detail: `${num(i.used)} of ${num(i.limit)} messages used this month`,
    href: businessHref(i.owner_id, "whatsapp"),
    action: open(i.owner_id, "whatsapp"),
  }),
  renewal_due: (i) => ({
    reason: "Renewal due",
    detail: `Plan ends ${dateIST(i.ends_at) || "soon"} and won't renew on its own`,
    href: businessHref(i.owner_id, "access"),
    action: open(i.owner_id, "access"),
    at: undefined,
  }),
  bot_disabled: (i) => ({
    reason: i.paused_by_admin ? ADMIN_PAUSED_LABEL : OWNER_OFF_LABEL,
    detail: i.paused_by_admin
      ? `${i.bot_name || "The bot"} is paused by SmartSeller. Customers on ${numberOf(i)} get no replies until you resume it.`
      : `${i.bot_name || "The bot"} is off: the owner turned it off. Customers on ${numberOf(i)} get no replies.`,
    href: businessHref(i.owner_id, "whatsapp"),
    action: open(i.owner_id, "whatsapp"),
  }),
  trial_ended: (i) => ({
    reason: "Trial ended",
    detail: `Free trial ended ${dateIST(i.ends_at) || "recently"}. ${isPetSku(i) ? "Pet tools and WhatsApp replies are off." : "WhatsApp replies are off."}`,
    href: businessHref(i.owner_id, "pet-shop"),
    action: open(i.owner_id, "pet-shop"),
    at: i.ends_at || i.since,
  }),
  never_signed_in: (i, { now }) => {
    const d = daysSince(i.since, now);
    return {
      reason: "Never logged in",
      detail: d != null ? `Signed up ${daysAgo(d)} and hasn't logged in` : "Signed up and hasn't logged in",
      href: businessHref(i.owner_id),
      action: open(i.owner_id),
    };
  },
  not_set_up: (i) => {
    const pets = i.signup_vertical === PET_VERTICAL;
    return {
      reason: pets ? "Pet shop, not set up" : "Not set up",
      detail: pets ? "Signed up from the pets page. Pet tools aren't on." : "Signed up but hasn't set up a bot yet.",
      href: businessHref(i.owner_id, pets ? "pet-shop" : undefined),
      action: open(i.owner_id, pets ? "pet-shop" : undefined),
    };
  },
};

const isGroup = (g: string): g is AttentionGroup => g in GROUP_ORDER;

/** Rows from GET /api/admin/attention (B2). */
export function attentionRows(items: AdminAttentionItem[], workspaces: AdminWorkspaceDetail[] | null = null, now: number = Date.now()): AttentionRow[] {
  const ctx = { wsById: new Map((workspaces ?? []).map((w) => [w.id, w])), now };
  return items.flatMap((i, n) => {
    const make = B2_ROWS[i.kind];
    if (!make || !isGroup(i.severity)) return [];
    const ws = i.workspace_id ? ctx.wsById.get(i.workspace_id) : undefined;
    return [{
      key: `b2:${i.kind}:${i.owner_id}:${i.bot_id ?? i.request_id ?? n}`,
      group: i.severity,
      business: i.business?.trim() || shopName(ws, i.owner_email || ws?.owner_email || UNNAMED_SHOP),
      at: i.since,
      ...make(i, ctx),
    }];
  });
}

/** Urgency first, then newest. */
export function sortAttention(rows: AttentionRow[]): AttentionRow[] {
  return [...rows].sort(
    (a, b) => GROUP_ORDER[a.group] - GROUP_ORDER[b.group] || (Date.parse(b.at ?? "") || 0) - (Date.parse(a.at ?? "") || 0),
  );
}

const actionClass =
  "inline-flex min-h-11 w-full items-center justify-center rounded-lg px-3 text-xs font-semibold transition-all disabled:opacity-40 disabled:cursor-not-allowed sm:min-h-8 sm:w-auto";

export default function AttentionList({
  rows,
  onChanged,
}: {
  rows: AttentionRow[];
  /** Reload the sources after an action changed something. */
  onChanged: () => void;
}) {
  const [showAll, setShowAll] = useState(false);
  const [confirm, setConfirm] = useState<string | null>(null);
  const [busy, setBusy] = useState<string | null>(null);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);

  const sorted = sortAttention(rows);
  const visible = showAll ? sorted : sorted.slice(0, ATTENTION_PAGE);

  const run = async (row: AttentionRow, work: () => Promise<string>) => {
    setConfirm(null);
    setBusy(row.key);
    setNotice(null);
    try {
      setNotice({ ok: true, text: await work() });
      refreshAdminBusinesses();
      onChanged();
    } catch (e) {
      setNotice({ ok: false, text: `${row.business}: ${e instanceof Error ? e.message : "that didn't work"}. Nothing was changed.` });
    } finally {
      setBusy(null);
    }
  };

  const confirmFor = (row: AttentionRow) => {
    const a = row.action;
    if (a.kind === "start_trial") {
      const ends = dateAfterDaysIST(TRIAL_DAYS.short);
      const text = a.inPets
        ? `Start a ${TRIAL_DAYS.short}-day free trial for ${row.business}? Pet tools and WhatsApp replies switch on until ${ends}.`
        : [MODE_ON_CONFIRM, a.liveLines, `The free trial runs until ${ends}.`].filter(Boolean).join(" ");
      return (
        <ConfirmRow
          text={text}
          confirmLabel={a.inPets ? "Start trial" : "Start trial and switch to Pets"}
          tone="brand"
          onCancel={() => setConfirm(null)}
          onConfirm={() =>
            run(row, async () => {
              const r = await api.adminStartPetTrial(a.workspaceId, TRIAL_DAYS.short);
              return `${row.business}: free trial on until ${dateIST(r.ends_at)}. Extend or end it on their Pet shop tab.`;
            })
          }
        />
      );
    }
    if (a.kind === "add_messages") {
      const n = a.messages.toLocaleString("en-IN");
      return (
        <ConfirmRow
          text={`Add ${n} free messages to ${row.business} for this month? This can't be taken back.`}
          confirmLabel={`Add ${n} messages`}
          onCancel={() => setConfirm(null)}
          onConfirm={() =>
            run(row, async () => {
              const u = await api.adminAddMessages(a.workspaceId, a.messages);
              return `${row.business}: ${n} messages added. ${u.remaining.toLocaleString("en-IN")} left this month.`;
            })
          }
        />
      );
    }
    return null;
  };

  return (
    <div>
      {notice && (
        <p
          role="status"
          className="mb-3 rounded-xl px-4 py-2.5 text-sm"
          style={
            notice.ok
              ? { backgroundColor: "var(--success-soft)", border: "1px solid var(--success-border)", color: "var(--text-primary)" }
              : { backgroundColor: "var(--danger-soft)", border: "1px solid var(--danger-border)", color: "var(--text-primary)" }
          }
        >
          {notice.text}
        </p>
      )}
      <div className="space-y-5">
        {ATTENTION_GROUPS.map((g) => {
          const all = sorted.filter((r) => r.group === g.id);
          const shown = visible.filter((r) => r.group === g.id);
          if (all.length === 0) return null;
          return (
            <section key={g.id} aria-labelledby={`attn-${g.id}`}>
              <h3 id={`attn-${g.id}`} className="mb-2 flex items-center gap-2 text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>
                <StatusBadge tone={g.tone}>{g.label}</StatusBadge>
                <span>{all.length}</span>
              </h3>
              {shown.length > 0 && (
                <ul className="overflow-hidden rounded-2xl" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
                  {shown.map((row, i) => (
                    <li
                      key={row.key}
                      className="relative px-4 py-3 transition-colors hover:bg-[var(--bg-hover)]"
                      style={i > 0 ? { borderTop: "1px solid var(--border-soft)" } : undefined}
                    >
                      <div className="flex flex-col gap-3 sm:flex-row sm:items-center">
                        <div className="min-w-0 flex-1">
                          <div className="flex min-w-0 items-center gap-2">
                            <Link
                              href={row.href}
                              title={row.business}
                              className="flex min-h-11 min-w-0 items-center text-sm font-semibold after:absolute after:inset-0 after:content-[''] sm:min-h-0"
                              style={{ color: "var(--text-primary)" }}
                            >
                              <span className="truncate">{row.business}</span>
                            </Link>
                            <StatusBadge tone={g.tone}>{row.reason}</StatusBadge>
                          </div>
                          <p className="mt-0.5 text-xs break-words" style={{ color: "var(--text-secondary)" }}>
                            {row.detail}
                            {row.at && <span style={{ color: "var(--text-muted)" }}> · {agoLabel(row.at)}</span>}
                          </p>
                          {row.quote && (
                            <p className="mt-0.5 truncate text-xs" title={row.quote} style={{ color: "var(--text-muted)" }}>
                              &ldquo;{row.quote}&rdquo;
                            </p>
                          )}
                        </div>
                        <div className="relative z-10 shrink-0">
                          {row.action.kind === "link" ? (
                            <Link href={row.action.href} className={actionClass} style={{ backgroundColor: "var(--brand-soft)", color: "var(--text-primary)" }}>
                              {row.action.label}
                            </Link>
                          ) : (
                            <button
                              type="button"
                              className={`${actionClass} text-white`}
                              disabled={busy !== null}
                              aria-busy={busy === row.key}
                              aria-expanded={confirm === row.key}
                              onClick={() => { setNotice(null); setConfirm(confirm === row.key ? null : row.key); }}
                              style={{ backgroundColor: "var(--brand)" }}
                            >
                              {busy === row.key
                                ? "Working…"
                                : row.action.kind === "start_trial"
                                  ? `Start ${TRIAL_DAYS.short}-day trial`
                                  : `Add ${row.action.messages.toLocaleString("en-IN")} messages`}
                            </button>
                          )}
                        </div>
                      </div>
                      {confirm === row.key && <div className="relative z-10">{confirmFor(row)}</div>}
                    </li>
                  ))}
                </ul>
              )}
            </section>
          );
        })}
      </div>
      {!showAll && sorted.length > ATTENTION_PAGE && (
        <button
          type="button"
          onClick={() => setShowAll(true)}
          className="mt-4 min-h-11 w-full rounded-xl text-sm font-semibold sm:w-auto sm:px-4"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)", color: "var(--text-primary)" }}
        >
          Show all {sorted.length}
        </button>
      )}
    </div>
  );
}

/** Loading placeholder: 4 skeleton rows. */
export function AttentionSkeleton() {
  return (
    <div className="overflow-hidden rounded-2xl" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }} aria-busy="true">
      {[0, 1, 2, 3].map((i) => (
        <div key={i} className="px-4 py-3" style={i > 0 ? { borderTop: "1px solid var(--border-soft)" } : undefined}>
          <div className="h-4 w-1/2 rounded animate-pulse" style={{ backgroundColor: "var(--bg-hover)" }} />
          <div className="mt-2 h-3 w-3/4 rounded animate-pulse" style={{ backgroundColor: "var(--bg-hover)" }} />
        </div>
      ))}
    </div>
  );
}
