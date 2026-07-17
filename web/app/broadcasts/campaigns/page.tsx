"use client";

import { useEffect, useMemo, useState } from "react";
import Link from "next/link";
import Modal from "@/components/Modal";
import Alert from "@/components/Alert";
import SendReviewModal from "@/components/broadcasts/SendReviewModal";
import {
  api,
  type Campaign,
  type CampaignSend,
  type CampaignStatus,
  type MarketingTemplate,
  type VariableBinding,
  type VariableKind,
} from "@/lib/api";

const STATUS_META: Record<CampaignStatus, { label: string; color: string; bg: string }> = {
  draft: { label: "Draft", color: "var(--text-muted)", bg: "var(--bg-hover)" },
  sending: { label: "Sending…", color: "var(--info)", bg: "var(--info-soft)" },
  done: { label: "Sent", color: "var(--success)", bg: "var(--success-soft)" },
  failed: { label: "Failed", color: "var(--danger)", bg: "var(--danger-soft)" },
  partial: { label: "Partially sent", color: "var(--warn)", bg: "var(--warn-soft)" },
};

function variableCount(body: string): number {
  const seen = new Set<number>();
  for (const m of body.matchAll(/\{\{\s*(\d+)\s*\}\}/g)) seen.add(Number(m[1]));
  return seen.size;
}

export default function Campaigns() {
  const [campaigns, setCampaigns] = useState<Campaign[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  const [detail, setDetail] = useState<string | null>(null);
  // The draft campaign queued for the "Review & send" modal.
  const [sendReview, setSendReview] = useState<Campaign | null>(null);

  const load = () => api.listCampaigns().then(setCampaigns).catch((e) => setError(e.message));
  useEffect(() => { load(); }, []);

  // Poll while anything is sending so counts update live.
  useEffect(() => {
    if (!campaigns?.some((c) => c.status === "sending")) return;
    const t = setInterval(load, 4000);
    return () => clearInterval(t);
  }, [campaigns]);

  const all = campaigns ?? [];

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>
            <Link href="/broadcasts" className="hover:underline">Broadcasts</Link> · Campaigns
          </p>
          <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Campaigns</h1>
          <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>Send an approved template to your opted-in contacts and track delivery.</p>
        </div>
        <button onClick={() => setCreating(true)} className="rounded-xl px-4 py-2 text-sm font-semibold text-white hover:opacity-90" style={{ backgroundColor: "var(--brand)" }}>New campaign</button>
      </div>

      {error && <Alert variant="error" dismissible onDismiss={() => setError(null)}>{error}</Alert>}

      {campaigns && all.length === 0 && (
        <div className="rounded-2xl p-10 text-center" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
          <p className="text-sm font-medium mb-1" style={{ color: "var(--text-primary)" }}>No campaigns yet</p>
          <p className="text-sm" style={{ color: "var(--text-muted)" }}>Create one from an approved template to broadcast to your contacts.</p>
        </div>
      )}

      <div className="space-y-2.5">
        {all.map((c) => (
          <CampaignCard
            key={c.id}
            c={c}
            onOpen={() => setDetail(c.id)}
            onSend={() => setSendReview(c)}
            onReload={load}
          />
        ))}
      </div>

      {creating && <NewCampaignModal onClose={() => setCreating(false)} onCreated={() => { setCreating(false); load(); }} />}
      {detail && <CampaignDetail id={detail} onClose={() => setDetail(null)} />}
      {sendReview && (
        <SendReviewModal
          campaign={sendReview}
          onClose={() => setSendReview(null)}
          onSent={() => { setSendReview(null); load(); }}
        />
      )}
    </div>
  );
}

// A single campaign row. 'partial'/'failed' runs stopped mid-send get a Resume button
// (busy-guarded — a resume is lower-stakes than a fresh broadcast, so no Review modal;
// the worker skips contacts already reached). 409 = not resumable, surfaced inline.
function CampaignCard({
  c,
  onOpen,
  onSend,
  onReload,
}: {
  c: Campaign;
  onOpen: () => void;
  onSend: () => void;
  onReload: () => void;
}) {
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const m = STATUS_META[c.status] ?? STATUS_META.draft;
  const resumable = c.status === "partial" || c.status === "failed";

  const resume = async () => {
    setBusy(true);
    setErr(null);
    try {
      await api.resumeCampaign(c.id);
      onReload();
    } catch (e) {
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="rounded-2xl p-4" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      <div className="flex items-start gap-3">
        <button onClick={onOpen} className="min-w-0 flex-1 text-left">
          <div className="flex items-center gap-2 flex-wrap">
            <span className="truncate text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{c.name || c.template_name}</span>
            <span className="inline-flex items-center rounded-full px-2 py-0.5 text-[11px] font-semibold" style={{ backgroundColor: m.bg, color: m.color }}>{m.label}</span>
          </div>
          <div className="mt-1 font-mono text-xs" style={{ color: "var(--text-muted)" }}>{c.template_name}</div>
          {c.status !== "draft" && (
            <div className="mt-1.5 text-xs" style={{ color: "var(--text-muted)" }}>
              <span style={{ color: "var(--success)" }}>{c.delivered_count} delivered</span> · {c.sent_count} sent · {c.read_count} read · <span style={{ color: c.failed_count ? "var(--danger)" : "var(--text-muted)" }}>{c.failed_count} failed</span> of {c.total_count}
            </div>
          )}
          {c.status === "partial" && (
            <div className="mt-1.5 text-xs font-medium" style={{ color: "var(--warn)" }}>
              Stopped mid-send — {c.delivered_count} of {c.total_count} delivered. Resume to reach the rest (contacts already messaged are skipped).
            </div>
          )}
        </button>
        {c.status === "draft" && (
          <button onClick={onSend} className="shrink-0 rounded-lg px-3 py-1.5 text-xs font-semibold text-white" style={{ backgroundColor: "var(--brand)" }}>Send</button>
        )}
        {resumable && (
          <button onClick={resume} disabled={busy} className="shrink-0 rounded-lg px-3 py-1.5 text-xs font-semibold text-white disabled:opacity-60" style={{ backgroundColor: "var(--brand)" }}>{busy ? "Resuming…" : "Resume"}</button>
        )}
      </div>
      {err && (
        <div className="mt-3">
          <Alert variant="error" size="sm" dismissible onDismiss={() => setErr(null)}>{err}</Alert>
        </div>
      )}
      {c.status !== "draft" && c.total_count > 0 && <Progress c={c} />}
    </div>
  );
}

function Progress({ c }: { c: Campaign }) {
  const pct = (n: number) => (c.total_count ? Math.round((n / c.total_count) * 100) : 0);
  return (
    <div className="mt-3 h-1.5 w-full overflow-hidden rounded-full" style={{ backgroundColor: "var(--bg-hover)" }}>
      <div className="flex h-full">
        <div style={{ width: `${pct(c.delivered_count)}%`, backgroundColor: "var(--success)" }} />
        <div style={{ width: `${pct(c.sent_count - c.delivered_count)}%`, backgroundColor: "var(--info)" }} />
        <div style={{ width: `${pct(c.failed_count)}%`, backgroundColor: "var(--danger)" }} />
      </div>
    </div>
  );
}

/* ── New campaign ─────────────────────────────────────────────────────────── */
const KIND_LABELS: { value: VariableKind; label: string }[] = [
  { value: "name", label: "Contact name" },
  { value: "phone", label: "Contact phone" },
  { value: "literal", label: "Fixed text" },
  { value: "attribute", label: "Contact field" },
];

function NewCampaignModal({ onClose, onCreated }: { onClose: () => void; onCreated: () => void }) {
  const [templates, setTemplates] = useState<MarketingTemplate[]>([]);
  const [name, setName] = useState("");
  const [templateId, setTemplateId] = useState("");
  const [tags, setTags] = useState("");
  const [bindings, setBindings] = useState<VariableBinding[]>([]);
  const [audienceCount, setAudienceCount] = useState<number | null>(null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  useEffect(() => {
    api.listTemplates().then((ts) => setTemplates(ts.filter((t) => t.meta_status === "approved"))).catch(() => {});
  }, []);

  const tagList = useMemo(() => tags.split(",").map((t) => t.trim()).filter(Boolean), [tags]);
  const selected = templates.find((t) => t.id === templateId) || null;
  const varCount = selected ? variableCount(selected.body) : 0;

  // Keep one binding per template variable when the template changes.
  useEffect(() => {
    setBindings((prev) => {
      const next = prev.slice(0, varCount);
      while (next.length < varCount) next.push({ kind: "name" });
      return next;
    });
  }, [varCount]);

  // Refresh the audience count when the tag filter changes.
  useEffect(() => {
    let live = true;
    api.previewAudience(tagList).then((r) => { if (live) setAudienceCount(r.count); }).catch(() => {});
    return () => { live = false; };
  }, [tags]); // eslint-disable-line react-hooks/exhaustive-deps

  const setBinding = (i: number, patch: Partial<VariableBinding>) =>
    setBindings((p) => p.map((b, j) => (j === i ? { ...b, ...patch } : b)));

  const create = async (thenSend: boolean) => {
    setBusy(true); setErr(null);
    try {
      const camp = await api.createCampaign({ name, template_id: templateId, tags: tagList, variables: bindings });
      if (thenSend) await api.sendCampaign(camp.id);
      onCreated();
    } catch (e) { setErr((e as Error).message); } finally { setBusy(false); }
  };

  return (
    <Modal onClose={onClose} className="flex max-h-[90vh] w-full max-w-lg flex-col overflow-hidden rounded-2xl" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      <div className="border-b px-6 py-4" style={{ borderColor: "var(--border)" }}>
        <h2 className="text-base font-bold" style={{ color: "var(--text-primary)" }}>New campaign</h2>
      </div>
      <div className="flex-1 space-y-4 overflow-y-auto p-6">
        {err && <Alert variant="error" size="sm" dismissible onDismiss={() => setErr(null)}>{err}</Alert>}

        {templates.length === 0 ? (
          <div className="rounded-xl p-4 text-sm" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)", color: "var(--text-muted)" }}>
            You need an <span className="font-semibold">approved</span> template first. <Link href="/broadcasts/templates" className="underline" style={{ color: "var(--brand)" }}>Go to Templates →</Link>
          </div>
        ) : (
          <>
            <Field label="Campaign name">
              <input value={name} onChange={(e) => setName(e.target.value)} placeholder="Diwali blast" style={inputStyle} />
            </Field>
            <Field label="Template (approved)">
              <select value={templateId} onChange={(e) => setTemplateId(e.target.value)} style={inputStyle}>
                <option value="">Select a template…</option>
                {templates.map((t) => <option key={t.id} value={t.id}>{t.name}</option>)}
              </select>
            </Field>

            {selected && (
              <div className="rounded-xl p-3 text-sm whitespace-pre-wrap" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)", color: "var(--text-secondary)" }}>
                {selected.body}
              </div>
            )}

            {varCount > 0 && (
              <div className="space-y-2">
                <p className="text-xs font-semibold" style={{ color: "var(--text-muted)" }}>Fill the variables</p>
                {bindings.map((b, i) => (
                  <div key={i} className="flex flex-wrap items-center gap-2">
                    <span className="font-mono text-xs shrink-0 w-9" style={{ color: "var(--text-muted)" }}>{`{{${i + 1}}}`}</span>
                    <select value={b.kind} onChange={(e) => setBinding(i, { kind: e.target.value as VariableKind, value: "" })} style={{ ...inputStyle, width: 150 }}>
                      {KIND_LABELS.map((k) => <option key={k.value} value={k.value}>{k.label}</option>)}
                    </select>
                    {(b.kind === "literal" || b.kind === "attribute") && (
                      <input value={b.value ?? ""} onChange={(e) => setBinding(i, { value: e.target.value })} placeholder={b.kind === "literal" ? "value for everyone" : "field name (e.g. first_name)"} style={inputStyle} />
                    )}
                  </div>
                ))}
              </div>
            )}

            <Field label="Audience tags (optional)" hint="comma-separated; blank = all opted-in">
              <input value={tags} onChange={(e) => setTags(e.target.value)} placeholder="vip, repeat" style={inputStyle} />
            </Field>
            <div className="rounded-xl px-4 py-3 text-sm" style={{ backgroundColor: "var(--success-soft)", border: "1px solid var(--success-border)", color: "var(--text-secondary)" }}>
              This will reach <span className="font-bold" style={{ color: "var(--success)" }}>{audienceCount ?? "…"}</span> opted-in contact{audienceCount === 1 ? "" : "s"}.
            </div>
          </>
        )}
      </div>
      <div className="flex flex-wrap justify-end gap-2 border-t px-4 py-4 sm:px-6" style={{ borderColor: "var(--border)" }}>
        <button onClick={onClose} className="rounded-lg px-4 py-2 text-sm font-medium" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>Cancel</button>
        <button onClick={() => create(false)} disabled={busy || !templateId} className="rounded-lg px-4 py-2 text-sm font-semibold disabled:opacity-50" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>Save draft</button>
        <button onClick={() => create(true)} disabled={busy || !templateId || !audienceCount} className="rounded-lg px-4 py-2 text-sm font-semibold text-white disabled:opacity-50" style={{ backgroundColor: "var(--brand)" }}>{busy ? "Sending…" : "Send now"}</button>
      </div>
    </Modal>
  );
}

/* ── Detail ───────────────────────────────────────────────────────────────── */
const SEND_COLOR: Record<string, string> = {
  queued: "var(--text-muted)", sent: "var(--info)", delivered: "var(--success)", read: "var(--success)", failed: "var(--danger)",
};

function CampaignDetail({ id, onClose }: { id: string; onClose: () => void }) {
  const [data, setData] = useState<{ campaign: Campaign; sends: CampaignSend[] } | null>(null);
  const [err, setErr] = useState<string | null>(null);
  useEffect(() => { api.getCampaign(id).then(setData).catch((e) => setErr(e.message)); }, [id]);

  return (
    <Modal onClose={onClose} className="flex max-h-[88vh] w-full max-w-xl flex-col overflow-hidden rounded-2xl" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      <div className="flex items-center justify-between border-b px-6 py-4" style={{ borderColor: "var(--border)" }}>
        <h2 className="text-base font-bold" style={{ color: "var(--text-primary)" }}>{data?.campaign.name || data?.campaign.template_name || "Campaign"}</h2>
        <button onClick={onClose} className="text-lg leading-none" style={{ color: "var(--text-muted)" }}>✕</button>
      </div>
      <div className="flex-1 space-y-4 overflow-y-auto p-6">
        {err && <Alert variant="error" size="sm" dismissible onDismiss={() => setErr(null)}>{err}</Alert>}
        {data && (
          <>
            <div className="grid grid-cols-4 gap-2">
              {[
                { l: "Total", v: data.campaign.total_count, c: "var(--text-primary)" },
                { l: "Delivered", v: data.campaign.delivered_count, c: "var(--success)" },
                { l: "Read", v: data.campaign.read_count, c: "var(--success)" },
                { l: "Failed", v: data.campaign.failed_count, c: "var(--danger)" },
              ].map((s) => (
                <div key={s.l} className="rounded-xl p-3 text-center" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
                  <div className="text-lg font-bold tabular-nums" style={{ color: s.c }}>{s.v}</div>
                  <div className="text-[10px] uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>{s.l}</div>
                </div>
              ))}
            </div>
            <div className="rounded-xl overflow-hidden" style={{ border: "1px solid var(--border)" }}>
              {data.sends.length === 0 && <div className="p-4 text-sm text-center" style={{ color: "var(--text-muted)" }}>No recipients yet.</div>}
              {data.sends.map((snd, i) => (
                <div key={snd.id} className="flex items-center justify-between gap-3 px-4 py-2.5 text-sm" style={{ backgroundColor: "var(--bg-app)", ...(i > 0 ? { borderTop: "1px solid var(--border)" } : {}) }}>
                  <span className="font-mono text-xs" style={{ color: "var(--text-secondary)" }}>+{snd.phone}</span>
                  <span className="flex items-center gap-2">
                    {snd.status === "failed" && snd.error_reason && <span className="text-[11px] truncate max-w-[180px]" style={{ color: "var(--danger)" }} title={snd.error_reason}>{snd.error_reason}</span>}
                    <span className="text-xs font-semibold capitalize" style={{ color: SEND_COLOR[snd.status] ?? "var(--text-muted)" }}>{snd.status}</span>
                  </span>
                </div>
              ))}
            </div>
          </>
        )}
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
