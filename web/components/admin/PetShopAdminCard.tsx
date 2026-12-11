"use client";

import { useCallback, useEffect, useState } from "react";
import { api, type AdminWorkspacePet, type ApiError, type BotConfig } from "@/lib/api";
import { isLiveState } from "@/lib/entitlements";
import { dateAfterDaysIST, dateIST, daysLeftLabel } from "@/lib/pets/format";
import { trialDaysLeft } from "@/lib/adminStatus";
import { PET_SHOP_SKU, type ProductState } from "@/lib/products";
import { PET_VERTICAL } from "@/lib/vertical";
import { liveNumberLines, MODE_OFF_CONFIRM, MODE_ON_CONFIRM } from "@/lib/botMode";
import StatusBadge, { type StatusTone } from "@/components/StatusBadge";
import PetPilotHealth from "./PetPilotHealth";
import { refreshAdminBusinesses } from "@/lib/adminSearch";
import { ActionButton, ConfirmRow, DaysForm, TRIAL_DAYS } from "./adminUi";
import TrialRequestBox from "./TrialRequestBox";

// Admin: SmartSeller Pets for one workspace (PET_TRIAL_PLAN §4 + §8). Pet mode (vertical)
// is the look; the pet tools (pet_shop entitlement) are a separate product the owner asks
// to try and an admin switches on as a timed free trial — every feature, WhatsApp replies
// included. pet_shop is managed only here, never in the generic Products & access list.

// Mirrors products.VerticalGrantedStates: the states that unlock the pet tools.
const GRANTED_STATES: ProductState[] = ["test", "active", "past_due"];
type Tone = StatusTone;

const TOOLS_BADGE: Record<ProductState, { tone: Tone; label: string }> = {
  none:     { tone: "muted",   label: "Not granted" },
  test:     { tone: "info",    label: "Setup only" },
  active:   { tone: "success", label: "Active" },
  past_due: { tone: "warn",    label: "Past due" },
  canceled: { tone: "muted",   label: "Revoked" },
};

type Action = "mode_on" | "mode_off" | "trial" | "end_trial" | "decline" | "setup" | "active" | "revoke";

const CONFLICTS: Record<string, string> = {
  paid_plan: "Pet tools are already on with no end date, so there is no trial to start or end here. Use Revoke to switch them off.",
  vertical_conflict: "This workspace runs a different business type, so pet mode can't be turned on. Nothing was changed.",
  autopay_running: "This workspace still has autopay running for SmartSeller Pets and it couldn't be cancelled, so nothing was changed. Try again, or ask the owner to cancel it on Billing.",
};

function errorText(e: unknown): string {
  const { status, code, message } = (e ?? {}) as ApiError;
  if (status === 409 && code && CONFLICTS[code]) return CONFLICTS[code];
  if (status === 400 && code === "invalid") return `Pick ${TRIAL_DAYS.min} to ${TRIAL_DAYS.max} days.`;
  if (e instanceof TypeError || !message) return "Couldn't reach the server — try again.";
  return message;
}

function toState(s: string | undefined): ProductState {
  return s && s in TOOLS_BADGE ? (s as ProductState) : "none";
}

function Badge({ tone, label }: { tone: Tone; label: string }) {
  return <StatusBadge tone={tone} className="mt-0.5">{label}</StatusBadge>;
}

export default function PetShopAdminCard({
  workspaceId,
  vertical,
  bots,
  petState,
  ownWhatsApp,
  onVerticalChange,
  onEntitlementsChange,
}: {
  workspaceId: string;
  /** The workspace's vertical ("" | "pet_shop"). */
  vertical: string;
  /** The workspace's bots in every mode (for the live-number line on a mode switch). */
  bots: BotConfig[];
  /** The pet_shop entitlement state; undefined = not granted. */
  petState: string | undefined;
  /** The workspace has its own live WhatsApp / All-Access plan. */
  ownWhatsApp: boolean;
  onVerticalChange: (vertical: string) => void;
  /** Called after a pet tools change succeeds. */
  onEntitlementsChange: () => Promise<void> | void;
}) {
  const [busy, setBusy] = useState<Action | null>(null);
  const [confirm, setConfirm] = useState<"mode_on" | "mode_on_hint" | "mode_off" | "trial" | "revoke" | "end_trial" | "active" | "setup" | "decline" | null>(null);
  const [trialDays, setTrialDays] = useState(0);
  const [daysForm, setDaysForm] = useState(false);
  const [startingDays, setStartingDays] = useState<number | null>(null);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const [health, setHealth] = useState<AdminWorkspacePet | null>(null);
  const [healthLoading, setHealthLoading] = useState(true);
  const [healthFailed, setHealthFailed] = useState(false);

  const loadHealth = useCallback(() => {
    setHealthLoading(true);
    setHealthFailed(false);
    return api
      .adminWorkspacePet(workspaceId)
      .then(setHealth)
      .catch(() => setHealthFailed(true))
      .finally(() => setHealthLoading(false));
  }, [workspaceId]);

  useEffect(() => {
    void loadHealth();
  }, [loadHealth]);

  const modeOn = vertical === PET_VERTICAL;
  const state = toState(petState);
  const granted = GRANTED_STATES.includes(state);
  const isTrial = health?.period === "trial";
  const onTrial = isTrial && isLiveState(state);
  const trialEnded = isTrial && state === "canceled";
  // "Make active" / paid: on with no end date — a trial can't be started over it (409 paid_plan).
  const onForGood = isLiveState(state) && !isTrial;
  // Trial actions wait for the health read (it says whether a live row is a trial).
  const ready = !!health || healthFailed;
  const request = health?.open_request ?? null;
  const endDate = dateIST(health?.ends_at);
  const daysLeft = onTrial ? trialDaysLeft(health?.ends_at) : null;

  const badge = onTrial
    ? { tone: "info" as Tone, label: `Free trial · ends ${endDate}${daysLeft === null ? "" : ` (${daysLeftLabel(daysLeft)})`}` }
    : trialEnded
      ? { tone: "muted" as Tone, label: `Trial ended ${endDate}` }
      : TOOLS_BADGE[state];

  const run = async (action: Action, fn: () => Promise<string>) => {
    setBusy(action);
    setMsg(null);
    setConfirm(null);
    try {
      setMsg({ ok: true, text: await fn() });
      setDaysForm(false);
    } catch (e) {
      setMsg({ ok: false, text: errorText(e) });
      // A refusal (409) can mean our copy is stale: re-read the plan rows too.
      void onEntitlementsChange();
    } finally {
      setBusy(null);
      void loadHealth();
      refreshAdminBusinesses();
    }
  };

  const setMode = (on: boolean) =>
    run(on ? "mode_on" : "mode_off", async () => {
      const v = on ? PET_VERTICAL : "";
      await api.adminSetWorkspaceVertical(workspaceId, v);
      onVerticalChange(v);
      return on ? "Pet mode is on. Products-mode data is kept. The owner sees the pet screens on their next page load." : "Pet mode is off. The owner is back on the standard CRM.";
    });

  const setTools = (action: "setup" | "active" | "revoke") =>
    run(action, async () => {
      // Revoke keeps the row as `canceled` (not deleted) so the owner sees "paused — talk to
      // us", not a fresh "Try free" offer.
      const next = action === "setup" ? "test" : action === "active" ? "active" : "canceled";
      await api.adminSetWorkspaceProduct(workspaceId, PET_SHOP_SKU, { state: next });
      await onEntitlementsChange();
      return action === "setup"
        ? "Setup only: the pet screens work and bills save. Nothing sends."
        : action === "active"
          ? "Pet tools are active with no end date. WhatsApp replies are included."
          : "Pet tools revoked.";
    });

  const startTrial = (days: number) => {
    setStartingDays(days);
    return run("trial", async () => {
      const r = await api.adminStartPetTrial(workspaceId, days);
      // The badge follows the answer at once; the reload in run() confirms it.
      setHealth((h) => (h ? { ...h, pet_tools: r.pet_tools, period: r.period, ends_at: r.ends_at, open_request: null } : h));
      onVerticalChange(r.vertical);
      await onEntitlementsChange();
      const petMode = r.vertical === PET_VERTICAL;
      return `Free trial on until ${dateIST(r.ends_at)}. Pet mode ${petMode ? "on" : "off"}.${petMode ? " Products-mode data is kept." : ""} WhatsApp: ${
        r.whatsapp === "own_plan" ? "already live — not changed" : "included in the trial"
      }.`;
    });
  };

  const endTrial = () =>
    run("end_trial", async () => {
      await api.adminEndPetTrial(workspaceId);
      await onEntitlementsChange();
      return "Trial ended. Pet tools are locked; the shop's data is kept.";
    });

  const decline = (id: string) =>
    run("decline", async () => {
      await api.adminDeclineTrialRequest(id);
      setHealth((h) => (h ? { ...h, open_request: null } : h));
      return "Request declined. Nothing was switched on.";
    });

  const anyBusy = busy !== null;
  const switchText = (base: string, leaving: string, nowOn: string) =>
    [base, liveNumberLines(bots, leaving, nowOn)].filter(Boolean).join(" ");
  const switchToPetsConfirm = (confirmLabel: string, onConfirm: () => void) => (
    <ConfirmRow
      text={switchText(MODE_ON_CONFIRM, "", "Pets")}
      confirmLabel={confirmLabel}
      tone="brand"
      onConfirm={onConfirm}
      onCancel={() => setConfirm(null)}
    />
  );
  const modeOnConfirm = switchToPetsConfirm("Switch to Pets", () => setMode(true));
  // Starting or moving a trial always asks first; from Products mode it also switches to Pets.
  const askTrial = (days: number) => {
    setMsg(null);
    setTrialDays(days);
    setConfirm("trial");
  };
  const trialConfirm =
    confirm === "trial" &&
    (modeOn ? (
      <ConfirmRow
        text={
          onTrial
            ? `Move the trial end to ${dateAfterDaysIST(trialDays)}? Pet tools and WhatsApp replies stay on until then.`
            : `Start a ${trialDays}-day free trial? Pet tools and WhatsApp replies switch on until ${dateAfterDaysIST(trialDays)}.`
        }
        confirmLabel={onTrial ? "Move end date" : "Start trial"}
        tone="brand"
        onConfirm={() => startTrial(trialDays)}
        onCancel={() => setConfirm(null)}
      />
    ) : (
      switchToPetsConfirm("Start trial and switch to Pets", () => startTrial(trialDays))
    ));
  const repliesAfter = ownWhatsApp ? " Their own WhatsApp plan keeps replies on." : " WhatsApp replies stop.";
  const setupText = onTrial
    ? `Switch pet tools to setup only? This ends the free trial now and erases its end date (${endDate}): nothing sends any more, the screens still work and bills save.${repliesAfter} To change the end date, use Extend instead.`
    : isLiveState(state)
      ? `Switch pet tools to setup only? Nothing sends any more (no receipts or reminders); the screens still work and bills save.${repliesAfter}`
      : "Turn on pet tools in setup only? The screens work and bills save. Nothing sends.";
  const requestHasStart = !!request && !onTrial && !onForGood;

  const startButtons = (
    <>
      <ActionButton label={`Start ${TRIAL_DAYS.short}-day trial`} busyLabel="Starting…" tone="info" busy={busy === "trial" && !daysForm && startingDays === TRIAL_DAYS.short} disabled={anyBusy} onClick={() => askTrial(TRIAL_DAYS.short)} />
      <ActionButton label="Start 1-month trial" busyLabel="Starting…" tone="info" busy={busy === "trial" && !daysForm && startingDays === TRIAL_DAYS.month} disabled={anyBusy} onClick={() => askTrial(TRIAL_DAYS.month)} />
      <ActionButton label="Custom…" busyLabel="Custom…" tone="brand" busy={false} disabled={anyBusy || daysForm} onClick={() => { setMsg(null); setConfirm(null); setDaysForm(true); }} />
    </>
  );

  return (
    <section
      className="rounded-2xl p-5 space-y-4"
      style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
    >
      <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
        <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Pet shop</h2>
        <span className="text-xs" style={{ color: "var(--text-muted)" }}>Separate product · free trial by admin</span>
      </div>
      <p className="text-xs" style={{ color: "var(--text-muted)" }}>
        <strong style={{ color: "var(--text-secondary)" }}>Pet mode</strong> switches the owner&apos;s CRM to the pet look and menu.{" "}
        <strong style={{ color: "var(--text-secondary)" }}>Pet tools</strong>{" "}unlock the counter bill, customers &amp; pets and reminders.
        The owner needs both. Starting a free trial turns on both.
      </p>

      {request && (
        <TrialRequestBox
          request={request}
          startButtons={requestHasStart ? startButtons : null}
          trialRunning={onTrial}
          declining={busy === "decline"}
          disabled={anyBusy}
          onDecline={() => { setMsg(null); setConfirm("decline"); }}
        />
      )}
      {request && confirm === "decline" && (
        <ConfirmRow
          text="Decline this free trial request? Nothing is switched on, and the owner can ask again."
          confirmLabel="Decline request"
          onConfirm={() => decline(request.id)}
          onCancel={() => setConfirm(null)}
        />
      )}
      {requestHasStart && trialConfirm}

      <div className="space-y-2">
        {/* Pet mode (workspace vertical) */}
        <div className="rounded-xl px-4 py-3" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border-soft)" }}>
          <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3">
            <div className="flex items-center gap-3 min-w-0">
              <span className="text-lg" aria-hidden>🐾</span>
              <div className="min-w-0">
                <p className="text-sm font-medium" style={{ color: "var(--text-primary)" }}>Pet mode</p>
                <Badge tone={modeOn ? "success" : "muted"} label={modeOn ? "On" : "Off"} />
              </div>
            </div>
            <div className="flex items-center gap-2 shrink-0">
              {modeOn ? (
                <ActionButton
                  label="Turn off"
                  busyLabel="Turning off…"
                  tone="brand"
                  busy={busy === "mode_off"}
                  disabled={anyBusy || confirm === "mode_off"}
                  onClick={() => { setMsg(null); setConfirm("mode_off"); }}
                />
              ) : (
                <ActionButton
                  label="Turn on"
                  busyLabel="Turning on…"
                  tone="brand"
                  busy={busy === "mode_on"}
                  disabled={anyBusy || confirm === "mode_on"}
                  onClick={() => { setMsg(null); setConfirm("mode_on"); }}
                />
              )}
            </div>
          </div>
          {confirm === "mode_on" && modeOnConfirm}
          {confirm === "mode_off" && (
            <ConfirmRow
              text={switchText(MODE_OFF_CONFIRM, PET_VERTICAL, "Products mode")}
              confirmLabel="Switch to Products"
              tone="brand"
              onConfirm={() => setMode(false)}
              onCancel={() => setConfirm(null)}
            />
          )}
        </div>

        {/* Pet tools (pet_shop entitlement) */}
        <div className="rounded-xl px-4 py-3" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border-soft)" }}>
          <div className="flex flex-col lg:flex-row lg:items-center lg:justify-between gap-3">
            <div className="flex items-center gap-3 min-w-0">
              <span className="text-lg" aria-hidden>🧾</span>
              <div className="min-w-0">
                <p className="text-sm font-medium" style={{ color: "var(--text-primary)" }}>Pet tools</p>
                <Badge tone={badge.tone} label={badge.label} />
              </div>
            </div>
            <div className="flex flex-wrap items-center gap-2 lg:justify-end">
              {!ready ? null : onTrial ? (
                <>
                  <ActionButton label="Extend…" busyLabel="Saving…" tone="info" busy={busy === "trial"} disabled={anyBusy || daysForm} onClick={() => { setMsg(null); setConfirm(null); setDaysForm(true); }} />
                  <ActionButton label="End trial now" busyLabel="Ending…" tone="danger" busy={busy === "end_trial"} disabled={anyBusy || confirm === "end_trial"} onClick={() => { setMsg(null); setDaysForm(false); setConfirm("end_trial"); }} />
                </>
              ) : (
                !onForGood && !request && startButtons
              )}
            </div>
          </div>
          {daysForm && (
            <DaysForm
              initial={onTrial ? Math.max(daysLeft ?? TRIAL_DAYS.short, TRIAL_DAYS.min) : TRIAL_DAYS.month}
              currentDays={onTrial ? daysLeft : null}
              submitLabel={onTrial ? "Move end date" : "Start trial"}
              busy={busy === "trial"}
              onSubmit={askTrial}
              onCancel={() => setDaysForm(false)}
            />
          )}
          {!requestHasStart && trialConfirm}
          {confirm === "end_trial" && (
            <ConfirmRow
              text="End the trial now? Pet tools lock and, if WhatsApp was part of the trial, the bot stops replying. Data is kept."
              confirmLabel="End trial now"
              onConfirm={endTrial}
              onCancel={() => setConfirm(null)}
            />
          )}
          <p className="mt-2 text-xs" style={{ color: "var(--text-muted)" }}>
            Free trial: every feature, including WhatsApp replies and receipts, until the end date. The shop&apos;s own
            WhatsApp plan, if any, is never changed. Meta&apos;s message fees are billed to the shop&apos;s own WhatsApp account.
          </p>

          <div className="mt-3 flex flex-wrap items-center gap-2 pt-3" style={{ borderTop: "1px solid var(--border-soft)" }}>
            <span className="text-xs font-semibold" style={{ color: "var(--text-muted)" }}>Other</span>
            <ActionButton
              label="Setup only (nothing sends)"
              busyLabel="Saving…"
              tone="brand"
              busy={busy === "setup"}
              disabled={anyBusy || state === "test" || confirm === "setup"}
              onClick={() => { setMsg(null); setDaysForm(false); setConfirm("setup"); }}
            />
            <ActionButton
              label="Make active"
              busyLabel="Activating…"
              tone="success"
              busy={busy === "active"}
              disabled={anyBusy || onForGood || confirm === "active"}
              onClick={() => { setMsg(null); setConfirm("active"); }}
            />
            <ActionButton
              label="Revoke"
              busyLabel="Revoking…"
              tone="danger"
              busy={busy === "revoke"}
              disabled={anyBusy || state === "none" || (state === "canceled" && !trialEnded) || confirm === "revoke"}
              onClick={() => { setMsg(null); setConfirm("revoke"); }}
            />
          </div>
          <p className="mt-2 text-xs" style={{ color: "var(--text-muted)" }}>
            Setup only: the screens work and bills save, nothing sends. Make active: on with no end date, WhatsApp replies
            included.
          </p>
          {state === "past_due" && (
            <p className="mt-1 text-xs" style={{ color: "var(--warn)" }}>
              Past due: the tools still work during the grace period. Make active to clear it.
            </p>
          )}
          {state === "canceled" && (
            <p className="mt-1 text-xs" style={{ color: "var(--text-muted)" }}>
              {trialEnded ? "Trial ended" : "Revoked"}: the tools are locked. Start a trial or make active to turn them back on.
            </p>
          )}
          {confirm === "setup" && (
            <ConfirmRow
              text={setupText}
              confirmLabel="Switch to setup only"
              tone={isLiveState(state) ? "danger" : "brand"}
              onConfirm={() => setTools("setup")}
              onCancel={() => setConfirm(null)}
            />
          )}
          {confirm === "active" && (
            <ConfirmRow
              text="Make pet tools active with no end date? The owner gets every pet feature and WhatsApp replies until you revoke them. Any running trial end date is dropped."
              confirmLabel="Make active"
              tone="brand"
              onConfirm={() => setTools("active")}
              onCancel={() => setConfirm(null)}
            />
          )}
          {confirm === "revoke" && (
            <ConfirmRow
              text="Revoke pet tools? The owner can no longer open the counter bill, customers & pets or reminders, and nothing sends. Their data is kept."
              confirmLabel="Revoke pet tools"
              onConfirm={() => setTools("revoke")}
              onCancel={() => setConfirm(null)}
            />
          )}
        </div>
      </div>

      {granted && !modeOn && (
        <div
          className="rounded-xl px-4 py-3"
          style={{ backgroundColor: "var(--warn-soft)", border: "1px solid var(--warn-border)" }}
        >
          <div className="flex flex-col sm:flex-row sm:items-center gap-2">
            <p className="text-xs flex-1" style={{ color: "var(--text-secondary)" }}>
              Pet tools are granted, but pet mode is off — the owner won&apos;t see the pet screens until it&apos;s on.
            </p>
            <ActionButton
              label="Turn on pet mode"
              busyLabel="Turning on…"
              tone="brand"
              busy={busy === "mode_on"}
              disabled={anyBusy || confirm === "mode_on_hint"}
              onClick={() => { setMsg(null); setConfirm("mode_on_hint"); }}
            />
          </div>
          {confirm === "mode_on_hint" && modeOnConfirm}
        </div>
      )}
      {modeOn && !granted && !request && (
        <div
          className="rounded-xl px-4 py-3"
          style={{ backgroundColor: "var(--info-soft)", border: "1px solid var(--info-border)" }}
        >
          <p className="text-xs" style={{ color: "var(--text-secondary)" }}>
            Pet mode is on but pet tools aren&apos;t — the owner sees {trialEnded ? "\u201cYour free trial ended\u201d" : "the \u201cTry SmartSeller Pets free\u201d card"} and
            can request a free trial. Start a trial to let them begin.
          </p>
        </div>
      )}

      {msg && (
        <p role="status" className="text-xs font-medium" style={{ color: msg.ok ? "var(--success)" : "var(--danger)" }}>
          {msg.text}
        </p>
      )}

      {(modeOn || granted) && (
        <div className="pt-4" style={{ borderTop: "1px solid var(--border-soft)" }}>
          <PetPilotHealth health={health} loading={healthLoading} failed={healthFailed} ownWhatsApp={ownWhatsApp} onReload={() => void loadHealth()} />
        </div>
      )}
    </section>
  );
}
