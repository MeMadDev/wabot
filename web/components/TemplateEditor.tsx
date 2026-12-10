"use client";

import { useVertical } from "@/components/VerticalProvider";
import type {
  ButtonSpec,
  RowSpec,
  Template,
  TemplateType,
  Trigger,
} from "@/lib/api";

const TYPES: TemplateType[] = ["text", "image", "buttons", "list"];
const TRIGGERS: Trigger[] = ["keyword", "exact", "regex"];

// Pet mode shows plain words for the same values (the stored values never change).
const PLAIN_TRIGGER: Record<Trigger, string> = {
  keyword: "Message contains these words",
  exact: "Message is exactly",
  regex: "Advanced pattern",
};
const PLAIN_TYPE: Record<TemplateType, string> = {
  text: "Text",
  image: "Photo",
  buttons: "Text with up to 3 buttons",
  list: "Menu list",
};

const labelCls = "block text-xs font-semibold uppercase tracking-wider mb-1.5";
const labelStyle = { color: "var(--text-muted)" };

const inputCls = "w-full rounded-lg px-3 py-2 text-sm focus:outline-none transition-all";
const inputStyle = {
  backgroundColor: "var(--input-bg, var(--bg-app))",
  color: "var(--text-primary)",
  border: "1px solid var(--input-border, var(--border))",
};

export function blankTemplate(): Template {
  return {
    name: "",
    trigger: "keyword",
    pattern: "",
    priority: 0,
    type: "text",
    response: "",
  };
}

export default function TemplateEditor({
  templates,
  onChange,
}: {
  templates: Template[];
  onChange: (next: Template[]) => void;
}) {
  const plain = useVertical().isPet;
  const update = (i: number, patch: Partial<Template>) => {
    const next = templates.slice();
    next[i] = { ...next[i], ...patch };
    onChange(next);
  };
  const remove = (i: number) => onChange(templates.filter((_, j) => j !== i));
  const add = () => onChange([...templates, blankTemplate()]);

  return (
    <div className="space-y-4">
      {templates.length === 0 && (
        <p className="text-sm" style={{ color: "var(--text-muted)" }}>
          No templates yet. Templates are instant, deterministic replies matched
          before the AI runs — great for greetings, menus, and pricing.
        </p>
      )}

      {templates.map((t, i) => (
        <div
          key={i}
          className="rounded-xl p-4 space-y-3"
          style={{ backgroundColor: "var(--bg-card-alt)", border: "1px solid var(--border)" }}
        >
          <div className="flex items-center justify-between">
            <span className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>
              {t.name || `Template ${i + 1}`}
            </span>
            <button
              type="button"
              onClick={() => remove(i)}
              className="text-xs font-medium px-2.5 py-1 rounded-lg transition-all"
              style={{ color: "#f87171", backgroundColor: "rgba(248,113,113,0.08)", border: "1px solid rgba(248,113,113,0.15)" }}
            >
              Remove
            </button>
          </div>

          <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
            <div className="col-span-2">
              <label className={labelCls} style={labelStyle}>Name</label>
              <input
                className={inputCls}
                style={inputStyle}
                value={t.name}
                onChange={(e) => update(i, { name: e.target.value })}
                placeholder="greeting"
              />
            </div>
            <div>
              <label className={labelCls} style={labelStyle}>{plain ? "Send it when" : "Trigger"}</label>
              <select
                className={inputCls}
                style={inputStyle}
                value={t.trigger}
                onChange={(e) => update(i, { trigger: e.target.value as Trigger })}
              >
                {TRIGGERS.map((tr) => (
                  <option key={tr} value={tr}>{plain ? PLAIN_TRIGGER[tr] : tr}</option>
                ))}
              </select>
            </div>
            <div>
              <label className={labelCls} style={labelStyle}>Priority</label>
              <input
                type="number"
                className={inputCls}
                style={inputStyle}
                value={t.priority ?? 0}
                onChange={(e) => update(i, { priority: Number(e.target.value) })}
              />
            </div>
            <div className="col-span-2">
              <label className={labelCls} style={labelStyle}>
                Pattern{" "}
                <span style={{ color: "var(--text-muted)", fontWeight: 400 }}>
                  ({t.trigger === "regex" ? (plain ? "advanced" : "regex") : "word/phrase"})
                </span>
              </label>
              <input
                className={inputCls}
                style={inputStyle}
                value={t.pattern}
                onChange={(e) => update(i, { pattern: e.target.value })}
                placeholder={t.trigger === "regex" ? "(?i)order\\s+#\\d+" : "hello"}
              />
            </div>
            <div className="col-span-2">
              <label className={labelCls} style={labelStyle}>{plain ? "Reply as" : "Reply type"}</label>
              <select
                className={inputCls}
                style={inputStyle}
                value={t.type}
                onChange={(e) => update(i, { type: e.target.value as TemplateType })}
              >
                {TYPES.map((ty) => (
                  <option key={ty} value={ty}>{plain ? PLAIN_TYPE[ty] : ty}</option>
                ))}
              </select>
            </div>
          </div>

          {/* AI description */}
          <div>
            <label className={labelCls} style={labelStyle}>
              When should the AI use this?{" "}
              <span style={{ color: "var(--text-muted)", fontWeight: 400 }}>(description — recommended)</span>
            </label>
            <input
              className={inputCls}
              style={inputStyle}
              value={t.description ?? ""}
              onChange={(e) => update(i, { description: e.target.value })}
              placeholder="e.g. Customer asks for prices or the rate card"
            />
            <p className="mt-1 text-[11px]" style={{ color: "var(--text-muted)" }}>
              The AI picks a template by this description and sends it exactly — great
              for fixed wording/prices. Leave the pattern blank if you rely on this.
            </p>
          </div>

          <TypeFields t={t} onPatch={(patch) => update(i, patch)} />
        </div>
      ))}

      <button
        type="button"
        onClick={add}
        className="rounded-xl px-4 py-2.5 text-sm font-medium transition-all border-dashed hover:opacity-80"
        style={{
          border: "1px dashed var(--border)",
          color: "var(--brand)",
          backgroundColor: "var(--brand-soft)",
        }}
      >
        + Add template
      </button>
    </div>
  );
}

function TypeFields({
  t,
  onPatch,
}: {
  t: Template;
  onPatch: (patch: Partial<Template>) => void;
}) {
  const labelCls2 = "block text-xs font-semibold uppercase tracking-wider mb-1.5";

  if (t.type === "text") {
    return (
      <div>
        <label className={labelCls2} style={labelStyle}>Response text</label>
        <textarea
          className={inputCls}
          style={inputStyle}
          rows={2}
          value={t.response ?? ""}
          onChange={(e) => onPatch({ response: e.target.value })}
          placeholder="Hi there! 👋 How can I help?"
        />
      </div>
    );
  }

  if (t.type === "image") {
    return (
      <div className="space-y-3">
        <div>
          <label className={labelCls2} style={labelStyle}>Image URL (https)</label>
          <input
            className={inputCls}
            style={inputStyle}
            value={t.image ?? ""}
            onChange={(e) => onPatch({ image: e.target.value })}
            placeholder="https://example.com/style.jpg"
          />
        </div>
        <div>
          <label className={labelCls2} style={labelStyle}>Caption (optional)</label>
          <input
            className={inputCls}
            style={inputStyle}
            value={t.caption ?? ""}
            onChange={(e) => onPatch({ caption: e.target.value })}
          />
        </div>
      </div>
    );
  }

  if (t.type === "buttons") {
    const buttons = t.buttons ?? [];
    const setButtons = (b: ButtonSpec[]) => onPatch({ buttons: b });
    return (
      <div className="space-y-3">
        <div>
          <label className={labelCls2} style={labelStyle}>Body text (shown above buttons)</label>
          <input
            className={inputCls}
            style={inputStyle}
            value={t.body ?? ""}
            onChange={(e) => onPatch({ body: e.target.value })}
            placeholder="What would you like to do?"
          />
        </div>
        <div className="space-y-2">
          {buttons.map((b, bi) => (
            // Mobile: wrap so each w-full input gets its own line; desktop (sm+) single row as before.
            <div key={bi} className="flex flex-wrap gap-2 sm:flex-nowrap">
              <input
                className={inputCls}
                style={inputStyle}
                value={b.id}
                onChange={(e) => {
                  const next = buttons.slice();
                  next[bi] = { ...b, id: e.target.value };
                  setButtons(next);
                }}
                placeholder="id (e.g. act_book)"
              />
              <input
                className={inputCls}
                style={inputStyle}
                value={b.title}
                onChange={(e) => {
                  const next = buttons.slice();
                  next[bi] = { ...b, title: e.target.value };
                  setButtons(next);
                }}
                placeholder="Title (≤20 chars)"
              />
              <button
                type="button"
                className="px-2 py-2 text-sm transition-colors sm:py-0"
                style={{ color: "#f87171" }}
                onClick={() => setButtons(buttons.filter((_, j) => j !== bi))}
              >
                ✕
              </button>
            </div>
          ))}
          {buttons.length < 3 && (
            <button
              type="button"
              className="text-xs font-medium transition-colors"
              style={{ color: "var(--brand)" }}
              onClick={() => setButtons([...buttons, { id: "", title: "" }])}
            >
              + Add button (max 3)
            </button>
          )}
        </div>
      </div>
    );
  }

  // list
  const section = t.sections?.[0] ?? { title: "", rows: [] };
  const rows = section.rows ?? [];
  const setRows = (r: RowSpec[]) =>
    onPatch({ sections: [{ title: section.title, rows: r }] });
  return (
    <div className="space-y-3">
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <div>
          <label className={labelCls2} style={labelStyle}>Body text</label>
          <input
            className={inputCls}
            style={inputStyle}
            value={t.body ?? ""}
            onChange={(e) => onPatch({ body: e.target.value })}
            placeholder="Pick a service:"
          />
        </div>
        <div>
          <label className={labelCls2} style={labelStyle}>List button label (CTA)</label>
          <input
            className={inputCls}
            style={inputStyle}
            value={t.cta ?? ""}
            onChange={(e) => onPatch({ cta: e.target.value })}
            placeholder="View services"
          />
        </div>
      </div>
      <div className="space-y-2">
        {rows.map((r, ri) => (
          // Mobile: stack the three text inputs (side-by-side they'd be ~100px each at 375px).
          <div key={ri} className="grid grid-cols-1 gap-2 sm:grid-cols-[1fr_1fr_1fr_auto]">
            <input
              className={inputCls}
              style={inputStyle}
              value={r.id}
              onChange={(e) => {
                const next = rows.slice();
                next[ri] = { ...r, id: e.target.value };
                setRows(next);
              }}
              placeholder="id"
            />
            <input
              className={inputCls}
              style={inputStyle}
              value={r.title}
              onChange={(e) => {
                const next = rows.slice();
                next[ri] = { ...r, title: e.target.value };
                setRows(next);
              }}
              placeholder="Title (≤24)"
            />
            <input
              className={inputCls}
              style={inputStyle}
              value={r.description ?? ""}
              onChange={(e) => {
                const next = rows.slice();
                next[ri] = { ...r, description: e.target.value };
                setRows(next);
              }}
              placeholder="Description (≤72)"
            />
            <button
              type="button"
              className="justify-self-end px-2 py-2 text-sm sm:justify-self-auto sm:py-0"
              style={{ color: "#f87171" }}
              onClick={() => setRows(rows.filter((_, j) => j !== ri))}
            >
              ✕
            </button>
          </div>
        ))}
        {rows.length < 10 && (
          <button
            type="button"
            className="text-xs font-medium transition-colors"
            style={{ color: "var(--brand)" }}
            onClick={() => setRows([...rows, { id: "", title: "", description: "" }])}
          >
            + Add row (max 10)
          </button>
        )}
      </div>
    </div>
  );
}
