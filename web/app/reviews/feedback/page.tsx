"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import Stars from "@/components/website/Stars";
import { api, type ReputationResponse } from "@/lib/api";

export default function ReviewsFeedback() {
  const [responses, setResponses] = useState<ReputationResponse[]>([]);
  const [loading, setLoading] = useState(true);
  const [tab, setTab] = useState<"feedback" | "testimonials">("feedback");
  // Suggested reply (BRAIN_V2 S3): the Daily Brief's "Make it right →" (address_complaint)
  // lands here with ?draft=<AI-drafted response> → a copyable strip above the feedback list.
  const [draft, setDraft] = useState<string | null>(null);

  const load = async () => {
    setLoading(true);
    try { setResponses((await api.listReputation()).responses); }
    catch { /* ignore */ }
    finally { setLoading(false); }
  };
  useEffect(() => {
    load();
    try { const d = new URLSearchParams(window.location.search).get("draft"); if (d) setDraft(d); } catch { /* ignore */ }
  }, []);

  const feedback = responses.filter((r) => r.route === "feedback");
  const testimonials = responses.filter((r) => r.route === "google" && (r.review_text || "").trim());

  const markHandled = async (id: string, v: boolean) => {
    setResponses((rs) => rs.map((r) => (r.id === id ? { ...r, handled: v } : r)));
    try { await api.handleFeedback(id, v); } catch { load(); }
  };
  const approve = async (id: string, v: boolean) => {
    setResponses((rs) => rs.map((r) => (r.id === id ? { ...r, approved: v } : r)));
    try { await api.approveReview(id, v); } catch { load(); }
  };

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-3xl mx-auto animate-fade-up space-y-6">
      <div>
        <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>Smart Reviews</p>
        <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Feedback &amp; testimonials</h1>
        <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>
          An optional private note a customer can choose to leave, straight to you. Approve great reviews to show them on your website.
        </p>
      </div>

      {/* Tabs */}
      <div className="flex gap-1 rounded-xl p-1" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
        <TabBtn active={tab === "feedback"} onClick={() => setTab("feedback")} label={`Private feedback${feedback.length ? ` (${feedback.length})` : ""}`} />
        <TabBtn active={tab === "testimonials"} onClick={() => setTab("testimonials")} label={`Testimonials${testimonials.length ? ` (${testimonials.length})` : ""}`} />
      </div>

      {draft && tab === "feedback" && <SuggestedReply text={draft} onDismiss={() => setDraft(null)} />}

      {loading ? (
        <p className="text-sm" style={{ color: "var(--text-muted)" }}>Loading…</p>
      ) : tab === "feedback" ? (
        feedback.length === 0 ? (
          <Empty text="No private feedback yet. When a customer chooses to leave an optional private note instead of posting publicly, it lands here." />
        ) : (
          <div className="space-y-3">
            {feedback.map((r) => (
              <div key={r.id} className="rounded-2xl p-4" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)", opacity: r.handled ? 0.6 : 1 }}>
                <div className="flex items-start justify-between gap-3">
                  <div className="min-w-0">
                    {r.rating > 0
                      ? <Stars value={r.rating} size={16} />
                      : <p className="text-xs" style={{ color: "var(--text-muted)" }}>No rating given</p>}
                    {r.feedback && <p className="mt-2 text-sm whitespace-pre-wrap" style={{ color: "var(--text-primary)" }}>{r.feedback}</p>}
                    {r.contact && <p className="mt-1.5 text-xs" style={{ color: "var(--text-muted)" }}>Contact: <span style={{ color: "var(--text-secondary)" }}>{r.contact}</span></p>}
                    <p className="mt-1 text-xs" style={{ color: "var(--text-muted)" }}>{fmtDate(r.created_at)}</p>
                  </div>
                  <button
                    onClick={() => markHandled(r.id, !r.handled)}
                    className="shrink-0 min-h-11 sm:min-h-0 rounded-lg px-3 py-1.5 text-xs font-medium"
                    style={r.handled
                      ? { backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }
                      : { backgroundColor: "var(--brand)", color: "#fff" }}
                  >{r.handled ? "Reopen" : "Mark handled"}</button>
                </div>
              </div>
            ))}
          </div>
        )
      ) : (
        testimonials.length === 0 ? (
          <Empty text="No review text captured yet. When a customer posts on Google through your review page, the text they chose appears here for you to approve for your website." />
        ) : (
          <div className="space-y-3">
            <p className="text-xs" style={{ color: "var(--text-muted)" }}>
              Approved reviews appear on your storefront when &ldquo;Show on website&rdquo; is on in <Link href="/reviews/settings" style={{ color: "var(--brand)" }}>Connect Google</Link>.
            </p>
            {testimonials.map((r) => (
              <div key={r.id} className="rounded-2xl p-4" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
                <div className="flex items-start justify-between gap-3">
                  <div className="min-w-0">
                    <Stars value={r.rating} size={16} />
                    <p className="mt-2 text-sm whitespace-pre-wrap" style={{ color: "var(--text-primary)" }}>{r.review_text}</p>
                    <p className="mt-1 text-xs" style={{ color: "var(--text-muted)" }}>{fmtDate(r.created_at)}</p>
                  </div>
                  <label className="flex min-h-11 sm:min-h-0 shrink-0 items-center gap-2 text-xs" style={{ color: "var(--text-secondary)" }}>
                    <input type="checkbox" checked={r.approved} onChange={(e) => approve(r.id, e.target.checked)} />
                    Show on site
                  </label>
                </div>
              </div>
            ))}
          </div>
        )
      )}
    </div>
  );
}

// SuggestedReply — the AI-drafted response to an unhappy customer (BRAIN_V2 S3). It's a
// copyable suggestion, not a composer (§9 OUT): the owner copies it, then replies wherever
// they talk to the customer (WhatsApp/phone). Reply channel-agnostic on purpose.
function SuggestedReply({ text, onDismiss }: { text: string; onDismiss: () => void }) {
  const [copied, setCopied] = useState(false);
  const copy = async () => {
    try { await navigator.clipboard.writeText(text); setCopied(true); setTimeout(() => setCopied(false), 2000); } catch { /* ignore */ }
  };
  return (
    <div className="rounded-2xl p-4 space-y-2" style={{ backgroundColor: "var(--brand-soft)", border: "1px solid var(--brand)" }}>
      <div className="flex items-center justify-between gap-3">
        <p className="text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--brand)" }}>Suggested reply</p>
        <button onClick={onDismiss} aria-label="Dismiss suggestion" className="text-xs" style={{ color: "var(--text-muted)" }}>✕</button>
      </div>
      <p className="whitespace-pre-wrap text-sm" style={{ color: "var(--text-primary)" }}>{text}</p>
      <div className="flex items-center gap-3">
        <button onClick={copy} className="min-h-11 sm:min-h-0 rounded-lg px-3 py-1.5 text-xs font-semibold text-white" style={{ backgroundColor: "var(--brand)" }}>
          {copied ? "Copied ✓" : "Copy reply"}
        </button>
        <span className="text-xs" style={{ color: "var(--text-muted)" }}>Reach out to the customer to make it right.</span>
      </div>
    </div>
  );
}

function TabBtn({ active, onClick, label }: { active: boolean; onClick: () => void; label: string }) {
  return (
    <button onClick={onClick} className="flex-1 min-h-11 sm:min-h-0 rounded-lg px-3 py-2 text-sm font-medium transition-colors"
      style={active ? { backgroundColor: "var(--brand)", color: "#fff" } : { color: "var(--text-secondary)" }}>{label}</button>
  );
}
function Empty({ text }: { text: string }) {
  return <div className="rounded-2xl p-8 text-center text-sm" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)", color: "var(--text-muted)" }}>{text}</div>;
}
function fmtDate(s: string) {
  try { return new Date(s).toLocaleString(); } catch { return s; }
}
