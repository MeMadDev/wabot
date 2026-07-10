"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { api, storeUrl, type Site } from "@/lib/api";
import { storefrontUrl } from "@/lib/config";

export default function WebsiteOverview() {
  const router = useRouter();
  const [site, setSite] = useState<Site | null>(null);
  const [loading, setLoading] = useState(true);
  const [copied, setCopied] = useState(false);
  const [deleting, setDeleting] = useState(false);

  const startOver = async () => {
    if (!confirm("Delete this website and start over with a new template? This can't be undone.")) return;
    setDeleting(true);
    try {
      await api.deleteWebsite();
      router.push("/website/new");
    } catch (e) {
      alert((e as Error).message);
      setDeleting(false);
    }
  };

  useEffect(() => {
    api.getWebsite()
      .then(setSite)
      .catch(() => setSite(null))
      .finally(() => setLoading(false));
  }, []);

  const liveUrl = site?.slug ? storefrontUrl(site.slug) : "";
  const visitUrl = site?.slug ? storeUrl(site.slug) : "";
  // Landing sites (config.kind === "landing") read for their goal — WhatsApp enquiries —
  // instead of a store's product/order framing. Absent/"" ⇒ today's exact store copy.
  const landing = site?.config.kind === "landing";

  const copy = () => {
    if (!liveUrl) return;
    navigator.clipboard.writeText(liveUrl);
    setCopied(true);
    setTimeout(() => setCopied(false), 1500);
  };

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-4xl mx-auto animate-fade-up">
      <div className="mb-8 flex items-start justify-between gap-4">
        <div>
          <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>Website</p>
          <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Your website</h1>
        </div>
        {site?.exists && (
          <Link href="/website/editor" className="rounded-xl px-4 py-2.5 text-sm font-semibold text-white" style={{ backgroundColor: "var(--brand)" }}>
            Edit site
          </Link>
        )}
      </div>

      {loading ? (
        <p className="text-sm" style={{ color: "var(--text-muted)" }}>Loading…</p>
      ) : !site?.exists ? (
        // Empty state — no site yet
        <div className="rounded-2xl p-10 text-center" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
          <div className="mx-auto mb-5 grid h-14 w-14 place-items-center rounded-2xl" style={{ backgroundColor: "var(--brand-soft)" }}>
            <span className="text-2xl">🌐</span>
          </div>
          <h2 className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>Build your website in minutes</h2>
          <p className="mx-auto mt-2 max-w-md text-sm leading-relaxed" style={{ color: "var(--text-secondary)" }}>
            Pick a style, describe your business (or speak it 🎤), choose colours, and let AI build a
            complete site — populated with your products and wired to your WhatsApp.
          </p>
          <Link href="/website/new" className="mt-6 inline-block rounded-xl px-6 py-3 text-sm font-semibold text-white" style={{ backgroundColor: "var(--brand)" }}>
            ✨ Create my website
          </Link>
        </div>
      ) : (
        <div className="space-y-5">
          {/* Status card */}
          <div className="rounded-2xl p-6" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
            <div className="flex items-center justify-between gap-4">
              <div>
                <div className="flex items-center gap-2">
                  <span className="h-2.5 w-2.5 rounded-full" style={{ backgroundColor: site.published ? "var(--emerald)" : "var(--text-muted)" }} />
                  <span className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>
                    {site.published ? "Published & live" : "Draft — not published yet"}
                  </span>
                </div>
                <p className="mt-1 text-sm" style={{ color: "var(--text-muted)" }}>{site.config.business.name}</p>
                {landing && (
                  <p className="mt-1 text-xs" style={{ color: "var(--text-muted)" }}>
                    Landing page — its job is to bring you enquiries on WhatsApp.
                  </p>
                )}
              </div>
            </div>

            {site.published && site.slug ? (
              <div className="mt-5">
                <label className="text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Live address</label>
                <div className="mt-2 flex items-center gap-2">
                  <div className="flex-1 truncate rounded-xl px-4 py-2.5 text-sm" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)", color: "var(--brand)" }}>
                    {liveUrl}
                  </div>
                  <button onClick={copy} className="rounded-xl px-4 py-2.5 text-sm font-medium" style={{ backgroundColor: "var(--bg-app)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>
                    {copied ? "Copied ✓" : "Copy"}
                  </button>
                  <a href={visitUrl} target="_blank" rel="noreferrer" className="rounded-xl px-4 py-2.5 text-sm font-medium text-white" style={{ backgroundColor: "var(--brand)" }}>
                    Visit ↗
                  </a>
                </div>
                <p className="mt-2 text-xs" style={{ color: "var(--text-muted)" }}>
                  {landing
                    ? "Your website is live at this address. Share it to get enquiries on WhatsApp."
                    : "Your store is live at this address. Share it with customers."}
                </p>
              </div>
            ) : (
              <div className="mt-5 flex items-center gap-3">
                <Link href="/website/editor" className="rounded-xl px-4 py-2.5 text-sm font-semibold text-white" style={{ backgroundColor: "var(--brand)" }}>
                  Open editor & publish
                </Link>
                <span className="text-xs" style={{ color: "var(--text-muted)" }}>Publish from inside the editor when you're ready.</span>
              </div>
            )}
          </div>

          {/* Quick facts */}
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
            <Stat label="Template" value={site.template.replace(/-/g, " ")} />
            <Stat label="Sections" value={String(site.config.sections.length)} />
            <Stat label="Status" value={site.published ? "Live" : "Draft"} />
          </div>

          {/* Start over — delete & try another template */}
          <div className="flex items-center justify-between gap-4 rounded-2xl p-5" style={{ backgroundColor: "var(--bg-card)", border: "1px solid rgba(248,113,113,0.25)" }}>
            <div>
              <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Want a different look?</p>
              <p className="text-xs mt-0.5" style={{ color: "var(--text-muted)" }}>Delete this website and start fresh with another template.</p>
            </div>
            <button
              onClick={startOver}
              disabled={deleting}
              className="shrink-0 rounded-xl px-4 py-2.5 text-sm font-semibold transition-all disabled:opacity-40"
              style={{ backgroundColor: "rgba(248,113,113,0.12)", color: "#f87171", border: "1px solid rgba(248,113,113,0.3)" }}
            >
              {deleting ? "Deleting…" : "Start over"}
            </button>
          </div>
        </div>
      )}
    </div>
  );
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-xl p-4" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      <div className="text-xs uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>{label}</div>
      <div className="mt-1 text-sm font-semibold capitalize" style={{ color: "var(--text-primary)" }}>{value}</div>
    </div>
  );
}
