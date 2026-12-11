"use client";

import type { AdminWorkspacePet } from "@/lib/api";
import { RECEIPT_REASONS, reasonCopyShort } from "@/lib/pets/receipt";
import { PET_VERTICAL } from "@/lib/vertical";

// Admin: can this shop's counter-bill receipts go out, and what happened in the last 7
// days (GET /api/admin/workspaces/{wsID}/pet, loaded by PetShopAdminCard). Each unmet
// prerequisite says who fixes it and how, in the server's fix order.

type Check = { key: string; label: string; ok: boolean; fix?: string };

const SETTINGS_PATH = "Settings → WhatsApp receipts";

function templateFix(h: AdminWorkspacePet): string {
  switch (h.receipt_template) {
    case "not_submitted":
      return `Shop: ${SETTINGS_PATH} → Submit for WhatsApp approval.`;
    case "waiting_for_approval":
      return "Meta is reviewing it (about a day). Nothing to do yet.";
    case "rejected":
      return `Rejected by Meta. Shop: ${SETTINGS_PATH} → Submit again for WhatsApp approval.`;
    default:
      return `Approved, but Meta changed its category or wording, so it can't be used as a receipt. Shop: ${SETTINGS_PATH} → check the status.`;
  }
}

function checklist(h: AdminWorkspacePet, ownWhatsApp: boolean): Check[] {
  const blocked = (code: string) => h.blockers.includes(code);
  const trial = h.period === "trial";
  // One price: live pet tools are themselves a live WhatsApp plan.
  const coveredBy = h.live && !ownWhatsApp ? (trial ? " — covered by the Pets trial" : " — covered by SmartSeller Pets") : "";
  const rows: Check[] = [
    {
      key: "pet_shop_not_live",
      label: "Pet tools are on (free trial or active)",
      ok: !blocked("pet_shop_not_live"),
      fix: h.pet_tools === "test"
        ? "You: start a free trial above. Setup only never sends receipts."
        : trial
          ? "The free trial has ended. You: start a new trial above."
          : "You: start a free trial above. Setup only unlocks the screens — it never sends.",
    },
    {
      key: "whatsapp_not_live",
      label: `WhatsApp plan is live${blocked("whatsapp_not_live") ? "" : coveredBy}`,
      ok: !blocked("whatsapp_not_live"),
      fix: "You: start a free trial above — it includes WhatsApp replies, no separate WhatsApp grant needed.",
    },
  ];
  if (!blocked("whatsapp_not_live")) {
    rows.push({
      key: "quota_exhausted",
      label: "Messages left this month",
      ok: !blocked("quota_exhausted"),
      fix: "Message limit reached this month — add messages on the WhatsApp tab.",
    });
  }
  rows.push(
    {
      key: "whatsapp_not_connected",
      label: "WhatsApp number is connected",
      ok: !blocked("whatsapp_not_connected"),
      fix: "Shop: Connect WhatsApp in setup.",
    },
    {
      key: "shop_name_missing",
      label: "Shop name is set",
      ok: !blocked("shop_name_missing"),
      fix: "Shop: add the shop name in Settings. It prints on every receipt.",
    },
    {
      key: "template_not_approved",
      label: "Receipt message is approved by WhatsApp",
      ok: !blocked("template_not_approved"),
      fix: templateFix(h),
    },
  );
  const known = new Set(rows.map((r) => r.key));
  for (const code of h.blockers) {
    if (!known.has(code)) rows.push({ key: code, label: reasonLabel(code), ok: false, fix: "Not a known blocker — ask engineering." });
  }
  return rows;
}

const n = (v: number) => v.toLocaleString("en-IN");

/** Never a raw code on screen: an unknown one reads as words ("not_on_whatsapp" → "Not on whatsapp"). */
function reasonLabel(code: string): string {
  if (code in RECEIPT_REASONS) return reasonCopyShort(code).copy;
  const words = code.replace(/[_-]+/g, " ").trim();
  return words ? `Other reason: ${words.charAt(0).toUpperCase()}${words.slice(1)}` : "Other reason";
}

function Mark({ ok }: { ok: boolean }) {
  return (
    <span
      className="mt-0.5 grid h-5 w-5 shrink-0 place-items-center rounded-full"
      style={{ backgroundColor: ok ? "var(--success-soft)" : "var(--danger-soft)", color: ok ? "var(--success)" : "var(--danger)" }}
    >
      <svg className="h-3 w-3" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={3} strokeLinecap="round" strokeLinejoin="round" aria-hidden>
        {ok ? <path d="M5 12.5 10 17.5 19 7.5" /> : <path d="M6 6l12 12M18 6 6 18" />}
      </svg>
      <span className="sr-only">{ok ? "Done" : "Not done"}</span>
    </span>
  );
}

function Tile({ label, value, sub, allTime }: { label: string; value: string; sub?: string; allTime?: number }) {
  return (
    <div className="rounded-xl px-3 py-2.5" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border-soft)" }}>
      <p className="text-[11px] font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>{label}</p>
      <p className="mt-0.5 text-base font-bold" style={{ color: "var(--text-primary)" }}>{value}</p>
      {sub && <p className="text-xs" style={{ color: "var(--text-secondary)" }}>{sub}</p>}
      {allTime !== undefined && <p className="text-[11px]" style={{ color: "var(--text-muted)" }}>{n(allTime)} all time</p>}
    </div>
  );
}

function Skeleton() {
  return (
    <div className="space-y-2" aria-busy="true" aria-label="Loading receipts health">
      {[0, 1, 2, 3].map((i) => (
        <div key={i} className="h-9 rounded-xl animate-pulse" style={{ backgroundColor: "var(--bg-hover)" }} />
      ))}
    </div>
  );
}

export default function PetPilotHealth({
  health,
  loading,
  failed,
  ownWhatsApp,
  onReload: load,
}: {
  health: AdminWorkspacePet | null;
  loading: boolean;
  failed: boolean;
  /** The shop has its own live WhatsApp / All-Access plan (apart from SmartSeller Pets). */
  ownWhatsApp: boolean;
  onReload: () => void;
}) {
  if (failed) {
    return (
      <div
        role="alert"
        className="flex items-center justify-between gap-3 rounded-xl px-4 py-3"
        style={{ backgroundColor: "var(--danger-soft)", border: "1px solid var(--danger-border)" }}
      >
        <p className="text-xs" style={{ color: "var(--text-secondary)" }}>Couldn&apos;t load this shop&apos;s receipts health.</p>
        <button
          type="button"
          onClick={load}
          className="shrink-0 rounded-lg px-3 py-1.5 text-xs font-semibold"
          style={{ backgroundColor: "var(--bg-card)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
        >
          Retry
        </button>
      </div>
    );
  }
  if (!health) return <Skeleton />;

  const rows = checklist(health, ownWhatsApp);
  const left = rows.filter((r) => !r.ok).length;

  return (
    <div className="space-y-4" style={{ opacity: loading ? 0.6 : 1 }} aria-busy={loading}>
      <div className="space-y-2">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h3 className="text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Receipts readiness</h3>
          <button type="button" onClick={load} disabled={loading} className="-my-3 inline-flex min-h-11 items-center text-xs font-semibold disabled:opacity-50 sm:my-0 sm:min-h-0" style={{ color: "var(--brand)" }}>
            {loading ? "Checking…" : "Check again"}
          </button>
        </div>
        <p
          className="rounded-xl px-4 py-2.5 text-sm font-semibold"
          style={
            health.receipts_ready
              ? { backgroundColor: "var(--success-soft)", color: "var(--success)" }
              : { backgroundColor: "var(--warn-soft)", color: "var(--warn)" }
          }
        >
          {health.receipts_ready
            ? "Receipts are sending"
            : left > 0
              ? `Receipts are not sending yet — ${left} ${left === 1 ? "thing" : "things"} left`
              : "Receipts are not sending yet"}
        </p>
        <ul className="rounded-xl" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border-soft)" }}>
          {rows.map((r, i) => (
            <li key={r.key} className="flex items-start gap-2.5 px-4 py-2.5" style={{ borderTop: i ? "1px solid var(--border-soft)" : undefined }}>
              <Mark ok={r.ok} />
              <div className="min-w-0">
                <p className="text-sm break-words" style={{ color: r.ok ? "var(--text-secondary)" : "var(--text-primary)", fontWeight: r.ok ? 400 : 600 }}>{r.label}</p>
                {!r.ok && r.fix && <p className="mt-0.5 text-xs" style={{ color: "var(--text-secondary)" }}>{r.fix}</p>}
              </div>
            </li>
          ))}
        </ul>
        <p className="text-xs" style={{ color: "var(--text-muted)" }}>
          {health.vertical === PET_VERTICAL
            ? "The owner's CRM is in Pets mode."
            : "The owner's CRM is in Products mode. Receipts still go from the Pets bot; the owner sees the pet screens only in Pets mode."}
        </p>
        {!health.template_synced && health.whatsapp_connected && (
          <p className="text-xs" style={{ color: "var(--text-muted)" }}>
            Showing the last receipt-message status we have — WhatsApp is checked at most once a minute.
          </p>
        )}
      </div>

      <PetWeekSummary health={health} />
    </div>
  );
}

/** The shop's last 7 days (bills, customers, pets, reminders, receipts). Also on the
 *  business page's Overview tab. */
export function PetWeekSummary({ health }: { health: AdminWorkspacePet }) {
  const week = health.last_7_days;
  const reasons = Object.entries(week.receipts_failed_by_reason ?? {}).sort((a, b) => b[1] - a[1]);
  return (
    <div className="space-y-2">
      <h3 className="text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Last 7 days</h3>
      <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
        <Tile
          label="Bills"
          value={week.bills > 0 ? n(week.bills) : "No bills yet"}
          sub={week.bills > 0 ? `${week.total} billed` : undefined}
        />
        <Tile label="Customers added" value={n(week.customers)} allTime={health.totals.customers} />
        <Tile label="Pets added" value={n(week.pets)} allTime={health.totals.pets} />
        <Tile label="Reminders: said yes" value={n(week.consents_yes)} allTime={health.totals.consents_yes} />
        <Tile label="Reminders: stopped" value={n(week.consents_stopped)} allTime={health.totals.consents_stopped} />
      </div>
      {week.bills > 0 && (
        <div className="rounded-xl px-4 py-3" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border-soft)" }}>
          <p className="text-[11px] font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Receipts</p>
          <dl className="mt-1.5 grid grid-cols-2 gap-x-4 gap-y-1.5 sm:grid-cols-4">
            {[
              { label: "Sent", value: week.receipts_sent, color: "var(--success)" },
              { label: "On the way", value: week.receipts_on_the_way, color: "var(--text-primary)" },
              { label: "Failed", value: week.receipts_failed, color: week.receipts_failed > 0 ? "var(--danger)" : "var(--text-primary)" },
              { label: "Not needed", value: week.receipts_not_needed, color: "var(--text-primary)" },
            ].map((s) => (
              <div key={s.label}>
                <dd className="text-base font-bold" style={{ color: s.color }}>{n(s.value)}</dd>
                <dt className="text-xs" style={{ color: "var(--text-secondary)" }}>{s.label}</dt>
              </div>
            ))}
          </dl>
          {reasons.length > 0 && (
            <div className="mt-3 pt-3" style={{ borderTop: "1px solid var(--border-soft)" }}>
              <p className="text-xs font-semibold" style={{ color: "var(--text-secondary)" }}>Why receipts failed</p>
              <ul className="mt-1 space-y-1">
                {reasons.map(([code, count]) => (
                  <li key={code} className="flex items-start gap-2 text-xs" style={{ color: "var(--text-secondary)" }}>
                    <span className="w-8 shrink-0 text-right font-semibold tabular-nums" style={{ color: "var(--text-primary)" }}>{n(count)}</span>
                    <span className="min-w-0 break-words">{reasonLabel(code)}</span>
                  </li>
                ))}
              </ul>
            </div>
          )}
        </div>
      )}
    </div>
  );
}
