"use client";

import { useCallback, useEffect, useState } from "react";
import { api, type StoreConnection, type DeliveryAccount, type DeliveryPickup } from "@/lib/api";

const inputCls = "w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none transition-all";
const inputStyle = { backgroundColor: "var(--bg-app)", color: "var(--text-primary)", border: "1px solid var(--border)" };

// Friendly, never-raw error copy mapped from the HTTP status (theme H). We branch
// on err.status (set by req()), never on the server's message string.
function statusOf(e: unknown): number {
  return (e as { status?: number })?.status ?? 0;
}
function connectError(e: unknown): string {
  switch (statusOf(e)) {
    case 400:
      return "That store address doesn't look right. Use your store's full https:// web address.";
    case 429:
      return "Too many attempts just now. Please wait a minute and try again.";
    case 502:
      return "We couldn't connect to your store. Check the URL is correct, your store is online, and the Consumer key and secret are right.";
    default:
      return "We couldn't connect to your store right now. Please try again.";
  }
}
function importError(e: unknown): string {
  switch (statusOf(e)) {
    case 400:
      return "Connect your store first, then import your products.";
    case 409:
      return "An import is already running — give it a moment to finish.";
    case 502:
      return "We couldn't reach your store to import. Check it's online and try again.";
    default:
      return "We couldn't import your products right now. Please try again.";
  }
}
function orderSyncError(e: unknown): string {
  switch (statusOf(e)) {
    case 400:
      return "Connect your store first, then sync your orders.";
    case 409:
      return "A sync is already running — give it a moment to finish.";
    case 502:
      return "We couldn't reach your store to sync orders. Check it's online and try again.";
    default:
      return "We couldn't sync your orders right now. Please try again.";
  }
}
function deliveryError(e: unknown): string {
  switch (statusOf(e)) {
    case 400:
      return "Please check your pickup nickname and package details, then try again.";
    case 401:
    case 403:
      return "Shiprocket didn't accept those API credentials. Double-check the API user email and password.";
    case 429:
      return "Too many attempts just now. Please wait a minute and try again.";
    case 502:
      return "We couldn't reach Shiprocket right now. Check your API user details and try again.";
    default:
      return "We couldn't save your delivery settings right now. Please try again.";
  }
}

// Parse an optional positive number from a dimension input ("" / 0 / junk → undefined).
function posNum(s: string): number | undefined {
  const n = parseFloat(s);
  return isFinite(n) && n > 0 ? n : undefined;
}

// Relative time ("2 hours ago") for the last-import line; the ISO string is the title.
function relTime(iso?: string): string {
  if (!iso) return "";
  const t = new Date(iso).getTime();
  if (!isFinite(t)) return "";
  const s = Math.round((Date.now() - t) / 1000);
  if (s < 60) return "just now";
  const m = Math.round(s / 60);
  if (m < 60) return `${m} minute${m === 1 ? "" : "s"} ago`;
  const h = Math.round(m / 60);
  if (h < 24) return `${h} hour${h === 1 ? "" : "s"} ago`;
  const d = Math.round(h / 24);
  return `${d} day${d === 1 ? "" : "s"} ago`;
}

// Show the host only when the full URL is long, so the summary stays tidy.
function shortUrl(u: string): string {
  try {
    if (u.length <= 34) return u.replace(/\/+$/, "");
    return new URL(u).host;
  } catch {
    return u;
  }
}

export default function Connections() {
  const [conns, setConns] = useState<StoreConnection[] | null>(null);
  const [pageError, setPageError] = useState(false);

  const load = useCallback(async () => {
    try {
      const r = await api.listConnections();
      setConns(r.connections ?? []);
      setPageError(false);
    } catch {
      setPageError(true);
    }
  }, []);

  useEffect(() => { load(); }, [load]);

  const woo = conns?.find((c) => c.platform === "woocommerce") ?? null;

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-3xl mx-auto animate-fade-up space-y-6">
      <div>
        <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>Storefronts &amp; fulfilment</p>
        <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Connections</h1>
        <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>
          Connect an existing online store to sync its products into your catalogue, website and WhatsApp replies — and a delivery partner to ship your orders, all in one place.
        </p>
      </div>

      {conns === null && !pageError && <PageSkeleton />}

      {pageError && (
        <div className="rounded-2xl p-8 text-center" style={{ backgroundColor: "var(--bg-card)", border: "1px dashed var(--border)" }}>
          <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>We couldn&apos;t load your connections right now.</p>
          <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>Please try again.</p>
          <button
            onClick={load}
            className="mt-4 rounded-xl px-4 py-2.5 text-sm font-semibold text-white transition-all hover:opacity-90"
            style={{ backgroundColor: "var(--brand)" }}
          >
            Retry
          </button>
        </div>
      )}

      {conns !== null && !pageError && (
        <>
          <WooCard conn={woo} onChanged={load} />
          <ShiprocketCard />
          <MorePlatforms />
        </>
      )}
    </div>
  );
}

/* ── WooCommerce card ───────────────────────────────────────────────────────── */
function WooCard({ conn, onChanged }: { conn: StoreConnection | null; onChanged: () => Promise<void> }) {
  const connected = !!conn?.connected;
  const hasImported = (conn?.imported_count ?? 0) > 0;

  // "form" is shown either on a first-time connect (user taps Connect store) or when a
  // connected merchant taps Edit connection to update rotated keys. Otherwise we show
  // the summary (connected) or the collapsed value line (not connected).
  const [showForm, setShowForm] = useState(false);

  const [siteUrl, setSiteUrl] = useState(conn?.site_url ?? "");
  const [key, setKey] = useState("");
  const [secret, setSecret] = useState("");
  const [busy, setBusy] = useState(false);
  const [importing, setImporting] = useState(false);
  const [syncing, setSyncing] = useState(false);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  // Keep the URL field in step with the loaded connection (e.g. on Reconnect).
  useEffect(() => { setSiteUrl(conn?.site_url ?? ""); }, [conn?.site_url]);

  const openForm = () => { setMsg(null); setShowForm(true); };
  const cancelForm = () => { setShowForm(false); setSecret(""); setKey(""); setMsg(null); };

  const connect = async () => {
    if (!siteUrl.trim()) { setMsg({ ok: false, text: "Enter your store's web address." }); return; }
    if (!/^https:\/\//i.test(siteUrl.trim())) { setMsg({ ok: false, text: "Use your store's https:// address." }); return; }
    if (!key.trim()) { setMsg({ ok: false, text: "Enter your WooCommerce Consumer key." }); return; }
    if (!connected && !secret.trim()) { setMsg({ ok: false, text: "Enter your WooCommerce Consumer secret." }); return; }
    setBusy(true); setMsg(null);
    try {
      await api.connectWoocommerce({ site_url: siteUrl.trim(), consumer_key: key.trim(), consumer_secret: secret.trim() });
      setSecret(""); setKey("");
      setShowForm(false);
      await onChanged();
      setMsg({ ok: true, text: "Store connected ✓" });
    } catch (e) {
      setMsg({ ok: false, text: connectError(e) });
    } finally {
      setBusy(false);
    }
  };

  const reimport = async () => {
    setImporting(true); setMsg(null);
    try {
      const r = await api.importWoocommerce();
      await onChanged();
      setMsg({ ok: true, text: `Imported ${r.imported} product${r.imported === 1 ? "" : "s"} ✓` });
    } catch (e) {
      setMsg({ ok: false, text: importError(e) });
    } finally {
      setImporting(false);
    }
  };

  const syncOrders = async () => {
    setSyncing(true); setMsg(null);
    try {
      const r = await api.syncWoocommerceOrders();
      setMsg({ ok: true, text: r.synced > 0
        ? (r.more
            ? `Synced ${r.synced} orders — more remain, click Sync again to continue`
            : `Synced ${r.synced} order${r.synced === 1 ? "" : "s"} into your Orders inbox ✓`)
        : "You're all caught up — no new orders to sync ✓" });
    } catch (e) {
      setMsg({ ok: false, text: orderSyncError(e) });
    } finally {
      setSyncing(false);
    }
  };

  const disconnect = async () => {
    if (!confirm("Disconnect WooCommerce? Imported products stay in your catalogue but will stop syncing.")) return;
    setBusy(true); setMsg(null);
    try {
      await api.disconnectWoocommerce();
      setSiteUrl(""); setKey(""); setSecret("");
      await onChanged();
    } catch (e) {
      setMsg({ ok: false, text: connectError(e) });
    } finally {
      setBusy(false);
    }
  };

  const pill = connected
    ? { bg: "var(--success-soft)", color: "var(--success)", label: "Connected ✓" }
    : { bg: "var(--bg-hover)", color: "var(--text-muted)", label: "Not connected" };

  return (
    <div className="rounded-2xl p-5 space-y-4" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      {/* Header */}
      <div className="flex items-start gap-3">
        <span className="grid h-10 w-10 shrink-0 place-items-center rounded-xl" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
          <IconWoo />
        </span>
        <div className="min-w-0 flex-1">
          <p className="text-base font-bold" style={{ color: "var(--text-primary)" }}>WooCommerce</p>
          <p className="text-xs mt-0.5" style={{ color: "var(--text-muted)" }}>Import products from your WooCommerce store.</p>
        </div>
        <span className="shrink-0 rounded-full px-2.5 py-1 text-[11px] font-semibold" style={{ backgroundColor: pill.bg, color: pill.color }}>
          {pill.label}
        </span>
      </div>

      {/* CONNECTED SUMMARY */}
      {connected && !showForm && (
        <div className="space-y-4">
          <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2 text-sm">
            <dt style={{ color: "var(--text-muted)" }}>Store</dt>
            <dd className="text-right sm:text-left">
              <a href={conn!.site_url} target="_blank" rel="noreferrer" className="font-medium hover:underline break-all" style={{ color: "var(--brand)" }}>
                {shortUrl(conn!.site_url)}
              </a>
            </dd>
            <dt style={{ color: "var(--text-muted)" }}>Products imported</dt>
            <dd className="text-right sm:text-left font-medium" style={{ color: conn!.imported_count > 0 ? "var(--text-primary)" : "var(--text-muted)" }}>
              {conn!.imported_count > 0 ? `${conn!.imported_count} product${conn!.imported_count === 1 ? "" : "s"}` : "None yet"}
            </dd>
            <dt style={{ color: "var(--text-muted)" }}>Last import</dt>
            <dd className="text-right sm:text-left font-medium" style={{ color: "var(--text-primary)" }} title={conn!.last_import_at ?? ""}>
              {conn!.last_import_at ? relTime(conn!.last_import_at) : "—"}
            </dd>
          </dl>

          {importing ? (
            <p className="flex items-center gap-2 text-xs font-medium" style={{ color: "var(--text-muted)" }}>
              <Spinner /> Importing your products…
            </p>
          ) : hasImported ? (
            <p className="flex items-center gap-2 text-xs font-medium" style={{ color: "var(--success)" }}>
              In sync
            </p>
          ) : (
            <p className="text-sm" style={{ color: "var(--text-secondary)" }}>
              Almost there — import your products to power your WhatsApp catalogue, website and replies.
            </p>
          )}

          {msg && <p className="text-sm" style={{ color: msg.ok ? "var(--success)" : "var(--danger)" }}>{msg.text}</p>}

          <div className="flex flex-wrap items-center gap-3 pt-1">
            <button
              onClick={reimport}
              disabled={importing || syncing || busy}
              className="rounded-xl px-4 py-2.5 text-sm font-semibold text-white transition-all hover:opacity-90 disabled:opacity-50"
              style={hasImported
                ? { backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }
                : { backgroundColor: "var(--brand)" }}
            >
              {importing ? "Importing…" : hasImported ? "Re-import products" : "Import products"}
            </button>
            <button
              onClick={openForm}
              disabled={busy || importing || syncing}
              className="rounded-xl px-4 py-2.5 text-sm font-semibold transition-all disabled:opacity-50"
              style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
            >
              Edit connection
            </button>
            <button
              onClick={disconnect}
              disabled={busy || importing || syncing}
              className="ml-auto inline-flex min-h-11 items-center text-xs font-medium disabled:opacity-50 sm:min-h-0"
              style={{ color: "var(--danger)" }}
            >
              Disconnect
            </button>
          </div>

          {/* ORDER SYNC — pull website orders into the Orders inbox (separate from the
              product import above; never messages the customer). */}
          <div className="rounded-xl p-4 space-y-3" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
            <div>
              <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Sync orders</p>
              <p className="text-xs mt-1 leading-relaxed" style={{ color: "var(--text-muted)" }}>
                Pull your store&apos;s orders into your <b>Orders</b>{" "}inbox and add customers with a phone number to your customer list.
                Syncing past orders does not message anyone — your customers won&apos;t get any WhatsApp notifications from this.
              </p>
            </div>

            {syncing && (
              <p className="flex items-center gap-2 text-xs font-medium" style={{ color: "var(--text-muted)" }}>
                <Spinner /> Syncing your orders…
              </p>
            )}

            <button
              onClick={syncOrders}
              disabled={syncing || importing || busy}
              className="inline-flex items-center gap-2 rounded-xl px-4 py-2.5 text-sm font-semibold transition-all hover:opacity-90 disabled:opacity-50"
              style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
            >
              {syncing && <Spinner />}
              {syncing ? "Syncing…" : "Sync orders now"}
            </button>
          </div>
        </div>
      )}

      {/* NOT CONNECTED — collapsed value line + CTA */}
      {!connected && !showForm && (
        <div className="space-y-4">
          <p className="text-sm" style={{ color: "var(--text-secondary)" }}>Paste your store&apos;s API keys and we&apos;ll pull your catalogue in.</p>
          {msg && <p className="text-sm" style={{ color: msg.ok ? "var(--success)" : "var(--danger)" }}>{msg.text}</p>}
          <button
            onClick={openForm}
            className="rounded-xl px-4 py-2.5 text-sm font-semibold text-white transition-all hover:opacity-90"
            style={{ backgroundColor: "var(--brand)" }}
          >
            Connect store
          </button>
          <details className="rounded-xl p-3" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
            <summary className="cursor-pointer text-sm font-semibold" style={{ color: "var(--text-primary)" }}>How to get your WooCommerce API keys</summary>
            <ol className="mt-3 space-y-2 pl-5 text-sm list-decimal" style={{ color: "var(--text-secondary)" }}>
              <li>In WordPress admin, go to <b>WooCommerce → Settings → Advanced → REST API</b>.</li>
              <li>Click <b>Add key</b> and set permissions to <b>Read</b> (Read is enough to import).</li>
              <li>Copy the <b>Consumer key</b> and <b>Consumer secret</b> — the secret is shown once.</li>
              <li>Paste your store URL and both keys below.</li>
            </ol>
          </details>
        </div>
      )}

      {/* CONNECT / RECONNECT FORM */}
      {showForm && (
        <div className="space-y-4">
          <Labeled label="Store URL">
            <input
              className={inputCls} style={inputStyle} type="url" inputMode="url"
              placeholder="https://yourstore.com" value={siteUrl} disabled={busy}
              onChange={(e) => setSiteUrl(e.target.value)}
            />
            <p className="mt-1 text-xs" style={{ color: "var(--text-muted)" }}>Your store&apos;s home address — https:// and the domain only.</p>
          </Labeled>
          <Labeled label="Consumer key">
            <input
              className={inputCls} style={inputStyle} autoComplete="off"
              placeholder="ck_xxxxxxxxxxxx" value={key} disabled={busy}
              onChange={(e) => setKey(e.target.value)}
            />
          </Labeled>
          <Labeled label="Consumer secret">
            <input
              className={inputCls} style={inputStyle} type="password" autoComplete="off"
              placeholder={connected ? "•••••••• (saved — leave blank to keep)" : "cs_xxxxxxxxxxxx"}
              value={secret} disabled={busy}
              onChange={(e) => setSecret(e.target.value)}
            />
            <p className="mt-1 text-xs" style={{ color: "var(--text-muted)" }}>Stored encrypted. We never show it again after saving.</p>
          </Labeled>

          {msg && <p className="text-sm" style={{ color: msg.ok ? "var(--success)" : "var(--danger)" }}>{msg.text}</p>}

          <div className="flex flex-wrap items-center gap-3 pt-1">
            <button
              onClick={connect}
              disabled={busy}
              className="rounded-xl px-4 py-2.5 text-sm font-semibold text-white transition-all hover:opacity-90 disabled:opacity-60"
              style={{ backgroundColor: "var(--brand)" }}
            >
              {busy ? "Connecting…" : "Connect store"}
            </button>
            <button
              onClick={cancelForm}
              disabled={busy}
              className="inline-flex min-h-11 items-center text-sm font-medium disabled:opacity-50 sm:min-h-0"
              style={{ color: "var(--text-secondary)" }}
            >
              Cancel
            </button>
          </div>
        </div>
      )}
    </div>
  );
}

/* ── Shiprocket delivery card ────────────────────────────────────────────────────
   Moved here from the retired standalone /delivery page. Same delivery client
   (getDelivery/saveDelivery/…), now self-serve for any workspace user. */
function ShiprocketCard() {
  const [acc, setAcc] = useState<DeliveryAccount | null>(null);
  const [loaded, setLoaded] = useState(false);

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

  const load = useCallback(async () => {
    try {
      const a = await api.getDelivery();
      setAcc(a);
      applyPickup(a.pickup);
    } catch (e) {
      // A never-connected workspace (404/no account) is the expected empty state —
      // treat as not connected. A real failure (500/network) is surfaced, not hidden
      // behind a misleading connect form.
      const status = (e as { status?: number })?.status;
      if (status && status !== 404) setMsg({ ok: false, text: "Couldn't load your delivery connection — refresh to try again." });
    } finally {
      setLoaded(true);
    }
  }, []);

  useEffect(() => { load(); }, [load]);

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
      setMsg({ ok: true, text: acc?.connected ? "Saved ✓" : "Shiprocket connected ✓" });
    } catch (e) {
      setMsg({ ok: false, text: deliveryError(e) });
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
      setMsg({ ok: false, text: deliveryError(e) });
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
      setMsg({ ok: true, text: "Shiprocket disconnected." });
    } catch (e) {
      setMsg({ ok: false, text: deliveryError(e) });
    } finally {
      setBusy(false);
    }
  };

  const connected = !!acc?.connected;
  const live = !!acc?.enabled && connected;

  const pill = connected
    ? { bg: "var(--success-soft)", color: "var(--success)", label: "Connected ✓" }
    : { bg: "var(--bg-hover)", color: "var(--text-muted)", label: "Not connected" };

  return (
    <div className="rounded-2xl p-5 space-y-4" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      {/* Header */}
      <div className="flex items-start gap-3">
        <span className="grid h-10 w-10 shrink-0 place-items-center rounded-xl" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
          <IconTruck />
        </span>
        <div className="min-w-0 flex-1">
          <p className="text-base font-bold" style={{ color: "var(--text-primary)" }}>Shiprocket</p>
          <p className="text-xs mt-0.5" style={{ color: "var(--text-muted)" }}>Create courier labels from an order and keep customers updated on WhatsApp.</p>
        </div>
        <span className="shrink-0 rounded-full px-2.5 py-1 text-[11px] font-semibold" style={{ backgroundColor: pill.bg, color: pill.color }}>
          {pill.label}
        </span>
      </div>

      {!loaded ? (
        <div className="h-16 rounded-xl animate-pulse" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }} />
      ) : (
        <>
          {/* Status line */}
          <p className="text-sm" style={{ color: "var(--text-secondary)" }}>
            {live
              ? "Shiprocket is live — confirmed orders can be shipped with one tap."
              : connected
                ? "Connected. Finish your pickup details, then ship an order."
                : "Not connected — orders won't create courier labels yet."}
          </p>

          {/* Guide */}
          <details className="rounded-xl p-3" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
            <summary className="cursor-pointer text-sm font-semibold" style={{ color: "var(--text-primary)" }}>How to get your Shiprocket API user</summary>
            <ol className="mt-3 space-y-2 pl-5 text-sm list-decimal" style={{ color: "var(--text-secondary)" }}>
              <li>Create an account at <a href="https://www.shiprocket.in" target="_blank" rel="noreferrer" style={{ color: "var(--brand)" }}>shiprocket.in</a> and complete KYC.</li>
              <li>Go to <b>Settings → API → Configure</b> and <b>create an API user</b>. This is a separate email + password from your Shiprocket login.</li>
              <li>Under <b>Settings → Company → Pickup Addresses</b>, add a pickup address and note its <b>nickname</b> — enter the exact nickname below.</li>
              <li>Paste the API user email, password and pickup nickname below, then <b>Connect</b>.</li>
              <li>Copy the <b>Webhook URL</b> + token below into <b>Settings → API → Webhooks</b> so tracking updates flow back automatically.</li>
            </ol>
          </details>

          {/* Credentials + pickup */}
          <div className="space-y-4">
            <p className="text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Shiprocket API user</p>
            <Labeled label="API user email">
              <input className={inputCls} style={inputStyle} type="email" placeholder="api-user@yourstore.com" value={email} disabled={busy} onChange={(e) => setEmail(e.target.value)} />
            </Labeled>
            <Labeled label="API user password">
              <input className={inputCls} style={inputStyle} type="password" placeholder={connected ? "•••••••• (saved — leave blank to keep)" : "Your API user password"} value={password} disabled={busy} onChange={(e) => setPassword(e.target.value)} />
            </Labeled>

            <div className="pt-1 border-t" style={{ borderColor: "var(--border)" }} />
            <p className="text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Pickup</p>
            <Labeled label="Pickup location nickname">
              <input className={inputCls} style={inputStyle} placeholder="e.g. Main Store" value={pickupLocation} disabled={busy} onChange={(e) => setPickupLocation(e.target.value)} />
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

            {msg && <p className="text-sm" style={{ color: msg.ok ? "var(--success)" : "var(--danger)" }}>{msg.text}</p>}

            <div className="flex flex-wrap items-center gap-3 pt-1">
              <button onClick={connect} disabled={busy} className="rounded-xl px-4 py-2.5 text-sm font-semibold text-white transition-all hover:opacity-90 disabled:opacity-50" style={{ backgroundColor: "var(--brand)" }}>
                {busy ? "Saving…" : connected ? "Save changes" : "Connect Shiprocket"}
              </button>
              {connected && (
                <button onClick={disconnect} disabled={busy} className="ml-auto inline-flex min-h-11 items-center text-xs font-medium disabled:opacity-50 sm:min-h-0" style={{ color: "var(--danger)" }}>Disconnect Shiprocket</button>
              )}
            </div>
          </div>

          {/* Webhook — only once connected */}
          {connected && acc?.webhook_url && (
            <div className="rounded-xl p-4 space-y-3" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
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
        </>
      )}
    </div>
  );
}

/* ── More platforms (coming soon) — reuses the Marketing teaser look ─────────── */
const FUTURE_PLATFORMS = [
  { icon: <IconShopify />, name: "Shopify", desc: "Sync your Shopify catalogue into WhatsApp and your SmartSeller site." },
];

function MorePlatforms() {
  return (
    <div className="space-y-3">
      <div>
        <p className="text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>More platforms</p>
        <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>We&apos;re adding more store connections. Tell us which you need.</p>
      </div>
      <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
        {FUTURE_PLATFORMS.map((p) => (
          <div key={p.name} className="rounded-2xl p-5 flex flex-col cursor-default" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
            <div className="flex items-center justify-between mb-3">
              <span className="grid h-10 w-10 place-items-center rounded-xl" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)", color: "var(--text-secondary)" }}>
                {p.icon}
              </span>
              <span className="text-[10px] font-semibold uppercase tracking-wide px-2 py-0.5 rounded-full" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-muted)" }}>
                Coming soon
              </span>
            </div>
            <h2 className="text-base font-bold" style={{ color: "var(--text-primary)" }}>{p.name}</h2>
            <p className="text-xs mt-1.5 leading-relaxed" style={{ color: "var(--text-muted)" }}>{p.desc}</p>
          </div>
        ))}
      </div>
    </div>
  );
}

/* ── Small shared primitives ────────────────────────────────────────────────── */
function Labeled({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div>
      <label className="mb-1.5 block text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>{label}</label>
      {children}
    </div>
  );
}

function PageSkeleton() {
  return (
    <div className="space-y-3">
      {[0, 1].map((i) => (
        <div key={i} className="h-20 rounded-2xl animate-pulse" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }} />
      ))}
    </div>
  );
}

function Spinner() {
  return (
    <svg className="h-3.5 w-3.5 animate-spin" viewBox="0 0 24 24" fill="none">
      <circle className="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" strokeWidth="4" />
      <path className="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4z" />
    </svg>
  );
}

// DimInput — a package-dimension field with a trailing unit (cm/kg).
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

function IconTruck() {
  return (
    <svg className="h-5 w-5" viewBox="0 0 24 24" fill="none" stroke="var(--text-secondary)" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
      <path d="M3 6.5A1.5 1.5 0 0 1 4.5 5H14a1 1 0 0 1 1 1v9H3z" />
      <path d="M15 8h3.2a1 1 0 0 1 .84.46L21 11.5V15h-6z" />
      <circle cx="7" cy="17.5" r="1.8" />
      <circle cx="17" cy="17.5" r="1.8" />
    </svg>
  );
}

/* Platform brand marks — the one place a literal brand colour is allowed (same as
   Marketing's Meta/Google glyphs). */
function IconWoo() {
  return (
    <svg className="h-5 w-5" viewBox="0 0 24 24" fill="#7f54b3" aria-hidden>
      <path d="M2.2 6.5C2.2 5.1 3.3 4 4.7 4h14.6c1.4 0 2.5 1.1 2.5 2.5v7c0 1.4-1.1 2.5-2.5 2.5H9l-3.4 4v-4h-.9C3.3 16 2.2 14.9 2.2 13.5v-7z" />
      <path fill="#fff" d="M5.1 8.1c.1-.5.5-.9 1-.9.5 0 .8.4.9.9.1.7.1 1.6.4 2.7.5-.9.9-1.7 1.2-2.3.2-.5.5-.8 1-.8.6 0 .9.4 1 .9.1 1 .3 2 .5 2.9.3-1.4.6-2.4.9-3.1.2-.4.5-.7.9-.7.5 0 .9.5.8 1-.4 1.7-1 3.4-1.6 5.1-.2.5-.6.7-1 .7-.5 0-.8-.4-1-.9-.2-.8-.4-1.7-.6-2.6-.4.8-.7 1.5-1 2.2-.3.6-.6.9-1.1.9s-.8-.4-1-1c-.5-1.5-.8-3.1-.9-4.8 0-.1 0-.1 0-.2z" />
    </svg>
  );
}
function IconShopify() {
  return (
    <svg className="h-5 w-5" viewBox="0 0 24 24" fill="#95bf47" aria-hidden>
      <path d="M15.3 4.3c-.1 0-.3.1-.4.1l-.6.2c-.4-1.1-1-2.1-2-2.1h-.2c-.3-.4-.7-.6-1-.6-2.6 0-3.8 3.2-4.2 4.9l-1.8.5c-.6.2-.6.2-.6.7L2.8 20.4 14 22.5V4.2c-.1 0-.1 0-.2.1zm-2.7.9-1.5.5c0-.6-.1-1.3-.3-1.9.8.2 1.4 1 1.8 1.4zm-2.6-1.1c.2.5.3 1.1.3 1.8l-1.8.6c.3-1.1.9-1.9 1.5-2.4zm-.9-1.1c.2 0 .3.1.5.2-.9.4-1.8 1.4-2.2 3.4l-1.4.4c.4-1.5 1.5-4 3.1-4z" />
      <path fill="#5e8e3e" d="M15.1 4.2v18.3l4.9-1.2s-2.1-14.2-2.1-14.3c0-.1-.1-.2-.2-.2s-2-.1-2-.1-1.3-1.2-1.4-1.4c0-.1-.1-.1-.1-.1l.9-.7z" />
      <path fill="#fff" d="M11.9 8.7 11.3 10.5s-.6-.3-1.3-.3c-1 0-1.1.6-1.1.8 0 .9 2.3 1.2 2.3 3.3 0 1.6-1 2.7-2.4 2.7-1.7 0-2.5-1-2.5-1l.4-1.5s.9.7 1.6.7c.5 0 .7-.4.7-.6 0-1.1-1.9-1.2-1.9-3.1 0-1.6 1.1-3.1 3.4-3.1.9 0 1.4.3 1.4.3z" />
    </svg>
  );
}
