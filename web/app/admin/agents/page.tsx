"use client";

import { useEffect, useState } from "react";
import { api, type IntelAgent, type Capability, type AdminWorkspaceDetail } from "@/lib/api";
import AgentEditor from "@/components/AgentEditor";

export default function AdminAgentsPage() {
  const [agents, setAgents] = useState<IntelAgent[] | null>(null);
  const [caps, setCaps] = useState<Capability[]>([]);
  const [scopes, setScopes] = useState<string[]>([]);
  const [workspaces, setWorkspaces] = useState<AdminWorkspaceDetail[]>([]);
  const [target, setTarget] = useState<string>("global"); // "global" | wsID
  const [err, setErr] = useState<string | null>(null);

  // Reference data once.
  useEffect(() => {
    api.adminCapabilities().then((r) => { setCaps(r.capabilities); setScopes(r.data_scopes); }).catch(() => {});
    api.adminListWorkspaces().then((r) => setWorkspaces(r.workspaces)).catch(() => {});
  }, []);

  const load = () => {
    setAgents(null);
    const p = target === "global" ? api.adminListAgents() : api.adminWorkspaceAgents(target);
    p.then(setAgents).catch((e) => setErr((e as Error).message));
  };
  useEffect(() => { load(); /* eslint-disable-next-line */ }, [target]);

  const mode = target === "global" ? "global" : "business";

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-4xl space-y-6">
      <div>
        <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Intelligence — Agents</h1>
        <p className="mt-1 text-sm" style={{ color: "var(--text-muted)" }}>
          The Brain&apos;s specialist roster. Edit each agent&apos;s skill, model tier, and the databases it reads.
          Agents can only recommend real, executable actions. Pick a business to tune its agents individually.
        </p>
      </div>

      {/* Global vs per-business selector */}
      <div className="flex flex-wrap items-center gap-3 rounded-xl p-3" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
        <span className="text-[11px] font-semibold uppercase tracking-wide" style={{ color: "var(--text-muted)" }}>Editing</span>
        <select value={target} onChange={(e) => setTarget(e.target.value)} className="rounded-lg px-3 py-2 text-sm"
          style={{ backgroundColor: "var(--bg-hover)", border: "1px solid var(--border)", color: "var(--text-primary)" }}>
          <option value="global">⚙️ Global defaults (all businesses)</option>
          {workspaces.map((w) => <option key={w.id} value={w.id}>🏢 {w.name || w.owner_email || w.id.slice(0, 8)}</option>)}
        </select>
        {mode === "business" && <span className="text-xs" style={{ color: "var(--text-muted)" }}>Tuning this business only — blank fields inherit the global default.</span>}
      </div>

      {err && <div className="rounded-xl px-4 py-3 text-sm" style={{ backgroundColor: "rgba(248,113,113,0.08)", color: "#f87171" }}>{err}</div>}

      {!agents ? (
        <div className="h-40 rounded-2xl animate-pulse" style={{ backgroundColor: "var(--bg-card)" }} />
      ) : agents.length === 0 ? (
        <p className="text-sm" style={{ color: "var(--text-muted)" }}>No agents yet.</p>
      ) : (
        <div className="space-y-4">
          {agents.map((a) => (
            <AgentEditor key={a.slug + target} agent={a} capabilities={caps} dataScopes={scopes}
              mode={mode} wsID={mode === "business" ? target : undefined} onSaved={load} />
          ))}
        </div>
      )}
    </div>
  );
}
