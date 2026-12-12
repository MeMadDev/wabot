"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import Modal from "@/components/Modal";
import Alert from "@/components/Alert";
import TemplatePreview from "@/components/broadcasts/TemplatePreview";
import { api, apiErrorText, segmentTitle, type ApiError, type Campaign, type CampaignSendExample, type CampaignSendPreview, type MarketingTemplate } from "@/lib/api";
import { SLOTS, describeBinding, slotLabel, templateNeeds, type SlotBindings } from "@/lib/campaignVariables";
import { formatPhone } from "@/lib/customerDisplay";

const SKIP_NOTE = "This contact won't get the message.";

// The link as a person reads it (a Hindi value, not %E0%A4…); the send uses the encoded one.
function readableLink(link: string): string {
  try { return decodeURI(link); } catch { return link; }
}


function exampleTitle(ex: CampaignSendExample): string {
  const who = ex.contact_name.trim() || formatPhone(ex.phone);
  if (ex.kind === "skipped") return `Example of a contact who'll be skipped (${who})`;
  if (ex.kind === "no_name") return `Example for a contact without a name (${formatPhone(ex.phone)})`;
  return `Example for ${who}`;
}

// One recipient's message as the server will build it (never the approval samples).
function MessageExample({ template, example }: { template: MarketingTemplate; example: CampaignSendExample }) {
  return (
    <div className="space-y-2">
      <p className="text-xs font-semibold" style={{ color: "var(--text-muted)" }}>{exampleTitle(example)}</p>
      {example.skipped ? (
        <Alert variant="warning" size="sm">
          {SKIP_NOTE}
          {example.skip_reason && <span className="mt-0.5 block opacity-80">{example.skip_reason}</span>}
        </Alert>
      ) : (
        <div className="rounded-xl p-4 sm:p-5" style={{ backgroundColor: "#0B141A" }}>
          <TemplatePreview
            headerFormat={template.header_format ?? ""}
            headerText={example.header ?? ""}
            headerMediaURL={template.header_media_url ?? ""}
            body={example.body}
            samples={[]}
            footer={template.footer ?? ""}
            buttons={template.buttons ?? []}
          />
          {example.link != null && (
            <p className="mx-auto mt-2 max-w-[260px] break-all text-[11px]" style={{ color: "rgba(255,255,255,0.6)" }}>
              Link opens {readableLink(example.link)}
            </p>
          )}
        </div>
      )}
    </div>
  );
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

// The pre-send confirmation for a draft broadcast: the message as real recipients will
// get it (resolved by the server with the send's own rules), what every variable
// becomes, and the live opted-in audience count.
export default function SendReviewModal({ campaign, onClose, onSent }: {
  campaign: Campaign;
  onClose: () => void;
  onSent: () => void;
}) {
  const [template, setTemplate] = useState<MarketingTemplate | null>(null);
  const [loaded, setLoaded] = useState(false); // template fetch has settled
  // One call yields the audience count, the savings estimate and the examples.
  const [preview, setPreview] = useState<CampaignSendPreview | null>(null);
  const [previewDone, setPreviewDone] = useState(false);
  const [previewErr, setPreviewErr] = useState<string | null>(null);
  const count = preview?.count ?? null;
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  // A 400 from the send: the campaign can't go out as it is, so Send stays off.
  const [refused, setRefused] = useState<string | null>(null);
  const panelRef = useRef<HTMLDivElement>(null);
  const bodyRef = useRef<HTMLDivElement>(null);

  const tags = useMemo(() => campaign.audience?.tags ?? [], [campaign.audience?.tags]);
  const seg = segmentTitle(campaign.audience?.segment);
  const bindings: SlotBindings = useMemo(() => ({
    header: campaign.header_variables ?? [],
    body: campaign.variables ?? [],
    url: campaign.url_variables ?? [],
  }), [campaign]);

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
    api.campaignSendPreview(campaign.id, { examples: true })
      .then((r) => { if (live) setPreview(r); })
      .catch((e: ApiError) => {
        if (!live) return;
        setPreviewErr(e.code === "broadcasts_not_in_mode" ? apiErrorText(e) : "Couldn't check this campaign. Try again.");
      })
      .finally(() => { if (live) setPreviewDone(true); });
    return () => { live = false; };
  }, [campaign.id, campaign.template_id]);

  const examples = preview?.examples;
  const refusal = refused ?? (preview?.examples_refusal || null);

  // Focus + Tab-trap within the dialog (reuses the ConfirmDiscard pattern).
  useEffect(() => {
    panelRef.current?.querySelector<HTMLElement>("[data-autofocus]")?.focus();
  }, []);
  const onKeyDown = (e: React.KeyboardEvent) => {
    if (e.key !== "Tab") return;
    const nodes = panelRef.current?.querySelectorAll<HTMLElement>("button:not([disabled])");
    if (!nodes || nodes.length === 0) return;
    const firstNode = nodes[0];
    const last = nodes[nodes.length - 1];
    if (e.shiftKey && document.activeElement === firstNode) { e.preventDefault(); last.focus(); }
    else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); firstNode.focus(); }
  };

  // Who the send will actually message; the rest are skipped for skip_reasons.
  const reach = preview?.will_send ?? null;
  const skipping = preview?.will_skip ?? 0;
  const reasons = preview?.skip_reasons ?? [];
  const otherSkips = preview?.skip_reasons_other ?? Math.max(0, skipping - reasons.reduce((n, r) => n + r.count, 0));
  const emptyAudience = count === 0;
  const blocked = !!refusal || reach === 0 || emptyAudience;
  const canSend = !busy && !!template && !blocked && reach != null && reach > 0;
  const primaryLabel = busy
    ? "Sending…"
    : blocked
      ? "Can't send"
      : reach == null
        ? "Send"
        : `Send to ${reach} contact${reach === 1 ? "" : "s"}`;

  const doSend = async () => {
    setBusy(true); setErr(null); // busy immediately = double-fire guard
    try {
      await api.sendCampaign(campaign.id);
      onSent();
    } catch (e) {
      if ((e as ApiError).status === 400) {
        setRefused(apiErrorText(e));
        bodyRef.current?.scrollTo({ top: 0 });
      }
      else setErr(apiErrorText(e)); // keep the modal open so the owner can retry
      setBusy(false);
    }
  };

  const need = template ? templateNeeds(template) : null;
  const rows = need ? SLOTS.flatMap((slot) => bindings[slot].slice(0, need[slot]).map((b, i) => ({ key: `${slot}${i}`, label: slotLabel(slot, i, need[slot]), b }))) : [];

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
        <div ref={bodyRef} className="min-h-0 flex-1 space-y-4 overflow-y-auto px-5 py-4 sm:p-6">
          {!loaded || !previewDone ? (
            <div className="space-y-3">
              <div className="skeleton-line w-full" style={{ height: 160 }} />
              <p className="text-sm" style={{ color: "var(--text-muted)" }}>Checking your audience…</p>
            </div>
          ) : !template ? (
            <Alert variant="error" size="sm">{err ?? "Couldn't load this template."}</Alert>
          ) : (
            <>
              {refusal && <Alert variant="error" size="sm">{refusal}</Alert>}
              {previewErr && <Alert variant="error" size="sm">{previewErr}</Alert>}

              {/* What real recipients get, resolved by the server */}
              {examples?.map((ex) => <MessageExample key={ex.kind} template={template} example={ex} />)}
              {preview && !examples && !refusal && (
                <p className="text-xs" style={{ color: "var(--text-muted)" }}>An example message isn&apos;t available right now. What fills each blank is listed below.</p>
              )}

              {rows.length > 0 && (
                <div className="space-y-2 rounded-xl p-3" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
                  <p className="text-xs font-semibold" style={{ color: "var(--text-muted)" }}>What fills each blank</p>
                  {rows.map((r) => (
                    <div key={r.key} className="grid grid-cols-1 gap-0.5 text-sm sm:grid-cols-[11rem_minmax(0,1fr)] sm:gap-3">
                      <span className="text-xs sm:text-sm" style={{ color: "var(--text-muted)" }}>{r.label}</span>
                      <span className="min-w-0 break-words" style={{ color: "var(--text-primary)" }}>{describeBinding(r.b)}</span>
                    </div>
                  ))}
                </div>
              )}

              {/* Audience */}
              {count != null && !refusal && (emptyAudience ? (
                <Alert variant="warning">No opted-in contacts match these tags — nothing will send.</Alert>
              ) : skipping > 0 ? (
                <Alert variant="warning">
                  Will reach {reach} of {count} contact{count === 1 ? "" : "s"}. {skipping} will be skipped:
                  {(reasons.length > 0 || otherSkips > 0) && (
                    <ul className="mt-1 list-disc space-y-0.5 pl-4">
                      {reasons.map((r) => <li key={r.reason}>{r.reason} ({r.count})</li>)}
                      {otherSkips > 0 && <li>and {otherSkips} more</li>}
                    </ul>
                  )}
                </Alert>
              ) : (
                <Alert variant="info">Will reach {count} opted-in contact{count === 1 ? "" : "s"}.</Alert>
              ))}
              {/* Freeform savings — only when some of the audience is in their 24-hour window. */}
              {preview && !refusal && preview.freeform_eligible && preview.in_window > 0 && (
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
          <button data-autofocus onClick={onClose} disabled={busy} className="btn btn-ghost">Cancel</button>
          <button onClick={doSend} disabled={!canSend} className="btn btn-primary">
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
