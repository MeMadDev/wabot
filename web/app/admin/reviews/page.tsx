"use client";

import { useEffect, useState } from "react";
import { api, type AdminWorkspaceDetail, type ReputationConfig } from "@/lib/api";

const inputCls = "w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none transition-all";
const inputStyle = { backgroundColor: "var(--bg-app)", color: "var(--text-primary)", border: "1px solid var(--border)" };

// Admin per-client Reviews configuration. A platform admin can connect Google and
// tune the routing threshold for ANY workspace (the defaults match the owner UI).
export default function AdminReviews() {
  const [workspaces, setWorkspaces] = useState<AdminWorkspaceDetail[]>([]);
  const [q, setQ] = useState("");
  const [selected, setSelected] = useState<AdminWorkspaceDetail | null>(null);

  useEffect(() => {
    api.adminListWorkspaces().then((r) => setWorkspaces(r.workspaces || [])).catch(() => {});
  }, []);

  const filtered = workspaces.filter((w) =>
    `${w.name} ${w.owner_email}`.toLowerCase().includes(q.toLowerCase()));

  return (
    <div className="p-4 sm:p-6 lg:p-8 animate-fade-up">
      <div className="mb-6">
        <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>Platform Admin</p>
        <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Reviews (per client)</h1>
        <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>Connect Google and tune the review routing for any client. Defaults match the owner-facing settings.</p>
      </div>

      <div className="grid gap-6 lg:grid-cols-[320px_1fr]">
        {/* Workspace list */}
        <div className="rounded-2xl p-3" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
          <input className={`${inputCls} mb-2`} style={inputStyle} placeholder="Search clients…" value={q} onChange={(e) => setQ(e.target.value)} />
          <div className="max-h-[60vh] space-y-1 overflow-y-auto">
            {filtered.map((w) => (
              <button key={w.id} onClick={() => setSelected(w)}
                className="block w-full rounded-xl px-3 py-2 text-left transition-colors"
                style={selected?.id === w.id ? { backgroundColor: "var(--brand-soft)" } : {}}>
                <p className="truncate text-sm font-medium" style={{ color: "var(--text-primary)" }}>{w.name || "(unnamed)"}</p>
                <p className="truncate text-xs" style={{ color: "var(--text-muted)" }}>{w.owner_email}</p>
              </button>
            ))}
            {filtered.length === 0 && <p className="px-3 py-4 text-sm" style={{ color: "var(--text-muted)" }}>No clients.</p>}
          </div>
        </div>

        {/* Editor */}
        {selected ? (
          <ConfigEditor key={selected.id} ws={selected} />
        ) : (
          <div className="grid place-items-center rounded-2xl p-10 text-sm" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)", color: "var(--text-muted)" }}>
            Select a client to configure their Reviews.
          </div>
        )}
      </div>
    </div>
  );
}

function ConfigEditor({ ws }: { ws: AdminWorkspaceDetail }) {
  const [cfg, setCfg] = useState<ReputationConfig | null>(null);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  useEffect(() => {
    api.adminGetReputation(ws.id).then((r) => setCfg(r.config)).catch((e) => setMsg({ ok: false, text: (e as Error).message }));
  }, [ws.id]);

  const set = <K extends keyof ReputationConfig>(k: K, v: ReputationConfig[K]) =>
    setCfg((c) => (c ? { ...c, [k]: v } : c));

  const save = async () => {
    if (!cfg) return;
    setBusy(true); setMsg(null);
    try {
      const r = await api.adminSaveReputation(ws.id, {
        connector: "manual",
        place_id: cfg.place_id.trim(),
        review_url: cfg.review_url.trim(),
        business_name: cfg.business_name.trim(),
        category: cfg.category.trim(),
        intercept_threshold: cfg.intercept_threshold,
        enabled: cfg.enabled,
        show_on_website: cfg.show_on_website,
        guidance: cfg.guidance,
        language: cfg.language || "English",
      });
      setCfg(r.config);
      setMsg({ ok: true, text: "Saved." });
    } catch (e) { setMsg({ ok: false, text: (e as Error).message }); }
    finally { setBusy(false); }
  };

  if (!cfg) return <div className="rounded-2xl p-10 text-sm" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)", color: "var(--text-muted)" }}>Loading…</div>;

  return (
    <div className="space-y-4 rounded-2xl p-5" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      <div>
        <h2 className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>{ws.name || "(unnamed)"}</h2>
        <p className="text-xs" style={{ color: "var(--text-muted)" }}>{ws.owner_email}</p>
      </div>
      <Field label="Google review link"><input className={inputCls} style={inputStyle} value={cfg.review_url} onChange={(e) => set("review_url", e.target.value)} placeholder="https://g.page/…/review" /></Field>
      <Field label="Place ID"><input className={inputCls} style={inputStyle} value={cfg.place_id} onChange={(e) => set("place_id", e.target.value)} placeholder="ChIJ…" /></Field>
      <Field label="Business name"><input className={inputCls} style={inputStyle} value={cfg.business_name} onChange={(e) => set("business_name", e.target.value)} /></Field>
      <Field label="Category"><input className={inputCls} style={inputStyle} value={cfg.category} onChange={(e) => set("category", e.target.value)} /></Field>
      <Field label="About the business (AI guidance)"><textarea className={inputCls} style={inputStyle} rows={3} maxLength={1500} value={cfg.guidance} onChange={(e) => set("guidance", e.target.value)} placeholder="Describe the business / desired review style" /></Field>
      <Field label="Review language">
        <select className={inputCls} style={inputStyle} value={cfg.language || "English"} onChange={(e) => set("language", e.target.value)}>
          {["English", "Hinglish", "Hindi", "Marathi", "Tamil", "Telugu", "Kannada", "Bengali", "Gujarati", "Punjabi", "Malayalam"].map((l) => <option key={l} value={l}>{l}</option>)}
        </select>
      </Field>
      <Field label="Send to Google at">
        <select className={inputCls} style={inputStyle} value={cfg.intercept_threshold} onChange={(e) => set("intercept_threshold", Number(e.target.value))}>
          <option value={1}>All ratings → Google (no private feedback)</option>
          <option value={2}>2 stars or more</option>
          <option value={3}>3 stars or more</option>
          <option value={4}>4 stars or more (default)</option>
          <option value={5}>5 stars only</option>
        </select>
      </Field>
      <label className="flex items-center gap-2 text-sm" style={{ color: "var(--text-secondary)" }}>
        <input type="checkbox" checked={cfg.enabled} onChange={(e) => set("enabled", e.target.checked)} /> Live (QR / page active)
      </label>
      <label className="flex items-center gap-2 text-sm" style={{ color: "var(--text-secondary)" }}>
        <input type="checkbox" checked={cfg.show_on_website} onChange={(e) => set("show_on_website", e.target.checked)} /> Show approved reviews on website
      </label>
      {msg && <p className="text-sm" style={{ color: msg.ok ? "var(--emerald)" : "#f87171" }}>{msg.text}</p>}
      <button onClick={save} disabled={busy} className="rounded-xl px-4 py-2.5 text-sm font-semibold text-white disabled:opacity-50" style={{ backgroundColor: "var(--brand)" }}>Save</button>
    </div>
  );
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div>
      <label className="mb-1.5 block text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>{label}</label>
      {children}
    </div>
  );
}
