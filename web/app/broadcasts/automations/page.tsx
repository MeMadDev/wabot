"use client";

import { useEffect, useMemo, useState } from "react";
import Link from "next/link";
import Alert from "@/components/Alert";
import TemplatePreview from "@/components/broadcasts/TemplatePreview";
import TokenTextarea from "@/components/broadcasts/TokenTextarea";
import OrderTemplateModal from "@/components/broadcasts/OrderTemplateModal";
import { BODY_MAX, FREEFORM_TOKENS, resolveTokens } from "@/components/broadcasts/orderTokens";
import {
  api,
  AUTOMATIONS_NOT_IN_MODE,
  primaryBot,
  type ApiError,
  type Automation,
  type AutomationEvent,
  type LifecycleDraft,
  type MarketingTemplate,
  type MarketingConnection,
  type TemplateStatus,
  type VariableBinding,
  type VariableKind,
} from "@/lib/api";
import { connectOrSetupHref } from "@/lib/connectWhatsApp";

// The 5 order-lifecycle stages, IN backend order. `when` = the one-line "when this sends"
// caption; `note` = a stage-specific honesty note (shown in the free-form editor).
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

// Mirrors the templates page STATUS_META (same theme tokens — the CSS vars are the shared source).
const STATUS_META: Record<TemplateStatus, { label: string; color: string; bg: string }> = {
  draft: { label: "Draft", color: "var(--text-muted)", bg: "var(--bg-hover)" },
  pending: { label: "In review", color: "var(--warn)", bg: "var(--warn-soft)" },
  approved: { label: "Approved", color: "var(--success)", bg: "var(--success-soft)" },
  rejected: { label: "Rejected", color: "var(--danger)", bg: "var(--danger-soft)" },
};

// tokenForKind / reverseBody turn a Meta {{n}} body back into editable {token} copy using
// the automation's ordered bindings, so an existing (draft/rejected) template reopens as
// copy — the owner never sees {{1}}. Unknown bindings are left as-is (won't happen for a
// curated order template, which only uses the closed token set).
function tokenForKind(kind: VariableKind): string {
  switch (kind) {
    case "customer_name":
    case "name":
      return "{customer_name}";
    case "order_number":
      return "{order_number}";
    case "amount":
      return "{amount}";
    case "literal":
      return "{store_name}";
    default:
      return "";
  }
}
function reverseBody(body: string, bindings: VariableBinding[]): string {
  return body.replace(/\{\{\s*(\d+)\s*\}\}/g, (m, n) => {
    const b = bindings[Number(n) - 1];
    return (b ? tokenForKind(b.kind) : "") || m;
  });
}

export default function Automations() {
  const [automations, setAutomations] = useState<Automation[] | null>(null);
  const [templates, setTemplates] = useState<MarketingTemplate[]>([]);
  const [drafts, setDrafts] = useState<Partial<Record<AutomationEvent, LifecycleDraft[]>>>({});
  const [conn, setConn] = useState<MarketingConnection | null>(null);
  const [botId, setBotId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  // Pets mode: order-update automations live in Products mode (409 automations_not_in_mode).
  const [notInMode, setNotInMode] = useState(false);

  useEffect(() => {
    api.listAutomations().then(setAutomations).catch((e: ApiError) => {
      if (e.code === "automations_not_in_mode") setNotInMode(true);
      else setError(e.message);
    });
    api.listTemplates().then(setTemplates).catch(() => {});
    api.listAutomationDrafts().then(setDrafts).catch(() => {});
    api.getMarketingConnection().then(setConn).catch(() => {});
    api.listBots()
      .then((bots) => setBotId(primaryBot(bots)?.id ?? null))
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
  const upsertTemplate = (t: MarketingTemplate) =>
    setTemplates((prev) => [t, ...prev.filter((x) => x.id !== t.id)]);
  const onCreated = (r: { automation: Automation; template: MarketingTemplate }) => {
    applySaved(r.automation);
    upsertTemplate(r.template);
  };

  const connectHref = connectOrSetupHref(botId);

  return (
    <div className="space-y-6">
      <div>
        <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>
          <Link href="/broadcasts" className="inline-flex min-h-11 items-center hover:underline sm:min-h-0">Broadcasts</Link> · Order updates
        </p>
        <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Order updates</h1>
        <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>
          We message your customer automatically at each step — review and edit what we say.
        </p>
      </div>

      {error && <Alert variant="error" dismissible onDismiss={() => setError(null)}>{error}</Alert>}
      {notInMode && <Alert variant="info">{AUTOMATIONS_NOT_IN_MODE}</Alert>}
      {conn && !conn.connected && !notInMode && (
        <Alert variant="warning" action={{ label: "Connect WhatsApp →", href: connectHref }}>
          Connect a WhatsApp number first (WhatsApp → Configuration) so these updates actually send. You can still edit the copy here.
        </Alert>
      )}

      {!automations && !notInMode && (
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
                drafts={drafts[meta.event] ?? []}
                connectHref={connectHref}
                isLast={i === STAGES.length - 1}
                onSaved={applySaved}
                onTemplateUpsert={upsertTemplate}
                onTemplatesReplace={setTemplates}
                onCreated={onCreated}
              />
            );
          })}
        </div>
      )}
    </div>
  );
}

const NEEDS_NEW_TEMPLATE = "This order update can't send: its template has a blank in the heading or link. Pick a different template.";

/* ── One lifecycle stage ──────────────────────────────────────────────────── */
function StageCard({
  meta, automation, template, drafts, connectHref, isLast,
  onSaved, onTemplateUpsert, onTemplatesReplace, onCreated,
}: {
  meta: (typeof STAGES)[number];
  automation: Automation;
  template?: MarketingTemplate;
  drafts: LifecycleDraft[];
  connectHref: string;
  isLast: boolean;
  onSaved: (a: Automation) => void;
  onTemplateUpsert: (t: MarketingTemplate) => void;
  onTemplatesReplace: (list: MarketingTemplate[]) => void;
  onCreated: (r: { automation: Automation; template: MarketingTemplate }) => void;
}) {
  const [expanded, setExpanded] = useState(false);
  const [body, setBody] = useState(automation.freeform_body);
  const [busy, setBusy] = useState(false);
  const [toggling, setToggling] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  // Out-of-window template state.
  const [modalOpen, setModalOpen] = useState(false);
  const [modalPrefill, setModalPrefill] = useState<{ body: string; name: string } | null>(null);
  const [statusBusy, setStatusBusy] = useState(false);
  const [statusErr, setStatusErr] = useState<string | null>(null);
  const [viewOpen, setViewOpen] = useState(false);

  const enabled = automation.enabled;
  const firstLine = (resolveTokens(automation.freeform_body).split("\n").find((l) => l.trim())) ?? "No message set.";
  const over = body.length > BODY_MAX;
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

  // Modal openers.
  const openPicker = () => { setModalPrefill(null); setModalOpen(true); };
  const openEdit = () => {
    if (template) setModalPrefill({ body: reverseBody(template.body, automation.variables), name: template.name });
    else setModalPrefill(null);
    setModalOpen(true);
  };

  // Status actions.
  const submitExisting = async () => {
    if (!template) return;
    setStatusBusy(true); setStatusErr(null);
    try { onTemplateUpsert(await api.submitTemplate(template.id)); }
    catch (e) { setStatusErr((e as Error).message); }
    finally { setStatusBusy(false); }
  };
  const checkStatus = async () => {
    setStatusBusy(true); setStatusErr(null);
    try { onTemplatesReplace(await api.syncTemplates()); }
    catch (e) { setStatusErr((e as Error).message); }
    finally { setStatusBusy(false); }
  };

  // The template has a blank an order update can't fill; the server skips it at send.
  const needsNewTemplate = automation.needs_new_template ? (
    <div className="mt-2">
      <Alert variant="warning" size="sm" action={{ label: "Pick a different template", onClick: openPicker }}>
        {NEEDS_NEW_TEMPLATE}
      </Alert>
    </div>
  ) : null;

  const renderStatus = (compact: boolean) => {
    const hasTemplate = !!automation.template_id;
    const st: TemplateStatus | "none" = hasTemplate ? (template?.meta_status ?? "draft") : "none";

    const pill =
      hasTemplate ? <DeliveryBadge template={template} /> : (
        <span className="inline-flex items-center rounded-full px-2 py-0.5 text-[11px] font-semibold" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-muted)" }}>
          Not set up
        </span>
      );

    let line = "";
    let actions: { label: string; run: () => void; primary?: boolean }[] = [];
    switch (st) {
      case "none":
        line = "WhatsApp needs an approved template to reach a customer after 24 hours.";
        actions = [{ label: "Set up a template", run: openPicker, primary: true }];
        break;
      case "draft":
        line = "Saved as a draft — not submitted yet.";
        actions = [{ label: "Continue", run: openEdit, primary: true }, { label: "Submit for approval", run: submitExisting }];
        break;
      case "pending":
        line = "WhatsApp is reviewing this — usually within a day.";
        actions = [{ label: statusBusy ? "Checking…" : "Check status", run: checkStatus }];
        break;
      case "approved":
        line = "Sends automatically once the 24-hour window closes.";
        actions = [{ label: viewOpen ? "Hide" : "View", run: () => setViewOpen((v) => !v) }, { label: "Replace", run: openPicker }];
        break;
      case "rejected":
        line = template?.meta_reject_reason
          ? `WhatsApp couldn’t approve this: ${template.meta_reject_reason}`
          : "WhatsApp couldn’t approve this template.";
        actions = [{ label: "Edit & resubmit", run: openEdit, primary: true }, { label: "Pick a different draft", run: openPicker }];
        break;
    }

    if (compact) {
      // "View" only reveals the inline preview inside the expanded card, so it's a no-op
      // when collapsed — approved needs no compact action (the pill already reassures).
      const primary = st === "approved" ? undefined : (actions.find((a) => a.primary) ?? actions[0]);
      return (
        <div className="mt-2 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs">
          <span className="shrink-0" style={{ color: "var(--text-muted)" }}>After 24h:</span>
          {pill}
          {primary && (
            <button
              onClick={primary.run}
              disabled={statusBusy}
              className="inline-flex min-h-11 items-center font-semibold underline disabled:opacity-50"
              style={{ color: "var(--brand)" }}
            >
              {primary.label} →
            </button>
          )}
          {needsNewTemplate && <div className="w-full">{needsNewTemplate}</div>}
        </div>
      );
    }

    return (
      <div className="space-y-2">
        <div className="flex flex-wrap items-center gap-2">{pill}</div>
        {needsNewTemplate ?? <p className="text-xs leading-relaxed" style={{ color: st === "rejected" ? "var(--danger)" : "var(--text-muted)" }}>{line}</p>}
        {statusErr && <Alert variant="error" size="sm" dismissible onDismiss={() => setStatusErr(null)}>{statusErr}</Alert>}
        <div className="flex flex-wrap gap-2">
          {actions.map((a) => (
            <button
              key={a.label}
              onClick={a.run}
              disabled={statusBusy}
              className={`min-h-11 rounded-lg px-3 text-xs font-semibold disabled:opacity-50 ${a.primary ? "text-white" : ""}`}
              style={
                a.primary
                  ? { backgroundColor: "var(--brand)" }
                  : { backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }
              }
            >
              {a.label}
            </button>
          ))}
        </div>
        {viewOpen && st === "approved" && template && (
          <div className="rounded-xl p-4" style={{ backgroundColor: "#0B141A" }}>
            <TemplatePreview
              headerFormat={template.header_format ?? ""}
              headerText={template.header ?? ""}
              headerMediaURL={template.header_media_url ?? ""}
              body={template.body}
              samples={template.variable_samples ?? []}
              footer={template.footer ?? ""}
              buttons={template.buttons ?? []}
            />
          </div>
        )}
      </div>
    );
  };

  return (
    <div className="relative flex gap-3 sm:gap-4">
      {/* Lifecycle rail — the connector line ties the stages into one flow. Phone: the
          rail is hidden and the stage icon sits beside the title instead. */}
      <div className="relative hidden flex-col items-center sm:flex">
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
              <h2 className="text-sm font-bold" style={{ color: "var(--text-primary)" }}>
                <span className="mr-1.5 sm:hidden" aria-hidden>{meta.icon}</span>
                {meta.label}
              </h2>
              <p className="mt-0.5 text-xs" style={{ color: "var(--text-muted)" }}>{meta.when}</p>
            </div>
            <div className="flex shrink-0 items-center gap-2">
              <Switch checked={enabled} disabled={toggling} onChange={toggle} label={`${meta.label} updates`} />
              {!expanded && (
                <button
                  onClick={openEditor}
                  className="min-h-11 rounded-lg px-3 py-1.5 text-xs font-semibold sm:min-h-9"
                  style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
                >
                  Edit
                </button>
              )}
            </div>
          </div>

          {/* Collapsed: first line of the resolved copy + compact out-of-window status. */}
          {!expanded && (
            <>
              <p className="mt-2 line-clamp-2 break-words text-sm sm:line-clamp-1" style={{ color: "var(--text-muted)" }}>{firstLine}</p>
              {renderStatus(true)}
            </>
          )}
        </div>

        {/* Expanded editor — TWO labelled blocks. */}
        {expanded && (
          <div className="border-t px-4 py-4 space-y-5" style={{ borderColor: "var(--border)" }}>
            {err && <Alert variant="error" size="sm" dismissible onDismiss={() => setErr(null)}>{err}</Alert>}

            {/* Block A — in-window free-form */}
            <section className="space-y-3">
              <div>
                <h3 className="text-xs font-bold uppercase tracking-wider" style={{ color: "var(--text-secondary)" }}>
                  When you’re already chatting (last 24h)
                </h3>
                <p className="mt-0.5 text-[11px]" style={{ color: "var(--text-muted)" }}>
                  Sent free when the customer messaged in the last 24 hours.
                </p>
              </div>
              <div className="grid grid-cols-1 gap-4 lg:grid-cols-[1fr_260px]">
                <div className="space-y-2">
                  <TokenTextarea
                    id={`freeform-${automation.event}`}
                    value={body}
                    onChange={setBody}
                    tokens={FREEFORM_TOKENS}
                    placeholder="Hi {customer_name}, your order {order_number} is confirmed…"
                  />
                  {meta.note && <p className="text-[11px] leading-relaxed" style={{ color: "var(--text-muted)" }}>{meta.note}</p>}
                </div>
                <div className="rounded-xl p-4" style={{ backgroundColor: "#0B141A" }}>
                  <p className="mb-3 text-[10px] font-semibold uppercase tracking-wider" style={{ color: "rgba(255,255,255,0.4)" }}>Preview</p>
                  <TemplatePreview headerFormat="" headerText="" headerMediaURL="" body={resolveTokens(body)} samples={[]} footer="" buttons={[]} />
                </div>
              </div>
              <div className="flex items-center justify-end gap-2">
                <button
                  onClick={cancel}
                  className="min-h-11 rounded-lg px-4 py-2 text-sm font-medium sm:min-h-10"
                  style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
                >
                  Cancel
                </button>
                <button
                  onClick={save}
                  disabled={busy || !canSave}
                  className="min-h-11 rounded-lg px-4 py-2 text-sm font-semibold text-white disabled:opacity-50 sm:min-h-10"
                  style={{ backgroundColor: "var(--brand)" }}
                >
                  {busy ? "Saving…" : "Save"}
                </button>
              </div>
            </section>

            {/* Block B — out-of-window template */}
            <section className="space-y-3 rounded-xl p-4" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
              <div>
                <h3 className="text-xs font-bold uppercase tracking-wider" style={{ color: "var(--text-secondary)" }}>
                  When it’s been longer than 24h
                </h3>
                <p className="mt-0.5 text-[11px]" style={{ color: "var(--text-muted)" }}>
                  WhatsApp only allows a pre-approved template outside the 24-hour window — set one up so no update goes unsent.
                </p>
              </div>
              {renderStatus(false)}
            </section>
          </div>
        )}
      </div>

      {modalOpen && (
        <OrderTemplateModal
          stageLabel={meta.label}
          event={automation.event}
          drafts={drafts}
          freeformBody={automation.freeform_body}
          initialBody={modalPrefill?.body}
          initialName={modalPrefill?.name}
          connectHref={connectHref}
          onClose={() => setModalOpen(false)}
          onCreated={(res) => { setModalOpen(false); onCreated(res); }}
        />
      )}
    </div>
  );
}

// DeliveryBadge — the out-of-window template's Meta status, in the same colours as the
// Templates page (reuses STATUS_META).
function DeliveryBadge({ template }: { template?: MarketingTemplate }) {
  const m = template ? STATUS_META[template.meta_status] : STATUS_META.draft;
  return (
    <span className="inline-flex items-center rounded-full px-2 py-0.5 text-[11px] font-semibold" style={{ backgroundColor: m.bg, color: m.color }}>
      Template: {m.label}
    </span>
  );
}

// Switch — a 36×20 toggle pill (tokens, theme-aware) inside a 44×44 hit area. Kept local
// to avoid pulling the website-editor bundle into the broadcasts route.
function Switch({ checked, onChange, disabled, label }: { checked: boolean; onChange: (v: boolean) => void; disabled?: boolean; label?: string }) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className="grid h-11 w-11 shrink-0 place-items-center rounded-full disabled:opacity-50"
    >
      <span
        className="relative inline-flex h-5 w-9 items-center rounded-full transition-colors"
        style={{ backgroundColor: checked ? "var(--brand)" : "var(--border)" }}
      >
        <span
          className="inline-block h-3.5 w-3.5 transform rounded-full bg-white transition-transform"
          style={{ transform: checked ? "translateX(18px)" : "translateX(3px)" }}
        />
      </span>
    </button>
  );
}
