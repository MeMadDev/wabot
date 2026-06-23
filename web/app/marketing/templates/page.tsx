"use client";

import { useEffect, useMemo, useState } from "react";
import Link from "next/link";
import Modal from "@/components/Modal";
import {
  api,
  type MarketingTemplate,
  type MarketingConnection,
  type TemplateCategory,
  type TemplateStatus,
} from "@/lib/api";

const STATUS_META: Record<TemplateStatus, { label: string; color: string; bg: string }> = {
  draft: { label: "Draft", color: "var(--text-muted)", bg: "var(--bg-hover)" },
  pending: { label: "Pending review", color: "#f59e0b", bg: "rgba(245,158,11,0.12)" },
  approved: { label: "Approved", color: "var(--emerald)", bg: "rgba(16,185,129,0.12)" },
  rejected: { label: "Rejected", color: "#ef4444", bg: "rgba(239,68,68,0.12)" },
};

const CATEGORIES: { value: TemplateCategory; label: string; hint: string }[] = [
  { value: "marketing", label: "Marketing", hint: "Offers, new arrivals, promotions" },
  { value: "utility", label: "Utility", hint: "Order/booking updates tied to a transaction" },
  { value: "authentication", label: "Authentication", hint: "One-time passcodes" },
];

// Count distinct {{n}} placeholders in a body (mirrors the server validator).
function variableCount(body: string): number {
  const seen = new Set<number>();
  for (const m of body.matchAll(/\{\{\s*(\d+)\s*\}\}/g)) seen.add(Number(m[1]));
  return seen.size;
}

function StatusBadge({ s }: { s: TemplateStatus }) {
  const m = STATUS_META[s] ?? STATUS_META.draft;
  return <span className="inline-flex items-center rounded-full px-2 py-0.5 text-[11px] font-semibold" style={{ backgroundColor: m.bg, color: m.color }}>{m.label}</span>;
}

export default function Templates() {
  const [templates, setTemplates] = useState<MarketingTemplate[] | null>(null);
  const [conn, setConn] = useState<MarketingConnection | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [editing, setEditing] = useState<MarketingTemplate | null>(null);
  const [creating, setCreating] = useState(false);
  const [addingExisting, setAddingExisting] = useState(false);

  const load = () => {
    api.listTemplates().then(setTemplates).catch((e) => setError(e.message));
    api.getMarketingConnection().then(setConn).catch(() => {});
  };
  useEffect(() => { load(); }, []);

  const sync = async () => {
    setBusy(true); setError(null);
    try { setTemplates(await api.syncTemplates()); }
    catch (e) { setError((e as Error).message); }
    finally { setBusy(false); }
  };
  const submit = async (t: MarketingTemplate) => {
    setBusy(true); setError(null);
    try { await api.submitTemplate(t.id); load(); }
    catch (e) { setError((e as Error).message); }
    finally { setBusy(false); }
  };
  const remove = async (t: MarketingTemplate) => {
    if (!confirm(`Delete template "${t.name}"?`)) return;
    try { await api.deleteTemplate(t.id); load(); } catch (e) { alert((e as Error).message); }
  };

  const all = templates ?? [];
  const needsWaba = conn && conn.connected && !conn.waba_id;

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-5xl mx-auto animate-fade-up space-y-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>
            <Link href="/marketing" className="hover:underline">Marketing</Link> · Templates
          </p>
          <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Message templates</h1>
          <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>WhatsApp requires an approved template to message customers outside a live chat.</p>
        </div>
        <div className="flex gap-2">
          <button onClick={sync} disabled={busy} className="rounded-xl px-4 py-2 text-sm font-semibold disabled:opacity-50" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>{busy ? "Syncing…" : "Sync status"}</button>
          <button onClick={() => setAddingExisting(true)} className="rounded-xl px-4 py-2 text-sm font-semibold" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>Add approved</button>
          <button onClick={() => setCreating(true)} className="rounded-xl px-4 py-2 text-sm font-semibold text-white hover:opacity-90" style={{ backgroundColor: "var(--brand)" }}>Create template</button>
        </div>
      </div>

      {error && <div className="rounded-xl px-4 py-3 text-sm text-red-300" style={{ backgroundColor: "rgba(248,113,113,0.1)", border: "1px solid rgba(248,113,113,0.2)" }}>{error}</div>}

      {/* Connection — needed to submit to Meta */}
      {conn && !conn.connected && (
        <Banner tone="amber">Connect a WhatsApp number first (WhatsApp → Settings) to submit templates for approval. You can still draft them here.</Banner>
      )}
      {needsWaba && <WabaConnect onSaved={(c) => setConn(c)} />}

      {/* Empty / list */}
      {templates && all.length === 0 && (
        <div className="rounded-2xl p-10 text-center" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
          <p className="text-sm font-medium mb-1" style={{ color: "var(--text-primary)" }}>No templates yet</p>
          <p className="text-sm mb-4" style={{ color: "var(--text-muted)" }}>Create one and submit it to WhatsApp, or add a template you&apos;ve already had approved.</p>
        </div>
      )}

      <div className="space-y-2.5">
        {all.map((t) => (
          <div key={t.id} className="rounded-2xl p-4" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
            <div className="flex items-start gap-3">
              <div className="min-w-0 flex-1">
                <div className="flex items-center gap-2 flex-wrap">
                  <span className="font-mono text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{t.name}</span>
                  <StatusBadge s={t.meta_status} />
                  <span className="rounded-full px-1.5 py-0.5 text-[10px] font-medium capitalize" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-muted)" }}>{t.category}</span>
                  <span className="text-[10px] uppercase" style={{ color: "var(--text-muted)" }}>{t.language}</span>
                </div>
                <p className="mt-1.5 text-sm whitespace-pre-wrap break-words" style={{ color: "var(--text-secondary)" }}>{t.body}</p>
                {t.meta_status === "rejected" && t.meta_reject_reason && (
                  <p className="mt-1 text-xs" style={{ color: "#f87171" }}>Rejected: {t.meta_reject_reason}</p>
                )}
              </div>
              <div className="flex shrink-0 items-center gap-1.5">
                {(t.meta_status === "draft" || t.meta_status === "rejected") && (
                  <>
                    <button onClick={() => setEditing(t)} className="rounded-lg px-3 py-1.5 text-xs font-semibold" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>Edit</button>
                    <button onClick={() => submit(t)} disabled={busy} className="rounded-lg px-3 py-1.5 text-xs font-semibold text-white disabled:opacity-50" style={{ backgroundColor: "var(--brand)" }}>Submit</button>
                  </>
                )}
                <button onClick={() => remove(t)} className="rounded-lg px-2.5 py-1.5 text-xs font-medium" style={{ color: "#f87171" }}>Delete</button>
              </div>
            </div>
          </div>
        ))}
      </div>

      {(creating || editing) && (
        <TemplateModal
          template={editing}
          onClose={() => { setCreating(false); setEditing(null); }}
          onSaved={() => { setCreating(false); setEditing(null); load(); }}
        />
      )}
      {addingExisting && (
        <TemplateModal existing onClose={() => setAddingExisting(false)} onSaved={() => { setAddingExisting(false); load(); }} />
      )}
    </div>
  );
}

function Banner({ children, tone }: { children: React.ReactNode; tone: "amber" }) {
  const c = tone === "amber" ? { bg: "rgba(245,158,11,0.1)", bd: "rgba(245,158,11,0.25)", fg: "#fbbf24" } : { bg: "", bd: "", fg: "" };
  return <div className="rounded-xl px-4 py-3 text-sm" style={{ backgroundColor: c.bg, border: `1px solid ${c.bd}`, color: c.fg }}>{children}</div>;
}

// WABA connect card — the WhatsApp Business Account id needed to submit templates.
function WabaConnect({ onSaved }: { onSaved: (c: MarketingConnection) => void }) {
  const [waba, setWaba] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const save = async () => {
    setBusy(true); setErr(null);
    try { onSaved(await api.setMarketingConnection(waba.trim())); }
    catch (e) { setErr((e as Error).message); }
    finally { setBusy(false); }
  };
  return (
    <div className="rounded-2xl p-5" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      <h2 className="text-sm font-bold" style={{ color: "var(--text-primary)" }}>Connect your WhatsApp Business Account</h2>
      <p className="text-xs mt-1 mb-3" style={{ color: "var(--text-muted)" }}>Enter your WABA ID (from Meta Business Manager → WhatsApp Accounts) so we can submit templates for approval.</p>
      {err && <div className="mb-2 rounded-lg px-3 py-2 text-xs text-red-300" style={{ backgroundColor: "rgba(248,113,113,0.1)" }}>{err}</div>}
      <div className="flex gap-2">
        <input value={waba} onChange={(e) => setWaba(e.target.value)} placeholder="WhatsApp Business Account ID" className="flex-1 rounded-xl px-3 py-2 text-sm outline-none" style={{ backgroundColor: "var(--bg-hover)", border: "1px solid var(--border)", color: "var(--text-primary)" }} />
        <button onClick={save} disabled={busy || !waba.trim()} className="rounded-xl px-4 py-2 text-sm font-semibold text-white disabled:opacity-50" style={{ backgroundColor: "var(--brand)" }}>{busy ? "Saving…" : "Save"}</button>
      </div>
    </div>
  );
}

/* ── Create / edit / add-existing modal ───────────────────────────────────── */
function TemplateModal({ template, existing, onClose, onSaved }: {
  template?: MarketingTemplate | null;
  existing?: boolean;
  onClose: () => void;
  onSaved: () => void;
}) {
  const [name, setName] = useState(template?.name ?? "");
  const [category, setCategory] = useState<TemplateCategory>(template?.category ?? "marketing");
  const [language, setLanguage] = useState(template?.language ?? "en");
  const [header, setHeader] = useState(template?.header ?? "");
  const [body, setBody] = useState(template?.body ?? "");
  const [footer, setFooter] = useState(template?.footer ?? "");
  const [samples, setSamples] = useState<string[]>(template?.variable_samples ?? []);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  const varCount = useMemo(() => variableCount(body), [body]);
  // Keep the samples array length in sync with the number of {{n}} variables.
  useEffect(() => {
    setSamples((prev) => {
      const next = prev.slice(0, varCount);
      while (next.length < varCount) next.push("");
      return next;
    });
  }, [varCount]);

  const save = async () => {
    setBusy(true); setErr(null);
    const payload = { id: template?.id, name, category, language, header, body, footer, variable_samples: samples };
    try {
      if (existing) await api.registerExistingTemplate(payload);
      else await api.saveTemplate(payload);
      onSaved();
    } catch (e) { setErr((e as Error).message); } finally { setBusy(false); }
  };

  return (
    <Modal onClose={onClose} className="flex max-h-[90vh] w-full max-w-lg flex-col overflow-hidden rounded-2xl" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      <div className="border-b px-6 py-4" style={{ borderColor: "var(--border)" }}>
        <h2 className="text-base font-bold" style={{ color: "var(--text-primary)" }}>
          {existing ? "Add an approved template" : template ? "Edit template" : "Create template"}
        </h2>
        {existing && <p className="text-xs mt-1" style={{ color: "var(--text-muted)" }}>For a template already approved on your WhatsApp account. We&apos;ll mark it ready to send.</p>}
      </div>
      <div className="flex-1 space-y-4 overflow-y-auto p-6">
        {err && <div className="rounded-lg px-3 py-2 text-sm text-red-300" style={{ backgroundColor: "rgba(248,113,113,0.1)" }}>{err}</div>}
        <Field label="Template name" hint="lowercase, letters/numbers/underscores">
          <input value={name} onChange={(e) => setName(e.target.value)} placeholder="diwali_offer" style={inputStyle} />
        </Field>
        <div className="grid grid-cols-2 gap-3">
          <Field label="Category">
            <select value={category} onChange={(e) => setCategory(e.target.value as TemplateCategory)} style={inputStyle}>
              {CATEGORIES.map((c) => <option key={c.value} value={c.value}>{c.label}</option>)}
            </select>
          </Field>
          <Field label="Language">
            <input value={language} onChange={(e) => setLanguage(e.target.value)} placeholder="en" style={inputStyle} />
          </Field>
        </div>
        <p className="-mt-2 text-xs" style={{ color: "var(--text-muted)" }}>{CATEGORIES.find((c) => c.value === category)?.hint}</p>
        <Field label="Header (optional)">
          <input value={header} onChange={(e) => setHeader(e.target.value)} placeholder="Festive Sale 🎉" style={inputStyle} />
        </Field>
        <Field label="Message body" hint="Use {{1}}, {{2}} for variables">
          <textarea value={body} onChange={(e) => setBody(e.target.value)} rows={4} placeholder="Hi {{1}}, get {{2}} off this weekend! Shop now." style={{ ...inputStyle, resize: "vertical" }} />
        </Field>
        {varCount > 0 && (
          <div className="rounded-xl p-3 space-y-2" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
            <p className="text-xs font-semibold" style={{ color: "var(--text-muted)" }}>Sample values (WhatsApp needs an example for each variable)</p>
            {samples.map((val, i) => (
              <div key={i} className="flex items-center gap-2">
                <span className="font-mono text-xs shrink-0" style={{ color: "var(--text-muted)" }}>{`{{${i + 1}}}`}</span>
                <input value={val} onChange={(e) => setSamples((p) => p.map((v, j) => (j === i ? e.target.value : v)))} placeholder={`example for {{${i + 1}}}`} style={inputStyle} />
              </div>
            ))}
          </div>
        )}
        <Field label="Footer (optional)">
          <input value={footer} onChange={(e) => setFooter(e.target.value)} placeholder="Reply STOP to opt out" style={inputStyle} />
        </Field>
      </div>
      <div className="flex justify-end gap-2 border-t px-6 py-4" style={{ borderColor: "var(--border)" }}>
        <button onClick={onClose} className="rounded-lg px-4 py-2 text-sm font-medium" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>Cancel</button>
        <button onClick={save} disabled={busy || !name.trim() || !body.trim()} className="rounded-lg px-4 py-2 text-sm font-semibold text-white disabled:opacity-50" style={{ backgroundColor: "var(--brand)" }}>{busy ? "Saving…" : existing ? "Add" : "Save draft"}</button>
      </div>
    </Modal>
  );
}

const inputStyle: React.CSSProperties = {
  width: "100%", backgroundColor: "var(--bg-hover)", border: "1px solid var(--border)",
  borderRadius: 10, padding: "8px 12px", fontSize: 14, color: "var(--text-primary)", outline: "none",
};
function Field({ label, hint, children }: { label: string; hint?: string; children: React.ReactNode }) {
  return (
    <div>
      <label className="mb-1 flex items-center gap-2 text-xs font-medium" style={{ color: "var(--text-muted)" }}>
        {label}{hint && <span className="font-normal opacity-70">· {hint}</span>}
      </label>
      {children}
    </div>
  );
}
