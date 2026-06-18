"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import VoiceInput from "@/components/website/VoiceInput";
import { api, type ReputationConfig } from "@/lib/api";

const inputCls = "w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none transition-all";
const inputStyle = { backgroundColor: "var(--bg-app)", color: "var(--text-primary)", border: "1px solid var(--border)" };

// Languages offered for AI review suggestions. "Hinglish" = casual Hindi-English
// mix in Roman script (very common for Indian businesses).
export const LANGUAGES = ["English", "Hinglish", "Hindi", "Marathi", "Tamil", "Telugu", "Kannada", "Bengali", "Gujarati", "Punjabi", "Malayalam"];

export default function ReviewsSettings() {
  const router = useRouter();
  const [cfg, setCfg] = useState<ReputationConfig | null>(null);
  const [connected, setConnected] = useState(false);
  const [busy, setBusy] = useState(false);
  const [fetching, setFetching] = useState(false);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  // form fields
  const [reviewUrl, setReviewUrl] = useState("");
  const [placeId, setPlaceId] = useState("");
  const [businessName, setBusinessName] = useState("");
  const [category, setCategory] = useState("");
  const [threshold, setThreshold] = useState(4);
  const [enabled, setEnabled] = useState(false);
  const [showOnWebsite, setShowOnWebsite] = useState(false);
  const [guidance, setGuidance] = useState("");
  const [language, setLanguage] = useState("English");

  const hydrate = (c: ReputationConfig) => {
    setCfg(c);
    setReviewUrl(c.review_url || "");
    setPlaceId(c.place_id || "");
    setBusinessName(c.business_name || "");
    setCategory(c.category || "");
    setThreshold(c.intercept_threshold || 4);
    setEnabled(c.enabled);
    setShowOnWebsite(c.show_on_website);
    setGuidance(c.guidance || "");
    setLanguage(c.language || "English");
  };

  const load = async () => {
    try {
      const r = await api.getReputation();
      hydrate(r.config);
      setConnected(r.connected);
    } catch (e) { setMsg({ ok: false, text: (e as Error).message }); }
  };
  useEffect(() => { load(); }, []);

  const save = async (next?: Partial<{ enabled: boolean; show_on_website: boolean }>): Promise<boolean> => {
    setBusy(true); setMsg(null);
    const wantEnabled = next?.enabled ?? enabled;
    try {
      const r = await api.saveReputation({
        connector: "manual",
        place_id: placeId.trim(),
        review_url: reviewUrl.trim(),
        business_name: businessName.trim(),
        category: category.trim(),
        intercept_threshold: threshold,
        enabled: wantEnabled,
        show_on_website: next?.show_on_website ?? showOnWebsite,
        guidance: guidance.trim(),
        language,
      });
      hydrate(r.config);
      setConnected(r.connected);
      setMsg({ ok: true, text: "Saved." });
      return true;
    } catch (e) {
      setMsg({ ok: false, text: (e as Error).message });
      // revert optimistic toggles on failure
      if (next?.enabled !== undefined) setEnabled(enabled);
      if (next?.show_on_website !== undefined) setShowOnWebsite(showOnWebsite);
      return false;
    } finally { setBusy(false); }
  };

  // Save, then take the owner to the Overview so they immediately see their QR.
  const saveAndGo = async () => {
    if (await save()) router.push("/reviews");
  };

  // Validate the Place ID / review link against Google and auto-fill name + category.
  const fetchDetails = async () => {
    setFetching(true); setMsg(null);
    try {
      const r = await api.fetchPlace({ place_id: placeId.trim(), review_url: reviewUrl.trim() });
      if (r.found) {
        if (r.name) setBusinessName(r.name);
        if (r.category) setCategory(r.category);
        if (r.place_id) setPlaceId(r.place_id);
        setMsg({ ok: true, text: `Found on Google: ${r.name}${r.category ? ` (${r.category})` : ""}` });
      } else {
        setMsg({ ok: false, text: r.error || "Couldn't find that on Google." });
      }
    } catch (e) { setMsg({ ok: false, text: (e as Error).message }); }
    finally { setFetching(false); }
  };

  const hasConnection = !!(reviewUrl.trim() || placeId.trim());

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-3xl mx-auto animate-fade-up space-y-6">
      <div>
        <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>Smart Reviews</p>
        <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Connect Google</h1>
        <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>
          Link your Google listing so happy customers can leave a review in one tap. Then print your
          QR from the <Link href="/reviews" style={{ color: "var(--brand)" }}>Overview</Link>.
        </p>
      </div>

      {/* Status banner */}
      <div className="flex items-center gap-3 rounded-2xl px-4 py-3" style={{ backgroundColor: cfg?.enabled ? "rgba(16,185,129,0.1)" : "var(--brand-soft)", border: "1px solid var(--border)" }}>
        <span className="text-lg">{cfg?.enabled ? "✅" : "⭐"}</span>
        <p className="text-sm" style={{ color: "var(--text-secondary)" }}>
          {cfg?.enabled ? "Live — your QR collects reviews." : connected ? "Connected. Turn on to go live." : "Not connected — paste a Google review link or Place ID below."}
        </p>
      </div>

      {/* Help */}
      <details className="rounded-2xl p-4" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
        <summary className="cursor-pointer text-sm font-semibold" style={{ color: "var(--text-primary)" }}>How do I find my Google review link?</summary>
        <ol className="mt-3 space-y-2 pl-5 text-sm list-decimal" style={{ color: "var(--text-secondary)" }}>
          <li>Open your <a href="https://business.google.com" target="_blank" rel="noreferrer" style={{ color: "var(--brand)" }}>Google Business Profile</a>.</li>
          <li>Click <b>Ask for reviews</b> (or <b>Get more reviews</b>) and copy the short review link (looks like <span className="font-mono">g.page/…/review</span>).</li>
          <li>Paste it below. <b>Or</b> paste your <b>Place ID</b> from the <a href="https://developers.google.com/maps/documentation/places/web-service/place-id" target="_blank" rel="noreferrer" style={{ color: "var(--brand)" }}>Place ID finder</a> — we&apos;ll build the link for you.</li>
        </ol>
      </details>

      {/* Connection */}
      <div className="space-y-4 rounded-2xl p-5" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
        <Labeled label="Google review link" hint="Recommended — paste the short link from your Business Profile.">
          <input className={inputCls} style={inputStyle} placeholder="https://g.page/your-shop/review" value={reviewUrl} onChange={(e) => setReviewUrl(e.target.value)} />
        </Labeled>
        <div className="flex items-center gap-3 text-xs" style={{ color: "var(--text-muted)" }}>
          <span className="h-px flex-1" style={{ backgroundColor: "var(--border)" }} /> or <span className="h-px flex-1" style={{ backgroundColor: "var(--border)" }} />
        </div>
        <Labeled label="Place ID" hint="We build the review link from this if you don't have the short link.">
          <input className={inputCls} style={inputStyle} placeholder="ChIJ………" value={placeId} onChange={(e) => setPlaceId(e.target.value)} />
        </Labeled>
        <div className="flex flex-wrap items-center gap-3">
          <button onClick={fetchDetails} disabled={fetching || !hasConnection}
            className="rounded-xl px-4 py-2.5 text-sm font-semibold disabled:opacity-50"
            style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-primary)", border: "1px solid var(--border)" }}>
            {fetching ? "Checking Google…" : "✨ Fetch details from Google"}
          </button>
          <span className="text-xs" style={{ color: "var(--text-muted)" }}>Validates your link/Place ID and auto-fills your business name &amp; category.</span>
        </div>
      </div>

      {/* Page details */}
      <div className="space-y-4 rounded-2xl p-5" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
        <Labeled label="Business name" hint="Shown on the review page (defaults to your workspace name).">
          <input className={inputCls} style={inputStyle} placeholder="Glow Salon" value={businessName} onChange={(e) => setBusinessName(e.target.value)} />
        </Labeled>
        <Labeled label="Category" hint="Helps the AI write natural review suggestions.">
          <input className={inputCls} style={inputStyle} placeholder="salon, cafe, clinic…" value={category} onChange={(e) => setCategory(e.target.value)} />
        </Labeled>
        <Labeled label="Send to Google at" hint="Lower ratings are routed to private feedback instead. Pick “All ratings” to send everyone to Google.">
          <select className={inputCls} style={inputStyle} value={threshold} onChange={(e) => setThreshold(Number(e.target.value))}>
            <option value={1}>All ratings → Google (no private feedback)</option>
            <option value={2}>2 stars or more</option>
            <option value={3}>3 stars or more</option>
            <option value={4}>4 stars or more (recommended)</option>
            <option value={5}>5 stars only</option>
          </select>
        </Labeled>
        <Labeled label="Review language" hint="The language the AI writes review suggestions in.">
          <select className={inputCls} style={inputStyle} value={language} onChange={(e) => setLanguage(e.target.value)}>
            {LANGUAGES.map((l) => <option key={l} value={l}>{l}</option>)}
          </select>
        </Labeled>
      </div>

      {/* About your business — feeds the AI */}
      <div className="space-y-3 rounded-2xl p-5" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
        <div className="flex items-center justify-between gap-3">
          <label className="block text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>About your business (helps the AI)</label>
          <VoiceInput onResult={(t) => setGuidance((g) => (g ? g + " " + t : t))} />
        </div>
        <textarea
          className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none transition-all"
          style={inputStyle}
          rows={4}
          maxLength={1500}
          placeholder="Describe your business and the kind of reviews you'd love — e.g. “Family-run South Indian restaurant famous for filter coffee and dosas; reviews should mention the food and the warm service.” Tap the mic to speak instead."
          value={guidance}
          onChange={(e) => setGuidance(e.target.value)}
        />
        <p className="text-xs" style={{ color: "var(--text-muted)" }}>We use this to make AI review suggestions sound specific to you. Tap 🎤 to dictate.</p>
      </div>

      {msg && <p className="text-sm" style={{ color: msg.ok ? "var(--emerald)" : "#f87171" }}>{msg.text}</p>}

      {/* Actions + toggles */}
      <div className="space-y-4 rounded-2xl p-5" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
        <ToggleRow
          label="Live" desc="Turn on to make your QR / review page active."
          checked={enabled} disabled={busy || !hasConnection}
          onChange={(v) => { setEnabled(v); save({ enabled: v }); }}
        />
        <ToggleRow
          label="Show approved reviews on my website" desc="Display 5★ reviews as testimonials on your storefront."
          checked={showOnWebsite} disabled={busy}
          onChange={(v) => { setShowOnWebsite(v); save({ show_on_website: v }); }}
        />
        <div className="flex flex-wrap items-center gap-3 pt-1">
          <button onClick={saveAndGo} disabled={busy} className="rounded-xl px-4 py-2.5 text-sm font-semibold text-white disabled:opacity-50" style={{ backgroundColor: "var(--brand)" }}>Save &amp; view my QR</button>
          <button onClick={() => save()} disabled={busy} className="rounded-xl px-4 py-2.5 text-sm font-medium disabled:opacity-50" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>Save &amp; stay</button>
        </div>
      </div>
    </div>
  );
}

function Labeled({ label, hint, children }: { label: string; hint?: string; children: React.ReactNode }) {
  return (
    <div>
      <label className="mb-1.5 block text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>{label}</label>
      {children}
      {hint && <p className="mt-1 text-xs" style={{ color: "var(--text-muted)" }}>{hint}</p>}
    </div>
  );
}

function ToggleRow({ label, desc, checked, disabled, onChange }: { label: string; desc: string; checked: boolean; disabled?: boolean; onChange: (v: boolean) => void }) {
  return (
    <div className="flex items-center justify-between gap-4">
      <div className="min-w-0">
        <p className="text-sm font-medium" style={{ color: "var(--text-primary)" }}>{label}</p>
        <p className="text-xs" style={{ color: "var(--text-muted)" }}>{desc}</p>
      </div>
      <button
        type="button" role="switch" aria-checked={checked} disabled={disabled}
        onClick={() => onChange(!checked)}
        className="relative inline-flex h-6 w-11 shrink-0 items-center rounded-full transition-colors disabled:opacity-40"
        style={{ backgroundColor: checked ? "var(--brand)" : "var(--bg-hover)", border: "1px solid var(--border)" }}
      >
        <span className="inline-block h-4 w-4 transform rounded-full bg-white transition-transform" style={{ transform: checked ? "translateX(22px)" : "translateX(3px)" }} />
      </button>
    </div>
  );
}
