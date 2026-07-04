"use client";

import { useEffect, useState } from "react";
import { api, API_BASE, type PaymentAccount } from "@/lib/api";

const inputCls = "w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none transition-all";
const inputStyle = { backgroundColor: "var(--bg-app)", color: "var(--text-primary)", border: "1px solid var(--border)" };

export default function Payments() {
  const [isAdmin, setIsAdmin] = useState<boolean | null>(null);
  const [acc, setAcc] = useState<PaymentAccount | null>(null);
  const [slug, setSlug] = useState<string>("");
  const [keyId, setKeyId] = useState("");
  const [keySecret, setKeySecret] = useState("");
  const [webhookSecret, setWebhookSecret] = useState("");
  const [enabled, setEnabled] = useState(false);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  const load = async () => {
    try {
      const a = await api.getPaymentAccount();
      setAcc(a);
      setKeyId(a.key_id || "");
      setEnabled(a.enabled);
    } catch (e) { setMsg({ ok: false, text: (e as Error).message }); }
    try { const site = await api.getWebsite(); if (site.exists) setSlug(site.slug); } catch {}
  };
  useEffect(() => {
    api.adminMe().then((me) => {
      setIsAdmin(me.is_admin);
      if (me.is_admin) load();
    }).catch(() => setIsAdmin(false));
  }, []);

  const webhookUrl = slug ? `${API_BASE}/public/site/${slug}/razorpay/webhook` : "";

  if (isAdmin === false) {
    return (
      <div className="p-4 sm:p-6 lg:p-8 max-w-3xl mx-auto animate-fade-up">
        <div className="rounded-2xl p-10 text-center" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
          <p className="text-2xl mb-2">🔒</p>
          <h1 className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>Payments — coming soon</h1>
          <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>We&apos;re finishing payment-provider onboarding. You&apos;ll be able to connect your gateway here shortly.</p>
        </div>
      </div>
    );
  }
  if (isAdmin === null) return <div className="p-8 text-sm" style={{ color: "var(--text-muted)" }}>Loading…</div>;

  const save = async (nextEnabled = enabled) => {
    setBusy(true); setMsg(null);
    try {
      const a = await api.savePaymentAccount({
        provider: "razorpay", key_id: keyId.trim(),
        key_secret: keySecret.trim() || undefined,
        webhook_secret: webhookSecret.trim() || undefined,
        enabled: nextEnabled,
      });
      setAcc(a); setEnabled(a.enabled); setKeySecret(""); setWebhookSecret("");
      setMsg({ ok: true, text: "Saved." });
    } catch (e) { setMsg({ ok: false, text: (e as Error).message }); }
    finally { setBusy(false); }
  };

  const test = async () => {
    setBusy(true); setMsg(null);
    try {
      if (keyId.trim() || keySecret.trim()) await api.savePaymentAccount({ provider: "razorpay", key_id: keyId.trim(), key_secret: keySecret.trim() || undefined, enabled });
      const r = await api.testPaymentAccount();
      setMsg({ ok: r.ok, text: r.ok ? "Razorpay connected ✓" : (r.message || "Could not verify the keys.") });
      if (r.ok) { setKeySecret(""); load(); }
    } catch (e) { setMsg({ ok: false, text: (e as Error).message }); }
    finally { setBusy(false); }
  };

  const disconnect = async () => {
    if (!confirm("Disconnect Razorpay? Checkout falls back to the sandbox until you reconnect.")) return;
    setBusy(true);
    try { await api.deletePaymentAccount(); setKeyId(""); setKeySecret(""); setWebhookSecret(""); setEnabled(false); await load(); setMsg(null); }
    catch (e) { setMsg({ ok: false, text: (e as Error).message }); }
    finally { setBusy(false); }
  };

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-3xl mx-auto animate-fade-up space-y-6">
      <div>
        <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>Commerce</p>
        <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Payments</h1>
        <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>
          Connect your own <span style={{ color: "var(--text-primary)" }}>Razorpay</span> account so customers pay
          <span style={{ color: "var(--text-primary)" }}> you directly</span>. Until you connect, checkout uses a test sandbox.
        </p>
      </div>

      {/* Status banner */}
      <div className="flex items-center gap-3 rounded-2xl px-4 py-3" style={{ backgroundColor: acc?.enabled ? "rgba(16,185,129,0.1)" : "var(--brand-soft)", border: "1px solid var(--border)" }}>
        <span className="text-lg">{acc?.enabled ? "✅" : "💳"}</span>
        <p className="text-sm" style={{ color: "var(--text-secondary)" }}>
          {acc?.enabled ? "Razorpay is live — real payments are on." : acc?.connected ? "Keys saved. Test, then enable to go live." : "Not connected — checkout is in sandbox (test) mode."}
        </p>
      </div>

      {/* Guide */}
      <details className="rounded-2xl p-4" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
        <summary className="cursor-pointer text-sm font-semibold" style={{ color: "var(--text-primary)" }}>How to get your Razorpay keys</summary>
        <ol className="mt-3 space-y-2 pl-5 text-sm list-decimal" style={{ color: "var(--text-secondary)" }}>
          <li>Create a free account at <a href="https://razorpay.com" target="_blank" rel="noreferrer" style={{ color: "var(--brand)" }}>razorpay.com</a> (Test Mode works without KYC).</li>
          <li>Go to <b>Settings → API Keys → Generate Test Key</b>. Copy the <b>Key ID</b> (<span className="font-mono">rzp_test_…</span>) and <b>Key Secret</b>.</li>
          <li>Paste them below and click <b>Test connection</b>.</li>
          <li>Go to <b>Settings → Webhooks → Add New Webhook</b>, paste the <b>Webhook URL</b> below, set a <b>secret</b> (enter the same one below), and subscribe to <span className="font-mono">order.paid</span> + <span className="font-mono">payment.captured</span>.</li>
          <li><b>Enable</b> below to go live. Complete KYC in Razorpay and switch to Live keys when you&apos;re ready.</li>
        </ol>
      </details>

      {/* Form */}
      <div className="space-y-4 rounded-2xl p-5" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
        <Labeled label="Key ID">
          <input className={inputCls} style={inputStyle} placeholder="rzp_test_xxxxxxxx" value={keyId} onChange={(e) => setKeyId(e.target.value)} />
        </Labeled>
        <Labeled label="Key Secret">
          <input className={inputCls} style={inputStyle} type="password" placeholder={acc?.connected ? "•••••••• (saved — leave blank to keep)" : "Your key secret"} value={keySecret} onChange={(e) => setKeySecret(e.target.value)} />
        </Labeled>
        <Labeled label="Webhook Secret">
          <input className={inputCls} style={inputStyle} type="password" placeholder="The secret you set on the Razorpay webhook" value={webhookSecret} onChange={(e) => setWebhookSecret(e.target.value)} />
        </Labeled>

        {webhookUrl ? (
          <Labeled label="Webhook URL (paste into Razorpay)">
            <div className="flex gap-2">
              <input className={`${inputCls} font-mono text-xs`} style={inputStyle} readOnly value={webhookUrl} onFocus={(e) => e.target.select()} />
              <button onClick={() => navigator.clipboard?.writeText(webhookUrl)} className="shrink-0 rounded-xl px-3 text-sm font-medium" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>Copy</button>
            </div>
          </Labeled>
        ) : (
          <p className="text-xs" style={{ color: "var(--text-muted)" }}>Publish your website first to get a webhook URL.</p>
        )}

        {msg && <p className="text-sm" style={{ color: msg.ok ? "var(--emerald)" : "#f87171" }}>{msg.text}</p>}

        <div className="flex flex-wrap items-center gap-3 pt-1">
          <button onClick={() => save()} disabled={busy} className="rounded-xl px-4 py-2.5 text-sm font-semibold text-white disabled:opacity-50" style={{ backgroundColor: "var(--brand)" }}>Save</button>
          <button onClick={test} disabled={busy} className="rounded-xl px-4 py-2.5 text-sm font-medium disabled:opacity-50" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>Test connection</button>
          <label className="ml-auto flex items-center gap-2 text-sm" style={{ color: "var(--text-secondary)" }}>
            <input type="checkbox" checked={enabled} onChange={(e) => { setEnabled(e.target.checked); save(e.target.checked); }} disabled={busy || (!acc?.connected && !keySecret.trim())} />
            Enable live payments
          </label>
        </div>
        {acc?.connected && (
          <button onClick={disconnect} disabled={busy} className="inline-flex min-h-11 items-center sm:min-h-0 text-xs font-medium text-red-400">Disconnect Razorpay</button>
        )}
      </div>
    </div>
  );
}

function Labeled({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div>
      <label className="mb-1.5 block text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>{label}</label>
      {children}
    </div>
  );
}
