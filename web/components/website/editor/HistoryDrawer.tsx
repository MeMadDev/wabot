"use client";

import { useState } from "react";
import { type WebsiteVersion } from "@/lib/api";

// HistoryDrawer — the version history (WEBSITE_V4 §A3). A right drawer listing recent
// snapshots (publishes + autosaves, newest first). Restore = restore-to-DRAFT (never
// straight to live): it loads the snapshot into the working copy and the owner
// reviews, then publishes. Autosaves live under an expandable group.

function relTime(iso: string): string {
  const then = new Date(iso).getTime();
  if (Number.isNaN(then)) return "";
  const s = Math.max(0, Math.floor((Date.now() - then) / 1000));
  if (s < 60) return "just now";
  const m = Math.floor(s / 60);
  if (m < 60) return `${m} min ago`;
  const h = Math.floor(m / 60);
  if (h < 24) return `${h} hr ago`;
  const d = Math.floor(h / 24);
  if (d < 30) return `${d} day${d === 1 ? "" : "s"} ago`;
  return new Date(iso).toLocaleDateString();
}

function Row({ v, current, onRestore, busy }: { v: WebsiteVersion; current: boolean; onRestore: () => void; busy: boolean }) {
  const isPublish = v.kind === "publish";
  return (
    <div className="flex items-center justify-between gap-2 rounded-lg px-3 py-2.5" style={{ border: "1px solid var(--border)" }}>
      <div className="min-w-0">
        <div className="flex items-center gap-2">
          <span className="rounded-full px-2 py-0.5 text-[10px] font-bold uppercase tracking-wide" style={isPublish ? { backgroundColor: "rgba(35,180,134,0.15)", color: "var(--emerald)" } : { backgroundColor: "var(--bg-hover)", color: "var(--text-muted)" }}>
            {isPublish ? "Published" : "Autosave"}
          </span>
          {current && <span className="rounded-full px-2 py-0.5 text-[10px] font-semibold" style={{ backgroundColor: "var(--brand-soft)", color: "var(--brand)" }}>Current</span>}
        </div>
        <div className="mt-1 text-[11px]" style={{ color: "var(--text-muted)" }}>{relTime(v.created_at)}</div>
      </div>
      {!current && (
        <button onClick={onRestore} disabled={busy} className="shrink-0 rounded-lg px-3 py-1.5 text-xs font-semibold disabled:opacity-40" style={{ border: "1px solid var(--border)", color: "var(--text-secondary)" }}>
          {busy ? "…" : "Restore"}
        </button>
      )}
    </div>
  );
}

export default function HistoryDrawer({
  versions,
  loading,
  onClose,
  onRestore,
}: {
  versions: WebsiteVersion[];
  loading: boolean;
  onClose: () => void;
  onRestore: (versionId: string) => Promise<void>;
}) {
  const [busyId, setBusyId] = useState<string | null>(null);
  const [showAuto, setShowAuto] = useState(false);
  const publishes = versions.filter((v) => v.kind === "publish");
  const autosaves = versions.filter((v) => v.kind === "autosave");
  const currentId = publishes[0]?.id; // newest publish = the live one

  const restore = async (id: string) => {
    setBusyId(id);
    try { await onRestore(id); } finally { setBusyId(null); }
  };

  return (
    <div className="fixed inset-0 z-50 flex justify-end" style={{ backgroundColor: "rgba(0,0,0,0.5)" }} onClick={onClose}>
      <aside className="flex h-full w-full max-w-[420px] flex-col" style={{ backgroundColor: "var(--bg-card)", borderLeft: "1px solid var(--border)" }} onClick={(e) => e.stopPropagation()}>
        <div className="flex items-center justify-between border-b px-5 py-3.5" style={{ borderColor: "var(--border)" }}>
          <h3 className="text-sm font-bold" style={{ color: "var(--text-primary)" }}>Version history</h3>
          <button onClick={onClose} className="text-sm" style={{ color: "var(--text-muted)" }}>✕</button>
        </div>
        <div className="flex-1 space-y-2 overflow-y-auto p-4">
          {loading ? (
            <p className="text-sm" style={{ color: "var(--text-muted)" }}>Loading…</p>
          ) : versions.length === 0 ? (
            <div className="mt-8 text-center">
              <p className="text-sm" style={{ color: "var(--text-muted)" }}>No saved versions yet.</p>
              <p className="mt-1 text-[11px]" style={{ color: "var(--text-muted)" }}>Publishing and autosaves will show up here.</p>
            </div>
          ) : (
            <>
              {publishes.map((v) => (
                <Row key={v.id} v={v} current={v.id === currentId} busy={busyId === v.id} onRestore={() => restore(v.id)} />
              ))}
              {autosaves.length > 0 && (
                <div className="pt-1">
                  <button onClick={() => setShowAuto((s) => !s)} className="flex w-full items-center gap-1.5 py-1.5 text-xs font-medium" style={{ color: "var(--text-muted)" }}>
                    <span style={{ transform: showAuto ? "rotate(90deg)" : "none" }}>▸</span>
                    Autosaves ({autosaves.length})
                  </button>
                  {showAuto && (
                    <div className="mt-1 space-y-2">
                      {autosaves.map((v) => (
                        <Row key={v.id} v={v} current={false} busy={busyId === v.id} onRestore={() => restore(v.id)} />
                      ))}
                    </div>
                  )}
                </div>
              )}
            </>
          )}
        </div>
        <div className="border-t px-4 py-3" style={{ borderColor: "var(--border)" }}>
          <p className="text-[11px] leading-relaxed" style={{ color: "var(--text-muted)" }}>
            Restoring loads that version as a <span className="font-semibold" style={{ color: "var(--text-secondary)" }}>draft</span> — review it, then Publish to go live.
          </p>
        </div>
      </aside>
    </div>
  );
}
