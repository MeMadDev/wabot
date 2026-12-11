"use client";

import { useState } from "react";
import { api, type WhatsAppUsage } from "@/lib/api";
import { refreshAdminBusinesses } from "@/lib/adminSearch";
import { USAGE_WARN_SHARE } from "@/lib/adminStatus";
import { ADMIN_BUTTON, ConfirmRow, type Msg } from "./adminUi";

// Admin: a workspace's WhatsApp messages this month + a free top-up (friends &
// family / support). Paid customers buy packs themselves from the CRM popup. A top-up
// can't be taken back (no subtract endpoint), so it is typed, never one tap, and asks first.
/** Largest free top-up in one go (ADMIN_UX_AUDIT §3.4). */
export const MAX_TOPUP = 50_000;

const n = (v: number) => v.toLocaleString("en-IN");

/** "2026-12" → "December 2026"; anything else as given. */
export function monthLabel(month: string): string {
  const m = /^(\d{4})-(\d{2})$/.exec(month);
  if (!m) return month;
  return new Date(Date.UTC(Number(m[1]), Number(m[2]) - 1, 15)).toLocaleString("en-IN", { month: "long", year: "numeric", timeZone: "UTC" });
}

/** Only a plain positive whole number: "-5", "2.5", "1e3" or "1,000" are refused, never rewritten. */
function customError(raw: string): string | null {
  if (!/^\d+$/.test(raw.trim())) return "Enter a whole number of messages, digits only (like 1000).";
  const v = Number(raw);
  if (v < 1) return "Add at least 1 message.";
  if (v > MAX_TOPUP) return `Add at most ${n(MAX_TOPUP)} messages at a time.`;
  return null;
}

export default function WhatsAppUsageCard({
  workspaceId,
  shopName,
  usage: u,
  onUsage,
  ask: initialAsk = null,
}: {
  workspaceId: string;
  shopName: string;
  usage: WhatsAppUsage;
  onUsage: (u: WhatsAppUsage) => void;
  /** Open with this amount's confirm already showing (a "Needs attention" row's action). */
  ask?: number | null;
}) {
  const [amount, setAmount] = useState("");
  const [amountErr, setAmountErr] = useState<string | null>(null);
  const [ask, setAsk] = useState<number | null>(initialAsk);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<Msg | null>(null);

  const add = async (v: number) => {
    setAsk(null);
    setBusy(true);
    setMsg(null);
    try {
      onUsage(await api.adminAddMessages(workspaceId, v));
      refreshAdminBusinesses();
      setAmount("");
      setMsg({ ok: true, text: `Added ${n(v)} free messages to ${shopName} for ${monthLabel(u.month)}.` });
    } catch (e) {
      setMsg({ ok: false, text: `${(e as Error).message || "Couldn't reach the server"}. Nothing was added.` });
    } finally {
      setBusy(false);
    }
  };

  const askCustom = () => {
    const err = customError(amount);
    setAmountErr(err);
    if (err) return;
    setMsg(null);
    setAsk(Number(amount));
  };

  const pct = u.limit > 0 ? Math.min(100, Math.round((u.used / u.limit) * 100)) : 0;
  const barColor = u.remaining <= 0 ? "var(--danger)" : pct >= USAGE_WARN_SHARE * 100 ? "var(--warn)" : "var(--success)";

  return (
    <section className="rounded-2xl p-5 space-y-4" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>WhatsApp messages · {monthLabel(u.month)}</h2>
        <span className="text-xs font-semibold" style={{ color: u.live ? "var(--success)" : "var(--text-muted)" }}>
          {u.live ? "Live" : "Not live — test only"}
        </span>
      </div>
      <div>
        <div className="flex flex-wrap justify-between gap-x-3 text-xs mb-1.5" style={{ color: "var(--text-secondary)" }}>
          <span>
            {n(u.used)} of {n(u.limit)} used
            {u.extra > 0 && ` (${n(u.included)} included + ${n(u.extra)} extra)`}
          </span>
          <span>{n(u.remaining)} left</span>
        </div>
        <div className="h-2 rounded-full overflow-hidden" style={{ backgroundColor: "var(--bg-app)" }}>
          <div className="h-full rounded-full" style={{ width: `${pct}%`, backgroundColor: barColor }} />
        </div>
        {u.live && u.remaining <= 0 && (
          <p className="mt-2 text-xs font-medium" style={{ color: "var(--danger)" }}>
            Limit reached — the bot has stopped replying until messages are added.
          </p>
        )}
        {!u.enforced && (
          <p className="mt-2 text-xs" style={{ color: "var(--warn)" }}>Limits are switched off on the server (WHATSAPP_ENFORCE_PLAN=off).</p>
        )}
      </div>
      <div className="space-y-2">
        <p className="text-xs font-semibold" style={{ color: "var(--text-muted)" }}>Add free messages</p>
        <div className="flex flex-wrap items-end gap-2">
          <form
            className="flex items-end gap-2"
            noValidate
            onSubmit={(e) => {
              e.preventDefault();
              askCustom();
            }}
          >
            <label className="flex flex-col gap-1 text-xs" style={{ color: "var(--text-secondary)" }}>
              Custom amount
              <input
                value={amount}
                onChange={(e) => {
                  const v = e.target.value;
                  setAmount(v);
                  setAmountErr(v.trim() && !/^\d+$/.test(v.trim()) ? customError(v) : null);
                }}
                inputMode="numeric"
                placeholder={`1 to ${n(MAX_TOPUP)}`}
                aria-invalid={!!amountErr}
                aria-describedby={amountErr ? "topup-err" : undefined}
                className="w-32 min-h-11 sm:min-h-8 rounded-lg px-2 text-sm focus:outline-none"
                style={{ backgroundColor: "var(--bg-app)", border: `1px solid ${amountErr ? "var(--danger-border)" : "var(--border)"}`, color: "var(--text-primary)" }}
              />
            </label>
            <button
              type="submit"
              disabled={busy || !amount.trim()}
              className={`${ADMIN_BUTTON} text-white disabled:opacity-40 disabled:cursor-not-allowed`}
              style={{ backgroundColor: "var(--brand)" }}
            >
              {busy ? "Adding…" : "Add…"}
            </button>
          </form>
        </div>
        {amountErr && (
          <p id="topup-err" className="text-xs" style={{ color: "var(--danger)" }}>{amountErr}</p>
        )}
        {ask !== null && (
          <ConfirmRow
            text={`Add ${n(ask)} free messages to ${shopName} for ${monthLabel(u.month)}? This can't be taken back.`}
            confirmLabel={`Add ${n(ask)} messages`}
            tone="brand"
            onConfirm={() => void add(ask)}
            onCancel={() => setAsk(null)}
          />
        )}
      </div>
      {msg && (
        <p className="text-xs" role="status" style={{ color: msg.ok ? "var(--success)" : "var(--danger)" }}>{msg.text}</p>
      )}
    </section>
  );
}
