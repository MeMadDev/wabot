"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import ModalSheet from "@/components/ModalSheet";
import Alert from "@/components/Alert";
import TemplatePreview from "@/components/broadcasts/TemplatePreview";
import OverflowMenu from "@/components/OverflowMenu";
import {
  api,
  primaryBot,
  type MarketingTemplate,
  type MarketingConnection,
  type TemplateCategory,
  type TemplateStatus,
  type TemplateButton,
  type ButtonType,
  type HeaderFormat,
  type ApiError,
} from "@/lib/api";
import { connectOrSetupHref } from "@/lib/connectWhatsApp";
import { useVertical } from "@/components/VerticalProvider";
import PageHeader from "@/components/PageHeader";
import MetaBillingNote from "@/components/MetaBillingNote";
import { PET_TEMPLATE_STATUS } from "@/lib/pets/templates";
import { variableIndices } from "@/lib/campaignVariables";
import PetTemplateSamples from "@/components/pets/PetTemplateSamples";
import PetAutoMessages from "@/components/pets/PetAutoMessages";
import { getPetTemplateSamples, type PetTemplateSample } from "@/lib/petApi";

/* ── limits (mirror the Go validator / Meta) ──────────────────────────────── */
const LIMITS = { header: 60, body: 1024, footer: 60, buttonText: 25, totalButtons: 10, url: 2, phone: 1, copy: 1, quick: 10 };

const STATUS_META: Record<TemplateStatus, { label: string; color: string; bg: string }> = {
  draft: { label: "Draft", color: "var(--text-muted)", bg: "var(--bg-hover)" },
  pending: { label: "Pending review", color: "var(--warn)", bg: "var(--warn-soft)" },
  approved: { label: "Approved", color: "var(--success)", bg: "var(--success-soft)" },
  rejected: { label: "Rejected", color: "var(--danger)", bg: "var(--danger-soft)" },
};
const CATEGORIES: { value: TemplateCategory; label: string; hint: string }[] = [
  { value: "marketing", label: "Marketing", hint: "Offers, new arrivals, promotions" },
  { value: "utility", label: "Utility", hint: "Order/booking updates tied to a transaction" },
  { value: "authentication", label: "Authentication", hint: "One-time passcodes" },
];
const HEADER_TYPES: { value: HeaderFormat; label: string }[] = [
  { value: "", label: "None" }, { value: "text", label: "Text" }, { value: "image", label: "Image" },
  { value: "video", label: "Video" }, { value: "document", label: "Document" },
];
// WhatsApp template language codes — English + the major Indian languages our SMBs use.
const LANGUAGES: { value: string; label: string }[] = [
  { value: "en", label: "English" },
  { value: "en_US", label: "English (US)" },
  { value: "en_GB", label: "English (UK)" },
  { value: "hi", label: "Hindi" },
  { value: "mr", label: "Marathi" },
  { value: "gu", label: "Gujarati" },
  { value: "bn", label: "Bengali" },
  { value: "pa", label: "Punjabi" },
  { value: "ta", label: "Tamil" },
  { value: "te", label: "Telugu" },
  { value: "kn", label: "Kannada" },
  { value: "ml", label: "Malayalam" },
  { value: "ur", label: "Urdu" },
];
const BUTTON_TYPES: { value: ButtonType; label: string; icon: string }[] = [
  { value: "quick_reply", label: "Quick reply", icon: "💬" },
  { value: "url", label: "Visit website", icon: "🔗" },
  { value: "phone_number", label: "Call phone number", icon: "📞" },
  { value: "copy_code", label: "Copy offer code", icon: "🏷️" },
];

// Validate the body the same way the server does, returning a human hint or null.
function bodyError(body: string): string | null {
  const b = body.trim();
  if (!b) return null;
  if (b.length > LIMITS.body) return `Body is ${b.length}/${LIMITS.body} characters.`;
  const idx = variableIndices(b);
  for (let i = 0; i < idx.length; i++) if (idx[i] !== i + 1) return "Variables must be {{1}}, {{2}}, … in order with no gaps.";
  const locs = [...b.matchAll(/\{\{\s*\d+\s*\}\}/g)];
  if (locs.length) {
    if (locs[0].index === 0) return "The body can't start with a variable — add text before it.";
    const last = locs[locs.length - 1];
    if ((last.index ?? 0) + last[0].length === b.length) return "The body can't end with a variable — add text after it.";
    for (let i = 1; i < locs.length; i++) {
      const between = b.slice((locs[i - 1].index ?? 0) + locs[i - 1][0].length, locs[i].index);
      if (!between.trim()) return "Two variables can't be next to each other — put text between them.";
    }
  }
  return null;
}

const PET_TEMPLATES_SUB = "WhatsApp needs an approved message to reach a customer after 24 hours, or to message first.";

/** The builder's starting values: a Brain handoff (`?prefill=`) or a pet sample. */
type Prefill = { body?: string; name?: string; category?: TemplateCategory; language?: string; samples?: string[]; sampleLabels?: string[] };

/** A row of a platform pack (the pet receipt and reminders). */
const isPackRow = (t: MarketingTemplate) => t.source === "pet_pack";

/** Row Submit: `.fab` is the token-restyled action pill (filled --brand in products, the
 *  white outlined pill in pet mode, where "Create template" stays the one filled button). */
const ROW_SUBMIT = "fab disabled:opacity-50";

/** `pet`: the pet status words (lib/pets/templates.ts), the same on samples and rows. */
function StatusBadge({ s, pet }: { s: TemplateStatus; pet?: boolean }) {
  const m = STATUS_META[s] ?? STATUS_META.draft;
  const label = pet ? (PET_TEMPLATE_STATUS[s] ?? PET_TEMPLATE_STATUS.draft).label : m.label;
  return <span className="inline-flex items-center rounded-full px-2 py-0.5 text-[11px] font-semibold" style={{ backgroundColor: m.bg, color: m.color }}>{label}</span>;
}

export default function Templates() {
  const [templates, setTemplates] = useState<MarketingTemplate[] | null>(null);
  const [conn, setConn] = useState<MarketingConnection | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [editing, setEditing] = useState<MarketingTemplate | null>(null);
  const [creating, setCreating] = useState(false);
  // The WhatsApp bot to send the "connect" prompt to (first non-disabled, else first).
  const [botId, setBotId] = useState<string | null>(null);
  // Prefill (BRAIN_V2 S3): the Daily Brief's "template_needed" handoff lands here with
  // ?prefill=<message> (+ optional ?suggest_name) → open the builder seeded with the text.
  const [prefill, setPrefill] = useState<Prefill | null>(null);
  // Open (Brain campaign loop): the "Draft it for me" handoff lands here with
  // ?open=<template_id> → open the EDIT modal on that existing template once it loads.
  const [openId, setOpenId] = useState<string | null>(null);
  // Pet mode (granted): sample drafts + the automatic messages above the owner's own list.
  const { isPet, granted, live } = useVertical();
  const petSections = isPet && granted;
  const [samples, setSamples] = useState<PetTemplateSample[] | null>(null);
  const [samplesErr, setSamplesErr] = useState(false);
  const loadSamples = () => {
    setSamplesErr(false);
    getPetTemplateSamples().then((r) => setSamples(r.samples ?? [])).catch(() => setSamplesErr(true));
  };
  useEffect(() => {
    if (petSections) loadSamples();
  }, [petSections]);
  const reviewSample = (x: PetTemplateSample) => {
    setPrefill({
      body: x.body,
      name: x.name,
      category: x.category,
      language: x.language,
      samples: x.variables.map((v) => v.sample),
      sampleLabels: x.variables.map((v) => v.label),
    });
    setCreating(true);
  };

  const load = () => {
    api.listTemplates().then(setTemplates).catch((e) => setError(e.message));
    api.getMarketingConnection().then(setConn).catch(() => {});
  };
  useEffect(() => {
    load();
    api.listBots()
      .then((bots) => setBotId(primaryBot(bots)?.id ?? null))
      .catch(() => {});
    try {
      const p = new URLSearchParams(window.location.search);
      const body = p.get("prefill");
      if (body) {
        setPrefill({ body, name: p.get("suggest_name") || undefined });
        setCreating(true);
      }
      const open = p.get("open");
      if (open) setOpenId(open);
    } catch { /* ignore */ }
  }, []);
  // Once templates load, honour ?open= by opening the edit modal on the matching template
  // (one-shot — cleared whether or not it's found, so it never re-fires on reload).
  useEffect(() => {
    if (!openId || !templates) return;
    const t = templates.find((x) => x.id === openId);
    if (t) setEditing(t);
    setOpenId(null);
  }, [openId, templates]);
  const closeBuilder = () => { setCreating(false); setEditing(null); setPrefill(null); };

  const sync = async () => {
    setBusy(true); setError(null);
    try { setTemplates(await api.syncTemplates()); } catch (e) { setError((e as Error).message); } finally { setBusy(false); }
  };
  const submit = async (t: MarketingTemplate) => {
    setBusy(true); setError(null);
    try { await api.submitTemplate(t.id); load(); } catch (e) { setError((e as Error).message); } finally { setBusy(false); }
  };
  const remove = async (t: MarketingTemplate) => {
    if (!confirm(`Delete template "${t.name}"?`)) return;
    try {
      await api.deleteTemplate(t.id);
      load();
    } catch (e) {
      const x = e as ApiError;
      // 404 = already deleted (another tab, a sync): drop the row, nothing to report.
      if (x.status === 404) {
        setTemplates((p) => p?.filter((r) => r.id !== t.id) ?? p);
        load();
      } else if (x.code === "template_managed") setError(x.message);
      else alert(x.message);
    }
  };

  // Pack rows are SmartSeller's: listed under Automatic messages, never here, never
  // deletable (the server answers 409 template_managed).
  const all = (templates ?? []).filter((t) => !isPackRow(t));
  const needsWaba = conn && conn.connected && !conn.waba_id;

  const headerActions = (
    <div className="flex w-full gap-2 sm:w-auto">
      <button onClick={sync} disabled={busy} className="min-h-11 flex-1 whitespace-nowrap rounded-xl px-4 py-2 text-sm font-semibold disabled:opacity-50 sm:min-h-10 sm:flex-none" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>{busy ? (isPet ? "Refreshing…" : "Syncing…") : isPet ? "Refresh status" : "Sync status"}</button>
      <button onClick={() => setCreating(true)} className="btn-primary min-h-11 flex-1 whitespace-nowrap rounded-xl px-4 py-2 text-sm font-semibold sm:min-h-10 sm:flex-none">Create template</button>
    </div>
  );

  return (
    <div className="space-y-6">
      {isPet ? (
        <>
          <PageHeader eyebrow="WhatsApp" title="Message templates" sub={PET_TEMPLATES_SUB} actions={headerActions} />
          <MetaBillingNote variant="calm" />
        </>
      ) : (
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>
              <Link href="/broadcasts" className="inline-flex min-h-11 items-center hover:underline sm:min-h-0">Broadcasts</Link> · Templates
            </p>
            <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Message templates</h1>
            <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>WhatsApp requires an approved template to message customers outside a live chat.</p>
          </div>
          {headerActions}
        </div>
      )}

      {error && <Alert variant="error" dismissible onDismiss={() => setError(null)}>{error}</Alert>}
      {conn && !conn.connected && (
        <Alert variant="warning" action={{ label: "Connect WhatsApp →", href: connectOrSetupHref(botId) }}>
          Connect a WhatsApp number first (WhatsApp → Configuration) to submit templates for approval. You can still draft them here.
        </Alert>
      )}
      {needsWaba && <WabaConnect onSaved={setConn} />}

      {petSections && (
        <>
          <PetTemplateSamples samples={samples} loadErr={samplesErr} onRetry={loadSamples} templates={templates} onReview={reviewSample} />
          <PetAutoMessages live={live} scrollReady={(samples !== null || samplesErr) && templates !== null} />
          <div>
            <h2 className="text-base font-semibold" style={{ color: "var(--text-primary)" }}>Your templates</h2>
            <p className="mt-1 text-sm" style={{ color: "var(--text-muted)" }}>Templates you saved or wrote yourself.</p>
          </div>
        </>
      )}

      {templates && all.length === 0 && (petSections ? (
        <p className="text-sm" style={{ color: "var(--text-muted)" }}>Nothing here yet. Review a sample above, or tap Create template to write your own.</p>
      ) : (
        <div className="rounded-2xl p-10 text-center" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
          <p className="text-sm font-medium mb-1" style={{ color: "var(--text-primary)" }}>No templates yet</p>
          <p className="text-sm" style={{ color: "var(--text-muted)" }}>Build one and submit it to WhatsApp for approval.</p>
        </div>
      ))}

      <div className="space-y-2.5">
        {all.map((t) => (
          <div key={t.id} className="rounded-2xl p-4" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
            <div className="flex items-start gap-3">
              <div className="min-w-0 flex-1">
                <div className="flex items-center gap-2 flex-wrap">
                  <span className="min-w-0 break-all font-mono text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{t.name}</span>
                  <StatusBadge s={t.meta_status} pet={isPet} />
                  <span className="rounded-full px-1.5 py-0.5 text-[10px] font-medium capitalize" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-muted)" }}>{t.category}</span>
                  {t.header_format === "image" && <span className="text-[10px]" style={{ color: "var(--text-muted)" }}>🖼 image</span>}
                  {!!t.buttons?.length && <span className="text-[10px]" style={{ color: "var(--text-muted)" }}>{t.buttons.length} button{t.buttons.length === 1 ? "" : "s"}</span>}
                </div>
                <p className="mt-1.5 text-sm whitespace-pre-wrap break-words" style={{ color: "var(--text-secondary)" }}>{t.body}</p>
                {t.meta_status === "rejected" && t.meta_reject_reason && <p className="mt-1 text-xs" style={{ color: "var(--danger)" }}>{isPet ? "WhatsApp said" : "Rejected"}: {t.meta_reject_reason}</p>}
              </div>
              {/* sm+: inline actions. Phone: one ⋮ menu (Edit / Submit stay as buttons below). */}
              <div className="hidden shrink-0 items-center gap-1.5 sm:flex">
                {(t.meta_status === "draft" || t.meta_status === "rejected") && (
                  <>
                    <button onClick={() => setEditing(t)} className="min-h-9 rounded-lg px-3 py-1.5 text-xs font-semibold" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>Edit</button>
                    <button onClick={() => submit(t)} disabled={busy} className={`min-h-9 rounded-lg px-3 py-1.5 text-xs font-semibold ${ROW_SUBMIT}`}>Submit</button>
                  </>
                )}
                <button onClick={() => remove(t)} className="min-h-9 rounded-lg px-2.5 py-1.5 text-xs font-medium" style={{ color: "var(--danger)" }}>Delete</button>
              </div>
              <OverflowMenu
                className="-mr-2 -mt-2 sm:hidden"
                label={`Actions for ${t.name}`}
                items={[{ label: "Delete template", onClick: () => remove(t), danger: true }]}
              />
            </div>
            {(t.meta_status === "draft" || t.meta_status === "rejected") && (
              <div className="mt-3 flex gap-2 sm:hidden">
                <button onClick={() => setEditing(t)} className="min-h-11 flex-1 rounded-xl px-3 text-sm font-semibold" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>Edit</button>
                <button onClick={() => submit(t)} disabled={busy} className={`min-h-11 flex-1 rounded-xl px-3 text-sm font-semibold ${ROW_SUBMIT}`}>Submit</button>
              </div>
            )}
          </div>
        ))}
      </div>

      {(creating || editing) && (
        <BuilderModal template={editing} prefill={editing ? undefined : prefill} onClose={closeBuilder} onSaved={() => { closeBuilder(); load(); }} />
      )}
    </div>
  );
}

function WabaConnect({ onSaved }: { onSaved: (c: MarketingConnection) => void }) {
  const [waba, setWaba] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const save = async () => {
    setBusy(true); setErr(null);
    try { onSaved(await api.setMarketingConnection(waba.trim())); } catch (e) { setErr((e as Error).message); } finally { setBusy(false); }
  };
  return (
    <div className="rounded-2xl p-5 space-y-3" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      <div>
        <h2 className="text-sm font-bold" style={{ color: "var(--text-primary)" }}>Connect your WhatsApp Business Account</h2>
        <p className="mt-1 text-sm" style={{ color: "var(--text-muted)" }}>
          Enter your WABA ID (Meta Business Manager → WhatsApp Accounts) so we can submit templates for approval.
        </p>
      </div>
      {err && <Alert variant="error" size="sm" dismissible onDismiss={() => setErr(null)}>{err}</Alert>}
      <div className="flex gap-2">
        <input value={waba} onChange={(e) => setWaba(e.target.value)} placeholder="WhatsApp Business Account ID" className="min-h-11 min-w-0 flex-1 rounded-xl px-3 py-2 text-sm outline-none" style={{ backgroundColor: "var(--bg-hover)", border: "1px solid var(--border)", color: "var(--text-primary)" }} />
        <button onClick={save} disabled={busy || !waba.trim()} className="min-h-11 rounded-xl px-4 py-2 text-sm font-semibold text-white disabled:opacity-50" style={{ backgroundColor: "var(--brand)" }}>{busy ? "Saving…" : "Save"}</button>
      </div>
    </div>
  );
}

/* ── The builder ──────────────────────────────────────────────────────────── */
function BuilderModal({ template, prefill, onClose, onSaved }: { template?: MarketingTemplate | null; prefill?: Prefill | null; onClose: () => void; onSaved: () => void }) {
  const [name, setName] = useState(template?.name ?? prefill?.name ?? "");
  const [category, setCategory] = useState<TemplateCategory>(template?.category ?? prefill?.category ?? "marketing");
  const [language, setLanguage] = useState(template?.language ?? prefill?.language ?? "en");
  const [headerFormat, setHeaderFormat] = useState<HeaderFormat>(template?.header_format ?? "");
  const [headerText, setHeaderText] = useState(template?.header ?? "");
  const [headerSample, setHeaderSample] = useState(template?.header_sample ?? "");
  const [headerMediaURL, setHeaderMediaURL] = useState(template?.header_media_url ?? "");
  const [body, setBody] = useState(template?.body ?? prefill?.body ?? "");
  const [footer, setFooter] = useState(template?.footer ?? "");
  const [samples, setSamples] = useState<string[]>(template?.variable_samples ?? prefill?.samples ?? []);
  const [buttons, setButtons] = useState<TemplateButton[]>(template?.buttons ?? []);
  const [busy, setBusy] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const bodyRef = useRef<HTMLTextAreaElement>(null);

  const varCount = useMemo(() => variableIndices(body).length, [body]);
  useEffect(() => {
    setSamples((prev) => { const n = prev.slice(0, varCount); while (n.length < varCount) n.push(""); return n; });
  }, [varCount]);

  const headerHasVar = headerFormat === "text" && variableIndices(headerText).length === 1;
  const bodyErr = bodyError(body);

  const counts = { url: buttons.filter((b) => b.type === "url").length, phone: buttons.filter((b) => b.type === "phone_number").length, copy: buttons.filter((b) => b.type === "copy_code").length, quick: buttons.filter((b) => b.type === "quick_reply").length };
  const canAdd = (t: ButtonType) => buttons.length < LIMITS.totalButtons &&
    (t === "url" ? counts.url < LIMITS.url : t === "phone_number" ? counts.phone < LIMITS.phone : t === "copy_code" ? counts.copy < LIMITS.copy : counts.quick < LIMITS.quick);

  const insertVariable = () => {
    const next = `{{${varCount + 1}}}`;
    setBody((b) => b + (b && !b.endsWith(" ") ? " " : "") + next);
    bodyRef.current?.focus();
  };

  const uploadHeader = async (file: File) => {
    setUploading(true); setErr(null);
    try { setHeaderMediaURL(await api.uploadImage(file)); } catch (e) { setErr((e as Error).message); } finally { setUploading(false); }
  };

  const addButton = (t: ButtonType) => setButtons((p) => [...p, { type: t, text: t === "copy_code" ? "Copy code" : "" }]);
  const setButton = (i: number, patch: Partial<TemplateButton>) => setButtons((p) => p.map((b, j) => (j === i ? { ...b, ...patch } : b)));
  const removeButton = (i: number) => setButtons((p) => p.filter((_, j) => j !== i));

  const save = async (submitAfter: boolean) => {
    setBusy(true); setErr(null);
    const payload = {
      id: template?.id, name, category, language,
      header_format: headerFormat, header: headerFormat === "text" ? headerText : "",
      header_sample: headerHasVar ? headerSample : "",
      header_media_url: headerFormat && headerFormat !== "text" ? headerMediaURL : "",
      body, footer, variable_samples: samples, buttons,
    };
    try {
      const saved = await api.saveTemplate(payload);
      if (submitAfter) await api.submitTemplate(saved.id);
      onSaved();
    } catch (e) { setErr((e as Error).message); } finally { setBusy(false); }
  };

  const canSave = !!name.trim() && !!body.trim() && !bodyErr;

  return (
    <ModalSheet
      title={template ? "Edit template" : "Create template"}
      onClose={onClose}
      size="wide"
      bodyClassName="grid grid-cols-1 lg:grid-cols-[1fr_360px]"
      footerLayout="plain"
      footer={<>
        {/* A refusal sits above the buttons, so it is in view wherever the form is scrolled. */}
        {err && <div className="mb-3"><Alert variant="error" size="sm" dismissible onDismiss={() => setErr(null)}>{err}</Alert></div>}
        <div className="flex flex-col-reverse gap-2 *:w-full sm:flex-row sm:justify-end sm:*:w-auto">
          <button onClick={onClose} className="btn btn-ghost">Cancel</button>
          <button onClick={() => save(false)} disabled={busy || !canSave} className="btn btn-secondary">Save draft</button>
          <button onClick={() => save(true)} disabled={busy || !canSave} className="btn btn-primary">{busy ? "Submitting…" : "Save & submit"}</button>
        </div>
      </>}
    >
      {/* Form */}
      <div className="space-y-5 overflow-y-auto px-5 py-4 sm:p-6">

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <Field label="Name" hint="lowercase, _ only">
            <input value={name} onChange={(e) => setName(e.target.value)} placeholder="diwali_offer" style={inputStyle} />
          </Field>
          <Field label="Language">
            <select value={language} onChange={(e) => setLanguage(e.target.value)} style={inputStyle}>
              {LANGUAGES.map((l) => <option key={l.value} value={l.value}>{l.label} · {l.value}</option>)}
            </select>
          </Field>
        </div>
        <Field label="Category" hint={CATEGORIES.find((c) => c.value === category)?.hint}>
          <select value={category} onChange={(e) => setCategory(e.target.value as TemplateCategory)} style={inputStyle}>
            {CATEGORIES.map((c) => <option key={c.value} value={c.value}>{c.label}</option>)}
          </select>
        </Field>

        {/* Header */}
        <div className="rounded-xl p-4 space-y-3" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Header · optional</span>
            <div className="flex flex-wrap gap-1">
              {HEADER_TYPES.map((h) => (
                <button key={h.value} onClick={() => setHeaderFormat(h.value)} className="min-h-11 rounded-lg px-2 py-1 text-xs font-medium sm:min-h-0" style={{ backgroundColor: headerFormat === h.value ? "var(--brand-soft)" : "var(--bg-hover)", color: headerFormat === h.value ? "var(--brand)" : "var(--text-muted)" }}>{h.label}</button>
              ))}
            </div>
          </div>
          {headerFormat === "text" && (
            <>
              <CharInput value={headerText} onChange={setHeaderText} max={LIMITS.header} placeholder="Festive Sale 🎉 (one {{1}} allowed)" />
              {headerHasVar && <input value={headerSample} onChange={(e) => setHeaderSample(e.target.value)} placeholder="sample for the header {{1}}" style={inputStyle} />}
            </>
          )}
          {headerFormat === "image" && (
            <div className="flex items-center gap-3">
              {headerMediaURL ? <img src={headerMediaURL} alt="" className="h-14 w-14 rounded-lg object-cover" /> : <div className="grid h-14 w-14 place-items-center rounded-lg text-xl" style={{ backgroundColor: "var(--bg-hover)" }}>🖼</div>}
              <label className="cursor-pointer rounded-lg px-3 py-1.5 text-xs font-semibold" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>
                {uploading ? "Uploading…" : headerMediaURL ? "Replace image" : "Upload image"}
                <input type="file" accept="image/*" className="hidden" onChange={(e) => { const f = e.target.files?.[0]; if (f) uploadHeader(f); }} />
              </label>
            </div>
          )}
          {(headerFormat === "video" || headerFormat === "document") && (
            <input value={headerMediaURL} onChange={(e) => setHeaderMediaURL(e.target.value)} placeholder={`public ${headerFormat} URL (sample)`} style={inputStyle} />
          )}
        </div>

        {/* Body */}
        <div>
          <div className="mb-1 flex items-center justify-between">
            <label className="text-xs font-medium" style={{ color: "var(--text-muted)" }}>Body</label>
            <div className="flex items-center gap-2">
              <button onClick={insertVariable} className="rounded-md px-2 py-0.5 text-xs font-semibold" style={{ backgroundColor: "var(--brand-soft)", color: "var(--brand)" }}>+ Add variable</button>
              <span className="text-[11px] tabular-nums" style={{ color: body.length > LIMITS.body ? "var(--danger)" : "var(--text-muted)" }}>{body.length}/{LIMITS.body}</span>
            </div>
          </div>
          <textarea ref={bodyRef} value={body} onChange={(e) => setBody(e.target.value)} rows={4} maxLength={LIMITS.body + 50} placeholder="Hi {{1}}, get {{2}} off this weekend! Shop now." style={{ ...inputStyle, resize: "vertical" }} />
          {bodyErr && <p className="mt-1 text-xs" style={{ color: "var(--danger)" }}>{bodyErr}</p>}
        </div>

        {varCount > 0 && (
          <div className="rounded-xl p-3 space-y-2" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
            <p className="text-xs font-semibold" style={{ color: "var(--text-muted)" }}>Sample values (required for approval)</p>
            {samples.map((val, i) => (
              <div key={i} className="flex items-center gap-2">
                <span className="font-mono text-xs shrink-0" style={{ color: "var(--text-muted)" }}>{`{{${i + 1}}}`}</span>
                <input value={val} onChange={(e) => setSamples((p) => p.map((v, j) => (j === i ? e.target.value : v)))} placeholder={prefill?.sampleLabels?.[i] ?? `example for {{${i + 1}}}`} style={inputStyle} />
              </div>
            ))}
          </div>
        )}

        <Field label="Footer · optional" hint="static text, no variables">
          <CharInput value={footer} onChange={setFooter} max={LIMITS.footer} placeholder="Reply STOP to opt out" />
        </Field>

        {/* Buttons */}
        <div className="rounded-xl p-4 space-y-3" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
          <div className="flex items-center justify-between">
            <span className="text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Buttons · optional ({buttons.length}/{LIMITS.totalButtons})</span>
          </div>
          {buttons.map((b, i) => (
            <div key={i} className="rounded-lg p-3 space-y-2" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
              <div className="flex items-center justify-between">
                <span className="text-xs font-semibold" style={{ color: "var(--text-secondary)" }}>{BUTTON_TYPES.find((x) => x.value === b.type)?.icon} {BUTTON_TYPES.find((x) => x.value === b.type)?.label}</span>
                <button onClick={() => removeButton(i)} className="text-xs" style={{ color: "var(--danger)" }}>Remove</button>
              </div>
              {b.type !== "copy_code" && <CharInput value={b.text ?? ""} onChange={(v) => setButton(i, { text: v })} max={LIMITS.buttonText} placeholder="Button text" />}
              {b.type === "url" && (
                <>
                  <input value={b.url ?? ""} onChange={(e) => setButton(i, { url: e.target.value })} placeholder="https://example.com/{{1}} (optional 1 variable at end)" style={inputStyle} />
                  {variableIndices(b.url ?? "").length === 1 && <input value={b.url_example ?? ""} onChange={(e) => setButton(i, { url_example: e.target.value })} placeholder="sample full URL" style={inputStyle} />}
                </>
              )}
              {b.type === "phone_number" && <input value={b.phone_number ?? ""} onChange={(e) => setButton(i, { phone_number: e.target.value })} placeholder="+91 98765 43210" style={inputStyle} />}
              {b.type === "copy_code" && <input value={b.code ?? ""} onChange={(e) => setButton(i, { code: e.target.value })} placeholder="OFFER20" style={inputStyle} />}
            </div>
          ))}
          <div className="flex flex-wrap gap-1.5">
            {BUTTON_TYPES.map((bt) => (
              <button key={bt.value} disabled={!canAdd(bt.value)} onClick={() => addButton(bt.value)} className="min-h-11 rounded-lg px-2.5 py-1.5 text-xs font-medium disabled:opacity-40 sm:min-h-0" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>+ {bt.icon} {bt.label}</button>
            ))}
          </div>
        </div>
      </div>

      {/* Live preview */}
      <div className="hidden overflow-y-auto border-l p-5 lg:block" style={{ borderColor: "var(--border)", backgroundColor: "#0B141A" }}>
        <p className="mb-3 text-[10px] font-semibold uppercase tracking-wider" style={{ color: "rgba(255,255,255,0.4)" }}>Preview</p>
        <TemplatePreview headerFormat={headerFormat} headerText={headerText} headerMediaURL={headerMediaURL} body={body} samples={samples} footer={footer} buttons={buttons} />
      </div>
    </ModalSheet>
  );
}

const inputStyle: React.CSSProperties = { width: "100%", backgroundColor: "var(--bg-hover)", border: "1px solid var(--border)", borderRadius: 10, padding: "8px 12px", fontSize: 14, color: "var(--text-primary)", outline: "none" };

function CharInput({ value, onChange, max, placeholder }: { value: string; onChange: (v: string) => void; max: number; placeholder?: string }) {
  return (
    <div className="relative">
      <input value={value} onChange={(e) => onChange(e.target.value)} placeholder={placeholder} maxLength={max} style={inputStyle} />
      <span className="pointer-events-none absolute right-2 top-1/2 -translate-y-1/2 text-[10px] tabular-nums" style={{ color: "var(--text-muted)" }}>{value.length}/{max}</span>
    </div>
  );
}

function Field({ label, hint, children }: { label: string; hint?: string; children: React.ReactNode }) {
  return (
    <div>
      <label className="mb-1 flex items-center gap-2 text-xs font-medium" style={{ color: "var(--text-muted)" }}>{label}{hint && <span className="font-normal opacity-70">· {hint}</span>}</label>
      {children}
    </div>
  );
}
