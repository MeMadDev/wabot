"use client";

import { useEffect, useMemo, useState } from "react";
import Link from "next/link";
import {
  api,
  type Automation,
  type AutomationEvent,
  type MarketingTemplate,
  type VariableBinding,
  type VariableKind,
} from "@/lib/api";

const EVENTS: { event: AutomationEvent; title: string; desc: string; icon: string }[] = [
  { event: "order_confirmed", title: "Order confirmed", desc: "Sent when you mark an order confirmed.", icon: "✅" },
  { event: "order_shipped", title: "Shipped / Out for delivery", desc: "Sent when you mark an order shipped.", icon: "🚚" },
  { event: "order_delivered", title: "Delivered", desc: "Sent when you mark an order delivered.", icon: "📦" },
];

// Order-sourced variable kinds (vs. campaign contact kinds).
const KINDS: { value: VariableKind; label: string }[] = [
  { value: "customer_name", label: "Customer name" },
  { value: "order_number", label: "Order number" },
  { value: "amount", label: "Order amount" },
  { value: "status", label: "Order status" },
  { value: "literal", label: "Fixed text" },
];

function variableCount(body: string): number {
  const seen = new Set<number>();
  for (const m of body.matchAll(/\{\{\s*(\d+)\s*\}\}/g)) seen.add(Number(m[1]));
  return seen.size;
}

export default function Automations() {
  const [automations, setAutomations] = useState<Automation[] | null>(null);
  const [templates, setTemplates] = useState<MarketingTemplate[]>([]);
  const [error, setError] = useState<string | null>(null);

  const load = () => {
    api.listAutomations().then(setAutomations).catch((e) => setError(e.message));
    api.listTemplates().then((ts) => setTemplates(ts.filter((t) => t.meta_status === "approved"))).catch(() => {});
  };
  useEffect(() => { load(); }, []);

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-3xl mx-auto animate-fade-up space-y-6">
      <div>
        <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>
          <Link href="/marketing" className="hover:underline">Marketing</Link> · Automations
        </p>
        <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Order automations</h1>
        <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>
          Automatically send an approved template when an order changes status. <span className="font-semibold">Off by default</span> — turn on the ones you want.
        </p>
      </div>

      {error && <div className="rounded-xl px-4 py-3 text-sm text-red-300" style={{ backgroundColor: "rgba(248,113,113,0.1)", border: "1px solid rgba(248,113,113,0.2)" }}>{error}</div>}

      {templates.length === 0 && (
        <div className="rounded-xl p-4 text-sm" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)", color: "var(--text-muted)" }}>
          You&apos;ll need an <span className="font-semibold">approved</span> utility template to enable an automation. <Link href="/marketing/templates" className="underline" style={{ color: "var(--brand)" }}>Go to Templates →</Link>
        </div>
      )}

      <div className="space-y-3">
        {EVENTS.map((e) => {
          const auto = automations?.find((a) => a.event === e.event);
          return <AutomationCard key={e.event} meta={e} automation={auto} templates={templates} onSaved={load} />;
        })}
      </div>
    </div>
  );
}

function AutomationCard({ meta, automation, templates, onSaved }: {
  meta: { event: AutomationEvent; title: string; desc: string; icon: string };
  automation?: Automation;
  templates: MarketingTemplate[];
  onSaved: () => void;
}) {
  const [enabled, setEnabled] = useState(automation?.enabled ?? false);
  const [templateId, setTemplateId] = useState(automation?.template_id ?? "");
  const [bindings, setBindings] = useState<VariableBinding[]>(automation?.variables ?? []);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const [savedOk, setSavedOk] = useState(false);

  useEffect(() => {
    setEnabled(automation?.enabled ?? false);
    setTemplateId(automation?.template_id ?? "");
    setBindings(automation?.variables ?? []);
  }, [automation]);

  const selected = templates.find((t) => t.id === templateId) || null;
  const varCount = selected ? variableCount(selected.body) : 0;
  useEffect(() => {
    setBindings((prev) => { const n = prev.slice(0, varCount); while (n.length < varCount) n.push({ kind: "customer_name" }); return n; });
  }, [varCount]);

  const setBinding = (i: number, patch: Partial<VariableBinding>) => setBindings((p) => p.map((b, j) => (j === i ? { ...b, ...patch } : b)));

  const save = async (nextEnabled: boolean) => {
    setBusy(true); setErr(null); setSavedOk(false);
    try {
      await api.saveAutomation(meta.event, { enabled: nextEnabled, template_id: templateId, variables: bindings });
      setEnabled(nextEnabled);
      setSavedOk(true);
      onSaved();
      setTimeout(() => setSavedOk(false), 1500);
    } catch (e) { setErr((e as Error).message); setEnabled(automation?.enabled ?? false); } finally { setBusy(false); }
  };

  return (
    <div className="rounded-2xl p-5" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      <div className="flex items-start justify-between gap-3">
        <div className="flex items-start gap-3">
          <span className="text-xl">{meta.icon}</span>
          <div>
            <h2 className="text-sm font-bold" style={{ color: "var(--text-primary)" }}>{meta.title}</h2>
            <p className="text-xs mt-0.5" style={{ color: "var(--text-muted)" }}>{meta.desc}</p>
          </div>
        </div>
        <Toggle on={enabled} disabled={busy} onChange={(v) => { if (v && !templateId) { setEnabled(true); } else { save(v); } }} />
      </div>

      {enabled && (
        <div className="mt-4 space-y-3 border-t pt-4" style={{ borderColor: "var(--border)" }}>
          {err && <div className="rounded-lg px-3 py-2 text-xs text-red-300" style={{ backgroundColor: "rgba(248,113,113,0.1)" }}>{err}</div>}
          <div>
            <label className="mb-1 block text-xs font-medium" style={{ color: "var(--text-muted)" }}>Template (approved)</label>
            <select value={templateId} onChange={(e) => setTemplateId(e.target.value)} style={inputStyle}>
              <option value="">Select a template…</option>
              {templates.map((t) => <option key={t.id} value={t.id}>{t.name}</option>)}
            </select>
          </div>
          {selected && (
            <div className="rounded-xl p-3 text-sm whitespace-pre-wrap" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)", color: "var(--text-secondary)" }}>{selected.body}</div>
          )}
          {varCount > 0 && (
            <div className="space-y-2">
              <p className="text-xs font-semibold" style={{ color: "var(--text-muted)" }}>Fill the variables from the order</p>
              {bindings.map((b, i) => (
                <div key={i} className="flex flex-wrap items-center gap-2">
                  <span className="font-mono text-xs shrink-0 w-9" style={{ color: "var(--text-muted)" }}>{`{{${i + 1}}}`}</span>
                  <select value={b.kind} onChange={(e) => setBinding(i, { kind: e.target.value as VariableKind, value: "" })} style={{ ...inputStyle, width: 160 }}>
                    {KINDS.map((k) => <option key={k.value} value={k.value}>{k.label}</option>)}
                  </select>
                  {b.kind === "literal" && <input value={b.value ?? ""} onChange={(e) => setBinding(i, { value: e.target.value })} placeholder="fixed text" style={inputStyle} />}
                </div>
              ))}
            </div>
          )}
          <div className="flex items-center gap-3">
            <button onClick={() => save(true)} disabled={busy || !templateId} className="rounded-lg px-4 py-2 text-sm font-semibold text-white disabled:opacity-50" style={{ backgroundColor: "var(--brand)" }}>{busy ? "Saving…" : "Save"}</button>
            {savedOk && <span className="text-xs font-medium" style={{ color: "var(--emerald)" }}>✓ Saved</span>}
          </div>
        </div>
      )}
    </div>
  );
}

function Toggle({ on, disabled, onChange }: { on: boolean; disabled?: boolean; onChange: (v: boolean) => void }) {
  return (
    <button onClick={() => !disabled && onChange(!on)} disabled={disabled} className="relative h-6 w-11 shrink-0 rounded-full transition-colors disabled:opacity-50" style={{ backgroundColor: on ? "var(--brand)" : "var(--bg-hover)", border: "1px solid var(--border)" }} aria-pressed={on}>
      <span className="absolute top-0.5 h-4 w-4 rounded-full bg-white transition-all" style={{ left: on ? "calc(100% - 1.125rem)" : "0.125rem" }} />
    </button>
  );
}

const inputStyle: React.CSSProperties = { width: "100%", backgroundColor: "var(--bg-hover)", border: "1px solid var(--border)", borderRadius: 10, padding: "8px 12px", fontSize: 14, color: "var(--text-primary)", outline: "none" };
