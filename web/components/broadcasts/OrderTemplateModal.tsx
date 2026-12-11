"use client";

import { useState } from "react";
import Modal from "@/components/Modal";
import Alert from "@/components/Alert";
import TemplatePreview from "@/components/broadcasts/TemplatePreview";
import TokenTextarea from "@/components/broadcasts/TokenTextarea";
import { BODY_MAX, TEMPLATE_TOKENS, resolveTokens } from "@/components/broadcasts/orderTokens";
import { api, type Automation, type LifecycleDraft, type MarketingTemplate } from "@/lib/api";

const NAME_RE = /^[a-z0-9_]+$/;
const NAME_MAX = 60;

// friendlyError maps a create→submit failure to owner-facing copy. The no-WABA and
// duplicate-name messages come back already human-readable from the server; a 502 is an
// upstream Meta failure we soften to a retry nudge.
function friendlyError(e: Error & { status?: number }): string {
  const msg = e.message || "";
  if (/connect your whatsapp business account/i.test(msg)) return msg;
  if (/already exists/i.test(msg)) return msg;
  if (e.status === 502 || e.status === 503) return "Couldn't submit for approval — please try again in a moment.";
  return msg || "Something went wrong. Please try again.";
}

// OrderTemplateModal — pick a curated draft (or reuse the current message), edit it with
// the closed order-token set, and submit it to Meta for approval. The owner works only in
// {token} copy and a WhatsApp preview; the {{1}} Meta form is never shown.
export default function OrderTemplateModal({
  stageLabel,
  event,
  drafts,
  freeformBody,
  initialBody,
  initialName,
  connectHref,
  onClose,
  onCreated,
}: {
  stageLabel: string;
  event: string;
  drafts: LifecycleDraft[];
  freeformBody: string;
  initialBody?: string;
  initialName?: string;
  connectHref: string;
  onClose: () => void;
  onCreated: (r: { automation: Automation; template: MarketingTemplate }) => void;
}) {
  // Open straight at the editor when a body was handed in (Replace / Edit & resubmit).
  const [step, setStep] = useState<1 | 2>(initialBody != null ? 2 : 1);
  const [name, setName] = useState(initialName ?? "");
  const [body, setBody] = useState(initialBody ?? "");
  // Which Step-1 card is chosen: a draft's name, "__current__", or null (nothing yet).
  const [picked, setPicked] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<(Error & { status?: number }) | null>(null);

  const pick = (d: LifecycleDraft | null) => {
    if (d) {
      setBody(d.body);
      setName(d.name);
      setPicked(d.name);
    } else {
      setBody(freeformBody);
      setName(`${event}_custom`);
      setPicked("__current__");
    }
  };

  const nameValid = name.length > 0 && name.length <= NAME_MAX && NAME_RE.test(name);
  const bodyValid = body.trim().length > 0 && body.length <= BODY_MAX;
  const canContinue = body.trim().length > 0;

  const submit = async () => {
    setBusy(true);
    setErr(null);
    try {
      const res = await api.createAutomationTemplate(event, {
        name: name.trim(),
        body,
        draft_id: picked && picked !== "__current__" ? picked : undefined,
      });
      onCreated(res);
    } catch (e) {
      setErr(e as Error & { status?: number });
    } finally {
      setBusy(false);
    }
  };

  const needsConnect = err ? /connect your whatsapp business account/i.test(err.message) : false;

  return (
    <Modal
      sheet
      label={step === 1 ? "Choose a message" : "Edit & submit"}
      onClose={onClose}
      className="flex max-h-[92dvh] w-full flex-col overflow-hidden rounded-t-[24px] sm:max-w-4xl sm:rounded-[24px]"
      style={{ backgroundColor: "var(--bg-card)" }}
    >
      {/* Header */}
      <div className="flex items-center justify-between gap-3 py-3 pl-5 pr-3 sm:pl-6" style={{ borderBottom: "1px solid var(--border-soft)" }}>
        <div className="min-w-0">
          <p className="text-[11px] font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>
            {stageLabel} · Out-of-window template
          </p>
          <h2 className="text-base font-bold" style={{ color: "var(--text-primary)" }}>
            {step === 1 ? "Choose a message" : "Edit & submit"}
          </h2>
        </div>
        <button
          onClick={onClose}
          className="grid h-11 w-11 shrink-0 place-items-center rounded-full text-lg leading-none transition-colors hover:bg-(--bg-hover)"
          style={{ color: "var(--text-secondary)" }}
          aria-label="Close"
        >
          ✕
        </button>
      </div>

      {/* Step 1 — pick a draft */}
      {step === 1 && (
        <div className="flex-1 overflow-y-auto p-5 sm:p-6">
          <p className="mb-4 text-sm" style={{ color: "var(--text-muted)" }}>
            Pick a ready-made message to send when it&apos;s been more than 24 hours since the customer last wrote.
            You can edit it in the next step.
          </p>
          <div
            role="radiogroup"
            aria-label="Message options"
            className="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3"
          >
            {drafts.map((d) => (
              <DraftCard
                key={d.name}
                pill={d.label}
                description={d.description}
                previewBody={resolveTokens(d.body)}
                selected={picked === d.name}
                onSelect={() => pick(d)}
              />
            ))}
            <DraftCard
              pill="Your current message"
              description="Reuse the copy you already send inside the 24-hour window."
              previewBody={freeformBody.trim() ? resolveTokens(freeformBody) : ""}
              emptyHint="You haven't written a message for this stage yet."
              selected={picked === "__current__"}
              onSelect={() => pick(null)}
            />
          </div>
        </div>
      )}

      {/* Step 2 — edit & submit */}
      {step === 2 && (
        <div className="flex-1 overflow-y-auto p-5 sm:p-6">
          {err &&
            (needsConnect ? (
              <Alert variant="warning" size="sm" action={{ label: "Connect WhatsApp →", href: connectHref }} className="mb-4">
                {err.message}
              </Alert>
            ) : (
              <Alert variant="error" size="sm" dismissible onDismiss={() => setErr(null)} className="mb-4">
                {friendlyError(err)}
              </Alert>
            ))}

          <div className="grid grid-cols-1 gap-5 lg:grid-cols-[1fr_260px]">
            {/* Left: form */}
            <div className="space-y-4">
              <div className="space-y-1.5">
                <label htmlFor="tpl-name" className="text-xs font-medium" style={{ color: "var(--text-muted)" }}>
                  Template name
                </label>
                <input
                  id="tpl-name"
                  value={name}
                  onChange={(e) => setName(e.target.value.toLowerCase())}
                  placeholder="order_confirmed_thanks"
                  maxLength={NAME_MAX}
                  className="w-full rounded-xl px-3 py-2 text-sm outline-none"
                  style={{
                    backgroundColor: "var(--bg-hover)",
                    border: `1px solid ${name && !nameValid ? "var(--danger)" : "var(--border)"}`,
                    color: "var(--text-primary)",
                  }}
                />
                <p className="text-[11px]" style={{ color: name && !nameValid ? "var(--danger)" : "var(--text-muted)" }}>
                  {name && !nameValid
                    ? "Use lowercase letters, numbers and underscores only."
                    : "Internal name — customers never see it."}
                </p>
              </div>

              <TokenTextarea
                id="tpl-body"
                label="Message"
                value={body}
                onChange={setBody}
                tokens={TEMPLATE_TOKENS}
                placeholder="Hi {customer_name}, your order {order_number} is confirmed…"
              />
              <p className="text-[11px] leading-relaxed" style={{ color: "var(--text-muted)" }}>
                Add details with <span className="font-semibold">+ Insert</span> — we fill each one in from the real order when it sends.
              </p>
            </div>

            {/* Right: live preview (stacks below the form under lg — never hidden) */}
            <div className="rounded-xl p-4" style={{ backgroundColor: "#0B141A" }}>
              <p className="mb-3 text-[10px] font-semibold uppercase tracking-wider" style={{ color: "rgba(255,255,255,0.4)" }}>
                Preview
              </p>
              <TemplatePreview
                headerFormat=""
                headerText=""
                headerMediaURL=""
                body={resolveTokens(body)}
                samples={[]}
                footer=""
                buttons={[]}
              />
            </div>
          </div>
        </div>
      )}

      {/* Footer */}
      <div className="flex items-center justify-between gap-2 px-5 pt-3 sm:px-6" style={{ borderTop: "1px solid var(--border-soft)", paddingBottom: "max(1rem, env(safe-area-inset-bottom))" }}>
        {step === 1 ? (
          <>
            <button
              onClick={onClose}
              className="min-h-11 rounded-lg px-4 text-sm font-medium"
              style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
            >
              Cancel
            </button>
            <button
              onClick={() => setStep(2)}
              disabled={!canContinue}
              className="min-h-11 rounded-lg px-4 text-sm font-semibold text-white disabled:opacity-50"
              style={{ backgroundColor: "var(--brand)" }}
            >
              Continue
            </button>
          </>
        ) : (
          <>
            <button
              onClick={() => setStep(1)}
              className="min-h-11 rounded-lg px-4 text-sm font-medium"
              style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
            >
              Back
            </button>
            <button
              onClick={submit}
              disabled={busy || !nameValid || !bodyValid}
              className="min-h-11 rounded-lg px-4 text-sm font-semibold text-white disabled:opacity-50"
              style={{ backgroundColor: "var(--brand)" }}
            >
              {busy ? "Submitting…" : "Submit for approval"}
            </button>
          </>
        )}
      </div>
    </Modal>
  );
}

// DraftCard — a keyboard-selectable option card: a label pill, a one-line "when to use
// this", and a WhatsApp-bubble preview of the (token-resolved) copy. Selected shows a ✓.
function DraftCard({
  pill,
  description,
  previewBody,
  emptyHint,
  selected,
  onSelect,
}: {
  pill: string;
  description: string;
  previewBody: string;
  emptyHint?: string;
  selected: boolean;
  onSelect: () => void;
}) {
  return (
    <button
      type="button"
      role="radio"
      aria-checked={selected}
      onClick={onSelect}
      className="flex flex-col gap-2 rounded-xl p-3 text-left transition-colors focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2"
      style={{
        backgroundColor: selected ? "var(--brand-soft)" : "var(--bg-app)",
        border: `1px solid ${selected ? "var(--brand)" : "var(--border)"}`,
        outlineColor: "var(--brand)",
      }}
    >
      <div className="flex items-center justify-between gap-2">
        <span
          className="inline-flex items-center rounded-full px-2 py-0.5 text-[11px] font-semibold"
          style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)" }}
        >
          {pill}
        </span>
        <span
          className="grid h-5 w-5 shrink-0 place-items-center rounded-full text-[11px] text-white"
          style={{
            backgroundColor: selected ? "var(--brand)" : "transparent",
            border: selected ? "none" : "1px solid var(--border)",
          }}
          aria-hidden
        >
          {selected ? "✓" : ""}
        </span>
      </div>
      <p className="text-xs leading-relaxed" style={{ color: "var(--text-muted)" }}>{description}</p>
      <div className="rounded-lg p-2" style={{ backgroundColor: "#0B141A" }}>
        {previewBody ? (
          <TemplatePreview headerFormat="" headerText="" headerMediaURL="" body={previewBody} samples={[]} footer="" buttons={[]} />
        ) : (
          <p className="px-1 py-3 text-center text-[11px]" style={{ color: "rgba(255,255,255,0.45)" }}>
            {emptyHint ?? "No preview yet."}
          </p>
        )}
      </div>
    </button>
  );
}
