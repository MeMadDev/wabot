"use client";

import { useEffect, useMemo, useState } from "react";
import Link from "next/link";
import ModalSheet from "@/components/ModalSheet";
import Alert from "@/components/Alert";
import { api, apiErrorText, SEGMENTS, type Campaign, type MarketingTemplate, type SegmentId, type VariableBinding } from "@/lib/api";
import {
  SLOTS,
  TWO_LINKS_REASON,
  bindingReady,
  isDynamicLink,
  nameFallbackSuggestion,
  slotContext,
  slotLabel,
  slotSample,
  slotText,
  templateNeeds,
  withSlotTokens,
  type Slot,
} from "@/lib/campaignVariables";

type PickKind = "name" | "phone" | "attribute" | "literal";
const PICK_LABELS: Record<PickKind, string> = {
  name: "Contact name",
  phone: "Contact phone",
  attribute: "Contact field",
  literal: "Fixed text",
};
type SlotPicks = Record<Slot, (VariableBinding | null)[]>;
const NO_NEEDS: Record<Slot, number> = { header: 0, body: 0, url: 0 };
const noPicks = (need: Record<Slot, number>): SlotPicks => ({
  header: Array(need.header).fill(null),
  body: Array(need.body).fill(null),
  url: Array(Math.min(need.url, 1)).fill(null),
});

export default function NewCampaignModal({ onClose, onCreated }: { onClose: () => void; onCreated: (c: Campaign, review: boolean) => void }) {
  const [templates, setTemplates] = useState<MarketingTemplate[]>([]);
  const [fieldKeys, setFieldKeys] = useState<string[]>([]);
  const [name, setName] = useState("");
  const [templateId, setTemplateId] = useState("");
  const [tags, setTags] = useState("");
  // A smart-audience segment (Brain campaign loop). When set it REPLACES the tag path —
  // preview + create send {segment}, and the tag input is hidden (segment wins server-side).
  const [segment, setSegment] = useState<SegmentId | "">("");
  // One pick per template variable; null = not chosen yet. Nothing is ever pre-chosen.
  const [picks, setPicks] = useState<SlotPicks>(noPicks(NO_NEEDS));
  const [audienceCount, setAudienceCount] = useState<number | null>(null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  useEffect(() => {
    api.listTemplates().then((ts) => setTemplates(ts.filter((t) => t.meta_status === "approved"))).catch(() => {});
    api.listMarketingContacts()
      .then((cs) => setFieldKeys([...new Set(cs.flatMap((c) => Object.keys(c.attributes ?? {})))].sort()))
      .catch(() => {});
  }, []);

  const tagList = useMemo(() => tags.split(",").map((t) => t.trim()).filter(Boolean), [tags]);
  const selected = templates.find((t) => t.id === templateId) || null;
  const need = useMemo(() => (selected ? templateNeeds(selected) : NO_NEEDS), [selected]);
  const twoLinks = need.url > 1;

  const chooseTemplate = (id: string) => {
    setTemplateId(id);
    const t = templates.find((x) => x.id === id);
    setPicks(noPicks(t ? templateNeeds(t) : NO_NEEDS));
  };

  // Refresh the audience count when the segment or tag filter changes (segment wins).
  useEffect(() => {
    let live = true;
    api.previewAudience(tagList, segment || undefined).then((r) => { if (live) setAudienceCount(r.count); }).catch(() => {});
    return () => { live = false; };
  }, [tags, segment]); // eslint-disable-line react-hooks/exhaustive-deps

  const setPick = (slot: Slot, i: number, b: VariableBinding | null) =>
    setPicks((p) => ({ ...p, [slot]: p[slot].map((x, j) => (j === i ? b : x)) }));

  const total = need.header + need.body + need.url;
  const left = SLOTS.reduce((n, s) => n + picks[s].filter((b) => !bindingReady(b)).length, 0);
  // Blanks whose only gap is the fallback (the choice itself is complete).
  const onlyFallback = SLOTS.reduce((n, s) => n + picks[s].filter((b) => !!b && !bindingReady(b) && bindingReady({ ...b, fallback: "x" })).length, 0);
  const ready = !!selected && !twoLinks && left === 0;
  const toChoose = left - onlyFallback;
  const blanks = (n: number) => `${n} ${n === 1 ? "blank" : "blanks"}`;
  const gate = !selected
    ? "Pick a template to continue."
    : twoLinks
      ? "Pick a different template to continue."
      : left === 0
        ? null
        : toChoose === 0
          ? `Add what to use instead for ${blanks(onlyFallback)} to continue.`
          : onlyFallback === 0
            ? `Choose what goes in ${toChoose} more ${toChoose === 1 ? "blank" : "blanks"} to continue.`
            : `Choose what goes in ${blanks(toChoose)} and add what to use instead for ${onlyFallback} to continue.`;

  // A refusal speaks about the form as it was; any edit makes it stale.
  useEffect(() => { setErr(null); }, [name, templateId, tags, segment, picks]);

  const create = async (review: boolean) => {
    if (!ready) return;
    setBusy(true); setErr(null);
    const clean = (bs: (VariableBinding | null)[]) => bs.map((b) => {
      const out: VariableBinding = { kind: b!.kind };
      if (b!.kind === "literal" || b!.kind === "attribute") out.value = (b!.value ?? "").trim();
      if (b!.kind === "name" || b!.kind === "attribute") out.fallback = (b!.fallback ?? "").trim();
      return out;
    });
    try {
      const camp = await api.createCampaign({
        name,
        template_id: templateId,
        ...(segment ? { segment } : { tags: tagList }),
        variables: clean(picks.body),
        ...(need.header ? { header_variables: clean(picks.header) } : {}),
        ...(need.url ? { url_variables: clean(picks.url) } : {}),
      });
      onCreated(camp, review);
    } catch (e) { setErr(apiErrorText(e)); } finally { setBusy(false); }
  };

  const linkButton = selected?.buttons?.find(isDynamicLink);

  return (
    <ModalSheet
      title="New campaign"
      onClose={onClose}
      size="lg"
      bodyClassName="space-y-4 px-5 py-4 sm:p-6"
      footerLayout="plain"
      footer={
        <>
          {err && <div className="mb-3"><Alert variant="error" size="sm" dismissible onDismiss={() => setErr(null)}>{err}</Alert></div>}
          {templates.length > 0 && gate && (
            <p className="mb-2 text-xs sm:text-right" style={{ color: "var(--text-muted)" }} role="status">{gate}</p>
          )}
          <div className="flex flex-col-reverse gap-2 *:w-full sm:flex-row sm:justify-end sm:*:w-auto">
            <button onClick={onClose} className="btn btn-ghost">Cancel</button>
            <button onClick={() => create(false)} disabled={busy || !ready} className="btn btn-secondary">Save draft</button>
            <button onClick={() => create(true)} disabled={busy || !ready} className="btn btn-primary">{busy ? "Saving…" : "Review & send"}</button>
          </div>
        </>
      }
    >
      {templates.length === 0 ? (
        <div className="rounded-xl p-4 text-sm" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)", color: "var(--text-muted)" }}>
          You need an <span className="font-semibold">approved</span> template first. <Link href="/broadcasts/templates" className="underline" style={{ color: "var(--brand)" }}>Go to Templates →</Link>
        </div>
      ) : (
        <>
          <Field label="Campaign name" htmlFor="campaign-name">
            <input id="campaign-name" value={name} onChange={(e) => setName(e.target.value)} placeholder="Diwali blast" style={inputStyle} />
          </Field>
          <Field label="Template (approved)" htmlFor="campaign-template">
            <select id="campaign-template" value={templateId} onChange={(e) => chooseTemplate(e.target.value)} style={inputStyle}>
              <option value="">Select a template…</option>
              {templates.map((t) => <option key={t.id} value={t.id}>{t.name}</option>)}
            </select>
          </Field>

          {selected && (
            <div className="rounded-xl p-3 text-sm whitespace-pre-wrap" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)", color: "var(--text-secondary)" }}>
              {selected.header_format === "text" && selected.header && <span className="mb-1 block font-semibold">{withSlotTokens(selected.header, "header")}</span>}
              {withSlotTokens(selected.body, "body")}
              {linkButton && !twoLinks && (
                <span className="mt-2 block break-all text-xs" style={{ color: "var(--text-muted)" }}>
                  {linkButton.text || "Button"} opens {withSlotTokens(linkButton.url ?? "", "url")}
                </span>
              )}
            </div>
          )}

          {twoLinks && <Alert variant="error" size="sm">{TWO_LINKS_REASON}</Alert>}

          {selected && !twoLinks && total > 0 && (
            <div className="space-y-3">
              <div>
                <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Fill the blanks</p>
                <p className="text-xs" style={{ color: "var(--text-muted)" }}>Choose what each person sees in each blank. You&apos;ll see the message for a real contact before it sends.</p>
              </div>
              {SLOTS.flatMap((slot) => picks[slot].map((b, i) => (
                <BindingRow
                  key={`${slot}${i}`}
                  id={`bind-${slot}-${i}`}
                  label={slotLabel(slot, i, need[slot])}
                  context={slotContext(slotText(selected, slot), slot, i)}
                  sample={slotSample(selected, slot, i)}
                  binding={b}
                  fieldKeys={fieldKeys}
                  nameFallback={nameFallbackSuggestion(selected.language)}
                  onChange={(nb) => setPick(slot, i, nb)}
                />
              )))}
            </div>
          )}

          <Field label="Who should get this?" hint="a smart audience, or choose by tag below" htmlFor="campaign-segment">
            <select id="campaign-segment" value={segment} onChange={(e) => setSegment(e.target.value as SegmentId | "")} style={inputStyle}>
              <option value="">Choose by tag (below)</option>
              <optgroup label="Smart audiences">
                {SEGMENTS.map((s) => <option key={s.id} value={s.id}>{s.title}</option>)}
              </optgroup>
            </select>
            {segment && (
              <p className="mt-1 text-xs" style={{ color: "var(--text-muted)" }}>{SEGMENTS.find((s) => s.id === segment)?.description}</p>
            )}
          </Field>
          {!segment && (
            <Field label="Audience tags (optional)" hint="comma-separated; blank = all opted-in" htmlFor="campaign-tags">
              <input id="campaign-tags" value={tags} onChange={(e) => setTags(e.target.value)} placeholder="vip, repeat" style={inputStyle} />
            </Field>
          )}
          <div className="rounded-xl px-4 py-3 text-sm" style={{ backgroundColor: "var(--success-soft)", border: "1px solid var(--success-border)", color: "var(--text-secondary)" }}>
            This will reach <span className="font-bold" style={{ color: "var(--success)" }}>{audienceCount ?? "…"}</span> opted-in contact{audienceCount === 1 ? "" : "s"}.
          </div>
        </>
      )}
    </ModalSheet>
  );
}

// One template variable: what fills it, plus the value or fallback that choice needs.
function BindingRow({ id, label, context, sample, binding, fieldKeys, nameFallback, onChange }: {
  id: string;
  label: string;
  context: string;
  sample: string;
  binding: VariableBinding | null;
  fieldKeys: string[];
  nameFallback: string;
  onChange: (b: VariableBinding | null) => void;
}) {
  // The fallback's "needed" error waits until the owner has left the box once.
  const [fallbackTouched, setFallbackTouched] = useState(false);
  const kind = (binding?.kind ?? "") as PickKind | "";
  const kinds = (Object.keys(PICK_LABELS) as PickKind[]).filter((k) => k !== "attribute" || fieldKeys.length > 0 || kind === "attribute");
  const pick = (k: PickKind | "") => {
    setFallbackTouched(false);
    if (!k) return onChange(null);
    if (k === "name") return onChange({ kind: "name", fallback: nameFallback });
    if (k === "attribute") return onChange({ kind: "attribute", value: fieldKeys.length === 1 ? fieldKeys[0] : "", fallback: "" });
    if (k === "literal") return onChange({ kind: "literal", value: "" });
    onChange({ kind: "phone" });
  };
  const set = (patch: Partial<VariableBinding>) => binding && onChange({ ...binding, ...patch });
  const fallbackEmpty = !(binding?.fallback ?? "").trim();
  return (
    <div className="rounded-xl p-3" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
      <div className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-0.5">
        <label htmlFor={id} className="text-sm font-medium" style={{ color: "var(--text-primary)" }}>{label}</label>
        {sample && <span className="min-w-0 truncate text-xs" style={{ color: "var(--text-muted)" }}>Example: &ldquo;{sample}&rdquo;</span>}
      </div>
      {context && <p className="mt-0.5 break-words text-xs italic" style={{ color: "var(--text-muted)" }}>{context}</p>}
      <select id={id} value={kind} onChange={(e) => pick(e.target.value as PickKind | "")} style={{ ...inputStyle, marginTop: 8 }}>
        <option value="">Choose what goes here…</option>
        {kinds.map((k) => <option key={k} value={k}>{PICK_LABELS[k]}</option>)}
      </select>
      {binding?.kind === "literal" && (
        <Field sub label="Text everyone gets" htmlFor={`${id}-value`}>
          <input id={`${id}-value`} value={binding.value ?? ""} onChange={(e) => set({ value: e.target.value })} placeholder="e.g. 20%" style={inputStyle} />
        </Field>
      )}
      {binding?.kind === "attribute" && (
        <Field sub label="Which field" htmlFor={`${id}-value`}>
          <select id={`${id}-value`} value={binding.value ?? ""} onChange={(e) => set({ value: e.target.value })} style={inputStyle}>
            <option value="">Choose a field…</option>
            {fieldKeys.map((k) => <option key={k} value={k}>{k}</option>)}
          </select>
        </Field>
      )}
      {(binding?.kind === "name" || binding?.kind === "attribute") && (
        <Field sub label={binding.kind === "name" ? "If a contact has no name, use…" : `If a contact has no ${binding.value?.trim() || "value"}, use…`} htmlFor={`${id}-fallback`}>
          <input
            id={`${id}-fallback`}
            value={binding.fallback ?? ""}
            onChange={(e) => set({ fallback: e.target.value })}
            onBlur={() => setFallbackTouched(true)}
            placeholder="What to write instead"
            aria-invalid={fallbackTouched && fallbackEmpty}
            style={inputStyle}
          />
          {fallbackTouched && fallbackEmpty
            ? <p className="mt-1 text-xs" style={{ color: "var(--danger)" }}>Needed, so contacts without one still get this message.</p>
            : <p className="mt-1 text-xs" style={{ color: "var(--text-muted)" }}>Used for contacts who don&apos;t have this.</p>}
        </Field>
      )}
    </div>
  );
}

const inputStyle: React.CSSProperties = {
  width: "100%", backgroundColor: "var(--bg-hover)", border: "1px solid var(--border)",
  borderRadius: 10, padding: "8px 12px", fontSize: 14, color: "var(--text-primary)", outline: "none",
};

// A labelled form control. `sub` = a smaller follow-up field inside a blank's row.
function Field({ label, hint, htmlFor, sub, children }: { label: string; hint?: string; htmlFor?: string; sub?: boolean; children: React.ReactNode }) {
  return (
    <div className={sub ? "mt-2" : undefined}>
      <label htmlFor={htmlFor} className="mb-1 flex items-center gap-2 text-xs font-medium" style={{ color: "var(--text-muted)" }}>
        {label}{hint && <span className="font-normal opacity-70">· {hint}</span>}
      </label>
      {children}
    </div>
  );
}
