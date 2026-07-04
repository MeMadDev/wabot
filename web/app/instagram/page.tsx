"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { api, type InstagramFunnel } from "@/lib/api";
import { Callout } from "@/components/Guidance";

/* ── Instagram icon (matches the sidebar/teaser glyph) ─────────────────────── */
function IconInstagram({ className }: { className?: string }) {
  return (
    <svg className={className} fill="currentColor" viewBox="0 0 24 24">
      <path d="M12 2.163c3.204 0 3.584.012 4.85.07 3.252.148 4.771 1.691 4.919 4.919.058 1.265.069 1.645.069 4.849 0 3.205-.012 3.584-.069 4.849-.149 3.225-1.664 4.771-4.919 4.919-1.266.058-1.644.07-4.85.07-3.204 0-3.584-.012-4.849-.07-3.26-.149-4.771-1.699-4.919-4.92-.058-1.265-.07-1.644-.07-4.849 0-3.204.013-3.583.07-4.849.149-3.227 1.664-4.771 4.919-4.919 1.266-.057 1.645-.069 4.849-.069zM12 0C8.741 0 8.333.014 7.053.072 2.695.272.273 2.69.073 7.052.014 8.333 0 8.741 0 12c0 3.259.014 3.668.072 4.948.2 4.358 2.618 6.78 6.98 6.98C8.333 23.986 8.741 24 12 24c3.259 0 3.668-.014 4.948-.072 4.354-.2 6.782-2.618 6.979-6.98.059-1.28.073-1.689.073-4.948 0-3.259-.014-3.667-.072-4.947-.196-4.354-2.617-6.78-6.979-6.98C15.668.014 15.259 0 12 0zm0 5.838a6.162 6.162 0 100 12.324 6.162 6.162 0 000-12.324zM12 16a4 4 0 110-8 4 4 0 010 8zm6.406-11.845a1.44 1.44 0 100 2.881 1.44 1.44 0 000-2.881z" />
    </svg>
  );
}

type Status = { enabled: boolean; connected: boolean; handle?: string; expires_at?: string; status?: string };

const TABS = [
  { key: "overview", label: "Overview" },
  { key: "connect", label: "Connect" },
  { key: "funnels", label: "Comment funnels" },
] as const;
type TabKey = (typeof TABS)[number]["key"];

export default function Instagram() {
  const [status, setStatus] = useState<Status | null>(null);
  const [tab, setTab] = useState<TabKey>("overview");
  const [botId, setBotId] = useState<string | null>(null);

  const loadStatus = useCallback(() => {
    api.instagramStatus()
      .then(setStatus)
      .catch(() => setStatus({ enabled: false, connected: false }));
  }, []);

  useEffect(() => {
    loadStatus();
    // Conversations live on the WhatsApp bot — grab one to deep-link into its
    // chats filtered to Instagram.
    api.listBots().then((bots) => {
      const b = bots.find((x) => !x.disabled) ?? bots[0];
      if (b?.id) setBotId(b.id);
    }).catch(() => {});
    // Meta lands the browser back on /instagram?connected=1 after OAuth.
    try {
      if (new URLSearchParams(window.location.search).get("connected") === "1") {
        setTab("connect");
        window.history.replaceState(null, "", "/instagram");
      }
    } catch {}
  }, [loadStatus]);

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-5xl mx-auto animate-fade-up">
      {/* Header */}
      <div className="mb-6 flex items-start gap-4">
        <div
          className="w-12 h-12 rounded-2xl flex items-center justify-center shrink-0"
          style={{ background: "linear-gradient(135deg, rgba(139,92,246,0.2), rgba(236,72,153,0.2))" }}
        >
          <IconInstagram className="w-6 h-6 text-pink-400" />
        </div>
        <div>
          <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>Instagram</p>
          <h1 className="text-2xl font-bold text-white">Instagram automation</h1>
          <p className="text-sm mt-1" style={{ color: "var(--text-secondary)" }}>
            SmartSeller answers your DMs and turns comments into customers — automatically, 24/7.
          </p>
        </div>
      </div>

      {/* Tabs (in-page; no new routes) */}
      <div className="flex gap-0.5 rounded-xl p-0.5 mb-6 w-full sm:w-fit" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
        {TABS.map((t) => {
          const on = tab === t.key;
          return (
            <button
              key={t.key}
              onClick={() => setTab(t.key)}
              className="flex-1 sm:flex-none rounded-lg px-4 py-2 text-sm font-semibold transition-all duration-150"
              style={on
                ? { backgroundColor: "var(--brand)", color: "#fff", boxShadow: "0 1px 2px rgba(0,0,0,0.15)" }
                : { backgroundColor: "transparent", color: "var(--text-muted)" }}
            >
              {t.label}
            </button>
          );
        })}
      </div>

      {tab === "overview" && <OverviewTab status={status} botId={botId} onConnectTab={() => setTab("connect")} />}
      {tab === "connect" && <ConnectTab status={status} onChanged={loadStatus} />}
      {tab === "funnels" && <FunnelsTab connected={!!status?.connected} configured={!!status?.enabled} />}
    </div>
  );
}

/* ── Overview ──────────────────────────────────────────────────────────────── */
function OverviewTab({ status, botId, onConnectTab }: { status: Status | null; botId: string | null; onConnectTab: () => void }) {
  if (!status) return <Skeleton />;

  if (status.connected) {
    return (
      <div className="space-y-4 max-w-2xl">
        <Card>
          <div className="flex items-start gap-3">
            <span className="mt-0.5 inline-grid h-9 w-9 place-items-center rounded-full shrink-0" style={{ backgroundColor: "rgba(16,185,129,0.12)" }}>
              <span className="h-2.5 w-2.5 rounded-full" style={{ backgroundColor: "#10b981" }} />
            </span>
            <div className="min-w-0">
              <p className="text-sm font-semibold text-white">SmartSeller is answering your Instagram DMs</p>
              <p className="text-sm mt-1" style={{ color: "var(--text-secondary)" }}>
                Every new DM gets an instant, on-brand reply — and comment funnels move people from your posts
                straight into a conversation. You stay in control; jump into any chat from Conversations.
              </p>
              {status.handle && (
                <div className="mt-3 inline-flex items-center gap-2 rounded-full px-3 py-1" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
                  <IconInstagram className="w-3.5 h-3.5 text-pink-400" />
                  <span className="text-sm font-medium text-white">@{status.handle}</span>
                </div>
              )}
            </div>
          </div>
        </Card>

        <div className="flex flex-wrap gap-3">
          {botId && (
            <Link
              href={`/bots/${botId}/chats?source=instagram`}
              className="rounded-xl px-4 py-2.5 text-sm font-semibold text-white transition-all hover:opacity-90"
              style={{ backgroundColor: "var(--brand)" }}
            >
              View Instagram conversations
            </Link>
          )}
          <button onClick={onConnectTab} className="rounded-xl px-4 py-2.5 text-sm font-semibold transition-all hover:bg-white/5" style={{ color: "var(--text-secondary)", border: "1px solid var(--border)" }}>
            Account &amp; settings
          </button>
        </div>
      </div>
    );
  }

  // Not connected — explain the value, point to Connect.
  return (
    <div className="space-y-4 max-w-2xl">
      <Card>
        <h2 className="text-lg font-bold text-white mb-2">Turn Instagram followers into customers</h2>
        <p className="text-sm mb-5 leading-relaxed" style={{ color: "var(--text-secondary)" }}>
          Instagram is where Indian customers discover small businesses — but DMs are a dead end.
          Connect your account and SmartSeller bridges Instagram discovery straight into a sale.
        </p>
        <div className="space-y-3">
          {[
            { icon: "💬", label: "Comment a keyword → auto-DM with your catalogue or booking link" },
            { icon: "📩", label: "Every new DM gets an instant, on-brand reply" },
            { icon: "⚡", label: "Answers 24/7 so no enquiry goes cold" },
            { icon: "🔄", label: "Catalogue stays in sync with your SmartSeller dashboard" },
          ].map((f) => (
            <div key={f.label} className="flex items-start gap-3">
              <span className="text-lg shrink-0">{f.icon}</span>
              <span className="text-sm" style={{ color: "var(--text-secondary)" }}>{f.label}</span>
            </div>
          ))}
        </div>
      </Card>
      <button
        onClick={onConnectTab}
        className="rounded-xl px-4 py-2.5 text-sm font-semibold text-white transition-all hover:opacity-90"
        style={{ backgroundColor: "var(--brand)" }}
      >
        Connect Instagram
      </button>
    </div>
  );
}

/* ── Connect ───────────────────────────────────────────────────────────────── */
function ConnectTab({ status, onChanged }: { status: Status | null; onChanged: () => void }) {
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");

  if (!status) return <Skeleton />;

  // Belt-and-suspenders: even an entitled workspace can't act until the server's
  // IG integration is configured (mirrors EmbeddedSignup hiding when !enabled).
  if (!status.enabled) {
    return (
      <div className="max-w-2xl">
        <Callout title="Instagram connect — setup pending" tone="warn">
          One-click Instagram connect isn&apos;t available on your account just yet. We&apos;re rolling it out —
          you&apos;ll be able to link your Instagram Business account here as soon as it&apos;s live. Nothing for
          you to do right now.
        </Callout>
      </div>
    );
  }

  const connect = async () => {
    setBusy(true);
    setErr("");
    try {
      const { url } = await api.instagramConnect();
      window.location.href = url; // hand off to Meta's OAuth
    } catch (e) {
      setErr((e as Error).message || "Couldn't start the Instagram connect flow.");
      setBusy(false);
    }
  };

  const disconnect = async () => {
    if (!confirm("Disconnect Instagram? SmartSeller will stop answering your DMs and comment funnels.")) return;
    setBusy(true);
    setErr("");
    try {
      await api.instagramDisconnect();
      onChanged();
    } catch (e) {
      setErr((e as Error).message || "Couldn't disconnect.");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="space-y-4 max-w-2xl">
      {status.connected ? (
        <Card>
          <div className="flex items-start justify-between gap-4 flex-wrap">
            <div className="min-w-0">
              <div className="flex items-center gap-2">
                <span className="h-2 w-2 rounded-full" style={{ backgroundColor: "#10b981" }} />
                <p className="text-sm font-semibold text-white">Connected</p>
              </div>
              {status.handle && (
                <p className="text-sm mt-1" style={{ color: "var(--text-secondary)" }}>
                  Linked to <span className="font-medium text-white">@{status.handle}</span>
                </p>
              )}
              {status.expires_at && (
                <p className="text-xs mt-1" style={{ color: "var(--text-muted)" }}>
                  Access valid until {new Date(status.expires_at).toLocaleDateString()}
                </p>
              )}
            </div>
            <button
              onClick={disconnect}
              disabled={busy}
              className="shrink-0 rounded-xl px-4 py-2.5 text-sm font-semibold transition-all hover:bg-red-400/10 disabled:opacity-60"
              style={{ color: "#f87171", border: "1px solid rgba(248,113,113,0.3)" }}
            >
              {busy ? "Working…" : "Disconnect"}
            </button>
          </div>
        </Card>
      ) : (
        <Card>
          <p className="text-sm font-semibold text-white">Connect your Instagram</p>
          <p className="text-sm mt-1 mb-4" style={{ color: "var(--text-secondary)" }}>
            Link your Instagram Business or Creator account. Meta handles the login — we never see your
            password, and you can disconnect any time.
          </p>
          <button
            onClick={connect}
            disabled={busy}
            className="rounded-xl px-4 py-2.5 text-sm font-semibold text-white transition-all hover:opacity-90 disabled:opacity-60"
            style={{ background: "linear-gradient(135deg, #8b5cf6, #ec4899)" }}
          >
            {busy ? "Opening Instagram…" : "Connect with Instagram"}
          </button>
        </Card>
      )}
      {err && <p className="text-xs font-medium" style={{ color: "#f87171" }}>{err}</p>}
    </div>
  );
}

/* ── Comment funnels ───────────────────────────────────────────────────────── */
function FunnelsTab({ connected, configured }: { connected: boolean; configured: boolean }) {
  const [funnels, setFunnels] = useState<InstagramFunnel[] | null>(null);
  const [editing, setEditing] = useState<InstagramFunnel | null>(null);
  const [loadErr, setLoadErr] = useState(false);

  const load = useCallback(() => {
    api.listInstagramFunnels()
      .then((r) => { setFunnels(r.funnels ?? []); setLoadErr(false); })
      // Degrade gracefully while H-7's endpoints deploy (404 / not-ready → empty list).
      .catch(() => { setFunnels([]); setLoadErr(true); });
  }, []);

  useEffect(() => { load(); }, [load]);

  const blank: InstagramFunnel = { id: "", keyword: "", response: "", enabled: true };

  const save = async (f: InstagramFunnel) => {
    await api.saveInstagramFunnel({ id: f.id || undefined, keyword: f.keyword.trim(), response: f.response.trim(), enabled: f.enabled });
    setEditing(null);
    load();
  };
  const remove = async (id: string) => {
    if (!confirm("Delete this funnel?")) return;
    await api.deleteInstagramFunnel(id);
    load();
  };
  const toggle = async (f: InstagramFunnel) => {
    await api.saveInstagramFunnel({ id: f.id, keyword: f.keyword, response: f.response, enabled: !f.enabled });
    load();
  };

  return (
    <div className="space-y-4 max-w-3xl">
      {!configured && (
        <Callout title="Available once Instagram is live on your account" tone="warn">
          Comment funnels run as soon as your Instagram account is connected. You can draft them now —
          they&apos;ll start working the moment you connect.
        </Callout>
      )}
      {configured && !connected && (
        <Callout title="Connect Instagram to switch funnels on" tone="info">
          Your funnels are saved, but they only fire once your Instagram account is linked on the Connect tab.
        </Callout>
      )}

      <div className="flex items-center justify-between gap-3">
        <p className="text-sm" style={{ color: "var(--text-secondary)" }}>
          When someone comments a <span className="font-semibold text-white">keyword</span> on your posts,
          SmartSeller auto-DMs them your reply — turning a comment into a conversation.
        </p>
        <button
          onClick={() => setEditing(blank)}
          className="shrink-0 rounded-xl px-3.5 py-2 text-sm font-semibold text-white transition-all hover:opacity-90"
          style={{ backgroundColor: "var(--brand)" }}
        >
          New funnel
        </button>
      </div>

      {loadErr && (
        <p className="text-xs" style={{ color: "var(--text-muted)" }}>
          Funnels couldn&apos;t load right now — this feature is rolling out. Try again shortly.
        </p>
      )}

      {funnels === null ? (
        <Skeleton />
      ) : funnels.length === 0 ? (
        <div className="rounded-2xl p-8 text-center" style={{ backgroundColor: "var(--bg-card)", border: "1px dashed var(--border)" }}>
          <div className="mx-auto mb-3 inline-grid h-11 w-11 place-items-center rounded-2xl" style={{ backgroundColor: "rgba(236,72,153,0.1)" }}>
            <IconInstagram className="w-5 h-5 text-pink-400" />
          </div>
          <p className="text-sm font-semibold text-white">No comment funnels yet</p>
          <p className="text-sm mt-1 mx-auto max-w-md" style={{ color: "var(--text-muted)" }}>
            Create your first funnel: pick a keyword like <span className="font-medium text-white">PRICE</span>,
            write the DM SmartSeller should send, and anyone who comments it gets your reply automatically.
          </p>
          <button
            onClick={() => setEditing(blank)}
            className="mt-4 rounded-xl px-4 py-2 text-sm font-semibold text-white transition-all hover:opacity-90"
            style={{ backgroundColor: "var(--brand)" }}
          >
            Create a funnel
          </button>
        </div>
      ) : (
        <div className="space-y-2">
          {funnels.map((f) => (
            <div key={f.id} className="rounded-2xl p-4 flex items-start justify-between gap-4" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
              <div className="min-w-0">
                <div className="flex items-center gap-2 flex-wrap">
                  <span className="rounded-md px-2 py-0.5 text-xs font-bold" style={{ backgroundColor: "rgba(236,72,153,0.12)", color: "#ec4899" }}>
                    {f.keyword}
                  </span>
                  {!f.enabled && (
                    <span className="rounded-md px-2 py-0.5 text-[10px] font-semibold uppercase tracking-wide" style={{ backgroundColor: "var(--bg-app)", color: "var(--text-muted)" }}>
                      Paused
                    </span>
                  )}
                </div>
                <p className="text-sm mt-1.5 line-clamp-2" style={{ color: "var(--text-secondary)" }}>{f.response}</p>
              </div>
              <div className="flex items-center gap-1 shrink-0">
                <Toggle on={f.enabled} onClick={() => toggle(f)} />
                <button onClick={() => setEditing(f)} className="min-h-11 rounded-lg px-2.5 py-1.5 text-xs font-semibold transition-all hover:bg-white/5 sm:min-h-0" style={{ color: "var(--text-secondary)" }}>Edit</button>
                <button onClick={() => remove(f.id)} className="min-h-11 rounded-lg px-2.5 py-1.5 text-xs font-semibold transition-all hover:bg-red-400/10 sm:min-h-0" style={{ color: "#f87171" }}>Delete</button>
              </div>
            </div>
          ))}
        </div>
      )}

      {editing && <FunnelEditor initial={editing} onCancel={() => setEditing(null)} onSave={save} />}
    </div>
  );
}

function FunnelEditor({ initial, onCancel, onSave }: { initial: InstagramFunnel; onCancel: () => void; onSave: (f: InstagramFunnel) => Promise<void> }) {
  const [f, setF] = useState<InstagramFunnel>(initial);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const valid = f.keyword.trim().length > 0 && f.response.trim().length > 0;

  const submit = async () => {
    if (!valid) return;
    setBusy(true);
    setErr("");
    try {
      await onSave(f);
    } catch (e) {
      setErr((e as Error).message || "Couldn't save the funnel.");
      setBusy(false);
    }
  };

  return (
    <div className="fixed inset-0 z-[60] flex items-center justify-center p-4" style={{ backgroundColor: "rgba(8,14,28,0.72)", backdropFilter: "blur(3px)" }}>
      <div className="max-h-[90dvh] w-full max-w-md overflow-y-auto rounded-2xl p-6" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
        <p className="text-base font-bold text-white mb-4">{initial.id ? "Edit funnel" : "New comment funnel"}</p>

        <label className="block text-xs font-semibold mb-1.5" style={{ color: "var(--text-secondary)" }}>Comment keyword</label>
        <input
          value={f.keyword}
          onChange={(e) => setF({ ...f, keyword: e.target.value })}
          placeholder="e.g. PRICE"
          className="w-full rounded-xl px-3 py-2.5 text-sm text-white outline-none mb-1"
          style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}
        />
        <p className="text-xs mb-4" style={{ color: "var(--text-muted)" }}>When someone comments this word on any of your posts.</p>

        <label className="block text-xs font-semibold mb-1.5" style={{ color: "var(--text-secondary)" }}>Auto-DM reply</label>
        <textarea
          value={f.response}
          onChange={(e) => setF({ ...f, response: e.target.value })}
          rows={4}
          placeholder="Hi! Here's our catalogue 👉 https://…"
          className="w-full rounded-xl px-3 py-2.5 text-sm text-white outline-none resize-none"
          style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}
        />

        <label className="mt-4 flex items-center justify-between gap-3">
          <span className="text-sm font-medium text-white">Active</span>
          <Toggle on={f.enabled} onClick={() => setF({ ...f, enabled: !f.enabled })} />
        </label>

        {err && <p className="mt-3 text-xs font-medium" style={{ color: "#f87171" }}>{err}</p>}

        <div className="mt-6 flex justify-end gap-2">
          <button onClick={onCancel} className="min-h-11 rounded-xl px-4 py-2 text-sm font-semibold transition-all hover:bg-white/5 sm:min-h-0" style={{ color: "var(--text-secondary)" }}>Cancel</button>
          <button
            onClick={submit}
            disabled={!valid || busy}
            className="min-h-11 rounded-xl px-4 py-2 text-sm font-semibold text-white transition-all hover:opacity-90 disabled:opacity-50 sm:min-h-0"
            style={{ backgroundColor: "var(--brand)" }}
          >
            {busy ? "Saving…" : "Save funnel"}
          </button>
        </div>
      </div>
    </div>
  );
}

/* ── Small shared primitives ───────────────────────────────────────────────── */
function Card({ children }: { children: React.ReactNode }) {
  return (
    <div className="rounded-2xl p-5 sm:p-6" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      {children}
    </div>
  );
}

function Toggle({ on, onClick }: { on: boolean; onClick: () => void }) {
  return (
    <button
      type="button"
      onClick={onClick}
      role="switch"
      aria-checked={on}
      className="relative h-5 w-9 shrink-0 rounded-full transition-colors duration-150"
      style={{ backgroundColor: on ? "var(--brand)" : "var(--border)" }}
    >
      <span className="absolute top-0.5 h-4 w-4 rounded-full bg-white transition-all duration-150" style={{ left: on ? "1.125rem" : "0.125rem" }} />
    </button>
  );
}

function Skeleton() {
  return (
    <div className="space-y-3 max-w-2xl">
      {[0, 1].map((i) => (
        <div key={i} className="h-20 rounded-2xl animate-pulse" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }} />
      ))}
    </div>
  );
}
