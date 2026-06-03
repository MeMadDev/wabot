"use client";

import type {
  ButtonSpec,
  RowSpec,
  Template,
  TemplateType,
  Trigger,
} from "@/lib/api";

const TYPES: TemplateType[] = ["text", "image", "buttons", "list"];
const TRIGGERS: Trigger[] = ["keyword", "exact", "regex"];

const labelCls = "block text-xs font-medium text-neutral-500 mb-1";
const inputCls =
  "w-full rounded-lg border border-neutral-300 px-3 py-2 text-sm focus:border-[#25D366] focus:outline-none";

function blankTemplate(): Template {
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
        <p className="text-sm text-neutral-500">
          No templates yet. Templates are instant, deterministic replies matched
          before the AI runs — great for greetings, menus, and pricing.
        </p>
      )}

      {templates.map((t, i) => (
        <div
          key={i}
          className="rounded-xl border border-neutral-200 bg-white p-4 shadow-sm"
        >
          <div className="mb-3 flex items-center justify-between">
            <span className="text-sm font-semibold text-neutral-700">
              {t.name || `Template ${i + 1}`}
            </span>
            <button
              type="button"
              onClick={() => remove(i)}
              className="text-xs text-red-500 hover:underline"
            >
              Remove
            </button>
          </div>

          <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
            <div className="col-span-2">
              <label className={labelCls}>Name</label>
              <input
                className={inputCls}
                value={t.name}
                onChange={(e) => update(i, { name: e.target.value })}
                placeholder="greeting"
              />
            </div>
            <div>
              <label className={labelCls}>Trigger</label>
              <select
                className={inputCls}
                value={t.trigger}
                onChange={(e) =>
                  update(i, { trigger: e.target.value as Trigger })
                }
              >
                {TRIGGERS.map((tr) => (
                  <option key={tr} value={tr}>
                    {tr}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label className={labelCls}>Priority</label>
              <input
                type="number"
                className={inputCls}
                value={t.priority ?? 0}
                onChange={(e) =>
                  update(i, { priority: Number(e.target.value) })
                }
              />
            </div>
            <div className="col-span-2">
              <label className={labelCls}>
                Pattern{" "}
                <span className="text-neutral-400">
                  ({t.trigger === "regex" ? "regex" : "word/phrase"})
                </span>
              </label>
              <input
                className={inputCls}
                value={t.pattern}
                onChange={(e) => update(i, { pattern: e.target.value })}
                placeholder={t.trigger === "regex" ? "(?i)order\\s+#\\d+" : "hello"}
              />
            </div>
            <div className="col-span-2">
              <label className={labelCls}>Reply type</label>
              <select
                className={inputCls}
                value={t.type}
                onChange={(e) =>
                  update(i, { type: e.target.value as TemplateType })
                }
              >
                {TYPES.map((ty) => (
                  <option key={ty} value={ty}>
                    {ty}
                  </option>
                ))}
              </select>
            </div>
          </div>

          <div className="mt-3">
            <label className={labelCls}>
              When should the AI use this?{" "}
              <span className="text-neutral-400">(description — recommended)</span>
            </label>
            <input
              className={inputCls}
              value={t.description ?? ""}
              onChange={(e) => update(i, { description: e.target.value })}
              placeholder="e.g. Customer asks for prices or the rate card"
            />
            <p className="mt-1 text-[11px] text-neutral-400">
              The AI picks a template by this description and sends it exactly — great
              for fixed wording/prices. Leave the pattern blank if you rely on this.
            </p>
          </div>

          <div className="mt-3">
            <TypeFields t={t} onPatch={(patch) => update(i, patch)} />
          </div>
        </div>
      ))}

      <button
        type="button"
        onClick={add}
        className="rounded-lg border border-dashed border-neutral-300 px-4 py-2 text-sm text-neutral-600 hover:border-[#25D366] hover:text-[#25D366]"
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
  if (t.type === "text") {
    return (
      <div>
        <label className={labelCls}>Response text</label>
        <textarea
          className={inputCls}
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
          <label className={labelCls}>Image URL (https)</label>
          <input
            className={inputCls}
            value={t.image ?? ""}
            onChange={(e) => onPatch({ image: e.target.value })}
            placeholder="https://example.com/style.jpg"
          />
        </div>
        <div>
          <label className={labelCls}>Caption (optional)</label>
          <input
            className={inputCls}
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
          <label className={labelCls}>Body text (shown above buttons)</label>
          <input
            className={inputCls}
            value={t.body ?? ""}
            onChange={(e) => onPatch({ body: e.target.value })}
            placeholder="What would you like to do?"
          />
        </div>
        <div className="space-y-2">
          {buttons.map((b, bi) => (
            <div key={bi} className="flex gap-2">
              <input
                className={inputCls}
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
                className="px-2 text-red-500"
                onClick={() => setButtons(buttons.filter((_, j) => j !== bi))}
              >
                ✕
              </button>
            </div>
          ))}
          {buttons.length < 3 && (
            <button
              type="button"
              className="text-xs text-[#25D366] hover:underline"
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
      <div className="grid grid-cols-2 gap-3">
        <div>
          <label className={labelCls}>Body text</label>
          <input
            className={inputCls}
            value={t.body ?? ""}
            onChange={(e) => onPatch({ body: e.target.value })}
            placeholder="Pick a service:"
          />
        </div>
        <div>
          <label className={labelCls}>List button label (CTA)</label>
          <input
            className={inputCls}
            value={t.cta ?? ""}
            onChange={(e) => onPatch({ cta: e.target.value })}
            placeholder="View services"
          />
        </div>
      </div>
      <div className="space-y-2">
        {rows.map((r, ri) => (
          <div key={ri} className="grid grid-cols-[1fr_1fr_1fr_auto] gap-2">
            <input
              className={inputCls}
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
              className="px-2 text-red-500"
              onClick={() => setRows(rows.filter((_, j) => j !== ri))}
            >
              ✕
            </button>
          </div>
        ))}
        {rows.length < 10 && (
          <button
            type="button"
            className="text-xs text-[#25D366] hover:underline"
            onClick={() => setRows([...rows, { id: "", title: "", description: "" }])}
          >
            + Add row (max 10)
          </button>
        )}
      </div>
    </div>
  );
}
