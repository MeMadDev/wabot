"use client";

import { useEffect, useRef, useState } from "react";
import Modal from "@/components/Modal";
import Alert from "@/components/Alert";
import TemplatePreview from "@/components/broadcasts/TemplatePreview";
import { api, apiErrorText, segmentTitle, type Campaign, type CampaignSendPreview, type MarketingTemplate, type VariableBinding, type ApiError } from "@/lib/api";

// Human-readable description of what each {{n}} resolves to at send time.
function bindingLabel(b: VariableBinding): string {
  switch (b.kind) {
    case "name": return "Contact's name";
    case "phone": return "Contact's phone";
    case "literal": return b.value ? `"${b.value}"` : "(empty)";
    case "attribute": return `Contact field: ${b.value || "?"}`;
    default: return b.value ? `"${b.value}"` : b.kind;
  }
}

// The savings line shown when some of the audience is inside their 24-hour chat
// window (free freeform sends). Callers gate on freeform_eligible && in_window > 0,
// so this always describes a real saving. The rupee clause is dropped below ₹1 so
// we never say "about ₹0" — the in-window count still lands.
function savingsLine(p: CampaignSendPreview): string {
  const showAmount = p.est_savings_paise >= 100;
  const rupees = Math.round(p.est_savings_paise / 100).toLocaleString("en-IN");
  if (p.in_window >= p.count) {
    return showAmount
      ? `All ${p.count} people are in their 24-hour chat window — this broadcast sends free (about ₹${rupees} saved).`
      : `All ${p.count} people are in their 24-hour chat window — this broadcast sends free.`;
  }
  return showAmount
    ? `${p.in_window} of ${p.count} people are in their 24-hour chat window — we'll message them free, saving about ₹${rupees}.`
    : `${p.in_window} of ${p.count} people are in their 24-hour chat window — we'll message them free.`;
}

// The pre-send confirmation for a draft broadcast: a filled preview, what every
// variable will become, and the live opted-in audience count — so an owner sees
// exactly what goes out before it does.
export default function SendReviewModal({ campaign, onClose, onSent }: {
  campaign: Campaign;
  onClose: () => void;
  onSent: () => void;
}) {
  const [template, setTemplate] = useState<MarketingTemplate | null>(null);
  const [loaded, setLoaded] = useState(false); // template fetch has settled
  // One call yields both the audience count and the freeform savings estimate.
  const [preview, setPreview] = useState<CampaignSendPreview | null>(null);
  const count = preview?.count ?? null;
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const panelRef = useRef<HTMLDivElement>(null);

  const tags = campaign.audience?.tags ?? [];
  const seg = segmentTitle(campaign.audience?.segment);
  const bindings = campaign.variables ?? [];

  useEffect(() => {
    let live = true;
    api.listTemplates()
      .then((ts) => {
        if (!live) return;
        const t = ts.find((x) => x.id === campaign.template_id) ?? null;
        setTemplate(t);
        if (!t) setErr("This template no longer exists.");
      })
      .catch((e) => { if (live) setErr((e as Error).message); })
      .finally(() => { if (live) setLoaded(true); });
    api.campaignSendPreview(campaign.id)
      .then((r) => { if (live) setPreview(r); })
      .catch((e: ApiError) => { if (live && e.code === "broadcasts_not_in_mode") setErr(apiErrorText(e)); });
    return () => { live = false; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [campaign.id]);

  // Focus + Tab-trap within the dialog (reuses the ConfirmDiscard pattern).
  useEffect(() => {
    panelRef.current?.querySelector<HTMLElement>("[data-autofocus]")?.focus();
  }, []);
  const onKeyDown = (e: React.KeyboardEvent) => {
    if (e.key !== "Tab") return;
    const nodes = panelRef.current?.querySelectorAll<HTMLElement>("button:not([disabled])");
    if (!nodes || nodes.length === 0) return;
    const first = nodes[0];
    const last = nodes[nodes.length - 1];
    if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus(); }
    else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus(); }
  };

  const emptyAudience = count === 0;
  const canSend = !busy && count != null && count > 0;
  const primaryLabel = busy
    ? "Sending…"
    : count == null
      ? "Send"
      : `Send to ${count} contact${count === 1 ? "" : "s"}`;

  const doSend = async () => {
    setBusy(true); setErr(null); // busy immediately = double-fire guard
    try {
      await api.sendCampaign(campaign.id);
      onSent();
    } catch (e) {
      setErr(apiErrorText(e));
      setBusy(false); // keep the modal open so the owner can retry
    }
  };

  return (
    <Modal
      sheet
      onClose={busy ? undefined : onClose}
      className="flex max-h-[92dvh] w-full flex-col overflow-hidden rounded-t-[24px] sm:max-w-lg sm:rounded-[24px]"
      style={{ backgroundColor: "var(--bg-card)" }}
    >
      <div
        ref={panelRef}
        onKeyDown={onKeyDown}
        role="dialog"
        aria-modal="true"
        aria-labelledby="send-review-title"
        className="flex min-h-0 flex-1 flex-col"
      >
        {/* Header */}
        <div className="px-5 py-4 sm:px-6" style={{ borderBottom: "1px solid var(--border-soft)" }}>
          <h2 id="send-review-title" className="text-base font-bold" style={{ color: "var(--text-primary)" }}>Review &amp; send</h2>
          <p className="mt-0.5 truncate text-sm" style={{ color: "var(--text-muted)" }}>{campaign.name || campaign.template_name}</p>
        </div>

        {/* Body */}
        <div className="min-h-0 flex-1 space-y-4 overflow-y-auto px-5 py-4 sm:p-6">
          {!loaded ? (
            <div className="space-y-3">
              <div className="skeleton-line w-full" style={{ height: 160 }} />
              <p className="text-sm" style={{ color: "var(--text-muted)" }}>Checking your audience…</p>
            </div>
          ) : !template ? (
            <Alert variant="error" size="sm">{err ?? "Couldn't load this template."}</Alert>
          ) : (
            <>
              {/* Filled preview — exactly what the customer receives */}
              <div className="rounded-xl p-5" style={{ backgroundColor: "#0B141A" }}>
                <p className="mb-3 text-[10px] font-semibold uppercase tracking-wider" style={{ color: "rgba(255,255,255,0.4)" }}>Preview</p>
                <TemplatePreview
                  headerFormat={template.header_format ?? ""}
                  headerText={template.header ?? ""}
                  headerMediaURL={template.header_media_url ?? ""}
                  body={template.body}
                  samples={template.variable_samples ?? []}
                  footer={template.footer ?? ""}
                  buttons={template.buttons ?? []}
                />
              </div>

              {/* Variable bindings — what each {{n}} becomes per contact */}
              {bindings.length > 0 && (
                <div className="space-y-1.5 rounded-xl p-3" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
                  <p className="text-xs font-semibold" style={{ color: "var(--text-muted)" }}>Variables</p>
                  {bindings.map((b, i) => (
                    <div key={i} className="flex items-center gap-2 text-sm">
                      <span className="shrink-0 rounded px-1.5 py-0.5 font-mono text-xs" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)" }}>{`{{${i + 1}}}`}</span>
                      <span aria-hidden style={{ color: "var(--text-muted)" }}>→</span>
                      <span className="min-w-0 break-words" style={{ color: "var(--text-secondary)" }}>{bindingLabel(b)}</span>
                    </div>
                  ))}
                </div>
              )}

              {/* Audience */}
              {emptyAudience ? (
                <Alert variant="warning">No opted-in contacts match these tags — nothing will send.</Alert>
              ) : (
                <Alert variant="info">Will reach {count == null ? "…" : count} opted-in contact{count === 1 ? "" : "s"}.</Alert>
              )}
              {/* Freeform savings — only when some of the audience is in their 24-hour window. */}
              {preview && preview.freeform_eligible && preview.in_window > 0 && (
                <Alert variant="success" size="sm">{savingsLine(preview)}</Alert>
              )}
              <p className="text-xs" style={{ color: "var(--text-muted)" }}>
                {seg ? `Smart audience: ${seg}` : tags.length ? `Audience: ${tags.join(", ")}` : "All opted-in contacts"}
              </p>

              {err && <Alert variant="error" size="sm">{err}</Alert>}
            </>
          )}
        </div>

        {/* Footer */}
        <div className="flex flex-col-reverse gap-2 px-5 pt-3 sm:flex-row sm:flex-wrap sm:justify-end sm:px-6" style={{ borderTop: "1px solid var(--border-soft)", paddingBottom: "max(1rem, env(safe-area-inset-bottom))" }}>
          <button
            data-autofocus
            onClick={onClose}
            disabled={busy}
            className="min-h-11 rounded-lg px-4 text-sm font-medium disabled:opacity-50"
            style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
          >
            Cancel
          </button>
          <button
            onClick={doSend}
            disabled={!canSend}
            className="inline-flex min-h-11 items-center gap-2 rounded-lg px-4 text-sm font-semibold text-white disabled:opacity-50"
            style={{ backgroundColor: "var(--brand)" }}
          >
            {busy && (
              <svg className="h-4 w-4 animate-spin" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2} aria-hidden>
                <path strokeLinecap="round" d="M12 3a9 9 0 109 9" />
              </svg>
            )}
            {primaryLabel}
          </button>
        </div>
      </div>
    </Modal>
  );
}
