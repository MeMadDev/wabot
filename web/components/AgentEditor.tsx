"use client";

import { useState } from "react";
import { api, type IntelAgent, type Capability } from "@/lib/api";

const SCOPE_LABEL: Record<string, string> = {
  customers: "Customers & spend", orders: "Orders & revenue", marketing: "Marketing audience",
  website: "Website analytics", ads: "Ad platforms",
};
const input = { backgroundColor: "var(--bg-hover)", border: "1px solid var(--border)", color: "var(--text-primary)" };

function parseScopes(s: string): Set<string> {
  return new Set(s.split(",").map((x) => x.trim()).filter(Boolean));
}

// AgentEditor edits one agent in either "global" mode (the default template) or
// "business" mode (a workspace's override: skill/goal/enabled, with reset-to-default).
export default function AgentEditor({
  agent, capabilities, dataScopes, mode, wsID, onSaved,
}: {
  agent: IntelAgent;
  capabilities: Capability[];
  dataScopes: string[];
  mode: "global" | "business";
  wsID?: string;
  onSaved: () => void;
}) {
  const [a, setA] = useState<IntelAgent>(agent);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<string | null>(null);
  const set = <K extends keyof IntelAgent>(k: K, v: IntelAgent[K]) => setA((p) => ({ ...p, [k]: v }));

  const scopes = parseScopes(a.data_scope || "all");
  const usable = dataScopes.filter((s) => s !== "all");
  function toggleScope(s: string) {
    const next = parseScopes(a.data_scope || "");
    next.delete("all");
    next.has(s) ? next.delete(s) : next.add(s);
    set("data_scope", next.size === 0 ? "all" : Array.from(next).join(","));
  }

  async function save() {
    setBusy(true); setMsg(null);
    try {
      if (mode === "global") {
        await api.adminUpdateAgent(a.slug, a);
      } else if (wsID) {
        await api.adminSetWorkspaceAgent(wsID, a.slug, { skill_prompt: a.skill_prompt, enabled: a.enabled, goal: a.goal ?? "" });
      }
      setMsg("Saved"); onSaved();
    } catch (e) { setMsg((e as Error).message); } finally { setBusy(false); }
  }

  async function resetToDefault() {
    if (!wsID) return;
    setBusy(true); setMsg(null);
    try { await api.adminSetWorkspaceAgent(wsID, a.slug, { skill_prompt: null, enabled: null, goal: "" }); setMsg("Reset to default"); onSaved(); }
    catch (e) { setMsg((e as Error).message); } finally { setBusy(false); }
  }

  return (
    <div className="rounded-2xl p-5 grid grid-cols-1 gap-5 lg:grid-cols-[1fr,260px]" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      {/* Editor */}
      <div className="min-w-0">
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

        {mode === "business" && (
          <label className="mt-3 block">
            <span className="text-[11px] font-semibold uppercase tracking-wide" style={{ color: "var(--text-muted)" }}>Goal for this business</span>
            <input value={a.goal ?? ""} onChange={(e) => set("goal", e.target.value)} placeholder="e.g. fill weekday slots" className="mt-1 w-full rounded-lg px-3 py-2 text-sm" style={input} />
          </label>
        )}

        <label className="mt-3 block">
          <span className="text-[11px] font-semibold uppercase tracking-wide" style={{ color: "var(--text-muted)" }}>Skill (prompt)</span>
          <textarea value={a.skill_prompt} onChange={(e) => set("skill_prompt", e.target.value)} rows={5} className="mt-1 w-full rounded-lg px-3 py-2 text-sm font-mono leading-relaxed" style={input} />
        </label>

        {mode === "global" && (
          <div className="mt-3">
            <span className="text-[11px] font-semibold uppercase tracking-wide" style={{ color: "var(--text-muted)" }}>Model tier</span>
            <select value={a.model_tier} onChange={(e) => set("model_tier", e.target.value)} className="mt-1 block w-full rounded-lg px-3 py-2 text-sm" style={input}>
              <option value="fast">Fast (cheap · routine extraction)</option>
              <option value="smart">Smart (strong · synthesis/judgment)</option>
            </select>
          </div>
        )}

        {mode === "global" && (
          <div className="mt-3">
            <span className="text-[11px] font-semibold uppercase tracking-wide" style={{ color: "var(--text-muted)" }}>Databases it can read (multiple)</span>
            <div className="mt-1.5 flex flex-wrap gap-2">
              {usable.map((s) => {
                const on = scopes.has("all") || scopes.has(s);
                return (
                  <button key={s} onClick={() => toggleScope(s)} className="rounded-lg px-2.5 py-1.5 text-[11px] font-semibold"
                    style={on ? { backgroundColor: "var(--brand-soft)", color: "var(--brand)", border: "1px solid var(--brand)" } : { ...input }}>
                    {SCOPE_LABEL[s] ?? s}
                  </button>
                );
              })}
            </div>
            <p className="mt-1 text-[10px]" style={{ color: "var(--text-muted)" }}>None selected = reads everything.</p>
          </div>
        )}

        <div className="mt-4 flex flex-wrap items-center gap-3">
          <button onClick={save} disabled={busy} className="rounded-lg px-4 py-2 text-xs font-semibold text-white disabled:opacity-50" style={{ backgroundColor: "var(--brand)" }}>
            {busy ? "Saving…" : mode === "global" ? "Save skill" : "Save for this business"}
          </button>
          {mode === "business" && (
            <button onClick={resetToDefault} disabled={busy} className="text-xs font-semibold" style={{ color: "var(--text-muted)" }}>Reset to default</button>
          )}
          {msg && <span className="text-xs" style={{ color: msg.startsWith("Saved") || msg.startsWith("Reset") ? "#10b981" : "#f87171" }}>{msg}</span>}
        </div>
      </div>

      {/* Info: what it does · reads · can recommend */}
      <aside className="rounded-xl p-3 text-xs lg:border-l lg:pl-4" style={{ backgroundColor: "var(--bg-hover)", borderColor: "var(--border)", color: "var(--text-secondary)" }}>
        <p className="font-semibold" style={{ color: "var(--text-primary)" }}>What this agent does</p>
        <p className="mt-1" style={{ color: "var(--text-muted)" }}>{a.description}</p>
        <p className="mt-3 font-semibold" style={{ color: "var(--text-primary)" }}>Reads from</p>
        <p className="mt-1" style={{ color: "var(--text-muted)" }}>
          {scopes.has("all") ? "All business data" : Array.from(scopes).map((s) => SCOPE_LABEL[s] ?? s).join(" · ")}
        </p>
        <p className="mt-3 font-semibold" style={{ color: "var(--text-primary)" }}>Can recommend</p>
        <ul className="mt-1 space-y-1" style={{ color: "var(--text-muted)" }}>
          {capabilities.map((c) => <li key={c.id}>• {c.title}</li>)}
        </ul>
      </aside>
    </div>
  );
}
