"use client";

import { useEffect, useState } from "react";
import { api, type DeliveryAccount, type DeliveryPickup } from "@/lib/api";

const inputCls = "w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none transition-all";
const inputStyle = { backgroundColor: "var(--bg-app)", color: "var(--text-primary)", border: "1px solid var(--border)" };

// Parse an optional positive number from a dimension input ("" / 0 / junk → undefined).
function posNum(s: string): number | undefined {
  const n = parseFloat(s);
  return isFinite(n) && n > 0 ? n : undefined;
}

export default function Delivery() {
  const [isAdmin, setIsAdmin] = useState<boolean | null>(null);
  const [acc, setAcc] = useState<DeliveryAccount | null>(null);

  // write-only credentials
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  // pickup
  const [pickupLocation, setPickupLocation] = useState("");
  const [length, setLength] = useState("");
  const [breadth, setBreadth] = useState("");
  const [height, setHeight] = useState("");
  const [weight, setWeight] = useState("");

  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  const applyPickup = (p?: DeliveryPickup) => {
    setPickupLocation(p?.pickup_location || "");
    setLength(p?.length ? String(p.length) : "");
    setBreadth(p?.breadth ? String(p.breadth) : "");
    setHeight(p?.height ? String(p.height) : "");
    setWeight(p?.weight ? String(p.weight) : "");
  };

  const load = async () => {
    try {
      const a = await api.getDelivery();
      setAcc(a);
      applyPickup(a.pickup);
    } catch (e) {
      setMsg({ ok: false, text: (e as Error).message });
    }
  };
  useEffect(() => {
    api.adminMe().then((me) => {
      setIsAdmin(me.is_admin);
      if (me.is_admin) load();
    }).catch(() => setIsAdmin(false));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  if (isAdmin === false) {
    return (
      <div className="p-4 sm:p-6 lg:p-8 max-w-3xl mx-auto animate-fade-up">
        <div className="rounded-2xl p-10 text-center" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
          <p className="text-2xl mb-2">🚚</p>
          <h1 className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>Delivery — coming soon</h1>
          <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>We&apos;re finishing courier onboarding. You&apos;ll be able to connect a delivery partner here shortly.</p>
        </div>
      </div>
    );
  }
  if (isAdmin === null) return <div className="p-8 text-sm" style={{ color: "var(--text-muted)" }}>Loading…</div>;

  const connect = async () => {
    if (!pickupLocation.trim()) { setMsg({ ok: false, text: "Add your pickup location nickname first." }); return; }
    if (!acc?.connected && (!email.trim() || !password.trim())) {
      setMsg({ ok: false, text: "Enter your Shiprocket API user email and password to connect." });
      return;
    }
    setBusy(true); setMsg(null);
    try {
      const pickup: DeliveryPickup = {
        pickup_location: pickupLocation.trim(),
        length: posNum(length), breadth: posNum(breadth), height: posNum(height), weight: posNum(weight),
      };
      const a = await api.saveDelivery({ email: email.trim(), password: password.trim(), pickup });
      setAcc(a);
      applyPickup(a.pickup);
      setPassword("");
      setMsg({ ok: true, text: acc?.connected ? "Saved." : "Shiprocket connected ✓" });
    } catch (e) {
      setMsg({ ok: false, text: (e as Error).message });
    } finally {
      setBusy(false);
    }
  };

  const regenerate = async () => {
    if (!confirm("Rotate the webhook token? You'll need to paste the new URL into Shiprocket again.")) return;
    setBusy(true); setMsg(null);
    try {
      const r = await api.regenerateDeliveryWebhook();
      setAcc((a) => (a ? { ...a, webhook_url: r.webhook_url, webhook_token: r.webhook_token } : a));
      setMsg({ ok: true, text: "New webhook token generated — re-paste it into Shiprocket." });
    } catch (e) {
      setMsg({ ok: false, text: (e as Error).message });
    } finally {
      setBusy(false);
    }
  };

  const disconnect = async () => {
    if (!confirm("Disconnect Shiprocket? New orders won't create courier labels until you reconnect.")) return;
    setBusy(true); setMsg(null);
    try {
      await api.deleteDelivery();
      setAcc(null);
      setEmail(""); setPassword("");
      applyPickup(undefined);
    } catch (e) {
      setMsg({ ok: false, text: (e as Error).message });
    } finally {
      setBusy(false);
    }
  };

  const live = !!acc?.enabled && !!acc?.connected;

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-3xl mx-auto animate-fade-up space-y-6">
      <div>
        <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>Commerce</p>
        <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Delivery</h1>
        <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>
          Connect <span style={{ color: "var(--text-primary)" }}>Shiprocket</span> to create courier labels straight from an order and
          keep the customer updated on WhatsApp as the parcel moves.
        </p>
      </div>

      {/* Status banner */}
      <div className="flex items-center gap-3 rounded-2xl px-4 py-3" style={{ backgroundColor: live ? "var(--success-soft)" : "var(--brand-soft)", border: "1px solid var(--border)" }}>
        <span className="text-lg">{live ? "✅" : "🚚"}</span>
        <p className="text-sm" style={{ color: "var(--text-secondary)" }}>
          {live
            ? "Shiprocket is live — confirmed orders can be shipped with one tap."
            : acc?.connected
              ? "Connected. Finish your pickup details, then ship an order."
              : "Not connected — orders won't create courier labels yet."}
        </p>
      </div>

      {/* Guide */}
      <details className="rounded-2xl p-4" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
        <summary className="cursor-pointer text-sm font-semibold" style={{ color: "var(--text-primary)" }}>How to get your Shiprocket API user</summary>
        <ol className="mt-3 space-y-2 pl-5 text-sm list-decimal" style={{ color: "var(--text-secondary)" }}>
          <li>Create an account at <a href="https://www.shiprocket.in" target="_blank" rel="noreferrer" style={{ color: "var(--brand)" }}>shiprocket.in</a> and complete KYC.</li>
          <li>Go to <b>Settings → API → Configure</b> and <b>create an API user</b>. This is a separate email + password from your Shiprocket login.</li>
          <li>Under <b>Settings → Company → Pickup Addresses</b>, add a pickup address and note its <b>nickname</b> — enter the exact nickname below.</li>
          <li>Paste the API user email, password and pickup nickname below, then <b>Connect</b>.</li>
          <li>Copy the <b>Webhook URL</b> + token below into <b>Settings → API → Webhooks</b> so tracking updates flow back automatically.</li>
        </ol>
      </details>

      {/* Connect form */}
      <div className="space-y-4 rounded-2xl p-5" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
        <p className="text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Shiprocket API user</p>
        <Labeled label="API user email">
          <input className={inputCls} style={inputStyle} type="email" placeholder="api-user@yourstore.com" value={email} onChange={(e) => setEmail(e.target.value)} />
        </Labeled>
        <Labeled label="API user password">
          <input className={inputCls} style={inputStyle} type="password" placeholder={acc?.connected ? "•••••••• (saved — leave blank to keep)" : "Your API user password"} value={password} onChange={(e) => setPassword(e.target.value)} />
        </Labeled>

        <div className="pt-1 border-t" style={{ borderColor: "var(--border)" }} />
        <p className="text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Pickup</p>
        <Labeled label="Pickup location nickname">
          <input className={inputCls} style={inputStyle} placeholder="e.g. Main Store" value={pickupLocation} onChange={(e) => setPickupLocation(e.target.value)} />
          <p className="mt-1 text-xs" style={{ color: "var(--text-muted)" }}>Must match a pickup address nickname registered in Shiprocket.</p>
        </Labeled>

        <div>
          <label className="mb-1.5 block text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Default package size <span className="normal-case font-normal" style={{ color: "var(--text-muted)" }}>(optional)</span></label>
          <div className="grid grid-cols-2 sm:grid-cols-4 gap-2">
            <DimInput label="Length" unit="cm" value={length} onChange={setLength} />
            <DimInput label="Breadth" unit="cm" value={breadth} onChange={setBreadth} />
            <DimInput label="Height" unit="cm" value={height} onChange={setHeight} />
            <DimInput label="Weight" unit="kg" value={weight} onChange={setWeight} />
          </div>
          <p className="mt-1.5 text-xs" style={{ color: "var(--text-muted)" }}>Used as a fallback when an order has no package dimensions.</p>
        </div>

        {msg && <p className="text-sm" style={{ color: msg.ok ? "var(--emerald)" : "var(--danger)" }}>{msg.text}</p>}

        <div className="flex flex-wrap items-center gap-3 pt-1">
          <button onClick={connect} disabled={busy} className="rounded-xl px-4 py-2.5 text-sm font-semibold text-white disabled:opacity-50" style={{ backgroundColor: "var(--brand)" }}>
            {busy ? "Saving…" : acc?.connected ? "Save changes" : "Connect Shiprocket"}
          </button>
          {acc?.connected && (
            <button onClick={disconnect} disabled={busy} className="ml-auto inline-flex min-h-11 items-center sm:min-h-0 text-xs font-medium" style={{ color: "var(--danger)" }}>Disconnect Shiprocket</button>
          )}
        </div>
      </div>

      {/* Webhook card — only once connected */}
      {acc?.connected && acc.webhook_url && (
        <div className="space-y-4 rounded-2xl p-5" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
          <div className="flex items-start justify-between gap-3">
            <div>
              <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Tracking webhook</p>
              <p className="mt-0.5 text-xs" style={{ color: "var(--text-muted)" }}>Paste these into Shiprocket → Settings → API → Webhooks.</p>
            </div>
            <button onClick={regenerate} disabled={busy} className="shrink-0 rounded-lg px-3 py-1.5 text-xs font-medium disabled:opacity-50" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>Regenerate</button>
          </div>
          <Labeled label="Webhook URL">
            <ReadonlyCopy value={acc.webhook_url} />
          </Labeled>
          {acc.webhook_token && (
            <Labeled label="Webhook token">
              <ReadonlyCopy value={acc.webhook_token} />
            </Labeled>
          )}
        </div>
      )}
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

function DimInput({ label, unit, value, onChange }: { label: string; unit: string; value: string; onChange: (v: string) => void }) {
  return (
    <div className="relative">
      <input
        type="number" min="0" step="0.1" inputMode="decimal"
        className="w-full rounded-xl pl-3 pr-9 py-2.5 text-sm focus:outline-none transition-all"
        style={inputStyle}
        placeholder={label} value={value} onChange={(e) => onChange(e.target.value)}
      />
      <span className="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-xs" style={{ color: "var(--text-muted)" }}>{unit}</span>
    </div>
  );
}

// ReadonlyCopy — a read-only field + copy button (same pattern as the dashboard link).
function ReadonlyCopy({ value }: { value: string }) {
  const [copied, setCopied] = useState(false);
  const copy = () => { navigator.clipboard?.writeText(value); setCopied(true); setTimeout(() => setCopied(false), 1500); };
  return (
    <div className="flex gap-2">
      <input className="w-full rounded-xl px-3 py-2.5 font-mono text-xs focus:outline-none" style={inputStyle} readOnly value={value} onFocus={(e) => e.target.select()} />
      <button onClick={copy} className="shrink-0 rounded-xl px-3 text-sm font-medium transition-all" style={{ backgroundColor: copied ? "var(--success-soft)" : "var(--bg-hover)", color: copied ? "var(--success)" : "var(--text-secondary)", border: "1px solid var(--border)" }}>
        {copied ? "Copied ✓" : "Copy"}
      </button>
    </div>
  );
}
