"use client";

import { useMemo, useState } from "react";
import { storeUrl, type EditableSite } from "@/lib/api";
import { ROOT_DOMAIN } from "@/lib/config";

// PublishModal — the go-live step (WEBSITE_V4 §A2). On first publish it collects the
// slug (the store address); afterwards it can update the address or take the site
// offline. Publishing atomically promotes the current draft → live (the page saves
// any pending edits first). The modal owns only the slug input; the page owns the API.

export default function PublishModal({
  site,
  onClose,
  onPublish,
  onUnpublish,
}: {
  site: EditableSite;
  onClose: () => void;
  onPublish: (slug: string) => Promise<void>;
  onUnpublish: () => Promise<void>;
}) {
  const suggested = useMemo(
    () => site.slug || site.config.business.name.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/(^-|-$)/g, "").slice(0, 40),
    [site],
  );
  const [slug, setSlug] = useState(suggested);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  const run = async (fn: () => Promise<void>) => {
    setBusy(true);
    setErr(null);
    try {
      await fn();
    } catch (e) {
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center p-4" style={{ backgroundColor: "rgba(0,0,0,0.7)" }} onClick={onClose}>
      <div className="w-full max-w-md space-y-4 rounded-2xl p-6" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }} onClick={(e) => e.stopPropagation()}>
        <h2 className="text-base font-bold" style={{ color: "var(--text-primary)" }}>
          {site.published ? "Publish your changes" : "Publish your website"}
        </h2>
        <p className="text-sm" style={{ color: "var(--text-muted)" }}>
          {site.published ? "Your latest edits will go live at this address:" : "Your site will be live at this address:"}
        </p>
        <div className="flex items-center rounded-xl px-3 py-2" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
          <input
            value={slug}
            onChange={(e) => setSlug(e.target.value.toLowerCase())}
            className="flex-1 bg-transparent text-base focus:outline-none"
            style={{ color: "var(--text-primary)" }}
          />
          <span className="text-base" style={{ color: "var(--text-muted)" }}>.{ROOT_DOMAIN}</span>
        </div>
        {!site.published && (
          <p className="rounded-xl px-3 py-2.5 text-xs leading-relaxed" style={{ backgroundColor: "var(--brand-soft)", color: "var(--text-secondary)" }}>
            Go live today — take Cash-on-Delivery orders right away. You can add online payments whenever you&apos;re ready.
          </p>
        )}
        {err && <p className="text-sm text-red-400">{err}</p>}
        {site.published && site.slug && (
          <a href={storeUrl(site.slug)} target="_blank" rel="noreferrer" className="block text-sm" style={{ color: "var(--brand)" }}>
            View live site ↗
          </a>
        )}
        <div className="flex items-center justify-between gap-3 pt-2">
          {site.published ? (
            <button onClick={() => run(onUnpublish)} disabled={busy} className="text-sm font-medium text-red-400 disabled:opacity-40">Unpublish</button>
          ) : <span />}
          <div className="flex gap-2">
            <button onClick={onClose} className="rounded-lg px-4 py-2 text-sm font-medium" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>Cancel</button>
            <button onClick={() => run(() => onPublish(slug))} disabled={busy} className="rounded-lg px-4 py-2 text-sm font-semibold text-white disabled:opacity-40" style={{ backgroundColor: "var(--brand)" }}>
              {busy ? "Publishing…" : site.published ? "Publish changes" : "Publish"}
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
