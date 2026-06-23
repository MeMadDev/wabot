"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import {
  ReactFlow,
  Background,
  Controls,
  MiniMap,
  Panel,
  Handle,
  Position,
  useNodesState,
  useEdgesState,
  type Node,
  type Edge,
  type NodeProps,
} from "@xyflow/react";
import "@xyflow/react/dist/style.css";
import {
  api,
  type AdminTask,
  type AdminTaskInput,
  type TaskCategory,
  type TaskStatus,
  type TaskPriority,
} from "@/lib/api";

// ── Display metadata ──────────────────────────────────────────────────────────

const CATEGORIES: { value: TaskCategory; label: string; color: string }[] = [
  { value: "development", label: "Development", color: "#60a5fa" },
  { value: "integration", label: "Integration", color: "#a78bfa" },
  { value: "uiux", label: "UI / UX", color: "#f472b6" },
  { value: "partnership", label: "Partnership", color: "#fbbf24" },
  { value: "marketing", label: "Marketing", color: "#34d399" },
  { value: "infra", label: "Infra / Ops", color: "#22d3ee" },
];
const CAT = Object.fromEntries(CATEGORIES.map((c) => [c.value, c])) as Record<TaskCategory, (typeof CATEGORIES)[number]>;

const STATUSES: { value: TaskStatus; label: string; color: string }[] = [
  { value: "backlog", label: "Backlog", color: "#94a3b8" },
  { value: "todo", label: "To do", color: "#60a5fa" },
  { value: "in_progress", label: "In progress", color: "#fbbf24" },
  { value: "blocked", label: "Blocked", color: "#f87171" },
  { value: "done", label: "Done", color: "#10b981" },
];
const ST = Object.fromEntries(STATUSES.map((s) => [s.value, s])) as Record<TaskStatus, (typeof STATUSES)[number]>;

const PRIORITIES: { value: TaskPriority; label: string; color: string }[] = [
  { value: "p0", label: "P0", color: "#f87171" },
  { value: "p1", label: "P1", color: "#fb923c" },
  { value: "p2", label: "P2", color: "#fbbf24" },
  { value: "medium", label: "Med", color: "#94a3b8" },
  { value: "low", label: "Low", color: "#64748b" },
];
const PR = Object.fromEntries(PRIORITIES.map((p) => [p.value, p])) as Record<TaskPriority, (typeof PRIORITIES)[number]>;

// ── Layout constants ────────────────────────────────────────────────────────────

const THEME_X = 0;
const CHILD_X = 460;
const ROW_H = 132; // vertical pitch per sub-task
const THEME_GAP = 56; // gap between theme blocks
const THEME_W = 320;
const CHILD_W = 360;

// ── Node data ───────────────────────────────────────────────────────────────────

type NodeActions = {
  onEdit: (t: AdminTask) => void;
  onAddSub: (parent: AdminTask) => void;
  onDelete: (t: AdminTask) => void;
  onStatus: (t: AdminTask, s: TaskStatus) => void;
};
type ThemeData = { task: AdminTask; done: number; total: number; dim: boolean } & NodeActions;
type TaskData = { task: AdminTask; dim: boolean } & NodeActions;

function Chip({ label, color }: { label: string; color: string }) {
  return (
    <span className="inline-flex items-center rounded-full px-2 py-0.5 text-[10px] font-semibold"
      style={{ backgroundColor: `${color}22`, color }}>
      {label}
    </span>
  );
}

// ── Theme (parent) node ─────────────────────────────────────────────────────────

function ThemeNode({ data }: NodeProps<Node<ThemeData>>) {
  const { task, done, total, dim, onEdit, onAddSub, onDelete } = data;
  const c = CAT[task.category];
  const pct = total ? Math.round((done / total) * 100) : 0;
  return (
    <div
      className="rounded-2xl shadow-lg transition-opacity"
      style={{
        width: THEME_W,
        opacity: dim ? 0.2 : 1,
        background: "linear-gradient(160deg, var(--bg-card), var(--bg-app))",
        border: `1.5px solid ${c.color}66`,
        borderLeft: `5px solid ${c.color}`,
      }}
    >
      <Handle type="source" position={Position.Right} style={{ background: c.color, width: 8, height: 8, border: "none" }} />
      <div className="p-3.5">
        <div className="flex items-start justify-between gap-2">
          <p className="text-sm font-bold leading-snug" style={{ color: "var(--text-primary)" }}>{task.title}</p>
          <div className="flex gap-1 shrink-0">
            <button onClick={() => onAddSub(task)} title="Add sub-task" className="nodrag rounded-md px-1.5 text-xs font-bold"
              style={{ backgroundColor: `${c.color}22`, color: c.color }}>+</button>
            <button onClick={() => onEdit(task)} title="Edit" className="nodrag rounded-md px-1 text-xs" style={{ color: "var(--text-muted)" }}>✎</button>
            <button onClick={() => onDelete(task)} title="Delete" className="nodrag rounded-md px-1 text-xs" style={{ color: "#f87171" }}>🗑</button>
          </div>
        </div>
        {task.detail && <p className="text-[11px] mt-1.5 leading-relaxed" style={{ color: "var(--text-muted)" }}>{task.detail}</p>}
        <div className="flex flex-wrap items-center gap-1 mt-2">
          <Chip label={c.label} color={c.color} />
          <Chip label={PR[task.priority].label} color={PR[task.priority].color} />
          {task.source_doc && <span className="text-[10px] font-mono" style={{ color: "var(--text-muted)" }}>{task.source_doc}</span>}
        </div>
        {total > 0 && (
          <div className="flex items-center gap-2 mt-2.5">
            <div className="h-1.5 flex-1 rounded-full overflow-hidden" style={{ backgroundColor: "var(--bg-app)" }}>
              <div className="h-full rounded-full" style={{ width: `${pct}%`, backgroundColor: "#10b981" }} />
            </div>
            <span className="text-[10px] font-semibold shrink-0" style={{ color: "var(--text-muted)" }}>{done}/{total}</span>
          </div>
        )}
      </div>
    </div>
  );
}

// ── Task (sub) node ───────────────────────────────────────────────────────────────

function TaskNode({ data }: NodeProps<Node<TaskData>>) {
  const { task, dim, onEdit, onDelete, onStatus } = data;
  const c = CAT[task.category];
  const s = ST[task.status];
  return (
    <div
      className="rounded-xl shadow-md transition-opacity"
      style={{
        width: CHILD_W,
        opacity: dim ? 0.2 : 1,
        backgroundColor: "var(--bg-card)",
        border: "1px solid var(--border)",
        borderLeft: `4px solid ${s.color}`,
      }}
    >
      <Handle type="target" position={Position.Left} style={{ background: c.color, width: 7, height: 7, border: "none" }} />
      <div className="p-3">
        <div className="flex items-start justify-between gap-2">
          <p className="text-[13px] font-semibold leading-snug"
            style={{ color: task.status === "done" ? "var(--text-muted)" : "var(--text-primary)", textDecoration: task.status === "done" ? "line-through" : "none" }}>
            {task.title}
          </p>
          <div className="flex gap-1 shrink-0">
            <button onClick={() => onEdit(task)} title="Edit" className="nodrag rounded-md px-1 text-xs" style={{ color: "var(--text-muted)" }}>✎</button>
            <button onClick={() => onDelete(task)} title="Delete" className="nodrag rounded-md px-1 text-xs" style={{ color: "#f87171" }}>🗑</button>
          </div>
        </div>
        {task.detail && <p className="text-[11px] mt-1 leading-relaxed line-clamp-4" style={{ color: "var(--text-muted)" }}>{task.detail}</p>}
        <div className="flex flex-wrap items-center gap-1.5 mt-2">
          <select
            value={task.status}
            onChange={(e) => onStatus(task, e.target.value as TaskStatus)}
            className="nodrag nowheel rounded-md px-1.5 py-0.5 text-[10px] font-semibold cursor-pointer focus:outline-none"
            style={{ backgroundColor: `${s.color}22`, color: s.color, border: `1px solid ${s.color}44` }}
          >
            {STATUSES.map((o) => <option key={o.value} value={o.value} style={{ color: "#0f172a" }}>{o.label}</option>)}
          </select>
          <Chip label={PR[task.priority].label} color={PR[task.priority].color} />
          <Chip label={c.label} color={c.color} />
          {task.source_doc && <span className="text-[10px] font-mono" style={{ color: "var(--text-muted)" }}>{task.source_doc}</span>}
        </div>
      </div>
    </div>
  );
}

const nodeTypes = { theme: ThemeNode, task: TaskNode };

// ── Editor modal ──────────────────────────────────────────────────────────────

const EMPTY: AdminTaskInput = {
  title: "", detail: "", category: "development", status: "backlog", priority: "medium", source_doc: "", parent_id: "",
};

function TaskModal({
  initial, parents, onClose, onSave,
}: {
  initial: AdminTaskInput & { id?: string };
  parents: AdminTask[];
  onClose: () => void;
  onSave: (body: AdminTaskInput, id?: string) => Promise<void>;
}) {
  const [form, setForm] = useState<AdminTaskInput & { id?: string }>(initial);
  const [saving, setSaving] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const set = <K extends keyof AdminTaskInput>(k: K, v: AdminTaskInput[K]) => setForm((f) => ({ ...f, [k]: v }));
  const inputStyle = { backgroundColor: "var(--bg-app)", color: "var(--text-primary)", border: "1px solid var(--border)" };

  async function submit() {
    if (!form.title.trim()) { setErr("Title is required"); return; }
    setSaving(true); setErr(null);
    try {
      const { id, ...body } = form;
      await onSave({ ...body, parent_id: body.parent_id || undefined }, id);
      onClose();
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to save"); setSaving(false);
    }
  }

  return (
    <div className="fixed inset-0 z-50 flex items-start justify-center overflow-y-auto p-4 sm:p-8" style={{ backgroundColor: "rgba(0,0,0,0.6)" }} onClick={onClose}>
      <div className="w-full max-w-lg rounded-2xl p-5 sm:p-6 my-auto" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }} onClick={(e) => e.stopPropagation()}>
        <h2 className="text-lg font-bold mb-4" style={{ color: "var(--text-primary)" }}>{form.id ? "Edit task" : "New task"}</h2>
        <div className="space-y-3.5">
          <div>
            <label className="block text-xs font-semibold mb-1" style={{ color: "var(--text-muted)" }}>Title</label>
            <input className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none" style={inputStyle} value={form.title} onChange={(e) => set("title", e.target.value)} placeholder="What needs doing?" autoFocus />
          </div>
          <div>
            <label className="block text-xs font-semibold mb-1" style={{ color: "var(--text-muted)" }}>Note / description</label>
            <textarea className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none resize-y" style={inputStyle} rows={3} value={form.detail ?? ""} onChange={(e) => set("detail", e.target.value)} placeholder="Notes, acceptance criteria, dependencies…" />
          </div>
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="block text-xs font-semibold mb-1" style={{ color: "var(--text-muted)" }}>Category</label>
              <select className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none" style={inputStyle} value={form.category} onChange={(e) => set("category", e.target.value as TaskCategory)}>
                {CATEGORIES.map((c) => <option key={c.value} value={c.value}>{c.label}</option>)}
              </select>
            </div>
            <div>
              <label className="block text-xs font-semibold mb-1" style={{ color: "var(--text-muted)" }}>Priority</label>
              <select className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none" style={inputStyle} value={form.priority} onChange={(e) => set("priority", e.target.value as TaskPriority)}>
                {PRIORITIES.map((p) => <option key={p.value} value={p.value}>{p.label}</option>)}
              </select>
            </div>
            <div>
              <label className="block text-xs font-semibold mb-1" style={{ color: "var(--text-muted)" }}>Status</label>
              <select className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none" style={inputStyle} value={form.status} onChange={(e) => set("status", e.target.value as TaskStatus)}>
                {STATUSES.map((s) => <option key={s.value} value={s.value}>{s.label}</option>)}
              </select>
            </div>
            <div>
              <label className="block text-xs font-semibold mb-1" style={{ color: "var(--text-muted)" }}>Due date</label>
              <input type="date" className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none" style={inputStyle} value={form.due_date ? form.due_date.slice(0, 10) : ""} onChange={(e) => set("due_date", e.target.value || null)} />
            </div>
          </div>
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="block text-xs font-semibold mb-1" style={{ color: "var(--text-muted)" }}>Parent theme</label>
              <select className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none" style={inputStyle} value={form.parent_id ?? ""} onChange={(e) => set("parent_id", e.target.value)}>
                <option value="">— Top-level theme —</option>
                {parents.filter((p) => p.id !== form.id).map((p) => <option key={p.id} value={p.id}>{p.title}</option>)}
              </select>
            </div>
            <div>
              <label className="block text-xs font-semibold mb-1" style={{ color: "var(--text-muted)" }}>Source doc</label>
              <input className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none" style={inputStyle} value={form.source_doc ?? ""} onChange={(e) => set("source_doc", e.target.value)} placeholder="e.g. INTEGRATIONS_PLAN — P2" />
            </div>
          </div>
        </div>
        {err && <p className="mt-3 text-sm" style={{ color: "#f87171" }}>{err}</p>}
        <div className="mt-5 flex justify-end gap-2">
          <button onClick={onClose} className="rounded-xl px-4 py-2 text-sm font-medium" style={{ color: "var(--text-muted)", border: "1px solid var(--border)" }}>Cancel</button>
          <button onClick={submit} disabled={saving} className="rounded-xl px-4 py-2 text-sm font-semibold text-white disabled:opacity-60" style={{ backgroundColor: "var(--brand)" }}>
            {saving ? "Saving…" : form.id ? "Save changes" : "Create task"}
          </button>
        </div>
      </div>
    </div>
  );
}

// ── Page ──────────────────────────────────────────────────────────────────────

export default function AdminTasks() {
  const [tasks, setTasks] = useState<AdminTask[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [catFilter, setCatFilter] = useState<string>("all");
  const [statusFilter, setStatusFilter] = useState<string>("all");
  const [search, setSearch] = useState("");
  const [editing, setEditing] = useState<(AdminTaskInput & { id?: string }) | null>(null);

  const [nodes, setNodes, onNodesChange] = useNodesState<Node>([]);
  const [edges, setEdges, onEdgesChange] = useEdgesState<Edge>([]);

  const load = useCallback(() => {
    api.adminListTasks()
      .then((r) => { setTasks(r.tasks); setLoading(false); })
      .catch((e) => { setError(e.message); setLoading(false); });
  }, []);
  useEffect(() => { load(); }, [load]);

  const parents = useMemo(() => tasks.filter((t) => !t.parent_id), [tasks]);

  // Stable action handlers passed into node data.
  const save = useCallback(async (body: AdminTaskInput, id?: string) => {
    if (id) await api.adminUpdateTask(id, body);
    else await api.adminCreateTask(body);
    load();
  }, [load]);

  const remove = useCallback(async (t: AdminTask) => {
    const kids = tasks.filter((x) => x.parent_id === t.id).length;
    if (!confirm(kids ? `Delete "${t.title}" and its ${kids} sub-task(s)?` : `Delete "${t.title}"?`)) return;
    await api.adminDeleteTask(t.id);
    load();
  }, [tasks, load]);

  const quickStatus = useCallback(async (t: AdminTask, status: TaskStatus) => {
    setTasks((prev) => prev.map((x) => (x.id === t.id ? { ...x, status } : x)));
    await api.adminUpdateTask(t.id, {
      title: t.title, detail: t.detail, category: t.category, status, priority: t.priority,
      source_doc: t.source_doc, parent_id: t.parent_id || undefined, due_date: t.due_date ?? null, sort_order: t.sort_order,
    });
  }, []);

  const actions: NodeActions = useMemo(() => ({
    onEdit: (t) => setEditing({ ...t }),
    onAddSub: (p) => setEditing({ ...EMPTY, parent_id: p.id, category: p.category }),
    onDelete: remove,
    onStatus: quickStatus,
  }), [remove, quickStatus]);

  const matches = useCallback((t: AdminTask) => {
    if (catFilter !== "all" && t.category !== catFilter) return false;
    if (statusFilter !== "all" && t.status !== statusFilter) return false;
    if (search && !`${t.title} ${t.detail} ${t.source_doc}`.toLowerCase().includes(search.toLowerCase())) return false;
    return true;
  }, [catFilter, statusFilter, search]);

  const filtering = catFilter !== "all" || statusFilter !== "all" || search !== "";

  // Build the flowchart whenever tasks/filters change.
  useEffect(() => {
    const childrenOf: Record<string, AdminTask[]> = {};
    for (const t of tasks) if (t.parent_id) (childrenOf[t.parent_id] ??= []).push(t);

    const ns: Node[] = [];
    const es: Edge[] = [];
    let yCursor = 0;

    for (const theme of parents) {
      const kids = childrenOf[theme.id] ?? [];
      const blockH = Math.max(kids.length, 1) * ROW_H;
      const themeY = yCursor + blockH / 2 - 60;
      const done = kids.filter((k) => k.status === "done").length;
      const themeDim = filtering && !matches(theme) && !kids.some(matches);

      ns.push({
        id: theme.id,
        type: "theme",
        position: { x: THEME_X, y: themeY },
        data: { task: theme, done, total: kids.length, dim: themeDim, ...actions } as ThemeData,
        draggable: true,
      });

      kids.forEach((k, j) => {
        const dim = filtering && !matches(k);
        ns.push({
          id: k.id,
          type: "task",
          position: { x: CHILD_X, y: yCursor + j * ROW_H },
          data: { task: k, dim, ...actions } as TaskData,
          draggable: true,
        });
        es.push({
          id: `${theme.id}-${k.id}`,
          source: theme.id,
          target: k.id,
          type: "smoothstep",
          animated: k.status === "in_progress",
          style: { stroke: dim ? "var(--border)" : `${CAT[theme.category].color}88`, strokeWidth: 1.5, opacity: dim ? 0.25 : 1 },
        });
      });

      yCursor += blockH + THEME_GAP;
    }

    setNodes(ns);
    setEdges(es);
  }, [tasks, parents, actions, matches, filtering, setNodes, setEdges]);

  const allLeaf = tasks.filter((t) => t.parent_id);
  const doneCount = allLeaf.filter((t) => t.status === "done").length;
  const inProgress = tasks.filter((t) => t.status === "in_progress").length;
  const blocked = tasks.filter((t) => t.status === "blocked").length;

  return (
    <div className="animate-fade-up" style={{ height: "calc(100vh - 132px)" }}>
      <div style={{ width: "100%", height: "100%" }}>
        <ReactFlow
          nodes={nodes}
          edges={edges}
          onNodesChange={onNodesChange}
          onEdgesChange={onEdgesChange}
          nodeTypes={nodeTypes}
          fitView
          minZoom={0.15}
          maxZoom={2}
          proOptions={{ hideAttribution: true }}
          defaultEdgeOptions={{ type: "smoothstep" }}
          style={{ backgroundColor: "var(--bg-app)" }}
        >
          <Background color="var(--border)" gap={28} size={1} />
          <Controls showInteractive={false} style={{ borderRadius: 10, overflow: "hidden" }} />
          <MiniMap
            pannable
            zoomable
            nodeColor={(n) => CAT[(n.data as TaskData).task?.category]?.color ?? "#64748b"}
            style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)", borderRadius: 10 }}
            maskColor="rgba(0,0,0,0.5)"
          />

          {/* Toolbar */}
          <Panel position="top-left">
            <div className="rounded-2xl p-3 shadow-lg" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)", width: 300 }}>
              <div className="flex items-center justify-between gap-2 mb-2.5">
                <div>
                  <h1 className="text-base font-bold" style={{ color: "var(--text-primary)" }}>Task map</h1>
                  <p className="text-[11px]" style={{ color: "var(--text-muted)" }}>
                    {loading ? "Loading…" : `${allLeaf.length} tasks · ${doneCount} done · ${inProgress} active · ${blocked} blocked`}
                  </p>
                </div>
                <button onClick={() => setEditing({ ...EMPTY })} className="rounded-xl px-3 py-2 text-xs font-semibold text-white shrink-0" style={{ backgroundColor: "var(--brand)" }}>+ New</button>
              </div>
              <input className="w-full rounded-lg px-2.5 py-2 text-xs focus:outline-none mb-2" style={{ backgroundColor: "var(--bg-app)", color: "var(--text-primary)", border: "1px solid var(--border)" }} placeholder="Search…" value={search} onChange={(e) => setSearch(e.target.value)} />
              <div className="flex gap-2">
                <select value={catFilter} onChange={(e) => setCatFilter(e.target.value)} className="flex-1 rounded-lg px-2 py-2 text-xs focus:outline-none" style={{ backgroundColor: "var(--bg-app)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>
                  <option value="all">All categories</option>
                  {CATEGORIES.map((c) => <option key={c.value} value={c.value}>{c.label}</option>)}
                </select>
                <select value={statusFilter} onChange={(e) => setStatusFilter(e.target.value)} className="flex-1 rounded-lg px-2 py-2 text-xs focus:outline-none" style={{ backgroundColor: "var(--bg-app)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>
                  <option value="all">All statuses</option>
                  {STATUSES.map((s) => <option key={s.value} value={s.value}>{s.label}</option>)}
                </select>
              </div>
            </div>
          </Panel>

          {/* Legend */}
          <Panel position="top-right">
            <div className="rounded-xl p-2.5 shadow-lg" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
              <p className="text-[10px] font-semibold uppercase tracking-wider mb-1.5" style={{ color: "var(--text-muted)" }}>Status</p>
              <div className="flex flex-col gap-1">
                {STATUSES.map((s) => (
                  <div key={s.value} className="flex items-center gap-1.5">
                    <span className="w-2.5 h-2.5 rounded-sm" style={{ backgroundColor: s.color }} />
                    <span className="text-[11px]" style={{ color: "var(--text-secondary)" }}>{s.label}</span>
                  </div>
                ))}
              </div>
            </div>
          </Panel>
        </ReactFlow>
      </div>

      {error && (
        <div className="absolute bottom-4 left-1/2 -translate-x-1/2 rounded-xl px-4 py-2 text-sm" style={{ backgroundColor: "rgba(248,113,113,0.12)", border: "1px solid rgba(248,113,113,0.3)", color: "#f87171" }}>{error}</div>
      )}

      {editing && <TaskModal initial={editing} parents={parents} onClose={() => setEditing(null)} onSave={save} />}
    </div>
  );
}
