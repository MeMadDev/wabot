"use client";

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import { supabase } from "@/lib/supabase";
import Alert from "@/components/Alert";
import { api, type Workspace, type ProductPrice } from "@/lib/api";
import { PRODUCTS } from "@/lib/products";
import { useVertical } from "@/components/VerticalProvider";
import PetSettingsCard, { PetBusinessNameHelp } from "@/components/pets/PetSettingsCard";
import { PET_APPEARANCE_NOTE } from "@/lib/pets";

const STATE_BADGE: Record<string, { label: string; bg: string; text: string }> = {
  active: { label: "Live", bg: "rgba(16,185,129,0.12)", text: "#10b981" },
  past_due: { label: "Renewal due", bg: "rgba(234,179,8,0.12)", text: "#eab308" },
  test: { label: "Testing — free", bg: "rgba(59,130,246,0.12)", text: "#60a5fa" },
  canceled: { label: "Canceled", bg: "rgba(100,116,139,0.12)", text: "#94a3b8" },
};

function rupees(paise?: number) {
  return paise == null ? "—" : `₹${Math.round(paise / 100).toLocaleString("en-IN")}`;
}

/* ── AI takeover pause ────────────────────────────────────────────────────── */

const PAUSE_DEFAULT_MINUTES = 720; // 12h — mirrors the backend default

const PAUSE_PRESETS: { value: number; label: string }[] = [
  { value: 30, label: "30 minutes" },
  { value: 60, label: "1 hour" },
  { value: 120, label: "2 hours" },
  { value: 240, label: "4 hours" },
  { value: 480, label: "8 hours" },
  { value: 720, label: "12 hours" },
  { value: 1440, label: "24 hours" },
  { value: 2880, label: "2 days" },
  { value: 4320, label: "3 days" },
];

// Honest label for any minute value the API may hold (e.g. 90 set via API → "90 minutes").
function formatPauseMinutes(m: number): string {
  if (m % 1440 === 0) { const d = m / 1440; return d === 1 ? "1 day" : `${d} days`; }
  if (m % 60 === 0) { const h = m / 60; return h === 1 ? "1 hour" : `${h} hours`; }
  return m === 1 ? "1 minute" : `${m} minutes`;
}

function pauseLabel(m: number): string {
  return PAUSE_PRESETS.find((p) => p.value === m)?.label ?? formatPauseMinutes(m);
}

// House CRM dropdown (same interaction pattern as FilterDropdown on /orders),
// styled as a full-width Settings form control.
function DurationDropdown({
  value, onChange, disabled,
}: {
  value: number;
  onChange: (v: number) => void;
  disabled?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) return;
    const handler = (e: MouseEvent) => { if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false); };
    document.addEventListener("mousedown", handler);
    return () => document.removeEventListener("mousedown", handler);
  }, [open]);
  return (
    <div ref={ref} className="relative max-w-xs">
      <button
        type="button"
        aria-haspopup="listbox"
        aria-expanded={open}
        disabled={disabled}
        onClick={() => setOpen((o) => !o)}
        className="w-full flex items-center justify-between gap-2 h-11 px-3 rounded-xl text-sm transition-all select-none disabled:opacity-50"
        style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)", color: "var(--text-primary)" }}
      >
        <span className="font-semibold">{pauseLabel(value)}</span>
        <svg
          className="w-3.5 h-3.5 shrink-0 transition-transform"
          style={{ transform: open ? "rotate(180deg)" : "rotate(0deg)", color: "var(--text-muted)" }}
          fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2.5}
        >
          <path strokeLinecap="round" strokeLinejoin="round" d="M19 9l-7 7-7-7" />
        </svg>
      </button>
      {open && (
        <div
          role="listbox"
          className="absolute top-full left-0 mt-2 z-50 w-full max-h-72 overflow-y-auto rounded-xl py-1"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)", boxShadow: "0 8px 24px rgba(0,0,0,0.4)" }}
        >
          {PAUSE_PRESETS.map((o) => (
            <button
              key={o.value}
              type="button"
              role="option"
              aria-selected={value === o.value}
              onClick={() => { onChange(o.value); setOpen(false); }}
              className="w-full flex items-center justify-between gap-4 px-4 py-3 text-sm transition-all text-left"
              style={{
                backgroundColor: value === o.value ? "var(--brand-soft)" : "transparent",
                color: value === o.value ? "var(--brand)" : "var(--text-secondary)",
              }}
            >
              <span className="font-medium">{o.label}</span>
              {o.value === PAUSE_DEFAULT_MINUTES && (
                <span className="text-xs" style={{ color: "var(--text-muted)" }}>Default</span>
              )}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

export default function Settings() {
  const { isPet, granted, live } = useVertical();
  const [email, setEmail] = useState<string | null>(null);
  const [workspace, setWorkspace] = useState<Workspace | null>(null);
  const [prices, setPrices] = useState<Record<string, ProductPrice>>({});
  const [ents, setEnts] = useState<Record<string, string>>({});
  // Password changes go through an emailed recovery link, never an in-session form,
  // so a hijacked session can't take over the account.
  const RESET_COOLDOWN_SECONDS = 60;
  const [resetSending, setResetSending] = useState(false);
  const [resetCooldown, setResetCooldown] = useState(0);
  const [resetMsg, setResetMsg] = useState<{ type: "ok" | "err"; text: string } | null>(null);
  // Editable business / workspace name.
  const [wsName, setWsName] = useState("");
  const [wsSaving, setWsSaving] = useState(false);
  const [wsMsg, setWsMsg] = useState<{ type: "ok" | "err"; text: string } | null>(null);
  // AI takeover pause duration (saved inline on change).
  const [pauseSaving, setPauseSaving] = useState(false);
  const [pauseMsg, setPauseMsg] = useState<{ type: "ok" | "err"; text: string } | null>(null);

  useEffect(() => {
    supabase.auth.getSession().then(({ data }) => {
      setEmail(data.session?.user?.email ?? null);
    });
    api.getWorkspace().then((w) => { setWorkspace(w); setWsName(w.name || ""); }).catch(() => {/* not logged in or file mode */});
    // Prices come from the admin-managed price book (never hardcoded).
    api.listProductPrices().then((r) => {
      const m: Record<string, ProductPrice> = {};
      r.products.forEach((x) => (m[x.sku] = x));
      setPrices(m);
    }).catch(() => {});
    api.myProducts().then((r) => {
      const m: Record<string, string> = {};
      r.entitlements.forEach((e) => (m[e.sku] = e.state));
      setEnts(m);
    }).catch(() => {});
  }, []);

  const allAccessActive = ents["all_access"] === "active" || ents["all_access"] === "past_due";

  const saveWorkspaceName = async (e: React.FormEvent) => {
    e.preventDefault();
    const name = wsName.trim();
    if (!name) { setWsMsg({ type: "err", text: "Business name can't be empty." }); return; }
    if (name === (workspace?.name ?? "")) { setWsMsg({ type: "ok", text: "No changes." }); return; }
    setWsSaving(true); setWsMsg(null);
    try {
      const updated = await api.updateWorkspace({ name });
      setWorkspace(updated);
      setWsName(updated.name);
      setWsMsg({ type: "ok", text: "Business name updated." });
    } catch (err) {
      setWsMsg({ type: "err", text: (err as Error).message });
    } finally { setWsSaving(false); }
  };

  const pauseMinutes = workspace?.pause_resume_minutes ?? PAUSE_DEFAULT_MINUTES;

  const savePause = async (minutes: number) => {
    if (!workspace || minutes === pauseMinutes) return;
    setPauseSaving(true); setPauseMsg(null);
    try {
      const updated = await api.updateWorkspace({ pause_resume_minutes: minutes });
      setWorkspace(updated);
      setPauseMsg({ type: "ok", text: `Saved — the AI now resumes after ${pauseLabel(minutes)}.` });
    } catch (err) {
      setPauseMsg({ type: "err", text: (err as Error).message });
    } finally { setPauseSaving(false); }
  };

  useEffect(() => {
    if (resetCooldown <= 0) return;
    const t = setTimeout(() => setResetCooldown((c) => c - 1), 1000);
    return () => clearTimeout(t);
  }, [resetCooldown]);

  const sendPasswordReset = async () => {
    setResetSending(true);
    setResetMsg(null);
    const { error } = await supabase.auth.resetPasswordForEmail(email!, {
      redirectTo: `${window.location.origin}/reset-password`,
    });
    setResetSending(false);
    if (error) {
      setResetMsg({ type: "err", text: error.message });
    } else {
      setResetMsg({ type: "ok", text: `Check your inbox — we've sent a link to ${email}. It expires in about an hour.` });
      setResetCooldown(RESET_COOLDOWN_SECONDS);
    }
  };

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-2xl mx-auto space-y-8 animate-fade-up">
      {/* Header */}
      <div>
        <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>
          Account
        </p>
        <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Settings</h1>
        <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>
          Manage your account and subscription.
        </p>
      </div>

      {/* Business / workspace name */}
      <section
        className="rounded-2xl p-5 space-y-4"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      >
        <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Business name</h2>
        <p className="text-xs" style={{ color: "var(--text-muted)" }}>
          Shown across your dashboard and used as the default name for your website and bot. Changing it
          here is safe — your existing website address and bot links don&apos;t change.
        </p>
        <form onSubmit={saveWorkspaceName} className="space-y-3">
          <input
            type="text"
            className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none transition-all"
            style={{ backgroundColor: "var(--bg-app)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
            value={wsName}
            onChange={(e) => setWsName(e.target.value)}
            placeholder="e.g. Glow Family Salon"
            autoComplete="organization"
          />
          {isPet && <PetBusinessNameHelp />}
          {wsMsg && (
            <Alert variant={wsMsg.type === "ok" ? "success" : "error"} size="sm">
              {wsMsg.text}
            </Alert>
          )}
          <button
            type="submit"
            disabled={wsSaving || !wsName.trim()}
            className="rounded-xl px-4 py-2.5 text-sm font-semibold text-white transition-all disabled:opacity-50 hover:opacity-90"
            style={{ backgroundColor: "var(--brand)" }}
          >
            {wsSaving ? "Saving…" : "Save name"}
          </button>
        </form>
      </section>

      {/* Pet shop: receipts template pack + reminder hours (granted pet mode only) */}
      {isPet && granted && <PetSettingsCard live={live} />}
      {isPet && (
        <section className="rounded-2xl p-5 space-y-2" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
          <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Appearance</h2>
          <p className="text-xs" style={{ color: "var(--text-muted)" }}>{PET_APPEARANCE_NOTE}</p>
        </section>
      )}

      {/* AI takeover pause */}
      <section
        className="rounded-2xl p-5 space-y-4"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      >
        <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>AI takeover pause</h2>
        <p className="text-xs" style={{ color: "var(--text-muted)" }}>
          When you reply to a customer yourself, the AI pauses on that chat. Choose how long before it
          resumes automatically.
        </p>
        <div className="flex items-center gap-3">
          <DurationDropdown value={pauseMinutes} onChange={savePause} disabled={!workspace || pauseSaving} />
          {pauseSaving && (
            <span className="text-xs" style={{ color: "var(--text-muted)" }}>Saving…</span>
          )}
        </div>
        <p className="text-xs" style={{ color: "var(--text-muted)" }}>
          Applies to every chat you take over, across all your WhatsApp conversations.
        </p>
        {pauseMsg && (
          <Alert variant={pauseMsg.type === "ok" ? "success" : "error"} size="sm">
            {pauseMsg.text}
          </Alert>
        )}
      </section>

      {/* Account info */}
      <section
        className="rounded-2xl p-5 space-y-4"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      >
        <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Account</h2>

        <div>
          <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>Email</p>
          <p
            className="rounded-xl px-3 py-2.5 text-sm"
            style={{ backgroundColor: "var(--bg-app)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
          >
            {email ?? "—"}
          </p>
          <p className="text-xs mt-1" style={{ color: "var(--text-muted)" }}>Your login email cannot be changed here.</p>
        </div>

        <div className="space-y-3">
          <div>
            <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>Change password</p>
            <p className="text-sm" style={{ color: "var(--text-secondary)" }}>
              We&apos;ll email a secure link to <strong style={{ color: "var(--text-primary)" }}>{email ?? "your login email"}</strong> to set a new password.
            </p>
          </div>

          {resetMsg && (
            <Alert variant={resetMsg.type === "ok" ? "success" : "error"} size="sm">
              {resetMsg.text}
            </Alert>
          )}

          <button
            type="button"
            onClick={sendPasswordReset}
            disabled={!email || resetSending || resetCooldown > 0}
            className="rounded-xl px-4 py-2.5 text-sm font-semibold text-white transition-all disabled:opacity-50 hover:opacity-90"
            style={{ backgroundColor: "var(--brand)" }}
          >
            {resetSending
              ? "Sending…"
              : resetCooldown > 0
                ? `Email sent — resend in ${resetCooldown}s`
                : "Send password reset email"}
          </button>
        </div>
      </section>

      {/* Subscription */}
      <section
        className="rounded-2xl p-5 space-y-4"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      >
        <div className="flex items-center justify-between">
          <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Your products</h2>
          <Link href="/billing" className="text-xs font-semibold" style={{ color: "var(--brand)" }}>
            Manage in Subscriptions →
          </Link>
        </div>

        <p className="text-xs" style={{ color: "var(--text-muted)" }}>
          Try any product free — pay only when you go live. Prices below are live.
        </p>

        <div className="space-y-3">
          {PRODUCTS.map((p) => {
            const soon = (prices[p.sku]?.status ?? p.status) === "coming_soon";
            const state = allAccessActive ? "active" : ents[p.sku];
            const badge = state ? STATE_BADGE[state] : undefined;
            return (
              <div
                key={p.sku}
                className="flex items-center justify-between rounded-xl px-4 py-3"
                style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border-soft)" }}
              >
                <div className="flex items-center gap-3 min-w-0">
                  <span className="text-lg" aria-hidden>{p.icon}</span>
                  <div className="min-w-0">
                    <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{p.name}</p>
                    <p className="text-xs truncate" style={{ color: "var(--text-muted)" }}>{p.tagline}</p>
                  </div>
                </div>
                <div className="flex items-center gap-3 shrink-0">
                  {badge && (
                    <span className="text-[11px] font-semibold px-2 py-0.5 rounded-full" style={{ backgroundColor: badge.bg, color: badge.text }}>
                      {badge.label}
                    </span>
                  )}
                  <span className="text-sm font-semibold" style={{ color: "var(--text-secondary)" }}>
                    {soon ? "Coming soon" : `${rupees(prices[p.sku]?.monthly_paise)}/mo`}
                  </span>
                </div>
              </div>
            );
          })}
        </div>
      </section>
    </div>
  );
}
