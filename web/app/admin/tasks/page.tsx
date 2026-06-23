"use client";

import { useEffect, useMemo, useState } from "react";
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

// ── Small UI atoms ────────────────────────────────────────────────────────────

function Chip({ label, color }: { label: string; color: string }) {
  return (
    <span
      className="inline-flex items-center rounded-full px-2 py-0.5 text-[11px] font-semibold"
      style={{ backgroundColor: `${color}1f`, color }}
    >
      {label}
    </span>
  );
}

function StatusSelect({ value, onChange }: { value: TaskStatus; onChange: (s: TaskStatus) => void }) {
  const s = ST[value];
  return (
    <select
      value={value}
      onChange={(e) => onChange(e.target.value as TaskStatus)}
      className="rounded-lg px-2 py-1 text-xs font-semibold focus:outline-none cursor-pointer"
      style={{ backgroundColor: `${s.color}1f`, color: s.color, border: `1px solid ${s.color}33` }}
    >
      {STATUSES.map((o) => (
        <option key={o.value} value={o.value} style={{ color: "#0f172a" }}>
          {o.label}
        </option>
      ))}
    </select>
  );
}

// ── Editor modal ──────────────────────────────────────────────────────────────

const EMPTY: AdminTaskInput = {
  title: "",
  detail: "",
  category: "development",
  status: "backlog",
  priority: "medium",
  source_doc: "",
  parent_id: "",
};

function TaskModal({
  initial,
  parents,
  onClose,
  onSave,
}: {
  initial: AdminTaskInput & { id?: string };
  parents: AdminTask[];
  onClose: () => void;
  onSave: (body: AdminTaskInput, id?: string) => Promise<void>;
}) {
  const [form, setForm] = useState<AdminTaskInput & { id?: string }>(initial);
  const [saving, setSaving] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  const set = <K extends keyof AdminTaskInput>(k: K, v: AdminTaskInput[K]) =>
    setForm((f) => ({ ...f, [k]: v }));

  const inputStyle = {
    backgroundColor: "var(--bg-app)",
    color: "var(--text-primary)",
    border: "1px solid var(--border)",
  };

  async function submit() {
    if (!form.title.trim()) {
      setErr("Title is required");
      return;
    }
    setSaving(true);
    setErr(null);
    try {
      const { id, ...body } = form;
      await onSave({ ...body, parent_id: body.parent_id || undefined }, id);
      onClose();
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to save");
      setSaving(false);
    }
  }

  return (
    <div
      className="fixed inset-0 z-50 flex items-start justify-center overflow-y-auto p-4 sm:p-8"
      style={{ backgroundColor: "rgba(0,0,0,0.6)" }}
      onClick={onClose}
    >
      <div
        className="w-full max-w-lg rounded-2xl p-5 sm:p-6 my-auto"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        onClick={(e) => e.stopPropagation()}
      >
        <h2 className="text-lg font-bold mb-4" style={{ color: "var(--text-primary)" }}>
          {form.id ? "Edit task" : "New task"}
        </h2>

        <div className="space-y-3.5">
          <div>
            <label className="block text-xs font-semibold mb-1" style={{ color: "var(--text-muted)" }}>Title</label>
            <input
              className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none"
              style={inputStyle}
              value={form.title}
              onChange={(e) => set("title", e.target.value)}
              placeholder="What needs doing?"
              autoFocus
            />
          </div>

          <div>
            <label className="block text-xs font-semibold mb-1" style={{ color: "var(--text-muted)" }}>Detail</label>
            <textarea
              className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none resize-y"
              style={inputStyle}
              rows={3}
              value={form.detail ?? ""}
              onChange={(e) => set("detail", e.target.value)}
              placeholder="Notes, acceptance criteria, dependencies…"
            />
          </div>

          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="block text-xs font-semibold mb-1" style={{ color: "var(--text-muted)" }}>Category</label>
              <select className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none" style={inputStyle}
                value={form.category} onChange={(e) => set("category", e.target.value as TaskCategory)}>
                {CATEGORIES.map((c) => <option key={c.value} value={c.value}>{c.label}</option>)}
              </select>
            </div>
            <div>
              <label className="block text-xs font-semibold mb-1" style={{ color: "var(--text-muted)" }}>Priority</label>
              <select className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none" style={inputStyle}
                value={form.priority} onChange={(e) => set("priority", e.target.value as TaskPriority)}>
                {PRIORITIES.map((p) => <option key={p.value} value={p.value}>{p.label}</option>)}
              </select>
            </div>
            <div>
              <label className="block text-xs font-semibold mb-1" style={{ color: "var(--text-muted)" }}>Status</label>
              <select className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none" style={inputStyle}
                value={form.status} onChange={(e) => set("status", e.target.value as TaskStatus)}>
                {STATUSES.map((s) => <option key={s.value} value={s.value}>{s.label}</option>)}
              </select>
            </div>
            <div>
              <label className="block text-xs font-semibold mb-1" style={{ color: "var(--text-muted)" }}>Due date</label>
              <input type="date" className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none" style={inputStyle}
                value={form.due_date ? form.due_date.slice(0, 10) : ""}
                onChange={(e) => set("due_date", e.target.value || null)} />
            </div>
          </div>

          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="block text-xs font-semibold mb-1" style={{ color: "var(--text-muted)" }}>Parent theme</label>
              <select className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none" style={inputStyle}
                value={form.parent_id ?? ""} onChange={(e) => set("parent_id", e.target.value)}
                disabled={!!form.id && parents.every((p) => p.id !== form.id) === false && form.parent_id === ""}>
                <option value="">— Top-level theme —</option>
                {parents.filter((p) => p.id !== form.id).map((p) => (
                  <option key={p.id} value={p.id}>{p.title}</option>
                ))}
              </select>
            </div>
            <div>
              <label className="block text-xs font-semibold mb-1" style={{ color: "var(--text-muted)" }}>Source doc</label>
              <input className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none" style={inputStyle}
                value={form.source_doc ?? ""} onChange={(e) => set("source_doc", e.target.value)}
                placeholder="e.g. INTEGRATIONS_PLAN — P2" />
            </div>
          </div>
        </div>

        {err && <p className="mt-3 text-sm" style={{ color: "#f87171" }}>{err}</p>}

        <div className="mt-5 flex justify-end gap-2">
          <button onClick={onClose} className="rounded-xl px-4 py-2 text-sm font-medium"
            style={{ color: "var(--text-muted)", border: "1px solid var(--border)" }}>
            Cancel
          </button>
          <button onClick={submit} disabled={saving}
            className="rounded-xl px-4 py-2 text-sm font-semibold text-white disabled:opacity-60"
            style={{ backgroundColor: "var(--brand)" }}>
            {saving ? "Saving…" : form.id ? "Save changes" : "Create task"}
          </button>
        </div>
      </div>
    </div>
  );
}

// ── Task row (sub-task) ───────────────────────────────────────────────────────

function TaskRow({
  task,
  onStatus,
  onEdit,
  onDelete,
}: {
  task: AdminTask;
  onStatus: (s: TaskStatus) => void;
  onEdit: () => void;
  onDelete: () => void;
}) {
  const [open, setOpen] = useState(false);
  return (
    <div className="rounded-xl px-3.5 py-3" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
      <div className="flex items-start gap-3">
        <StatusSelect value={task.status} onChange={onStatus} />
        <div className="min-w-0 flex-1">
          <button onClick={() => task.detail && setOpen((o) => !o)} className="text-left w-full">
            <p className="text-sm font-medium" style={{ color: task.status === "done" ? "var(--text-muted)" : "var(--text-primary)", textDecoration: task.status === "done" ? "line-through" : "none" }}>
              {task.title}
            </p>
          </button>
          {open && task.detail && (
            <p className="text-xs mt-1.5 whitespace-pre-wrap" style={{ color: "var(--text-muted)" }}>{task.detail}</p>
          )}
          <div className="flex flex-wrap items-center gap-1.5 mt-2">
            <Chip label={PR[task.priority].label} color={PR[task.priority].color} />
            <Chip label={CAT[task.category].label} color={CAT[task.category].color} />
            {task.source_doc && (
              <span className="text-[11px] font-mono" style={{ color: "var(--text-muted)" }}>{task.source_doc}</span>
            )}
            {task.due_date && (
              <span className="text-[11px]" style={{ color: "#fbbf24" }}>
                ⏱ {new Date(task.due_date).toLocaleDateString("en-IN", { day: "numeric", month: "short" })}
              </span>
            )}
          </div>
        </div>
        <div className="flex items-center gap-1 shrink-0">
          <button onClick={onEdit} title="Edit" className="rounded-lg p-1.5 text-xs hover:opacity-80" style={{ color: "var(--text-muted)" }}>✎</button>
          <button onClick={onDelete} title="Delete" className="rounded-lg p-1.5 text-xs hover:opacity-80" style={{ color: "#f87171" }}>🗑</button>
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

  function load() {
    api.adminListTasks()
      .then((r) => { setTasks(r.tasks); setLoading(false); })
      .catch((e) => { setError(e.message); setLoading(false); });
  }
  useEffect(load, []);

  const parents = useMemo(() => tasks.filter((t) => !t.parent_id), [tasks]);
  const childrenOf = useMemo(() => {
    const m: Record<string, AdminTask[]> = {};
    for (const t of tasks) if (t.parent_id) (m[t.parent_id] ??= []).push(t);
    return m;
  }, [tasks]);

  function matches(t: AdminTask) {
    if (catFilter !== "all" && t.category !== catFilter) return false;
    if (statusFilter !== "all" && t.status !== statusFilter) return false;
    if (search && !(`${t.title} ${t.detail} ${t.source_doc}`.toLowerCase().includes(search.toLowerCase()))) return false;
    return true;
  }

  // Overall progress
  const allLeaf = tasks.filter((t) => t.parent_id);
  const doneCount = allLeaf.filter((t) => t.status === "done").length;
  const blockedCount = tasks.filter((t) => t.status === "blocked").length;
  const inProgressCount = tasks.filter((t) => t.status === "in_progress").length;

  async function save(body: AdminTaskInput, id?: string) {
    if (id) await api.adminUpdateTask(id, body);
    else await api.adminCreateTask(body);
    load();
  }
  async function quickStatus(t: AdminTask, status: TaskStatus) {
    setTasks((prev) => prev.map((x) => (x.id === t.id ? { ...x, status } : x))); // optimistic
    await api.adminUpdateTask(t.id, {
      title: t.title, detail: t.detail, category: t.category, status,
      priority: t.priority, source_doc: t.source_doc, parent_id: t.parent_id || undefined,
      due_date: t.due_date ?? null, sort_order: t.sort_order,
    });
  }
  async function remove(t: AdminTask) {
    const kids = childrenOf[t.id]?.length ?? 0;
    if (!confirm(kids ? `Delete "${t.title}" and its ${kids} sub-task(s)?` : `Delete "${t.title}"?`)) return;
    await api.adminDeleteTask(t.id);
    load();
  }

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-6xl mx-auto space-y-6 animate-fade-up">
      {/* Header */}
      <div className="flex items-start justify-between gap-4 flex-wrap">
        <div>
          <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Tasks</h1>
          <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>
            {loading ? "Loading…" : `${allLeaf.length} tasks · ${doneCount} done · ${inProgressCount} in progress · ${blockedCount} blocked`}
          </p>
        </div>
        <button
          onClick={() => setEditing({ ...EMPTY })}
          className="rounded-xl px-4 py-2.5 text-sm font-semibold text-white"
          style={{ backgroundColor: "var(--brand)" }}
        >
          + New task
        </button>
      </div>

      {/* Filters */}
      <div className="flex items-center gap-2 flex-wrap">
        <input
          className="rounded-xl px-3 py-2.5 text-sm flex-1 min-w-[160px] sm:flex-none sm:w-56 focus:outline-none"
          style={{ backgroundColor: "var(--bg-card)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
          placeholder="Search tasks…" value={search} onChange={(e) => setSearch(e.target.value)}
        />
        <select value={catFilter} onChange={(e) => setCatFilter(e.target.value)}
          className="rounded-xl px-3 py-2.5 text-sm focus:outline-none"
          style={{ backgroundColor: "var(--bg-card)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>
          <option value="all">All categories</option>
          {CATEGORIES.map((c) => <option key={c.value} value={c.value}>{c.label}</option>)}
        </select>
        <select value={statusFilter} onChange={(e) => setStatusFilter(e.target.value)}
          className="rounded-xl px-3 py-2.5 text-sm focus:outline-none"
          style={{ backgroundColor: "var(--bg-card)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>
          <option value="all">All statuses</option>
          {STATUSES.map((s) => <option key={s.value} value={s.value}>{s.label}</option>)}
        </select>
      </div>

      {error && (
        <div className="rounded-xl px-4 py-3 text-sm"
          style={{ backgroundColor: "rgba(248,113,113,0.08)", border: "1px solid rgba(248,113,113,0.2)", color: "#f87171" }}>
          {error}
        </div>
      )}

      {/* Themes */}
      {loading ? (
        <p className="text-sm py-8 text-center" style={{ color: "var(--text-muted)" }}>Loading tasks…</p>
      ) : (
        <div className="space-y-4">
          {parents.map((p) => {
            const kids = (childrenOf[p.id] ?? []).filter(matches);
            const allKids = childrenOf[p.id] ?? [];
            const parentVisible = matches(p);
            if (!parentVisible && kids.length === 0) return null;
            const done = allKids.filter((k) => k.status === "done").length;
            const pct = allKids.length ? Math.round((done / allKids.length) * 100) : 0;
            return (
              <div key={p.id} className="rounded-2xl p-4 sm:p-5"
                style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
                {/* Theme header */}
                <div className="flex items-start justify-between gap-3 flex-wrap">
                  <div className="min-w-0">
                    <div className="flex items-center gap-2 flex-wrap">
                      <h2 className="text-base font-bold" style={{ color: "var(--text-primary)" }}>{p.title}</h2>
                      <Chip label={CAT[p.category].label} color={CAT[p.category].color} />
                      <Chip label={PR[p.priority].label} color={PR[p.priority].color} />
                    </div>
                    {p.detail && <p className="text-xs mt-1.5" style={{ color: "var(--text-muted)" }}>{p.detail}</p>}
                    {p.source_doc && <p className="text-[11px] font-mono mt-1" style={{ color: "var(--text-muted)" }}>{p.source_doc}</p>}
                  </div>
                  <div className="flex items-center gap-1 shrink-0">
                    <button onClick={() => setEditing({ ...EMPTY, parent_id: p.id, category: p.category })}
                      className="rounded-lg px-2.5 py-1.5 text-xs font-semibold"
                      style={{ backgroundColor: "rgba(84,72,217,0.10)", color: "var(--brand)" }}>+ Sub-task</button>
                    <button onClick={() => setEditing({ ...p })} className="rounded-lg p-1.5 text-xs" style={{ color: "var(--text-muted)" }}>✎</button>
                    <button onClick={() => remove(p)} className="rounded-lg p-1.5 text-xs" style={{ color: "#f87171" }}>🗑</button>
                  </div>
                </div>

                {/* Progress */}
                {allKids.length > 0 && (
                  <div className="mt-3 flex items-center gap-3">
                    <div className="h-1.5 flex-1 rounded-full overflow-hidden" style={{ backgroundColor: "var(--bg-app)" }}>
                      <div className="h-full rounded-full" style={{ width: `${pct}%`, backgroundColor: "#10b981" }} />
                    </div>
                    <span className="text-xs font-semibold shrink-0" style={{ color: "var(--text-muted)" }}>{done}/{allKids.length}</span>
                  </div>
                )}

                {/* Sub-tasks */}
                <div className="mt-3 space-y-2">
                  {kids.map((c) => (
                    <TaskRow key={c.id} task={c}
                      onStatus={(s) => quickStatus(c, s)}
                      onEdit={() => setEditing({ ...c })}
                      onDelete={() => remove(c)} />
                  ))}
                  {kids.length === 0 && allKids.length > 0 && (
                    <p className="text-xs italic" style={{ color: "var(--text-muted)" }}>No sub-tasks match the filter.</p>
                  )}
                </div>
              </div>
            );
          })}
          {parents.length === 0 && (
            <p className="text-sm py-8 text-center" style={{ color: "var(--text-muted)" }}>
              No tasks yet. Click “New task” to add one.
            </p>
          )}
        </div>
      )}

      {editing && (
        <TaskModal initial={editing} parents={parents} onClose={() => setEditing(null)} onSave={save} />
      )}
    </div>
  );
}
