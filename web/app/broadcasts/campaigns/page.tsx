"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import ModalSheet from "@/components/ModalSheet";
import Alert from "@/components/Alert";
import SendReviewModal from "@/components/broadcasts/SendReviewModal";
import NewCampaignModal from "@/components/broadcasts/NewCampaignModal";
import {
  api,
  apiErrorText,
  CAMPAIGN_NOT_IN_MODE,
  type ApiError,
  segmentTitle,
  type Campaign,
  type CampaignAnalytics,
  type CampaignSend,
  type CampaignStatus,
  type TemplateStatus,
} from "@/lib/api";

const POLL_MS = 4000;

const STATUS_META: Record<CampaignStatus, { label: string; color: string; bg: string }> = {
  draft: { label: "Draft", color: "var(--text-muted)", bg: "var(--bg-hover)" },
  sending: { label: "Sending…", color: "var(--info)", bg: "var(--info-soft)" },
  done: { label: "Sent", color: "var(--success)", bg: "var(--success-soft)" },
  failed: { label: "Failed", color: "var(--danger)", bg: "var(--danger-soft)" },
  partial: { label: "Partially sent", color: "var(--warn)", bg: "var(--warn-soft)" },
};

// A finished run in which every contact was skipped reached nobody: say so, not "Sent".
const NOTHING_SENT = { label: "Nothing sent", color: "var(--text-secondary)", bg: "var(--bg-hover)" };
function statusMeta(c: Campaign) {
  const reachedNobody = c.sent_count === 0 && c.failed_count === 0 && (c.skipped_count ?? 0) > 0;
  if (reachedNobody && (c.status === "done" || c.status === "failed")) return NOTHING_SENT;
  return STATUS_META[c.status] ?? STATUS_META.draft;
}

// The wired template's approval state, shown as a chip on a draft campaign (reuses the
// STATUS_META chip pattern). A Brain-drafted campaign starts on a not-yet-approved
// template; "approved" is the only state that unlocks Send.
const TEMPLATE_STATUS_META: Record<TemplateStatus, { label: string; color: string; bg: string }> = {
  draft: { label: "Template: draft", color: "var(--text-muted)", bg: "var(--bg-hover)" },
  pending: { label: "Awaiting WhatsApp approval", color: "var(--warn)", bg: "var(--warn-soft)" },
  approved: { label: "Template approved", color: "var(--success)", bg: "var(--success-soft)" },
  rejected: { label: "Template rejected", color: "var(--danger)", bg: "var(--danger-soft)" },
};

// Why a draft can't send yet, by its template's state: the Send slot's label and the
// line under the card. Approved templates send; everything else waits or must change.
const TEMPLATE_BLOCK: Record<Exclude<TemplateStatus, "approved">, { label: string; line: string; color: string }> = {
  draft: { label: "Not submitted", line: "Its template hasn't been sent to WhatsApp for approval yet. Submit it on the Templates page.", color: "var(--text-muted)" },
  pending: { label: "Waiting for approval", line: "WhatsApp is reviewing its template. You can send once it's approved.", color: "var(--text-muted)" },
  rejected: { label: "Can't send", line: "WhatsApp rejected its template, so this campaign can't send. Start a new campaign with an approved template.", color: "var(--danger)" },
};

export default function Campaigns() {
  const [campaigns, setCampaigns] = useState<Campaign[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  const [detail, setDetail] = useState<string | null>(null);
  // The draft campaign queued for the "Review & send" modal.
  const [sendReview, setSendReview] = useState<Campaign | null>(null);
  // template_id → approval status, so a draft campaign's card can show the wired
  // template's state + gate Send until it's approved (frontend-derived; no new endpoint).
  const [tplStatus, setTplStatus] = useState<Record<string, TemplateStatus>>({});

  const load = () => api.listCampaigns().then(setCampaigns).catch((e) => setError(e.message));
  useEffect(() => {
    load();
    api.listTemplates()
      .then((ts) => setTplStatus(Object.fromEntries(ts.map((t) => [t.id, t.meta_status]))))
      .catch(() => {});
  }, []);

  // Poll while anything is sending so counts update live.
  useEffect(() => {
    if (!campaigns?.some((c) => c.status === "sending")) return;
    const t = setInterval(load, POLL_MS);
    return () => clearInterval(t);
  }, [campaigns]);

  const all = campaigns ?? [];

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>
            <Link href="/broadcasts" className="inline-flex min-h-11 items-center hover:underline sm:min-h-0">Broadcasts</Link> · Campaigns
          </p>
          <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Campaigns</h1>
          <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>Send an approved template to your opted-in contacts and track delivery.</p>
        </div>
        <button onClick={() => setCreating(true)} className="min-h-11 w-full rounded-xl px-4 py-2 text-sm font-semibold text-white hover:opacity-90 sm:min-h-10 sm:w-auto" style={{ backgroundColor: "var(--brand)" }}>New campaign</button>
      </div>

      {error && <Alert variant="error" dismissible onDismiss={() => setError(null)}>{error}</Alert>}

      {campaigns && all.length === 0 && (
        <div className="rounded-2xl p-10 text-center" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
          <p className="text-sm font-medium mb-1" style={{ color: "var(--text-primary)" }}>No campaigns yet</p>
          <p className="text-sm" style={{ color: "var(--text-muted)" }}>Create one from an approved template to broadcast to your contacts.</p>
        </div>
      )}

      <div className="space-y-2.5">
        {all.map((c) => (
          <CampaignCard
            key={c.id}
            c={c}
            templateStatus={tplStatus[c.template_id]}
            onOpen={() => setDetail(c.id)}
            onSend={() => setSendReview(c)}
            onReload={load}
          />
        ))}
      </div>

      {creating && (
        <NewCampaignModal
          onClose={() => setCreating(false)}
          onCreated={(c, review) => { setCreating(false); load(); if (review) setSendReview(c); }}
        />
      )}
      {detail && <CampaignDetail id={detail} onClose={() => setDetail(null)} />}
      {sendReview && (
        <SendReviewModal
          campaign={sendReview}
          onClose={() => setSendReview(null)}
          onSent={() => { setSendReview(null); load(); }}
        />
      )}
    </div>
  );
}

// A single campaign row. 'partial'/'failed' runs stopped mid-send get a Resume button
// (busy-guarded — a resume is lower-stakes than a fresh broadcast, so no Review modal;
// the worker skips contacts already reached). 409 = not resumable, surfaced inline.
function CampaignCard({
  c,
  templateStatus,
  onOpen,
  onSend,
  onReload,
}: {
  c: Campaign;
  templateStatus?: TemplateStatus;
  onOpen: () => void;
  onSend: () => void;
  onReload: () => void;
}) {
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const m = statusMeta(c);
  const resumable = c.status === "partial" || c.status === "failed";
  // A smart-audience (Brain-wired) campaign shows its segment instead of a tag list.
  const smartAudience = segmentTitle(c.audience?.segment);
  // Draft campaigns gate Send on the wired template's approval. Unknown status (templates
  // not loaded / template gone) falls through to a normal Send — the backend 400 is the
  // backstop. tplMeta drives the status chip.
  const tplMeta = templateStatus ? TEMPLATE_STATUS_META[templateStatus] : null;
  const block = c.status === "draft" && templateStatus != null && templateStatus !== "approved" ? TEMPLATE_BLOCK[templateStatus] : null;

  const resume = async () => {
    setBusy(true);
    setErr(null);
    try {
      await api.resumeCampaign(c.id);
      onReload();
    } catch (e) {
      setErr(apiErrorText(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="rounded-2xl p-4" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      <div className="flex items-start gap-3">
        <button onClick={onOpen} className="min-w-0 flex-1 text-left">
          <div className="flex items-center gap-2 flex-wrap">
            <span className="truncate text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{c.name || c.template_name}</span>
            <span className="inline-flex items-center rounded-full px-2 py-0.5 text-[11px] font-semibold" style={{ backgroundColor: m.bg, color: m.color }}>{m.label}</span>
            {c.status === "draft" && tplMeta && (
              <span className="inline-flex items-center rounded-full px-2 py-0.5 text-[11px] font-semibold" style={{ backgroundColor: tplMeta.bg, color: tplMeta.color }}>{tplMeta.label}</span>
            )}
          </div>
          <div className="mt-1 break-all font-mono text-xs" style={{ color: "var(--text-muted)" }}>{c.template_name}</div>
          {smartAudience && (
            <div className="mt-1 text-xs" style={{ color: "var(--text-secondary)" }}>Smart audience: <span className="font-semibold">{smartAudience}</span></div>
          )}
          {c.status !== "draft" && (
            <div className="mt-1.5 text-xs" style={{ color: "var(--text-muted)" }}>
              <span style={{ color: "var(--success)" }}>{c.delivered_count} delivered</span> · {c.sent_count} sent · {c.read_count} read · <span style={{ color: c.failed_count ? "var(--danger)" : "var(--text-muted)" }}>{c.failed_count} failed</span>{(c.skipped_count ?? 0) > 0 && ` · ${c.skipped_count} skipped`} of {c.total_count}
            </div>
          )}
          {block && (
            <div className="mt-1.5 text-xs font-medium" style={{ color: block.color }}>{block.line}</div>
          )}
          {c.status === "partial" && (
            <div className="mt-1.5 text-xs font-medium" style={{ color: "var(--warn)" }}>
              Stopped mid-send — {c.delivered_count} of {c.total_count} delivered. Resume to reach the rest (contacts already messaged are skipped).
            </div>
          )}
        </button>
        {c.status === "draft" && (
          block ? (
            <span
              className="inline-flex min-h-11 shrink-0 cursor-not-allowed items-center rounded-lg px-3 py-1.5 text-xs font-semibold sm:min-h-9"
              style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-muted)", border: "1px solid var(--border)" }}
            >
              {block.label}
            </span>
          ) : (
            <button onClick={onSend} className="min-h-11 shrink-0 rounded-lg px-3 py-1.5 text-xs font-semibold text-white sm:min-h-9" style={{ backgroundColor: "var(--brand)" }}>Send</button>
          )
        )}
        {resumable && (
          <button onClick={resume} disabled={busy} className="min-h-11 shrink-0 rounded-lg px-3 py-1.5 text-xs font-semibold text-white disabled:opacity-60 sm:min-h-9" style={{ backgroundColor: "var(--brand)" }}>{busy ? "Resuming…" : "Resume"}</button>
        )}
      </div>
      {err && (
        <div className="mt-3">
          <Alert variant="error" size="sm" dismissible onDismiss={() => setErr(null)}>{err}</Alert>
        </div>
      )}
      {c.status !== "draft" && c.total_count > 0 && <Progress c={c} />}
    </div>
  );
}

function Progress({ c }: { c: Campaign }) {
  const pct = (n: number) => (c.total_count ? Math.round((n / c.total_count) * 100) : 0);
  return (
    <div className="mt-3 h-1.5 w-full overflow-hidden rounded-full" style={{ backgroundColor: "var(--bg-hover)" }}>
      <div className="flex h-full">
        <div style={{ width: `${pct(c.delivered_count)}%`, backgroundColor: "var(--success)" }} />
        <div style={{ width: `${pct(c.sent_count - c.delivered_count)}%`, backgroundColor: "var(--info)" }} />
        <div style={{ width: `${pct(c.failed_count)}%`, backgroundColor: "var(--danger)" }} />
        {(c.skipped_count ?? 0) > 0 && <div style={{ width: `${pct(c.skipped_count ?? 0)}%`, backgroundColor: "var(--text-muted)" }} />}
      </div>
    </div>
  );
}

/* ── Detail ───────────────────────────────────────────────────────────────── */
const SEND_COLOR: Record<string, string> = {
  queued: "var(--text-muted)", sent: "var(--info)", delivered: "var(--success)", read: "var(--success)", failed: "var(--danger)", skipped: "var(--text-secondary)",
};

const fmtNum = (n: number) => n.toLocaleString("en-IN");
const fmtDate = (s: string) =>
  new Date(s).toLocaleDateString("en-IN", { day: "numeric", month: "short", year: "numeric" });
// Percent of the audience; a small-but-nonzero count shows "<1%", never "0%".
function fmtPct(n: number, total: number): string {
  if (total <= 0) return "0%";
  const p = (n / total) * 100;
  if (n > 0 && p < 0.5) return "<1%";
  return `${Math.round(p)}%`;
}

function CampaignDetail({ id, onClose }: { id: string; onClose: () => void }) {
  const [data, setData] = useState<{ campaign: Campaign; sends: CampaignSend[] } | null>(null);
  const [analytics, setAnalytics] = useState<CampaignAnalytics | null>(null);
  const [analyticsFailed, setAnalyticsFailed] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const [listOpen, setListOpen] = useState(false);
  const [resuming, setResuming] = useState(false);
  const [resumeErr, setResumeErr] = useState<string | null>(null);
  // 404: the campaign belongs to the other mode (or was removed). A calm note, not an error.
  const [gone, setGone] = useState(false);

  // The analytics endpoint is the source for Replied/Leads. If it errors (e.g. the
  // backend hasn't deployed it yet) we keep the campaign counters for the delivery
  // stages and render Replied/Leads in the pre-attribution style — never a fake 0.
  const load = useCallback(() => {
    api.getCampaign(id)
      .then((d) => { setData(d); setErr(null); setGone(false); })
      .catch((e: ApiError) => { if (e.status === 404) setGone(true); else setErr(e.message); });
    api.campaignAnalytics(id)
      .then((a) => { setAnalytics(a); setAnalyticsFailed(false); })
      .catch(() => setAnalyticsFailed(true));
  }, [id]);
  useEffect(() => { load(); }, [load]);

  // Same 4s poll the list uses, while the send is in flight.
  useEffect(() => {
    if (data?.campaign.status !== "sending") return;
    const t = setInterval(load, POLL_MS);
    return () => clearInterval(t);
  }, [data?.campaign.status, load]);

  const resume = async () => {
    if (resuming) return;
    setResuming(true);
    setResumeErr(null);
    try {
      await api.resumeCampaign(id);
      load(); // status flips to sending → the poll above resumes
    } catch (e) {
      setResumeErr(apiErrorText(e));
    } finally {
      setResuming(false);
    }
  };

  const c = data?.campaign;
  const m = c ? statusMeta(c) : STATUS_META.draft;
  const a = analytics;
  const total = a?.total ?? c?.total_count ?? 0;
  const sent = a?.sent ?? c?.sent_count ?? 0;
  const delivered = a?.delivered ?? c?.delivered_count ?? 0;
  const read = a?.read ?? c?.read_count ?? 0;
  const failed = a?.failed ?? c?.failed_count ?? 0;
  // Refused before WhatsApp was called (Review's "will be skipped"); never part of failed.
  const skipped = a?.skipped ?? c?.skipped_count ?? 0;
  // Missing replied/leads (endpoint absent, fetch failed, or dated) = pre-attribution.
  const attributed = a != null && a.replies_tracked_from == null && a.replied != null && a.leads != null;
  const replied = attributed ? a?.replied ?? null : null;
  const leads = attributed ? a?.leads ?? null : null;
  const sending = c?.status === "sending";
  const showRows = !!c && c.status !== "draft" && total > 0;
  const failedHeavy = showRows && total >= 10 && failed / total >= 0.2;
  const noReceipt = Math.max(0, delivered - read);
  // Skipped recipients first, so the reasons the funnel points to sit at the top.
  const sends = data?.sends.some((x) => x.status === "skipped")
    ? [...data.sends.filter((x) => x.status === "skipped"), ...data.sends.filter((x) => x.status !== "skipped")]
    : data?.sends ?? [];

  return (
    <ModalSheet title={c?.name || c?.template_name || "Campaign"} onClose={onClose} size="lg" bodyClassName="space-y-4 p-4 sm:p-6">
        {err && <Alert variant="error" size="sm" dismissible onDismiss={() => setErr(null)}>{err}</Alert>}
        {gone && <Alert variant="info" size="sm">{CAMPAIGN_NOT_IN_MODE}</Alert>}
        {data && c && !gone && (
          <>
            <div className="rounded-2xl p-4 sm:p-5" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
              <div className="flex items-start justify-between gap-3">
                <div className="min-w-0 flex-1">
                  <div className="flex min-w-0 items-center gap-2">
                    <span className="min-w-0 truncate text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{c.name || c.template_name}</span>
                    <span className="inline-flex shrink-0 items-center rounded-full px-2 py-0.5 text-[11px] font-semibold" style={{ backgroundColor: m.bg, color: m.color }}>{m.label}</span>
                  </div>
                  {showRows && (
                    <div className="mt-1 flex items-center gap-1.5 text-xs" style={{ color: "var(--text-secondary)" }}>
                      {sending && <span aria-hidden className="h-2 w-2 shrink-0 animate-pulse rounded-full" style={{ backgroundColor: "var(--info)", animationDuration: "1.2s" }} />}
                      <span>{sending ? `Sending now · to ${fmtNum(total)} people` : skipped > 0 ? `Went out to ${fmtNum(Math.max(0, total - skipped))} of ${fmtNum(total)} people · ${fmtNum(skipped)} skipped (not sent) · ${fmtDate(c.created_at)}` : `Sent to ${fmtNum(total)} people · ${fmtDate(c.created_at)}`}</span>
                    </div>
                  )}
                </div>
                {showRows && <span className="shrink-0 pt-0.5 text-[11px]" style={{ color: "var(--text-muted)" }}>% of audience</span>}
              </div>

              {c.status === "draft" ? (
                <p className="mt-3 text-sm" style={{ color: "var(--text-muted)" }}>This campaign hasn&apos;t been sent yet. Results will appear here after you send it.</p>
              ) : total === 0 ? (
                <div className="mt-3">
                  <p className="text-sm font-medium" style={{ color: "var(--text-primary)" }}>No opted-in contacts matched this audience.</p>
                  <p className="mt-0.5 text-sm" style={{ color: "var(--text-muted)" }}>Add contacts or widen the tags, then send again.</p>
                </div>
              ) : (
                <>
                  <div className="mt-4 space-y-3.5">
                    <FunnelRow label="Audience" sublabel={skipped > 0 ? "everyone in the audience when the send started" : "everyone this campaign went out to"} count={total} total={total} bar="var(--bg-hover)" accent="var(--text-primary)" />
                    {skipped > 0 && (
                      <LeakRow swatch="var(--text-muted)" color="var(--text-secondary)" text={`${fmtNum(skipped)} skipped (not sent) — reasons in the recipient list`} wrap />
                    )}
                    <FunnelRow label="Sent" sublabel="left your WhatsApp successfully" count={sent} total={total} bar="var(--info-soft)" accent="var(--info)" />
                    {failed > 0 && (
                      <LeakRow swatch="var(--danger)" color="var(--danger)" text={`${fmtNum(failed)} failed — couldn't be delivered`} />
                    )}
                    <FunnelRow label="Delivered" sublabel="arrived on their phone" count={delivered} total={total} bar="var(--info)" accent="var(--info)" />
                    <FunnelRow label="Seen" sublabel="opened the message — at least this many" count={read} countSuffix="+" total={total} bar="var(--emerald)" accent="var(--success)" />
                    {noReceipt > 0 && (
                      <LeakRow swatch="var(--bg-hover)" swatchBorder="var(--border)" color="var(--text-secondary)" text={`${fmtNum(noReceipt)} delivered, no read receipt — some of these people saw it too`} />
                    )}
                    <FunnelRow label="Replied" sublabel="wrote back or tapped a button within 3 days" count={replied} total={total} bar="var(--brand)" accent="var(--brand)" />
                    <FunnelRow hero label="Leads" sublabel="replies that sound ready to buy" count={leads} total={total} bar="var(--brand-gradient)" accent="var(--brand)" />
                  </div>
                  <p className="mt-4 text-xs" style={{ color: "var(--text-secondary)" }}>&ldquo;Seen&rdquo; counts WhatsApp read receipts. People who turn receipts off show as delivered only — the true number who saw it is higher.</p>
                  {a?.savings_paise != null && a.savings_paise >= 100 && (
                    <p className="mt-2 text-xs" style={{ color: "var(--text-secondary)" }}>
                      About ₹{fmtNum(Math.round(a.savings_paise / 100))} saved — {fmtNum(a.freeform_delivered ?? 0)} message{(a.freeform_delivered ?? 0) === 1 ? "" : "s"} went free inside the 24-hour window.
                    </p>
                  )}
                </>
              )}
            </div>

            {resumeErr && <Alert variant="error" size="sm" dismissible onDismiss={() => setResumeErr(null)}>{resumeErr}</Alert>}
            {c.status === "partial" && (
              <Alert variant="warning" size="sm" action={{ label: resuming ? "Resuming…" : "Resume", onClick: resume }}>
                Stopped mid-send — {fmtNum(delivered)} of {fmtNum(total)} reached so far. Resume to reach the rest; people already messaged are skipped.
              </Alert>
            )}
            {failedHeavy && (
              <Alert variant="warning" size="sm">
                {fmtNum(failed)} messages ({Math.round((failed / total) * 100)}%) couldn&apos;t be delivered. This usually means numbers that aren&apos;t on WhatsApp or have blocked business messages. Open the recipient list below to see the reason for each.
              </Alert>
            )}
            {showRows && !attributed && (analyticsFailed || !!a?.replies_tracked_from) && (
              <Alert variant="info" size="sm">
                {a?.replies_tracked_from
                  ? `Reply tracking started ${fmtDate(a.replies_tracked_from)}. This campaign was sent before that, so replies and leads aren't counted for it — newer campaigns will show them.`
                  : "Reply tracking isn't available for this campaign yet."}
              </Alert>
            )}

            {c.status !== "draft" && (
              <div className="overflow-hidden rounded-xl" style={{ border: "1px solid var(--border)" }}>
                <button
                  type="button"
                  onClick={() => setListOpen((o) => !o)}
                  aria-expanded={listOpen}
                  className="flex min-h-[44px] w-full items-center justify-between gap-3 bg-[var(--bg-app)] px-4 py-2.5 text-sm font-semibold transition-colors hover:bg-[var(--bg-hover)]"
                  style={{ color: "var(--text-primary)" }}
                >
                  <span>Recipient list ({data.sends.length})</span>
                  <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" aria-hidden className={`shrink-0 transition-transform ${listOpen ? "rotate-180" : ""}`} style={{ color: "var(--text-muted)" }}>
                    <path d="m6 9 6 6 6-6" />
                  </svg>
                </button>
                {listOpen && (
                  <div style={{ borderTop: "1px solid var(--border)" }}>
                    {data.sends.length === 0 && <div className="p-4 text-sm text-center" style={{ backgroundColor: "var(--bg-app)", color: "var(--text-muted)" }}>No recipients yet.</div>}
                    {sends.map((snd, i) => (
                      <div key={snd.id} className="flex items-center justify-between gap-3 px-4 py-2.5 text-sm" style={{ backgroundColor: "var(--bg-app)", ...(i > 0 ? { borderTop: "1px solid var(--border)" } : {}) }}>
                        <span className={snd.status === "skipped" ? "min-w-0 flex-1" : "shrink-0"}>
                          <span className="block font-mono text-xs" style={{ color: "var(--text-secondary)" }}>+{snd.phone}</span>
                          {snd.status === "skipped" && snd.error_reason && <span className="mt-0.5 block break-words text-[11px]" style={{ color: "var(--text-secondary)" }}>{snd.error_reason}</span>}
                        </span>
                        <span className="flex min-w-0 items-center gap-2">
                          {snd.status === "failed" && snd.error_reason && <span className="text-[11px] truncate max-w-[180px]" style={{ color: "var(--danger)" }} title={snd.error_reason}>{snd.error_reason}</span>}
                          <span className="shrink-0 text-xs font-semibold capitalize" style={{ color: SEND_COLOR[snd.status] ?? "var(--text-muted)" }}>{snd.status}</span>
                        </span>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            )}
          </>
        )}
    </ModalSheet>
  );
}

// One funnel stage: label + count/% (all percentages are of the audience), an
// audience-based bar, and — on phones — the sublabel on its own line. count=null
// is the pre-attribution state: em-dash + empty track, never a zero that reads
// as failure.
function FunnelRow({ label, sublabel, count, countSuffix, total, bar, accent, hero }: {
  label: string;
  sublabel: string;
  count: number | null;
  countSuffix?: string;
  total: number;
  bar: string;
  accent: string;
  hero?: boolean;
}) {
  const raw = count != null && total > 0 ? (count / total) * 100 : 0;
  const fill = count != null && count > 0 ? Math.max(raw, 2) : 0;
  return (
    <div>
      <div className="flex items-baseline justify-between gap-3">
        <div className="min-w-0 truncate">
          <span className="text-[13px]" style={{ color: "var(--text-primary)", fontWeight: hero ? 700 : 600 }}>{label}</span>
          <span className="hidden text-[13px] font-normal sm:inline" style={{ color: "var(--text-secondary)" }}> — {sublabel}</span>
        </div>
        <div className="shrink-0 whitespace-nowrap">
          {count == null ? (
            <span className="font-bold tabular-nums" style={{ fontSize: hero ? 17 : 15, color: "var(--text-muted)" }}>—</span>
          ) : (
            <>
              <span className="font-bold tabular-nums" style={{ fontSize: hero ? 17 : 15, color: accent }}>{fmtNum(count)}{countSuffix}</span>
              <span className="text-xs" style={{ color: "var(--text-muted)" }}> · {fmtPct(count, total)}</span>
            </>
          )}
        </div>
      </div>
      <div className="mt-1 h-2.5 w-full overflow-hidden rounded-full" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
        <div className="h-full rounded-full" style={{ width: `${fill}%`, background: bar, transition: "width .4s ease" }} />
      </div>
      <p className="mt-1 text-xs sm:hidden" style={{ color: "var(--text-secondary)" }}>{sublabel}</p>
    </div>
  );
}

// A single-line "leak" annotation under a stage (failed sends, no read receipt).
function LeakRow({ swatch, swatchBorder, color, text, wrap }: {
  swatch: string;
  swatchBorder?: string;
  color: string;
  text: string;
  wrap?: boolean; // let a line that must be read in full wrap instead of truncating
}) {
  return (
    <div className="flex min-w-0 items-center gap-2 pl-3 text-xs" style={{ color }}>
      <span aria-hidden className="h-2 w-2 shrink-0 rounded-sm" style={{ backgroundColor: swatch, ...(swatchBorder ? { border: `1px solid ${swatchBorder}` } : {}) }} />
      {wrap ? <span className="min-w-0">{text}</span> : <span className="min-w-0 truncate" title={text}>{text}</span>}
    </div>
  );
}
