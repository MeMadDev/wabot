"use client";

import { useState } from "react";
import Link from "next/link";
import type { BillingOverview, BillingRecord, Entitlement, ProductPrice, SubscriptionDetail, WhatsAppUsage } from "@/lib/api";
import { PET_SHOP_SKU, PRODUCT_MAP, planDisplayName, type ProductSku } from "@/lib/products";
import { isAdminGranted, isLiveState, isPetTrial } from "@/lib/entitlements";
import { dateIST, daysLeftIST, NO_AMOUNT } from "@/lib/pets/format";
import { TRIAL_COPY, TRIAL_STAGE, type PetTrialStage } from "@/lib/pets/trial";
import { useVertical } from "@/components/VerticalProvider";
import { useTrialRequest } from "@/components/pets/useTrialRequest";
import StatusBadge, { GRANTED_STATE, type StatusTone } from "@/components/StatusBadge";
import { SUPPORT_EMAIL } from "@/lib/config";
import { TERM_LABEL, termTotal, type Term } from "@/lib/pricing";
import { PACK_CHOICES, buyMessagePacks } from "@/lib/messagePacks";
import { isRefundOwed } from "@/lib/billingLedger";

// "My subscription" — the top of /billing: what the workspace has bought (dates,
// amounts, renewal), this month's WhatsApp messages, add-a-pack, and history.
// All numbers come from /api/billing/overview + /api/usage/whatsapp; the plan
// picker below it stays the one place to buy or change a plan.

const DAY_MS = 86_400_000;

function rupees(paise?: number) {
  return paise == null ? NO_AMOUNT : `₹${Math.round(paise / 100).toLocaleString("en-IN")}`;
}
/** "25 Dec 2026" in IST (the same dates as the pet screens), "—" when unknown. */
function fmtDate(iso?: string) {
  return dateIST(iso) || NO_AMOUNT;
}
function productName(sku: string) {
  if (sku === "message_pack") return "WhatsApp messages";
  return planDisplayName(sku);
}
function productIcon(sku: string) {
  return sku === "all_access" ? "✨" : (PRODUCT_MAP[sku as ProductSku]?.icon ?? "📦");
}
const isTerm = (p?: string): p is Term => p === "monthly" || p === "quarterly" || p === "yearly";

type Tone = StatusTone;
const Badge = StatusBadge;

function Card({ children, className = "" }: { children: React.ReactNode; className?: string }) {
  return (
    <section className={`rounded-2xl p-5 sm:p-6 ${className}`} style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      {children}
    </section>
  );
}

function CardTitle({ title, sub, right }: { title: string; sub?: string; right?: React.ReactNode }) {
  return (
    <div className="flex items-start justify-between gap-3">
      <div className="min-w-0">
        <h2 className="text-base font-bold" style={{ color: "var(--text-primary)" }}>{title}</h2>
        {sub && <p className="mt-0.5 text-sm" style={{ color: "var(--text-muted)" }}>{sub}</p>}
      </div>
      {right}
    </div>
  );
}

function Fact({ label, value, hint }: { label: string; value: React.ReactNode; hint?: string }) {
  return (
    <div className="min-w-0">
      <dt className="text-xs" style={{ color: "var(--text-muted)" }}>{label}</dt>
      <dd className="mt-0.5 text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{value}</dd>
      {hint && <dd className="text-xs" style={{ color: "var(--text-muted)" }}>{hint}</dd>}
    </div>
  );
}

function PaymentsOff() {
  return (
    <p className="rounded-xl px-3 py-2.5 text-sm" style={{ backgroundColor: "var(--info-soft)", border: "1px solid var(--info-border)", color: "var(--text-secondary)" }}>
      Online payment isn&apos;t enabled yet — email{" "}
      <a href={`mailto:${SUPPORT_EMAIL}?subject=SmartSeller%20subscription`} className="font-semibold underline" style={{ color: "var(--link)" }}>
        {SUPPORT_EMAIL}
      </a>{" "}
      and we&apos;ll set it up for you.
    </p>
  );
}

// ── Plan card ───────────────────────────────────────────────────────────────────
function status(s: SubscriptionDetail, now: number): { tone: Tone; label: string } {
  const ended = s.current_period_end && new Date(s.current_period_end).getTime() < now;
  if (s.state === "canceled" || (s.state !== "past_due" && ended && !s.admin_granted)) return { tone: "muted", label: "Expired" };
  if (s.state === "past_due") return { tone: "danger", label: "Past due" };
  if (s.admin_granted) return GRANTED_STATE;
  if (s.cancel_at_period_end) return { tone: "warn", label: `Cancels on ${fmtDate(s.current_period_end)}` };
  return { tone: "success", label: "Active" };
}

function PlanCard({
  s, price, manageHref, canBuy, busy, onChangePlan, onCancel,
}: {
  s: SubscriptionDetail;
  price?: ProductPrice;
  manageHref: string;
  canBuy: boolean;
  busy: boolean;
  onChangePlan: () => void;
  onCancel: () => void;
}) {
  const { isPet } = useVertical();
  // Pet screens never show "₹0" (an admin-granted plan has no charge).
  const money = (paise?: number) => (isPet && paise === 0 ? NO_AMOUNT : rupees(paise));
  const now = Date.now();
  const st = status(s, now);
  const live = s.state === "active" || s.state === "past_due";
  const term = isTerm(s.period) ? s.period : undefined;
  const termPaise = term ? termTotal(price, term) : 0;
  const monthly = term === "monthly";
  const end = s.current_period_end;
  const daysLeft = end ? Math.max(0, Math.ceil((new Date(end).getTime() - now) / DAY_MS)) : null;
  const autoRenews = monthly && live && !s.cancel_at_period_end;
  const canCancel = monthly && s.state === "active" && !s.cancel_at_period_end;

  const planLine = s.admin_granted
    ? "Admin grant — no end date"
    : term
      ? `${TERM_LABEL[term]} · ${money(termPaise)}${monthly ? (autoRenews ? " · auto-renews" : " · won't renew") : " · one-time"}`
      : "Plan";

  const endLabel = s.admin_granted ? "Ends" : !live ? "Ended on" : autoRenews ? "Renews on" : s.state === "past_due" ? "Was due on" : "Ends on";
  const renew = !live || s.state === "past_due" || (!monthly && !s.admin_granted);
  // Pet mode keeps one filled button per screen (PET_CALM_UI_SPEC §1.2): "Change plan" only
  // scrolls to the plans, so it is outlined there; "Renew" stays the primary.
  const filled = renew || !isPet;

  return (
    <Card>
      <div className="flex items-start gap-3">
        <span className="grid h-11 w-11 shrink-0 place-items-center rounded-xl text-2xl" style={{ backgroundColor: "var(--bg-app)" }} aria-hidden>
          {productIcon(s.sku)}
        </span>
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
            <h3 className="text-base font-bold" style={{ color: "var(--text-primary)" }}>{productName(s.sku)}</h3>
            <Badge tone={st.tone}>{st.label}</Badge>
          </div>
          <p className="mt-0.5 text-sm" style={{ color: "var(--text-secondary)" }}>{planLine}</p>
        </div>
      </div>

      <dl className="mt-5 grid grid-cols-2 gap-x-4 gap-y-4 sm:grid-cols-4">
        <Fact label="Started" value={fmtDate(s.started_at)} />
        <Fact label={endLabel} value={s.admin_granted ? "No end date" : fmtDate(end)} />
        <Fact
          label="Days left"
          value={s.admin_granted ? "Unlimited" : daysLeft == null ? "—" : live ? `${daysLeft} day${daysLeft === 1 ? "" : "s"}` : "0"}
        />
        {s.admin_granted ? (
          <Fact label="Amount" value="Free" hint="Granted by SmartSeller" />
        ) : autoRenews ? (
          <Fact label="Next charge" value={money(price?.monthly_paise)} hint={`on ${fmtDate(end)}`} />
        ) : (
          <Fact label="Last payment" value={s.last_paid_paise ? money(s.last_paid_paise) : "—"} hint={s.last_paid_at ? `on ${fmtDate(s.last_paid_at)}` : undefined} />
        )}
      </dl>
      {autoRenews && s.last_paid_paise ? (
        <p className="mt-3 text-xs" style={{ color: "var(--text-muted)" }}>
          Last payment {money(s.last_paid_paise)} on {fmtDate(s.last_paid_at)}.
        </p>
      ) : null}
      {s.state === "past_due" && (
        <p className="mt-3 text-xs font-medium" style={{ color: "var(--danger)" }}>
          Your plan is in its grace period — renew to keep it live. Nothing is deleted.
        </p>
      )}

      <div className="mt-5 flex flex-wrap items-center gap-2">
        {!s.admin_granted && (
          <button
            onClick={onChangePlan}
            className={`min-h-11 rounded-xl px-4 text-sm font-semibold transition-all ${filled ? "text-white hover:opacity-90" : "hover:bg-[var(--bg-hover)]"}`}
            style={filled ? { backgroundColor: "var(--brand)" } : { color: "var(--text-primary)", border: "1px solid var(--border)" }}
          >
            {renew ? "Renew" : "Change plan"}
          </button>
        )}
        {canCancel && canBuy && (
          <button
            onClick={onCancel}
            disabled={busy}
            className="min-h-11 rounded-xl px-4 text-sm font-semibold transition-all hover:bg-[var(--bg-hover)] disabled:opacity-60"
            style={{ color: "var(--text-secondary)", border: "1px solid var(--border)" }}
          >
            {busy ? "Cancelling…" : "Cancel auto-renew"}
          </button>
        )}
        <Link
          href={manageHref}
          className="inline-flex min-h-11 items-center rounded-xl px-4 text-sm font-semibold transition-all hover:bg-[var(--bg-hover)]"
          style={{ color: "var(--link)" }}
        >
          Manage →
        </Link>
      </div>
    </Card>
  );
}

// ── SmartSeller Pets row ────────────────────────────────────────────────────────
// Its own product, switched on by SmartSeller as a free trial (or for good). Never an
// amount, never "Renew": the price isn't published and nothing is bought here.
function PetsPlanCard({ s, manageHref }: { s: SubscriptionDetail; manageHref: string }) {
  const trial = isPetTrial(s);
  const live = isLiveState(s.state);
  const end = dateIST(s.current_period_end);
  const daysLeft = trial && live ? daysLeftIST(s.current_period_end) : null;
  const stage: PetTrialStage = trial ? (live ? "trial" : "trial_ended") : live ? "active" : "ended";
  const tone: Record<PetTrialStage, Tone> = { none: "muted", requested: "warn", more_time: "warn", trial: "info", active: "success", setup: "info", trial_ended: "muted", ended: "muted" };
  const view = { tone: tone[stage], badge: TRIAL_STAGE[stage].label, line: TRIAL_STAGE[stage].line({ ends: end, requested: "" }) };

  return (
    <Card>
      <div className="flex items-start gap-3">
        <span className="grid h-11 w-11 shrink-0 place-items-center rounded-xl text-2xl" style={{ backgroundColor: "var(--bg-app)" }} aria-hidden>
          🐾
        </span>
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
            <h3 className="text-base font-bold" style={{ color: "var(--text-primary)" }}>{productName(s.sku)}</h3>
            <Badge tone={view.tone}>{view.badge}</Badge>
          </div>
          <p className="mt-0.5 text-sm" style={{ color: "var(--text-secondary)" }}>{view.line}</p>
        </div>
      </div>

      {trial && (
        <dl className="mt-5 grid grid-cols-2 gap-x-4 gap-y-4 sm:grid-cols-4">
          <Fact label="Started" value={dateIST(s.started_at) || "—"} />
          <Fact label={live ? "Ends on" : "Ended on"} value={end || "—"} />
          {daysLeft !== null && <Fact label="Days left" value={daysLeft === 0 ? "Last day today" : `${daysLeft} day${daysLeft === 1 ? "" : "s"}`} />}
        </dl>
      )}

      {live && (
        <div className="mt-5">
          <Link
            href={manageHref}
            className="inline-flex min-h-11 items-center rounded-xl px-4 text-sm font-semibold transition-all hover:bg-[var(--bg-hover)]"
            style={{ color: "var(--link)" }}
          >
            Manage →
          </Link>
        </div>
      )}
    </Card>
  );
}

// ── Message usage ───────────────────────────────────────────────────────────────
function DailyBars({ month, daily }: { month: string; daily: BillingOverview["daily"] }) {
  const [y, m] = month.split("-").map(Number);
  const days = new Date(y, m, 0).getDate();
  const byDay = new Map(daily.map((d) => [Number(d.day.slice(8, 10)), d.sent]));
  const max = Math.max(1, ...daily.map((d) => d.sent));
  const today = new Date();
  const thisMonth = today.getFullYear() === y && today.getMonth() + 1 === m;
  const peak = daily.reduce((a, d) => (d.sent > a.sent ? d : a), { day: "", sent: 0 });
  return (
    <div className="mt-5">
      <div className="flex items-baseline justify-between gap-2">
        <p className="text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Messages per day</p>
        {peak.sent > 0 && (
          <p className="text-xs" style={{ color: "var(--text-muted)" }}>
            Busiest: {peak.sent.toLocaleString("en-IN")} on {new Date(peak.day).toLocaleDateString("en-IN", { day: "numeric", month: "short" })}
          </p>
        )}
      </div>
      <div className="mt-2 flex h-16 items-end gap-[2px]" role="img" aria-label={`Messages sent per day this month, busiest ${peak.sent}`}>
        {Array.from({ length: days }, (_, i) => {
          const d = i + 1;
          const n = byDay.get(d) ?? 0;
          const isToday = thisMonth && d === today.getDate();
          const future = thisMonth && d > today.getDate();
          return (
            <div
              key={d}
              title={`${d} ${new Date(y, m - 1, d).toLocaleDateString("en-IN", { month: "short" })}: ${n.toLocaleString("en-IN")} messages`}
              className="flex-1 rounded-t-[3px]"
              style={{
                height: n > 0 ? `${Math.max(6, (n / max) * 100)}%` : "2px",
                backgroundColor: n > 0 ? (isToday ? "var(--usage-bar-today)" : "var(--usage-bar)") : future ? "transparent" : "var(--border)",
                opacity: n > 0 && !isToday ? 0.85 : 1,
              }}
            />
          );
        })}
      </div>
      {peak.sent === 0 && (
        <p className="mt-1 text-xs" style={{ color: "var(--text-muted)" }}>No messages yet this month.</p>
      )}
      <div className="mt-1 flex justify-between text-[10px]" style={{ color: "var(--text-muted)" }}>
        <span>1</span>
        <span>{Math.ceil(days / 2)}</span>
        <span>{days}</span>
      </div>
    </div>
  );
}

function UsageCard({ usage, daily, notLiveHint }: { usage: WhatsAppUsage; daily: BillingOverview["daily"]; notLiveHint?: string }) {
  const limit = Math.max(usage.limit, 1);
  const pct = Math.min(100, Math.round((usage.used / limit) * 100));
  const full = usage.remaining <= 0;
  const tone: Tone = !usage.live ? "muted" : full ? "danger" : pct >= 80 ? "warn" : "success";
  const barColor = full ? "var(--danger)" : pct >= 80 ? "var(--warn)" : "var(--usage-fill)";
  const [y, m] = usage.month.split("-").map(Number);
  const resets = new Date(y, m, 1); // 1st of next month (IST month)
  const monthName = new Date(y, m - 1, 1).toLocaleDateString("en-IN", { month: "long" });

  return (
    <Card>
      <CardTitle
        title="WhatsApp messages"
        sub={`${monthName} · resets on ${fmtDate(resets.toISOString())}`}
        right={<Badge tone={tone}>{!usage.live ? "Not live" : full ? "Bot paused" : `${pct}% used`}</Badge>}
      />
      <p className="mt-4 text-2xl font-bold tracking-tight" style={{ color: "var(--text-primary)" }}>
        {usage.used.toLocaleString("en-IN")}
        <span className="text-base font-medium" style={{ color: "var(--text-muted)" }}> of {usage.limit.toLocaleString("en-IN")} used</span>
      </p>
      <div
        className="mt-3 h-2.5 w-full overflow-hidden rounded-full"
        style={{ backgroundColor: "var(--bg-hover)" }}
        role="progressbar"
        aria-valuenow={usage.used}
        aria-valuemin={0}
        aria-valuemax={usage.limit}
        aria-label="WhatsApp messages used this month"
      >
        <div className="h-full rounded-full transition-all" style={{ width: `${pct}%`, backgroundColor: barColor }} />
      </div>
      <dl className="mt-4 grid grid-cols-3 gap-3">
        <Fact label="Included" value={usage.included.toLocaleString("en-IN")} />
        <Fact label="Extra (packs)" value={`+${usage.extra.toLocaleString("en-IN")}`} />
        <Fact label="Left" value={Math.max(0, usage.remaining).toLocaleString("en-IN")} />
      </dl>

      {usage.live && full && (
        <p className="mt-4 rounded-xl px-3 py-2.5 text-sm font-medium" style={{ backgroundColor: "var(--danger-soft)", border: "1px solid var(--danger-border)", color: "var(--danger)" }}>
          Bot paused — your bot isn&apos;t replying to customers. Add messages below to turn it back on.
        </p>
      )}
      {usage.live && !full && pct >= 80 && (
        <p className="mt-4 rounded-xl px-3 py-2.5 text-sm" style={{ backgroundColor: "var(--warn-soft)", border: "1px solid var(--warn-border)", color: "var(--text-secondary)" }}>
          You&apos;ve used {pct}% of this month&apos;s messages. Add a pack before you run out so your bot keeps replying.
        </p>
      )}
      {!usage.live && (
        <p className="mt-4 text-sm" style={{ color: "var(--text-muted)" }}>
          {notLiveHint ?? "WhatsApp isn't live yet — Test chat is free and doesn't count. Go live below to message real customers."}
        </p>
      )}

      <DailyBars month={usage.month} daily={daily} />

      <p className="mt-4 text-xs leading-relaxed" style={{ color: "var(--text-muted)" }}>
        Every real WhatsApp message counts — bot replies, your staff&apos;s replies, broadcasts and order updates. Test chat
        is free. Meta bills its conversation fees to your own WhatsApp account.
      </p>
    </Card>
  );
}

// ── Add messages ────────────────────────────────────────────────────────────────
function AddMessages({ usage, canBuy, onBought }: { usage: WhatsAppUsage; canBuy: boolean; onBought: (u: WhatsAppUsage, added: number) => void }) {
  const [packs, setPacks] = useState(1);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState("");
  const max = Math.max(1, usage.max_packs || 10);
  const set = (n: number) => setPacks(Math.min(max, Math.max(1, n)));
  const total = packs * usage.pack_price_paise;

  const buy = () => {
    setBusy(true);
    setMsg("");
    void buyMessagePacks(packs, usage.pack_size, {
      onPaid: (out) => {
        onBought(out.usage, out.added);
        setMsg(`Added ${out.added.toLocaleString("en-IN")} messages.`);
      },
      onError: setMsg,
      onDone: () => setBusy(false),
    });
  };

  return (
    <Card>
      <CardTitle
        title="Add messages"
        sub={`${usage.pack_size.toLocaleString("en-IN")} messages for ${rupees(usage.pack_price_paise)} per pack · valid until the month ends`}
      />
      <div className="mt-4 grid grid-cols-3 gap-2">
        {PACK_CHOICES.filter((n) => n <= max).map((n) => (
          <button
            key={n}
            onClick={() => set(n)}
            aria-pressed={packs === n}
            className="min-h-11 rounded-xl py-2.5 text-sm font-semibold transition-all"
            style={{
              border: `1px solid ${packs === n ? "var(--brand)" : "var(--border)"}`,
              backgroundColor: packs === n ? "var(--brand-soft)" : "transparent",
              color: "var(--text-primary)",
            }}
          >
            {(n * usage.pack_size).toLocaleString("en-IN")}
            <span className="block text-xs font-normal" style={{ color: "var(--text-muted)" }}>{rupees(n * usage.pack_price_paise)}</span>
          </button>
        ))}
      </div>
      <div className="mt-4 flex items-center justify-between gap-3">
        <div className="inline-flex items-center rounded-xl" style={{ border: "1px solid var(--border)" }}>
          <button onClick={() => set(packs - 1)} disabled={packs <= 1} aria-label="Fewer packs" className="h-11 w-11 text-lg font-semibold disabled:opacity-40" style={{ color: "var(--text-primary)" }}>−</button>
          <span className="min-w-16 text-center text-sm font-semibold" style={{ color: "var(--text-primary)" }} aria-live="polite">
            {packs} pack{packs === 1 ? "" : "s"}
          </span>
          <button onClick={() => set(packs + 1)} disabled={packs >= max} aria-label="More packs" className="h-11 w-11 text-lg font-semibold disabled:opacity-40" style={{ color: "var(--text-primary)" }}>+</button>
        </div>
        <div className="text-right">
          <p className="text-xs" style={{ color: "var(--text-muted)" }}>{(packs * usage.pack_size).toLocaleString("en-IN")} messages</p>
          <p className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>{rupees(total)}</p>
        </div>
      </div>
      <div className="mt-4">
        {canBuy && usage.can_buy ? (
          // Before WhatsApp is live, "Go live" is the page's one filled button: packs stay outlined.
          <button
            onClick={buy}
            disabled={busy}
            className={`min-h-11 w-full rounded-xl py-3 text-sm font-semibold transition-all disabled:opacity-60 ${usage.live ? "text-white hover:opacity-90" : "hover:bg-(--bg-hover)"}`}
            style={usage.live ? { backgroundColor: "var(--brand)" } : { color: "var(--text-primary)", border: "1px solid var(--border)" }}
          >
            {busy ? "Opening payment…" : `Pay ${rupees(total)}`}
          </button>
        ) : (
          <PaymentsOff />
        )}
      </div>
      {msg && <p className="mt-3 text-xs font-medium" role="status" style={{ color: "var(--text-secondary)" }}>{msg}</p>}
    </Card>
  );
}

// ── History lists ───────────────────────────────────────────────────────────────
function Row({ title, sub, amount, badge }: { title: string; sub: string; amount: string; badge: React.ReactNode }) {
  return (
    <li className="flex items-center justify-between gap-3 py-3" style={{ borderTop: "1px solid var(--border-soft)" }}>
      <div className="min-w-0">
        <p className="truncate text-sm font-medium" style={{ color: "var(--text-primary)" }}>{title}</p>
        <p className="text-xs" style={{ color: "var(--text-muted)" }}>{sub}</p>
      </div>
      <div className="flex shrink-0 flex-col items-end gap-1">
        <span className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{amount}</span>
        {badge}
      </div>
    </li>
  );
}

function paymentTitle(r: BillingRecord) {
  if (r.sku === "message_pack") return "WhatsApp message pack";
  const term = isTerm(r.period) ? ` · ${TERM_LABEL[r.period]}` : "";
  return `${productName(r.sku)}${term}${r.kind === "renewal" ? " renewal" : ""}`;
}

function paymentBadge(r: BillingRecord) {
  if (isRefundOwed(r)) return <Badge tone="warn">Refund due</Badge>;
  if (r.kind === "refund") return <Badge tone="muted">Refunded</Badge>;
  return <Badge tone="success">Paid</Badge>;
}

function History({ overview }: { overview: BillingOverview }) {
  return (
    <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
      <Card>
        <CardTitle title="Payments" sub="Every charge on your account" />
        {overview.payments.length === 0 ? (
          <p className="mt-4 text-sm" style={{ color: "var(--text-muted)" }}>No payments yet.</p>
        ) : (
          <ul className="mt-3">
            {overview.payments.map((r, i) => (
              <Row
                key={`${r.created_at}-${i}`}
                title={paymentTitle(r)}
                sub={isRefundOwed(r) ? `${fmtDate(r.created_at)} · not applied, contact SmartSeller about this payment` : fmtDate(r.created_at)}
                amount={r.kind === "refund" ? `−${rupees(r.amount_paise)}` : rupees(r.amount_paise)}
                badge={paymentBadge(r)}
              />
            ))}
          </ul>
        )}
      </Card>
      <Card>
        <CardTitle title="Message packs" sub="Extra messages added to your account" />
        {overview.packs.length === 0 ? (
          <p className="mt-4 text-sm" style={{ color: "var(--text-muted)" }}>No packs yet — your monthly messages are enough so far.</p>
        ) : (
          <ul className="mt-3">
            {overview.packs.map((p, i) => (
              <Row
                key={`${p.created_at}-${i}`}
                title={`+${p.messages.toLocaleString("en-IN")} messages`}
                sub={`${fmtDate(p.created_at)} · for ${new Date(`${p.month}-01T00:00:00`).toLocaleDateString("en-IN", { month: "long", year: "numeric" })}`}
                amount={p.source === "admin" ? "Free" : rupees(p.amount_paise)}
                badge={<Badge tone={p.source === "admin" ? "info" : "success"}>{p.source === "admin" ? "Added by SmartSeller" : "Paid"}</Badge>}
              />
            ))}
          </ul>
        )}
      </Card>
    </div>
  );
}

// ── The section ─────────────────────────────────────────────────────────────────
export default function MySubscription({
  overview, usage, ents, prices, busySku, manageHref, onChangePlan, onCancel, onUsage,
}: {
  overview: BillingOverview | null;
  usage: WhatsAppUsage | null;
  ents: Record<string, Entitlement>;
  prices: Record<string, ProductPrice>;
  busySku: string | null;
  manageHref: (sku: string) => string;
  onChangePlan: () => void;
  onCancel: (sku: string) => void;
  onUsage: (u: WhatsAppUsage) => void;
}) {
  const canBuy = overview?.can_buy ?? usage?.can_buy ?? false;
  // Without the overview (older API / load error) fall back to the bare
  // entitlements, so a paying customer never sees "free test plan".
  const base: SubscriptionDetail[] =
    overview?.subscriptions ??
    Object.values(ents).map((e) => ({ ...e, admin_granted: isAdminGranted(e) }));
  // Owned products only (bought, granted, lapsed) — test rows aren't subscriptions.
  // The page's entitlement map wins for state, so a cancel shows immediately.
  const subs = base
    .filter((s) => s.state !== "test")
    .map((s) => ({ ...s, ...(ents[s.sku] ?? {}) }) as SubscriptionDetail);
  const owned = subs.length > 0;
  const showMessages = !!usage?.metered;
  // Pet mode never sells the generic "free test plan": SmartSeller Pets starts with a trial.
  const { isPet } = useVertical();
  const { request } = useTrialRequest(isPet && !owned);
  const petEmpty =
    request?.status === "open" ? TRIAL_COPY.subscriptionRequested(dateIST(request.created_at)) : TRIAL_COPY.subscriptionNone;

  return (
    <div className="space-y-4">
      <div>
        <h2 className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>My subscription</h2>
        <p className="mt-0.5 text-sm" style={{ color: "var(--text-muted)" }}>What you&apos;re paying for, how much you&apos;ve used, and every payment.</p>
      </div>

      {owned ? (
        <div className="space-y-4">
          {subs.map((s) => s.sku === PET_SHOP_SKU ? (
            <PetsPlanCard key={s.sku} s={s} manageHref={manageHref(s.sku)} />
          ) : (
            <PlanCard
              key={s.sku}
              s={s}
              price={prices[s.sku]}
              manageHref={manageHref(s.sku)}
              canBuy={canBuy}
              busy={busySku === s.sku}
              onChangePlan={onChangePlan}
              onCancel={() => onCancel(s.sku)}
            />
          ))}
        </div>
      ) : isPet ? (
        <Card>
          <CardTitle title={petEmpty.title} sub={petEmpty.sub} />
        </Card>
      ) : (
        <Card>
          <CardTitle title="You're on the free test plan" sub="Build and test your WhatsApp bot free. Go live to reply to real customers." />
          <button
            onClick={onChangePlan}
            className="mt-4 min-h-11 rounded-xl px-4 text-sm font-semibold transition-all hover:bg-(--bg-hover)"
            style={{ color: "var(--text-primary)", border: "1px solid var(--border)" }}
          >
            See plans
          </button>
        </Card>
      )}

      {showMessages && usage && (
        // Pet mode sells message packs only once WhatsApp replies are live.
        isPet && !usage.live ? (
          <UsageCard usage={usage} daily={overview?.daily ?? []} notLiveHint={TRIAL_COPY.messagesNotLive} />
        ) : (
          <div className="grid grid-cols-1 gap-4 lg:grid-cols-[3fr_2fr]">
            <UsageCard usage={usage} daily={overview?.daily ?? []} notLiveHint={isPet ? TRIAL_COPY.messagesNotLive : undefined} />
            <AddMessages usage={usage} canBuy={canBuy} onBought={(u) => onUsage(u)} />
          </div>
        )
      )}

      {overview && <History overview={overview} />}
    </div>
  );
}
