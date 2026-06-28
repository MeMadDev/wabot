"use client";

import { useEffect, useState } from "react";
import { api, type IntelAgent } from "@/lib/api";

const TIERS = [
  { value: "fast", label: "Fast (cheap · routine extraction)" },
  { value: "smart", label: "Smart (strong · synthesis/judgment)" },
];
const SCOPES = ["all", "customers", "orders", "marketing", "website", "ads"];

function AgentCard({ agent, onSaved }: { agent: IntelAgent; onSaved: () => void }) {
  const [a, setA] = useState<IntelAgent>(agent);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<string | null>(null);

  const set = <K extends keyof IntelAgent>(k: K, v: IntelAgent[K]) => setA((p) => ({ ...p, [k]: v }));

  async function save() {
    setBusy(true);
    setMsg(null);
    try {
      await api.adminUpdateAgent(a.slug, a);
      setMsg("Saved");
      onSaved();
    } catch (e) {
      setMsg((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  const input = { backgroundColor: "var(--bg-hover)", border: "1px solid var(--border)", color: "var(--text-primary)" };
  return (
    <div className="rounded-2xl p-5" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      <div className="flex items-start justify-between gap-3">
        <div>
          <h3 className="text-base font-bold" style={{ color: "var(--text-primary)" }}>{a.name}</h3>
          <p className="text-xs" style={{ color: "var(--text-muted)" }}>{a.description}</p>
        </div>
        <label className="flex shrink-0 items-center gap-2 text-xs font-semibold" style={{ color: "var(--text-secondary)" }}>
          <input type="checkbox" checked={a.enabled} onChange={(e) => set("enabled", e.target.checked)} />
          {a.enabled ? "Enabled" : "Disabled"}
        </label>
      </div>

      <label className="mt-4 block">
        <span className="text-[11px] font-semibold uppercase tracking-wide" style={{ color: "var(--text-muted)" }}>Skill (prompt)</span>
        <textarea value={a.skill_prompt} onChange={(e) => set("skill_prompt", e.target.value)} rows={5}
          className="mt-1 w-full rounded-lg px-3 py-2 text-sm font-mono leading-relaxed" style={input} />
      </label>

      <div className="mt-3 grid gap-3 sm:grid-cols-2">
        <label className="block">
          <span className="text-[11px] font-semibold uppercase tracking-wide" style={{ color: "var(--text-muted)" }}>Model tier</span>
          <select value={a.model_tier} onChange={(e) => set("model_tier", e.target.value)} className="mt-1 w-full rounded-lg px-3 py-2 text-sm" style={input}>
            {TIERS.map((t) => <option key={t.value} value={t.value}>{t.label}</option>)}
          </select>
        </label>
        <label className="block">
          <span className="text-[11px] font-semibold uppercase tracking-wide" style={{ color: "var(--text-muted)" }}>Data scope</span>
          <select value={a.data_scope} onChange={(e) => set("data_scope", e.target.value)} className="mt-1 w-full rounded-lg px-3 py-2 text-sm" style={input}>
            {SCOPES.map((s) => <option key={s} value={s}>{s}</option>)}
          </select>
        </label>
      </div>

      <div className="mt-4 flex items-center gap-3">
        <button onClick={save} disabled={busy} className="rounded-lg px-4 py-2 text-xs font-semibold text-white disabled:opacity-50" style={{ backgroundColor: "var(--brand)" }}>
          {busy ? "Saving…" : "Save skill"}
        </button>
        {msg && <span className="text-xs" style={{ color: msg === "Saved" ? "#10b981" : "#f87171" }}>{msg}</span>}
      </div>
    </div>
  );
}

export default function AdminAgentsPage() {
  const [agents, setAgents] = useState<IntelAgent[] | null>(null);
  const [err, setErr] = useState<string | null>(null);

  const load = () => api.adminListAgents().then(setAgents).catch((e) => setErr((e as Error).message));
  useEffect(() => { load(); }, []);

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-3xl space-y-6">
      <div>
        <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Intelligence — Agents</h1>
        <p className="mt-1 text-sm" style={{ color: "var(--text-muted)" }}>
          The Brain&apos;s default specialist roster. Edit each agent&apos;s skill (prompt), model tier, and data scope.
          These are the global defaults; each business can further tune its own copy. Agents can only recommend real,
          executable actions.
        </p>
      </div>

      {err && <div className="rounded-xl px-4 py-3 text-sm" style={{ backgroundColor: "rgba(248,113,113,0.08)", color: "#f87171" }}>{err}</div>}

      {!agents ? (
        <div className="h-40 rounded-2xl animate-pulse" style={{ backgroundColor: "var(--bg-card)" }} />
      ) : agents.length === 0 ? (
        <p className="text-sm" style={{ color: "var(--text-muted)" }}>No agents yet.</p>
      ) : (
        <div className="space-y-4">
          {agents.map((a) => <AgentCard key={a.slug} agent={a} onSaved={load} />)}
        </div>
      )}
    </div>
  );
}
