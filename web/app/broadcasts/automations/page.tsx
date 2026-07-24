"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import Alert from "@/components/Alert";
import TemplatePreview from "@/components/broadcasts/TemplatePreview";
import {
  api,
  type Automation,
  type AutomationEvent,
  type MarketingTemplate,
  type MarketingConnection,
  type TemplateStatus,
} from "@/lib/api";

const MAX = 1024; // freeform_body cap (mirrors the backend validator)

// The 5 order-lifecycle stages, IN backend order. `when` = the one-line "when this sends"
// caption; `note` = a stage-specific honesty note (shown in the editor).
const STAGES: { event: AutomationEvent; icon: string; label: string; when: string; note?: string }[] = [
  { event: "order_confirmed", icon: "✅", label: "Order confirmed", when: "The moment a customer places an order." },
  {
    event: "order_shipped", icon: "🚚", label: "Shipped", when: "When you mark the order as shipped.",
    note: "{tracking_link} fills in automatically once you connect a courier (Delivery). Until then it’s left out.",
  },
  { event: "order_out_for_delivery", icon: "📦", label: "Out for delivery", when: "When the courier heads out for the final drop." },
  {
    event: "order_delivered", icon: "🎉", label: "Delivered", when: "When the order is marked delivered.",
    note: "When Google Reviews is connected, a review request ({review_link}) is added to this message automatically.",
  },
  { event: "order_cancelled", icon: "❌", label: "Cancelled", when: "When an order is cancelled." },
];

// The closed token set the copy can use. The server resolves each at send time.
const TOKENS: { token: string; label: string }[] = [
  { token: "{customer_name}", label: "Customer name" },
  { token: "{order_number}", label: "Order number" },
  { token: "{amount}", label: "Amount" },
  { token: "{tracking_link}", label: "Tracking link" },
  { token: "{store_name}", label: "Store name" },
  { token: "{review_link}", label: "Review link" },
];

// Sample values used only to render the WhatsApp preview (never sent).
const SAMPLE: Record<string, string> = {
  "{customer_name}": "Aarav",
  "{order_number}": "1042",
  "{amount}": "₹1,299",
  "{tracking_link}": "track.smartseller.in/o/1042",
  "{store_name}": "Aria Store",
  "{review_link}": "g.page/r/review",
};

function resolveTokens(body: string): string {
  return body.replace(/\{(customer_name|order_number|amount|tracking_link|store_name|review_link)\}/g, (m) => SAMPLE[m] ?? m);
}

// Mirrors the templates page STATUS_META (same theme tokens — the CSS vars are the shared source).
const STATUS_META: Record<TemplateStatus, { label: string; color: string; bg: string }> = {
  draft: { label: "Draft", color: "var(--text-muted)", bg: "var(--bg-hover)" },
  pending: { label: "Pending", color: "var(--warn)", bg: "var(--warn-soft)" },
  approved: { label: "Approved", color: "var(--success)", bg: "var(--success-soft)" },
  rejected: { label: "Rejected", color: "var(--danger)", bg: "var(--danger-soft)" },
};

export default function Automations() {
  const [automations, setAutomations] = useState<Automation[] | null>(null);
  const [templates, setTemplates] = useState<MarketingTemplate[]>([]);
  const [conn, setConn] = useState<MarketingConnection | null>(null);
  const [botId, setBotId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api.listAutomations().then(setAutomations).catch((e) => setError((e as Error).message));
    api.listTemplates().then(setTemplates).catch(() => {});
    api.getMarketingConnection().then(setConn).catch(() => {});
    api.listBots()
      .then((bots) => setBotId((bots.find((b) => !b.disabled) ?? bots[0])?.id ?? null))
      .catch(() => {});
  }, []);

  // Keep the list in backend order regardless of what the API returned.
  const byEvent = useMemo(() => {
    const m = new Map<AutomationEvent, Automation>();
    for (const a of automations ?? []) m.set(a.event, a);
    return m;
  }, [automations]);

  const applySaved = (saved: Automation) =>
    setAutomations((prev) => (prev ?? []).map((a) => (a.event === saved.event ? saved : a)));

  return (
    <div className="space-y-6">
      <div>
        <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>
          <Link href="/broadcasts" className="hover:underline">Broadcasts</Link> · Order updates
        </p>
        <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Order updates</h1>
        <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>
          We message your customer automatically at each step — review and edit what we say.
        </p>
      </div>

      {error && <Alert variant="error" dismissible onDismiss={() => setError(null)}>{error}</Alert>}
      {conn && !conn.connected && (
        <Alert variant="warning" action={{ label: "Connect WhatsApp →", href: botId ? `/bots/${botId}/settings` : "/setup" }}>
          Connect a WhatsApp number first (WhatsApp → Configuration) so these updates actually send. You can still edit the copy here.
        </Alert>
      )}

      {!automations && (
        <div className="space-y-3">
          {STAGES.map((s) => (
            <div key={s.event} className="h-20 rounded-2xl animate-pulse" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }} />
          ))}
        </div>
      )}

      {automations && (
        <div className="relative space-y-3">
          {STAGES.map((meta, i) => {
            const a = byEvent.get(meta.event);
            if (!a) return null;
            return (
              <StageCard
                key={meta.event}
                meta={meta}
                automation={a}
                template={a.template_id ? templates.find((t) => t.id === a.template_id) : undefined}
                isLast={i === STAGES.length - 1}
                onSaved={applySaved}
              />
            );
          })}
        </div>
      )}
    </div>
  );
}

/* ── One lifecycle stage ──────────────────────────────────────────────────── */
function StageCard({
  meta, automation, template, isLast, onSaved,
}: {
  meta: (typeof STAGES)[number];
  automation: Automation;
  template?: MarketingTemplate;
  isLast: boolean;
  onSaved: (a: Automation) => void;
}) {
  const [expanded, setExpanded] = useState(false);
  const [body, setBody] = useState(automation.freeform_body);
  const [busy, setBusy] = useState(false);
  const [toggling, setToggling] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const [menuOpen, setMenuOpen] = useState(false);
  const taRef = useRef<HTMLTextAreaElement>(null);

  const enabled = automation.enabled;
  const preview = resolveTokens(expanded ? body : automation.freeform_body);
  const firstLine = preview.split("\n").find((l) => l.trim()) ?? "No message set.";
  const over = body.length > MAX;
  const canSave = body.trim().length > 0 && !over && body !== automation.freeform_body;

  const persist = async (patch: { enabled: boolean; freeform_body: string }) => {
    const saved = await api.saveAutomation(automation.event, {
      ...patch,
      template_id: automation.template_id || undefined,
      variables: automation.variables,
    });
    onSaved(saved);
    return saved;
  };

  const toggle = async (next: boolean) => {
    setToggling(true); setErr(null);
    try { await persist({ enabled: next, freeform_body: automation.freeform_body }); }
    catch (e) { setErr((e as Error).message); }
    finally { setToggling(false); }
  };

  const save = async () => {
    setBusy(true); setErr(null);
    try { await persist({ enabled, freeform_body: body }); setExpanded(false); }
    catch (e) { setErr((e as Error).message); }
    finally { setBusy(false); }
  };

  const openEditor = () => { setBody(automation.freeform_body); setErr(null); setExpanded(true); };
  const cancel = () => { setBody(automation.freeform_body); setErr(null); setExpanded(false); };

  const insert = (token: string) => {
    setMenuOpen(false);
    const ta = taRef.current;
    if (!ta) { setBody((b) => b + token); return; }
    const start = ta.selectionStart ?? body.length;
    const end = ta.selectionEnd ?? body.length;
    const next = body.slice(0, start) + token + body.slice(end);
    setBody(next);
    requestAnimationFrame(() => { ta.focus(); const pos = start + token.length; ta.setSelectionRange(pos, pos); });
  };

  return (
    <div className="relative flex gap-3 sm:gap-4">
      {/* Lifecycle rail — the connector line ties the stages into one flow. */}
      <div className="relative flex flex-col items-center">
        <div
          className="relative z-10 grid h-10 w-10 shrink-0 place-items-center rounded-full text-lg"
          style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)", opacity: enabled ? 1 : 0.55 }}
        >
          {meta.icon}
        </div>
        {!isLast && <div className="absolute top-10 w-px" style={{ left: "50%", bottom: -12, backgroundColor: "var(--border)" }} aria-hidden />}
      </div>

      {/* Card */}
      <div
        className="min-w-0 flex-1 rounded-2xl transition-opacity"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)", opacity: enabled ? 1 : 0.7 }}
      >
        <div className="p-4">
          <div className="flex items-start gap-3">
            <div className="min-w-0 flex-1">
              <div className="flex flex-wrap items-center gap-2">
                <h2 className="text-sm font-bold" style={{ color: "var(--text-primary)" }}>{meta.label}</h2>
                <DeliveryBadge template={template} hasTemplate={!!automation.template_id} />
              </div>
              <p className="mt-0.5 text-xs" style={{ color: "var(--text-muted)" }}>{meta.when}</p>
            </div>
            <div className="flex shrink-0 items-center gap-2">
              <Switch checked={enabled} disabled={toggling} onChange={toggle} label={`${meta.label} updates`} />
              {!expanded && (
                <button
                  onClick={openEditor}
                  className="rounded-lg px-3 py-1.5 text-xs font-semibold"
                  style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
                >
                  Edit
                </button>
              )}
            </div>
          </div>

          {/* Collapsed preview — first line of the resolved copy. */}
          {!expanded && (
            <p className="mt-2 truncate text-sm" style={{ color: "var(--text-muted)" }}>{firstLine}</p>
          )}
        </div>

        {/* Expanded editor */}
        {expanded && (
          <div className="border-t px-4 py-4 space-y-4" style={{ borderColor: "var(--border)" }}>
            {err && <Alert variant="error" size="sm" dismissible onDismiss={() => setErr(null)}>{err}</Alert>}
            <div className="grid grid-cols-1 gap-4 lg:grid-cols-[1fr_260px]">
              {/* Left: message editor */}
              <div className="space-y-2">
                <div className="flex items-center justify-between">
                  <label className="text-xs font-medium" style={{ color: "var(--text-muted)" }}>Message</label>
                  <div className="flex items-center gap-2">
                    <div className="relative">
                      <button
                        onClick={() => setMenuOpen((o) => !o)}
                        className="rounded-md px-2 py-0.5 text-xs font-semibold"
                        style={{ backgroundColor: "var(--brand-soft)", color: "var(--brand)" }}
                      >
                        + Insert
                      </button>
                      {menuOpen && (
                        <>
                          <div className="fixed inset-0 z-20" onClick={() => setMenuOpen(false)} aria-hidden />
                          <div
                            className="absolute right-0 z-30 mt-1 w-52 overflow-hidden rounded-xl py-1 shadow-lg"
                            style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
                          >
                            {TOKENS.map((t) => (
                              <button
                                key={t.token}
                                onClick={() => insert(t.token)}
                                className="flex w-full items-center justify-between gap-2 px-3 py-2 text-left text-xs hover:opacity-80"
                                style={{ color: "var(--text-secondary)" }}
                              >
                                <span>{t.label}</span>
                                <span className="font-mono text-[10px]" style={{ color: "var(--text-muted)" }}>{t.token}</span>
                              </button>
                            ))}
                          </div>
                        </>
                      )}
                    </div>
                    <span className="text-[11px] tabular-nums" style={{ color: over ? "var(--danger)" : "var(--text-muted)" }}>{body.length}/{MAX}</span>
                  </div>
                </div>
                <textarea
                  ref={taRef}
                  value={body}
                  onChange={(e) => setBody(e.target.value)}
                  rows={6}
                  maxLength={MAX + 100}
                  placeholder="Hi {customer_name}, your order {order_number} is confirmed…"
                  className="w-full rounded-xl px-3 py-2 text-sm outline-none"
                  style={{ backgroundColor: "var(--bg-hover)", border: `1px solid ${over ? "var(--danger)" : "var(--border)"}`, color: "var(--text-primary)", resize: "vertical" }}
                />
                {meta.note && <p className="text-[11px] leading-relaxed" style={{ color: "var(--text-muted)" }}>{meta.note}</p>}
                <p className="text-[11px] leading-relaxed" style={{ color: "var(--text-muted)" }}>
                  Sent free when the customer messaged in the last 24 hours. Outside that window, WhatsApp needs an approved template —{" "}
                  <Link href="/broadcasts/templates" className="font-semibold underline" style={{ color: "var(--brand)" }}>use a template</Link>.
                </p>
              </div>

              {/* Right: live WhatsApp preview */}
              <div className="rounded-xl p-4" style={{ backgroundColor: "#0B141A" }}>
                <p className="mb-3 text-[10px] font-semibold uppercase tracking-wider" style={{ color: "rgba(255,255,255,0.4)" }}>Preview</p>
                <TemplatePreview headerFormat="" headerText="" headerMediaURL="" body={resolveTokens(body)} samples={[]} footer="" buttons={[]} />
              </div>
            </div>

            <div className="flex items-center justify-end gap-2">
              <button
                onClick={cancel}
                className="rounded-lg px-4 py-2 text-sm font-medium"
                style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
              >
                Cancel
              </button>
              <button
                onClick={save}
                disabled={busy || !canSave}
                className="rounded-lg px-4 py-2 text-sm font-semibold text-white disabled:opacity-50"
                style={{ backgroundColor: "var(--brand)" }}
              >
                {busy ? "Saving…" : "Save"}
              </button>
            </div>
          </div>
        )}
      </div>
    </div>
  );
}

// DeliveryBadge — honest transport indicator. Default free-form; a set template shows its
// Meta status in the same colours as the Templates page.
function DeliveryBadge({ template, hasTemplate }: { template?: MarketingTemplate; hasTemplate: boolean }) {
  if (hasTemplate) {
    const m = template ? STATUS_META[template.meta_status] : STATUS_META.draft;
    return (
      <span className="inline-flex items-center rounded-full px-2 py-0.5 text-[11px] font-semibold" style={{ backgroundColor: m.bg, color: m.color }}>
        Template: {m.label}
      </span>
    );
  }
  return (
    <span className="inline-flex items-center rounded-full px-2 py-0.5 text-[11px] font-semibold" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-muted)" }}>
      Free-form
    </span>
  );
}

// Switch — a 36×20 toggle pill (tokens, theme-aware). Kept local to avoid pulling the
// website-editor bundle into the broadcasts route.
function Switch({ checked, onChange, disabled, label }: { checked: boolean; onChange: (v: boolean) => void; disabled?: boolean; label?: string }) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className="relative inline-flex h-5 w-9 shrink-0 items-center rounded-full transition-colors disabled:opacity-50"
      style={{ backgroundColor: checked ? "var(--brand)" : "var(--border)" }}
    >
      <span
        className="inline-block h-3.5 w-3.5 transform rounded-full bg-white transition-transform"
        style={{ transform: checked ? "translateX(18px)" : "translateX(3px)" }}
      />
    </button>
  );
}
