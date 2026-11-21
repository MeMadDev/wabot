"use client";

import { useEffect, useState } from "react";
import { api, type WhatsAppUsage } from "@/lib/api";

// Admin: a workspace's WhatsApp messages this month + a free top-up (friends &
// family / support). Paid customers buy packs themselves from the CRM popup.
const QUICK = [1000, 5000, 10000];

export default function WhatsAppUsageCard({ workspaceId }: { workspaceId: string }) {
  const [u, setU] = useState<WhatsAppUsage | null>(null);
  const [amount, setAmount] = useState("1000");
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  useEffect(() => {
    api.adminWorkspaceUsage(workspaceId).then(setU).catch(() => {/* Postgres only */});
  }, [workspaceId]);

  const add = async (n: number) => {
    if (!Number.isInteger(n) || n < 1) {
      setMsg({ ok: false, text: "Enter a whole number of messages." });
      return;
    }
    setBusy(true);
    setMsg(null);
    try {
      setU(await api.adminAddMessages(workspaceId, n));
      setMsg({ ok: true, text: `Added ${n.toLocaleString("en-IN")} free messages for this month.` });
    } catch (e) {
      setMsg({ ok: false, text: (e as Error).message });
    } finally {
      setBusy(false);
    }
  };

  if (!u) return null;
  const pct = u.limit > 0 ? Math.min(100, Math.round((u.used / u.limit) * 100)) : 0;
  const barColor = u.remaining <= 0 ? "var(--danger)" : pct >= 80 ? "var(--warn)" : "var(--success)";

  return (
    <section className="rounded-2xl p-5 space-y-4" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      <div className="flex items-center justify-between">
        <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>WhatsApp messages · {u.month}</h2>
        <span className="text-xs font-semibold" style={{ color: u.live ? "var(--success)" : "var(--text-muted)" }}>
          {u.live ? "Live" : "Not live — test only"}
        </span>
      </div>
      <div>
        <div className="flex justify-between text-xs mb-1.5" style={{ color: "var(--text-secondary)" }}>
          <span>
            {u.used.toLocaleString("en-IN")} of {u.limit.toLocaleString("en-IN")} used
            {u.extra > 0 && ` (${u.included.toLocaleString("en-IN")} included + ${u.extra.toLocaleString("en-IN")} extra)`}
          </span>
          <span>{u.remaining.toLocaleString("en-IN")} left</span>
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
      <div className="flex flex-wrap items-center gap-2">
        <span className="text-xs" style={{ color: "var(--text-muted)" }}>Add free messages:</span>
        {QUICK.map((n) => (
          <button
            key={n}
            onClick={() => add(n)}
            disabled={busy}
            className="rounded-lg px-3 py-1.5 text-xs font-semibold disabled:opacity-40"
            style={{ backgroundColor: "var(--brand-soft)", color: "var(--text-primary)" }}
          >
            +{n.toLocaleString("en-IN")}
          </button>
        ))}
        <input
          value={amount}
          onChange={(e) => setAmount(e.target.value)}
          inputMode="numeric"
          aria-label="Messages to add"
          className="w-24 rounded-lg px-2 py-1.5 text-xs"
          style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)", color: "var(--text-primary)" }}
        />
        <button
          onClick={() => add(Number(amount))}
          disabled={busy}
          className="rounded-lg px-3 py-1.5 text-xs font-semibold text-white disabled:opacity-40"
          style={{ backgroundColor: "var(--brand)" }}
        >
          {busy ? "…" : "Add"}
        </button>
      </div>
      {msg && (
        <p className="text-xs" role="status" style={{ color: msg.ok ? "var(--success)" : "var(--danger)" }}>{msg.text}</p>
      )}
    </section>
  );
}
