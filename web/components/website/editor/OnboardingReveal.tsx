"use client";

import { useEffect, useState } from "react";
import { QRCodeCanvas } from "qrcode.react";
import { storeUrl } from "@/lib/api";
import type { ImportLane } from "@/components/import/useImportJob";

// OnboardingReveal — the editor side of the import-first reveal (WEBSITE_V4 S7 §1.3/§1.4)
// and the go-live celebration (§2.3 Moment A). Presentational only: the editor owns the
// job (useImportJob), the publish action, and the confetti trigger.

// ── Import reveal: a one-time "your store is ready" strip + a non-blocking pill ──
export function ImportReveal({
  jobId,
  lane,
  showReady,
  onDismissReady,
  onPublish,
  onPreview,
  productsHref = "/products",
}: {
  jobId: string | null;
  lane: ImportLane;
  showReady: boolean;
  onDismissReady: () => void;
  onPublish: () => void;
  onPreview: () => void;
  productsHref?: string;
}) {
  const [showPill, setShowPill] = useState(true);

  // Auto-dismiss the pill ~6s after the import settles (done/failed).
  useEffect(() => {
    if (!jobId) return;
    if (lane.done || lane.failed) {
      const t = setTimeout(() => setShowPill(false), 6000);
      return () => clearTimeout(t);
    }
  }, [jobId, lane.done, lane.failed]);

  const currencyCode = lane.job?.warnings?.find((w) => w.code === "currency")?.value?.toUpperCase() || "another currency";

  return (
    <>
      {/* One-time "your store is ready" strip */}
      {showReady && (
        <div
          className="flex flex-col gap-2 px-4 py-3 sm:flex-row sm:items-center sm:justify-between sm:px-5 animate-fade-up"
          style={{ backgroundColor: "var(--brand-soft)", borderBottom: "1px solid var(--border)" }}
        >
          <div className="min-w-0">
            <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>🎉 Your store is ready — have a look below.</p>
            <p className="text-xs" style={{ color: "var(--text-secondary)" }}>
              Tweak anything you like, then publish to go live.{" "}
              <span style={{ color: "var(--text-muted)" }}>Taking Cash-on-Delivery orders from day one — add online payments anytime.</span>
            </p>
          </div>
          <div className="flex shrink-0 items-center gap-2">
            <button onClick={onPreview} className="rounded-lg px-3 py-2 text-sm font-medium" style={{ backgroundColor: "var(--bg-card)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>Preview ↗</button>
            <button onClick={onPublish} className="rounded-lg px-3.5 py-2 text-sm font-semibold text-white" style={{ backgroundColor: "var(--brand)" }}>Publish</button>
            <button onClick={onDismissReady} aria-label="Dismiss" className="grid h-11 w-11 place-items-center rounded-lg text-lg leading-none" style={{ color: "var(--text-muted)" }}>✕</button>
          </div>
        </div>
      )}

      {/* Non-blocking import pill (bottom-right) */}
      {jobId && showPill && (
        <div
          className="fixed bottom-4 right-4 z-40 max-w-[calc(100vw-2rem)] rounded-xl px-3.5 py-3 shadow-2xl animate-fade-up"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
          {lane.needsCurrency ? (
            <div className="space-y-2">
              <p className="text-sm" style={{ color: "var(--text-secondary)" }}>
                Prices look like <span className="font-semibold" style={{ color: "var(--text-primary)" }}>{currencyCode}</span>, not ₹. Import the numbers as-is?
              </p>
              <div className="flex gap-2">
                <button onClick={lane.confirmKeep} className="rounded-lg px-3 py-1.5 text-xs font-semibold text-white" style={{ backgroundColor: "var(--brand)" }}>Keep as-is</button>
                <button onClick={lane.skipProducts} className="rounded-lg px-3 py-1.5 text-xs font-medium" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>Skip</button>
              </div>
            </div>
          ) : lane.failed ? (
            <div className="flex items-center gap-2.5">
              <span className="text-base" aria-hidden>⚠️</span>
              <p className="text-sm" style={{ color: "var(--text-secondary)" }}>
                Couldn&apos;t bring products across.{" "}
                <a href={productsHref} className="font-semibold" style={{ color: "var(--brand)" }}>Add on Products →</a>
              </p>
            </div>
          ) : lane.done ? (
            <div className="flex items-center gap-2.5">
              <span className="grid h-5 w-5 shrink-0 place-items-center rounded-full text-[11px] font-bold text-white" style={{ backgroundColor: "var(--emerald)" }}>✓</span>
              <p className="text-sm" style={{ color: "var(--text-secondary)" }}>
                {lane.imported} product{lane.imported === 1 ? "" : "s"} added{lane.failedCount > 0 ? ` · ${lane.failedCount} couldn’t be added` : ""} ·{" "}
                <a href={productsHref} className="font-semibold" style={{ color: "var(--brand)" }}>Review products</a>
              </p>
            </div>
          ) : (
            <div className="flex items-center gap-2.5">
              <span className="h-4 w-4 shrink-0 animate-spin rounded-full" style={{ border: "2px solid var(--border)", borderTopColor: "var(--brand)" }} />
              <p className="text-sm" style={{ color: "var(--text-secondary)" }}>
                {lane.job?.status === "importing" ? `Adding your products… ${lane.imported}${lane.total ? ` of ${lane.total}` : ""}` : "Bringing your products across…"}
              </p>
            </div>
          )}
        </div>
      )}
    </>
  );
}

// ── Go-live celebration card (§2.3 Moment A) ──────────────────────────────────
export function GoLiveCard({
  business,
  slug,
  onClose,
}: {
  business: string;
  slug: string;
  onClose: () => void;
}) {
  const url = slug ? storeUrl(slug) : "";
  const [copied, setCopied] = useState(false);
  const [showQr, setShowQr] = useState(false);
  const copy = () => {
    if (!url) return;
    navigator.clipboard?.writeText(url);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };
  const waShare = url ? `https://wa.me/?text=${encodeURIComponent(`We're live! Shop ${business}: ${url}`)}` : "";

  return (
    <div className="fixed inset-0 z-[110] flex items-center justify-center p-4" style={{ backgroundColor: "rgba(0,0,0,0.7)" }} onClick={onClose}>
      <div
        className="w-full max-w-md space-y-4 rounded-2xl p-6 animate-fade-up"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        onClick={(e) => e.stopPropagation()}
      >
        <div className="text-center">
          <div className="text-4xl" aria-hidden>🎉</div>
          <h2 className="mt-2 text-xl font-bold" style={{ color: "var(--text-primary)" }}>{business} is live!</h2>
          <p className="mt-1 text-sm" style={{ color: "var(--text-muted)" }}>Your store is on the internet. Share the link and start taking orders.</p>
        </div>

        {url && (
          <div className="flex items-center gap-2 rounded-xl px-3 py-2.5" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
            <a href={url} target="_blank" rel="noreferrer" className="min-w-0 flex-1 truncate text-sm" style={{ color: "var(--brand)" }}>{url}</a>
            <button onClick={copy} className="shrink-0 rounded-lg px-3 py-1.5 text-xs font-semibold" style={{ backgroundColor: copied ? "var(--emerald)" : "var(--bg-hover)", color: copied ? "#fff" : "var(--text-secondary)", border: "1px solid var(--border)" }}>
              {copied ? "Copied ✓" : "Copy"}
            </button>
          </div>
        )}

        <div className="flex flex-wrap gap-2">
          {waShare && (
            <a href={waShare} target="_blank" rel="noreferrer" className="flex-1 rounded-xl px-3 py-2.5 text-center text-sm font-semibold text-white" style={{ backgroundColor: "#25D366" }}>
              Share on WhatsApp
            </a>
          )}
          {url && (
            <button onClick={() => setShowQr((v) => !v)} className="flex-1 rounded-xl px-3 py-2.5 text-sm font-medium" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>
              {showQr ? "Hide QR" : "Show QR"}
            </button>
          )}
        </div>

        {showQr && url && (
          <div className="flex justify-center">
            <div className="rounded-xl bg-white p-3">
              <QRCodeCanvas value={url} size={168} marginSize={2} level="M" />
            </div>
          </div>
        )}

        <p className="rounded-xl px-3 py-2 text-center text-xs" style={{ backgroundColor: "var(--brand-soft)", color: "var(--text-secondary)" }}>
          Taking Cash-on-Delivery orders now · add online payments anytime.
        </p>

        <button onClick={onClose} className="w-full rounded-xl py-3 text-sm font-semibold text-white" style={{ backgroundColor: "var(--brand)" }}>
          Done
        </button>
      </div>
    </div>
  );
}
