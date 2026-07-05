"use client";

import { useEffect, useRef, useState } from "react";
import type { Product, WebsiteConfig, WebsiteRegistry } from "@/lib/api";
import { BRAND } from "@/lib/config";
import { BOUNDARY_COPY, type AssistMessage, type UseAssistant } from "@/components/website/editor/useAssistant";
import { SECTION_BLURBS } from "@/components/website/editor/sectionMeta";

// AssistantPanel — the "Ask SmartSeller" chat-to-edit surface (WEBSITE_V4 S8 §2). It is
// PURELY presentational: all session state + the request loop live in useAssistant
// (called ONCE in the editor page, so this panel can mount in the desktop right-panel
// AND the mobile "Ask" tab while sharing one transcript). Every value/spacing/colour is
// a CRM token. Voice = SmartSeller-as-doer, first-person "I", NEVER "AI" (MANIFESTO §2.1).
//
// The panel never touches the config: an applied edit flows through assistant → onApply
// (the page's history.update) so draft/undo/publish safety is reused. clarify / refuse /
// error / suggest NEVER mutate. See the spec §0 (the one principle).

const SHIMMER_CSS =
  "@keyframes ssAsstShimmer{0%{background-position:-200% 0}100%{background-position:200% 0}}" +
  ".ss-asst-shimmer{background:linear-gradient(90deg,var(--bg-hover) 25%,var(--border) 37%,var(--bg-hover) 63%);background-size:200% 100%;animation:ssAsstShimmer 1.4s ease-in-out infinite}" +
  "@media (prefers-reduced-motion: reduce){.ss-asst-shimmer{animation:none}}";

// Empty-state example prompts (§2 / §7). They scroll horizontally on narrow panels.
const EXAMPLES = [
  "Make the hero about my Diwali offer",
  "Add an FAQ about delivery",
  "Make it feel more premium",
  "Suggest sections for my business",
];

// Scoped quick-actions shown when a section is selected → sent WITH scope so the server
// confines the edit to that one section.
const SCOPED_ACTIONS: { label: string; instruction: string }[] = [
  { label: "Rewrite this", instruction: "Rewrite this section in a fresh way" },
  { label: "Regenerate", instruction: "Regenerate this section with new content" },
  { label: "Make it shorter", instruction: "Make this section shorter and punchier" },
];

export interface AssistantPanelProps {
  assistant: UseAssistant;
  config: WebsiteConfig;
  selected: number | null; // the scope: the currently selected section, or null
  registry: WebsiteRegistry | null;
  products: Product[];
  onClearScope: () => void;
  onUndo: () => void; // the editor's undo (one step) — the result card's "Undo"
  onFineTune: (idx: number) => void; // open the section editor for a changed section
  onSeeIt: (idx: number) => void; // mobile: flip to Preview + scroll+pulse the change
  focusNonce: number; // bump (launcher / Cmd-J) → focus the composer if visible
  onComposerFocusChange: (focused: boolean) => void; // suppress the global ⌘Z while typing
}

export default function AssistantPanel({
  assistant,
  config,
  selected,
  registry,
  products,
  onClearScope,
  onUndo,
  onFineTune,
  onSeeIt,
  focusNonce,
  onComposerFocusChange,
}: AssistantPanelProps) {
  const [draft, setDraft] = useState("");
  const taRef = useRef<HTMLTextAreaElement>(null);
  const endRef = useRef<HTMLDivElement>(null);

  const labelOf = (type: string) => registry?.sections.find((d) => d.type === type)?.label ?? type;
  const scopeLabel = selected != null && config.sections[selected] ? labelOf(config.sections[selected].type) : null;
  const scopeType = selected != null ? config.sections[selected]?.type : null;
  const scopedShowsProducts = scopeType === "services" || scopeType === "gallery";
  const emptyCatalogueHint = scopedShowsProducts && products.length === 0;

  // Auto-grow the composer (1 row → up to ~7 rows).
  useEffect(() => {
    const el = taRef.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = `${Math.min(el.scrollHeight, 168)}px`;
  }, [draft]);

  // Focus the composer when the launcher / Cmd-J fires — but only for the VISIBLE
  // instance (the hidden breakpoint's textarea has no offsetParent).
  useEffect(() => {
    const el = taRef.current;
    if (focusNonce > 0 && el && el.offsetParent !== null) el.focus();
  }, [focusNonce]);

  // Keep the newest turn in view.
  useEffect(() => {
    endRef.current?.scrollIntoView({ block: "nearest" });
  }, [assistant.messages, assistant.thinking]);

  const submit = () => {
    const v = draft.trim();
    if (!v || assistant.thinking) return;
    assistant.send(v);
    setDraft("");
  };
  const onKeyDown = (e: React.KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === "Enter" && !e.shiftKey) { e.preventDefault(); submit(); }
  };

  const empty = assistant.messages.length === 0;

  return (
    <div className="flex h-full min-h-0 flex-col" style={{ backgroundColor: "var(--bg-sidebar)" }}>
      <style>{SHIMMER_CSS}</style>

      {/* ── Header: title + trust line + "What can I change?" ── */}
      <div className="shrink-0 px-4 pb-3 pt-4" style={{ borderBottom: "1px solid var(--border)" }}>
        <div className="flex items-center gap-2">
          <span aria-hidden className="text-base">✨</span>
          <h3 className="text-sm font-bold" style={{ color: "var(--text-primary)" }}>Ask {BRAND}</h3>
        </div>
        <p className="mt-1.5 text-xs leading-relaxed" style={{ color: "var(--text-muted)" }}>
          Tell me what to change — I&apos;ll update your draft. Nothing goes live until you publish.
        </p>
        <details className="mt-2 group">
          <summary className="cursor-pointer list-none text-xs font-medium" style={{ color: "var(--brand)" }}>
            What can I change?
          </summary>
          <div className="mt-2 space-y-1.5 rounded-lg p-3 text-xs leading-relaxed" style={{ backgroundColor: "var(--bg-card)", color: "var(--text-secondary)" }}>
            <p><span style={{ color: "var(--text-primary)" }}>You can ask me to</span> rewrite your words, add / remove / reorder sections, tweak the layout, and change colours &amp; fonts.</p>
            <p style={{ color: "var(--text-muted)" }}>{BOUNDARY_COPY}</p>
          </div>
        </details>
      </div>

      {/* ── Scope chip ── */}
      {scopeLabel && (
        <div className="flex shrink-0 items-center gap-2 px-4 py-2" style={{ borderBottom: "1px solid var(--border)" }}>
          <span className="inline-flex min-w-0 items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-medium" style={{ backgroundColor: "var(--brand-soft)", color: "var(--brand)" }}>
            <span className="shrink-0" style={{ color: "var(--text-muted)" }}>Editing:</span>
            <span className="truncate">{scopeLabel}</span>
            <button onClick={onClearScope} aria-label="Edit the whole page instead" className="ml-0.5 shrink-0 leading-none" style={{ color: "var(--text-muted)" }}>✕</button>
          </span>
        </div>
      )}

      {/* ── Transcript ── */}
      <div className="min-h-0 flex-1 space-y-3 overflow-y-auto px-4 py-3">
        {empty && !assistant.thinking && (
          <div className="rounded-xl p-4 text-center" style={{ border: "1px dashed var(--border)", backgroundColor: "var(--bg-card-alt)" }}>
            <p className="text-sm font-semibold" style={{ color: "var(--text-secondary)" }}>What would you like to change?</p>
            <p className="mt-1 text-xs leading-relaxed" style={{ color: "var(--text-muted)" }}>
              Describe it in your own words — I&apos;ll make the change in your draft, and you can undo it or fine-tune it after.
            </p>
          </div>
        )}

        {assistant.messages.map((m) => (
          <MessageView
            key={m.id}
            m={m}
            labelOf={labelOf}
            onUndo={onUndo}
            assistant={assistant}
            onFineTune={onFineTune}
            onSeeIt={onSeeIt}
          />
        ))}

        {assistant.thinking && (
          <ThinkingCard stillWorking={assistant.stillWorking} onCancel={assistant.cancel} />
        )}
        <div ref={endRef} />
      </div>

      {/* ── Chips (scoped actions + empty-state examples) ── */}
      <div className="shrink-0 px-4 pt-2" style={{ borderTop: "1px solid var(--border)" }}>
        {selected != null && (
          <>
            <div className="flex gap-2 overflow-x-auto pb-2">
              {SCOPED_ACTIONS.map((a) => (
                <Chip key={a.label} onClick={() => assistant.send(a.instruction)} disabled={assistant.thinking}>{a.label}</Chip>
              ))}
            </div>
            {emptyCatalogueHint && (
              <p className="pb-1.5 text-[11px] leading-relaxed" style={{ color: "var(--text-muted)" }}>
                Your catalogue is empty, so this section has nothing to show yet — add products first.
              </p>
            )}
          </>
        )}
        {empty && (
          <div className="flex gap-2 overflow-x-auto pb-2">
            {EXAMPLES.map((ex) => (
              <Chip key={ex} onClick={() => assistant.send(ex)} disabled={assistant.thinking}>{ex}</Chip>
            ))}
          </div>
        )}

        {/* ── Composer ── */}
        <div className="flex items-end gap-2 pb-3 pt-1">
          <div className="min-w-0 flex-1">
            <textarea
              ref={taRef}
              value={draft}
              onChange={(e) => setDraft(e.target.value.slice(0, 500))}
              onKeyDown={onKeyDown}
              onFocus={() => onComposerFocusChange(true)}
              onBlur={() => onComposerFocusChange(false)}
              rows={1}
              maxLength={500}
              placeholder={`Tell ${BRAND} what to change…`}
              aria-label={`Tell ${BRAND} what to change`}
              className="w-full resize-none rounded-xl px-3 py-2.5 outline-none"
              style={{ fontSize: 16, lineHeight: 1.4, minHeight: 44, backgroundColor: "var(--input-bg)", border: "1px solid var(--input-border)", color: "var(--text-primary)" }}
            />
            {draft.length > 400 && (
              <div className="mt-0.5 text-right text-[11px]" style={{ color: draft.length >= 500 ? "#f59e0b" : "var(--text-muted)" }}>{draft.length}/500</div>
            )}
          </div>
          <button
            onClick={submit}
            disabled={!draft.trim() || assistant.thinking}
            aria-label="Send"
            className="grid shrink-0 place-items-center rounded-xl text-white transition-opacity disabled:opacity-40"
            style={{ minWidth: 44, minHeight: 44, backgroundColor: "var(--brand)" }}
          >
            <SendIcon />
          </button>
        </div>
      </div>
    </div>
  );
}

// ── one transcript entry ────────────────────────────────────────────────────────
function MessageView({
  m,
  labelOf,
  onUndo,
  assistant,
  onFineTune,
  onSeeIt,
}: {
  m: AssistMessage;
  labelOf: (t: string) => string;
  onUndo: () => void;
  assistant: UseAssistant;
  onFineTune: (idx: number) => void;
  onSeeIt: (idx: number) => void;
}) {
  if (m.role === "owner") {
    return (
      <div className="flex justify-end">
        <div className="max-w-[85%] rounded-2xl rounded-br-md px-3 py-2 text-sm leading-relaxed" style={{ backgroundColor: "var(--brand-soft)", color: "var(--text-primary)" }}>
          {m.text}
        </div>
      </div>
    );
  }

  if (m.role === "note") {
    return <p className="text-center text-[11px]" style={{ color: "var(--text-muted)" }}>{m.text}</p>;
  }

  // Every SmartSeller reply is a card on --bg-card.
  const Card = ({ children }: { children: React.ReactNode }) => (
    <div className="rounded-2xl rounded-bl-md p-3" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>{children}</div>
  );

  if (m.role === "result") {
    return (
      <Card>
        <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Done — here&apos;s what I changed:</p>
        {m.summary.length > 0 ? (
          <ul className="mt-2 space-y-1">
            {m.summary.map((b, i) => (
              <li key={i} className="flex gap-2 text-sm leading-relaxed" style={{ color: "var(--text-secondary)" }}>
                <span aria-hidden style={{ color: "var(--brand)" }}>•</span>
                <span className="min-w-0">{b}</span>
              </li>
            ))}
          </ul>
        ) : (
          <p className="mt-1 text-sm" style={{ color: "var(--text-secondary)" }}>Your draft is updated.</p>
        )}
        <div className="mt-3 flex flex-wrap items-center gap-x-3 gap-y-1.5">
          <TextAction onClick={onUndo}>Undo</TextAction>
          <TextAction onClick={() => assistant.tryAgain(m.ctx)}>Try again</TextAction>
          {m.changedIdx != null && <TextAction onClick={() => onFineTune(m.changedIdx as number)}>Fine-tune →</TextAction>}
          {m.changedIdx != null && (
            <button onClick={() => onSeeIt(m.changedIdx as number)} className="text-xs font-semibold lg:hidden" style={{ color: "var(--brand)" }}>See it →</button>
          )}
        </div>
      </Card>
    );
  }

  if (m.role === "clarify") {
    return (
      <Card>
        <p className="text-sm leading-relaxed" style={{ color: "var(--text-primary)" }}>{m.question}</p>
        {m.options.length > 0 && (
          <div className="mt-2.5 flex flex-wrap gap-2">
            {m.options.map((o) => (
              <button
                key={o}
                onClick={() => assistant.send(o)}
                disabled={assistant.thinking}
                className="rounded-full px-3 py-1.5 text-xs font-medium transition-colors disabled:opacity-40"
                style={{ border: "1px solid var(--border)", color: "var(--text-secondary)", backgroundColor: "var(--bg-card-alt)" }}
              >
                {o}
              </button>
            ))}
          </div>
        )}
      </Card>
    );
  }

  if (m.role === "refused") {
    return (
      <Card>
        <p className="text-sm leading-relaxed" style={{ color: "var(--text-secondary)" }}>{m.message}</p>
      </Card>
    );
  }

  if (m.role === "suggest") {
    return (
      <Card>
        <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Here are a few sections that could help:</p>
        <div className="mt-2.5 space-y-2">
          {m.suggestions.map((s) => {
            const added = m.added.includes(s.type);
            const blurb = s.reason || SECTION_BLURBS[s.type]?.description || "";
            return (
              <div key={s.type} className="flex items-start gap-2 rounded-lg p-2.5" style={{ backgroundColor: "var(--bg-card-alt)", border: "1px solid var(--border)" }}>
                <div className="min-w-0 flex-1">
                  <p className="text-sm font-medium" style={{ color: "var(--text-primary)" }}>{labelOf(s.type)}</p>
                  {blurb && <p className="mt-0.5 text-xs leading-relaxed" style={{ color: "var(--text-muted)" }}>{blurb}</p>}
                </div>
                <button
                  onClick={() => assistant.addSuggestion(m.id, s.type)}
                  disabled={added}
                  className="shrink-0 rounded-lg px-2.5 py-1.5 text-xs font-semibold transition-opacity"
                  style={added ? { color: "var(--emerald)" } : { color: "#fff", backgroundColor: "var(--brand)" }}
                >
                  {added ? "Added ✓" : "+ Add"}
                </button>
              </div>
            );
          })}
        </div>
      </Card>
    );
  }

  // error
  return (
    <Card>
      <p className="text-sm leading-relaxed" style={{ color: "var(--text-secondary)" }}>{m.message}</p>
      <div className="mt-2.5">
        <button onClick={() => assistant.retry(m.ctx)} disabled={assistant.thinking} className="rounded-lg px-3 py-1.5 text-xs font-semibold text-white transition-opacity disabled:opacity-40" style={{ backgroundColor: "var(--brand)" }}>
          Retry
        </button>
      </div>
    </Card>
  );
}

function ThinkingCard({ stillWorking, onCancel }: { stillWorking: boolean; onCancel: () => void }) {
  return (
    <div className="rounded-2xl rounded-bl-md p-3" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      <div className="flex items-center justify-between gap-2">
        <p className="text-sm" style={{ color: "var(--text-secondary)" }}>{BRAND} is making that change…</p>
        <button onClick={onCancel} className="shrink-0 text-xs font-medium" style={{ color: "var(--text-muted)" }}>Cancel</button>
      </div>
      <div className="mt-2.5 space-y-1.5">
        <div className="ss-asst-shimmer h-2.5 w-3/4 rounded-full" />
        <div className="ss-asst-shimmer h-2.5 w-1/2 rounded-full" />
      </div>
      {stillWorking && <p className="mt-2 text-[11px]" style={{ color: "var(--text-muted)" }}>Still working…</p>}
    </div>
  );
}

function Chip({ children, onClick, disabled }: { children: React.ReactNode; onClick: () => void; disabled?: boolean }) {
  return (
    <button
      onClick={onClick}
      disabled={disabled}
      className="shrink-0 whitespace-nowrap rounded-full px-3 py-1.5 text-xs font-medium transition-colors disabled:opacity-40"
      style={{ border: "1px solid var(--border)", color: "var(--text-secondary)", backgroundColor: "var(--bg-card)" }}
    >
      {children}
    </button>
  );
}

function TextAction({ children, onClick }: { children: React.ReactNode; onClick: () => void }) {
  return (
    <button onClick={onClick} className="text-xs font-semibold transition-opacity hover:opacity-80" style={{ color: "var(--brand)" }}>
      {children}
    </button>
  );
}

function SendIcon() {
  return (
    <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" aria-hidden>
      <path d="M4 12l16-8-6 16-2.5-6.5L4 12z" />
    </svg>
  );
}
