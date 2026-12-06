"use client";

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import { QRCodeCanvas } from "qrcode.react";
import { api, type ReputationConfig, type ReputationStats } from "@/lib/api";

export default function ReviewsOverview() {
  const [cfg, setCfg] = useState<ReputationConfig | null>(null);
  const [wsID, setWsID] = useState("");
  const [stats, setStats] = useState<ReputationStats | null>(null);
  const [origin, setOrigin] = useState("");
  const [copied, setCopied] = useState(false);
  const qrWrap = useRef<HTMLDivElement>(null);

  useEffect(() => {
    setOrigin(window.location.origin);
    (async () => {
      try {
        const r = await api.getReputation();
        setCfg(r.config);
        setWsID(r.workspace_id);
      } catch { /* ignore */ }
      try { setStats((await api.listReputation()).stats); } catch { /* ignore */ }
    })();
  }, []);

  const landingUrl = wsID ? `${origin}/review/${wsID}` : "";

  const copy = () => {
    if (!landingUrl) return;
    navigator.clipboard?.writeText(landingUrl);
    setCopied(true);
    setTimeout(() => setCopied(false), 1500);
  };

  const download = () => {
    const canvas = qrWrap.current?.querySelector("canvas");
    if (!canvas) return;
    const a = document.createElement("a");
    a.href = canvas.toDataURL("image/png");
    a.download = "smartseller-review-qr.png";
    a.click();
  };

  const enabled = cfg?.enabled;

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-5xl mx-auto animate-fade-up space-y-6">
      <div>
        <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>Smart Reviews</p>
        <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Get more Google reviews</h1>
        <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>
          Print this QR for your counter or receipts. Customers scan, tap a rating, and post to Google in seconds.
        </p>
      </div>

      {!enabled && (
        <div className="flex flex-wrap items-center gap-3 rounded-2xl px-4 py-3" style={{ backgroundColor: "var(--brand-soft)", border: "1px solid var(--border)" }}>
          <span className="text-lg">⭐</span>
          <p className="text-sm" style={{ color: "var(--text-secondary)" }}>Your review page isn&apos;t live yet.</p>
          <Link href="/reviews/settings" className="ml-auto inline-flex min-h-11 items-center sm:min-h-0 rounded-lg px-3 py-1.5 text-sm font-semibold text-white" style={{ backgroundColor: "var(--brand)" }}>Connect Google →</Link>
        </div>
      )}

      <div className="grid gap-6 lg:grid-cols-[320px_1fr]">
        {/* QR card */}
        <div className="rounded-2xl p-5 flex flex-col items-center text-center" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
          <div ref={qrWrap} className="rounded-xl bg-white p-4">
            {landingUrl ? (
              <QRCodeCanvas value={landingUrl} size={196} marginSize={2} level="M" />
            ) : (
              <div className="h-[196px] w-[196px] animate-pulse rounded bg-slate-200" />
            )}
          </div>
          <div className="mt-4 flex w-full flex-col gap-2">
            <button onClick={download} disabled={!landingUrl} className="rounded-xl px-4 py-2.5 text-sm font-semibold text-white disabled:opacity-50" style={{ backgroundColor: "var(--brand)" }}>Download QR (PNG)</button>
            <button onClick={copy} disabled={!landingUrl} className="rounded-xl px-4 py-2.5 text-sm font-medium disabled:opacity-50" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>{copied ? "Copied ✓" : "Copy review link"}</button>
          </div>
          {landingUrl && (
            <a href={landingUrl} target="_blank" rel="noreferrer" className="mt-3 break-all text-xs" style={{ color: "var(--text-muted)" }}>{landingUrl}</a>
          )}
        </div>

        {/* Metrics + tips */}
        <div className="space-y-6">
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
            <Stat label="QR scans" value={stats?.scans ?? 0} />
            <Stat label="Responses" value={stats?.responses ?? 0} />
            <Stat label="Avg rating" value={stats ? (stats.avg_rating ? stats.avg_rating.toFixed(1) : "—") : "—"} accent="#7b42e5" />
            <Stat label="Sent to Google" value={stats?.google_routed ?? 0} accent="var(--emerald)" />
            <Stat label="Private feedback" value={stats?.feedback ?? 0} />
            <Stat label="Conversion" value={stats ? `${Math.round((stats.conversion || 0) * 100)}%` : "—"} />
          </div>

          <div className="rounded-2xl p-5" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
            <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Where to place your QR</h2>
            <ul className="mt-3 space-y-2 text-sm" style={{ color: "var(--text-secondary)" }}>
              <li>🧾 On receipts / bills</li>
              <li>🪑 A small card on the counter or each table</li>
              <li>🚪 At the exit, with a friendly &ldquo;How did we do? Scan to review!&rdquo;</li>
            </ul>
            <p className="mt-3 text-xs" style={{ color: "var(--text-muted)" }}>
              Every customer is invited to review on Google. Anyone who prefers to tell you privately can — that lands in <Link href="/reviews/feedback" style={{ color: "var(--brand)" }}>Feedback</Link>.
            </p>
          </div>
        </div>
      </div>
    </div>
  );
}

function Stat({ label, value, accent }: { label: string; value: number | string; accent?: string }) {
  return (
    <div className="rounded-2xl p-4" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      <p className="text-2xl font-bold" style={{ color: accent || "var(--text-primary)" }}>{value}</p>
      <p className="text-xs mt-0.5" style={{ color: "var(--text-muted)" }}>{label}</p>
    </div>
  );
}
