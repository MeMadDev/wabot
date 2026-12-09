"use client";

import { useState } from "react";
import { api } from "@/lib/api";
import type { ProductState } from "@/lib/products";
import { VERTICALS, type Vertical } from "@/lib/vertical";

// Admin: put a workspace into pet mode and grant its pet tools (PET_MODE_PLAN
// Slice 0 — vertical = the look, pet_shop grant = the tools, live grant + live
// WhatsApp plan = receipts/reminders send). pet_shop is managed only here, never
// in the generic Products & access grant list.

const PET_SKU = "pet_shop";
const PET_VERTICAL: Vertical = VERTICALS[0];
// Mirrors products.VerticalGrantedStates: the states that unlock the pet tools.
const GRANTED_STATES: ProductState[] = ["test", "active", "past_due"];

type Tone = "success" | "info" | "warn" | "muted";
const TONE: Record<Tone, { bg: string; text: string }> = {
  success: { bg: "var(--success-soft)", text: "var(--success)" },
  info:    { bg: "var(--info-soft)",    text: "var(--info)" },
  warn:    { bg: "var(--warn-soft)",    text: "var(--warn)" },
  muted:   { bg: "var(--bg-card)",      text: "var(--text-muted)" },
};

const TOOLS_BADGE: Record<ProductState, { tone: Tone; label: string }> = {
  none:     { tone: "muted",   label: "Not granted" },
  test:     { tone: "info",    label: "Trial" },
  active:   { tone: "success", label: "Active" },
  past_due: { tone: "warn",    label: "Past due" },
  canceled: { tone: "muted",   label: "Canceled" },
};

type Action = "mode_on" | "mode_off" | "trial" | "active" | "revoke";

function errorText(e: unknown): string {
  const m = e instanceof Error ? e.message : "";
  if (e instanceof TypeError || !m) return "Couldn't reach the server — try again.";
  return m;
}

function toState(s: string | undefined): ProductState {
  return s && s in TOOLS_BADGE ? (s as ProductState) : "none";
}

function Badge({ tone, label }: { tone: Tone; label: string }) {
  const t = TONE[tone];
  return (
    <span
      className="inline-block mt-0.5 text-[11px] font-semibold px-2 py-0.5 rounded-full"
      style={{ backgroundColor: t.bg, color: t.text, border: tone === "muted" ? "1px solid var(--border-soft)" : undefined }}
    >
      {label}
    </span>
  );
}

function ActionButton({
  label,
  busyLabel,
  onClick,
  disabled,
  busy,
  tone,
}: {
  label: string;
  busyLabel: string;
  onClick: () => void;
  disabled: boolean;
  busy: boolean;
  tone: "success" | "info" | "danger" | "brand";
}) {
  const style =
    tone === "danger"
      ? { backgroundColor: "var(--danger-soft)", color: "var(--danger)" }
      : tone === "brand"
        ? { backgroundColor: "var(--brand-soft)", color: "var(--text-primary)" }
        : { backgroundColor: TONE[tone].bg, color: TONE[tone].text };
  return (
    <button
      type="button"
      onClick={onClick}
      disabled={disabled}
      aria-busy={busy}
      className="rounded-lg px-3 py-1.5 text-xs font-semibold transition-all disabled:opacity-40 disabled:cursor-not-allowed"
      style={style}
    >
      {busy ? busyLabel : label}
    </button>
  );
}

function ConfirmRow({
  text,
  confirmLabel,
  onConfirm,
  onCancel,
}: {
  text: string;
  confirmLabel: string;
  onConfirm: () => void;
  onCancel: () => void;
}) {
  return (
    <div
      role="alertdialog"
      aria-label={confirmLabel}
      className="mt-2 flex flex-col sm:flex-row sm:items-center gap-2 rounded-lg px-3 py-2.5"
      style={{ backgroundColor: "var(--danger-soft)", border: "1px solid var(--danger-border)" }}
    >
      <p className="text-xs flex-1" style={{ color: "var(--text-secondary)" }}>{text}</p>
      <div className="flex gap-2 shrink-0">
        <button
          type="button"
          onClick={onCancel}
          className="rounded-lg px-3 py-1.5 text-xs font-semibold"
          style={{ backgroundColor: "var(--bg-card)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
        >
          Cancel
        </button>
        <button
          type="button"
          onClick={onConfirm}
          className="rounded-lg px-3 py-1.5 text-xs font-semibold text-white"
          style={{ backgroundColor: "var(--danger)" }}
        >
          {confirmLabel}
        </button>
      </div>
    </div>
  );
}

export default function PetShopAdminCard({
  workspaceId,
  vertical,
  petState,
  onVerticalChange,
  onEntitlementsChange,
}: {
  workspaceId: string;
  /** The workspace's vertical ("" | "pet_shop"). */
  vertical: string;
  /** The pet_shop entitlement state; undefined = not granted. */
  petState: string | undefined;
  onVerticalChange: (vertical: string) => void;
  /** Called after a pet tools change succeeds. */
  onEntitlementsChange: () => Promise<void> | void;
}) {
  const [busy, setBusy] = useState<Action | null>(null);
  const [confirm, setConfirm] = useState<"mode_off" | "revoke" | null>(null);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  const modeOn = vertical === PET_VERTICAL;
  const state = toState(petState);
  const badge = TOOLS_BADGE[state];
  const granted = GRANTED_STATES.includes(state);

  const run = async (action: Action, fn: () => Promise<void>, okText: string) => {
    setBusy(action);
    setMsg(null);
    setConfirm(null);
    try {
      await fn();
      setMsg({ ok: true, text: okText });
    } catch (e) {
      setMsg({ ok: false, text: errorText(e) });
    } finally {
      setBusy(null);
    }
  };

  const setMode = (on: boolean) =>
    run(on ? "mode_on" : "mode_off", async () => {
      const v = on ? PET_VERTICAL : "";
      await api.adminSetWorkspaceVertical(workspaceId, v);
      onVerticalChange(v);
    }, on ? "Pet mode is on. The owner sees the pet screens on their next page load." : "Pet mode is off. The owner is back on the standard CRM.");

  const setTools = (action: "trial" | "active" | "revoke") => {
    const next = action === "trial" ? "test" : action === "active" ? "active" : "";
    const okText =
      action === "trial" ? "Pet tools granted as a trial." :
      action === "active" ? "Pet tools are active." :
      "Pet tools revoked.";
    return run(action, async () => {
      await api.adminSetWorkspaceProduct(workspaceId, PET_SKU, { state: next });
      await onEntitlementsChange();
    }, okText);
  };

  const anyBusy = busy !== null;

  return (
    <section
      className="rounded-2xl p-5 space-y-4"
      style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
    >
      <div className="flex items-center justify-between gap-3">
        <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Pet shop</h2>
        <span className="text-xs" style={{ color: "var(--text-muted)" }}>Pilot workspaces only</span>
      </div>
      <p className="text-xs" style={{ color: "var(--text-muted)" }}>
        <strong style={{ color: "var(--text-secondary)" }}>Pet mode</strong> switches the owner&apos;s CRM to the pet look and menu.{" "}
        <strong style={{ color: "var(--text-secondary)" }}>Pet tools</strong>{" "}unlock the counter bill, customers &amp; pets and reminders.
        The owner needs both.
      </p>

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
                  tone="danger"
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
                  disabled={anyBusy}
                  onClick={() => setMode(true)}
                />
              )}
            </div>
          </div>
          {confirm === "mode_off" && (
            <ConfirmRow
              text="Turn off pet mode? The owner goes back to the standard CRM and loses the pet menu. Their bills, customers and pets are kept."
              confirmLabel="Turn off pet mode"
              onConfirm={() => setMode(false)}
              onCancel={() => setConfirm(null)}
            />
          )}
        </div>

        {/* Pet tools (pet_shop entitlement) */}
        <div className="rounded-xl px-4 py-3" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border-soft)" }}>
          <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3">
            <div className="flex items-center gap-3 min-w-0">
              <span className="text-lg" aria-hidden>🧾</span>
              <div className="min-w-0">
                <p className="text-sm font-medium" style={{ color: "var(--text-primary)" }}>Pet tools</p>
                <Badge tone={badge.tone} label={badge.label} />
              </div>
            </div>
            <div className="flex flex-wrap items-center gap-2 shrink-0">
              <ActionButton
                label="Grant trial"
                busyLabel="Granting…"
                tone="info"
                busy={busy === "trial"}
                disabled={anyBusy || state === "test"}
                onClick={() => setTools("trial")}
              />
              <ActionButton
                label="Make active"
                busyLabel="Activating…"
                tone="success"
                busy={busy === "active"}
                disabled={anyBusy || state === "active"}
                onClick={() => setTools("active")}
              />
              <ActionButton
                label="Revoke"
                busyLabel="Revoking…"
                tone="danger"
                busy={busy === "revoke"}
                disabled={anyBusy || state === "none" || confirm === "revoke"}
                onClick={() => { setMsg(null); setConfirm("revoke"); }}
              />
            </div>
          </div>
          <p className="mt-2 text-xs" style={{ color: "var(--text-muted)" }}>
            Trial: the tools work but no WhatsApp receipts or reminders are sent. Active: they send too, once the
            workspace also has a live WhatsApp plan and a connected number.
          </p>
          {state === "past_due" && (
            <p className="mt-1 text-xs" style={{ color: "var(--warn)" }}>
              Past due: the tools still work during the grace period. Make active to clear it.
            </p>
          )}
          {state === "canceled" && (
            <p className="mt-1 text-xs" style={{ color: "var(--text-muted)" }}>
              Canceled: the tools are locked. Grant a trial or make active to turn them back on.
            </p>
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
          className="flex flex-col sm:flex-row sm:items-center gap-2 rounded-xl px-4 py-3"
          style={{ backgroundColor: "var(--warn-soft)", border: "1px solid var(--warn-border)" }}
        >
          <p className="text-xs flex-1" style={{ color: "var(--text-secondary)" }}>
            Pet tools are granted, but pet mode is off — the owner won&apos;t see the pet screens until it&apos;s on.
          </p>
          <ActionButton
            label="Turn on pet mode"
            busyLabel="Turning on…"
            tone="brand"
            busy={busy === "mode_on"}
            disabled={anyBusy}
            onClick={() => setMode(true)}
          />
        </div>
      )}
      {modeOn && !granted && (
        <div
          className="rounded-xl px-4 py-3"
          style={{ backgroundColor: "var(--info-soft)", border: "1px solid var(--info-border)" }}
        >
          <p className="text-xs" style={{ color: "var(--text-secondary)" }}>
            Pet mode is on but pet tools aren&apos;t granted — the owner sees an &ldquo;Early access — awaiting pilot
            approval&rdquo; card. Grant a trial to let them start.
          </p>
        </div>
      )}

      {msg && (
        <p role="status" className="text-xs font-medium" style={{ color: msg.ok ? "var(--success)" : "var(--danger)" }}>
          {msg.text}
        </p>
      )}
    </section>
  );
}
