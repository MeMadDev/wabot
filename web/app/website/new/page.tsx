"use client";

import { useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { api, type ThemePreset, type WebsiteTemplate } from "@/lib/api";
import VoiceInput from "@/components/website/VoiceInput";
import { useImportJob, type ImportLane } from "@/components/import/useImportJob";

// Content limits (WEBSITE_V4 S7 §1.7). URL/name/description caps mirror the server.
const MAX_DESC = 1000;
const MAX_NAME = 60;
const MAX_URL = 2048;

// Steps shown in the "designing" animation (visual only — they advance on a timer
// while the single generation call runs).
const BUILD_STEPS = [
  "Understanding your business",
  "Choosing a design that fits",
  "Choosing a look that fits your business",
  "Writing your headline & copy",
  "Laying out your shop",
  "Adding your products",
  "Polishing the details",
];

// Landing sites have no catalogue — the ticker swaps the shop/products steps for the
// page + WhatsApp-CTA steps (same length, so the timer logic is unchanged).
const LANDING_BUILD_STEPS = [
  "Understanding your business",
  "Choosing a design that fits",
  "Choosing a look that fits your business",
  "Writing your headline & copy",
  "Laying out your page",
  "Adding your WhatsApp call-to-action",
  "Polishing the details",
];

type Mode = "import" | "scratch";
// Site shape the wizard will generate: "" = an online store (default), "landing" = a
// simple one-page site (no products/cart) that funnels enquiries to WhatsApp.
type SiteKind = "" | "landing";

// prettyHost turns a store URL into a friendly fallback name so we never block the
// import on a typed business name (the store title/OG refines it; owner renames later).
function prettyHost(u: string): string {
  try {
    const h = new URL(u.startsWith("http") ? u : `https://${u}`).hostname.replace(/^www\./, "");
    const label = h.split(".")[0];
    return label ? label.charAt(0).toUpperCase() + label.slice(1) : "";
  } catch {
    return "";
  }
}

export default function NewWebsite() {
  const router = useRouter();
  // Primary (import) lane inputs.
  const [url, setUrl] = useState("");
  const [owns, setOwns] = useState(false);
  // Secondary (scratch) lane inputs.
  const [businessName, setBusinessName] = useState("");
  const [description, setDescription] = useState("");
  const [wsName, setWsName] = useState("");

  // Site type — one extra tap before generating. "" (Online store) is the default and
  // keeps the wizard byte-identical to today; "landing" hides the store-import lane and
  // rides through to the generator as kind="landing".
  const [siteKind, setSiteKind] = useState<SiteKind>("");
  const [building, setBuilding] = useState(false);
  const [mode, setMode] = useState<Mode>("import");
  const [stepIdx, setStepIdx] = useState(0);
  const [error, setError] = useState<string | null>(null);

  // Optional style override (Website AI v2, AI-1). null = the DEFAULT: SmartSeller
  // designs it — the AI recommends the template + picks a curated look. The gallery
  // is lazy-loaded the first time the disclosure opens (0 cost on the default path).
  const [styleOpen, setStyleOpen] = useState(false);
  const [pickedTemplate, setPickedTemplate] = useState<string | null>(null);
  const [pickedTheme, setPickedTheme] = useState<string | null>(null);
  const [gallery, setGallery] = useState<{ templates: WebsiteTemplate[]; themes: ThemePreset[] } | null>(null);
  const [galleryErr, setGalleryErr] = useState(false);
  const toggleStyle = () => {
    setStyleOpen((v) => !v);
    if (!gallery) api.websiteTemplates().then(setGallery).catch(() => setGalleryErr(true));
  };

  // Import lane state (set once startImport resolves). importStartError = the URL
  // couldn't even be started (unsupported/blocked/rate-limited) → CSV recovery.
  const [importJobId, setImportJobId] = useState<string | null>(null);
  const [importStartError, setImportStartError] = useState<string | null>(null);
  // Mirror the job id in a ref so the reveal navigation reads the LATEST id even when a
  // CSV recovery upload replaces the failed URL job mid-build (§1.5 race).
  const importJobIdRef = useRef<string | null>(null);
  const setJobId = (id: string | null) => { importJobIdRef.current = id; setImportJobId(id); };
  const lane = useImportJob(mode === "import" ? importJobId : null);

  useEffect(() => {
    // Pre-fill the scratch business name (workspace → bot) so it's never blank.
    api.getWorkspace().then((ws) => { if (ws.name) { setWsName(ws.name); setBusinessName((n) => n || ws.name); } }).catch(() => {});
    api.listBots().then((bots) => {
      const b = bots.find((x) => !x.disabled) ?? bots[0];
      if (b?.name) setBusinessName((n) => n || b.name);
    }).catch(() => {});
  }, []);

  // Advance the "designing" checklist while generating (purely visual).
  useEffect(() => {
    if (!building) return;
    const id = setInterval(() => setStepIdx((i) => Math.min(i + 1, BUILD_STEPS.length - 1)), 2600);
    return () => clearInterval(id);
  }, [building]);

  // Draft lane: generate → save → reveal (navigate to the editor). Shared by both
  // paths; `storeUrl` is passed only for the import path so the backend can read it.
  // DEFAULT = SmartSeller designs it: template "" + no theme → the AI recommends the
  // template and chooses a curated look from the description / scraped store (Website
  // AI v2, AI-1). An explicit "Choose a style yourself" pick always wins server-side.
  const runDraft = async (name: string, desc: string, storeUrl?: string, saveName = true, kind: SiteKind = "") => {
    if (saveName) api.updateWorkspace({ name }).catch(() => {});
    const cfg = await api.generateWebsite({
      business_name: name,
      template: pickedTemplate ?? "",
      ...(pickedTheme ? { theme: { preset: pickedTheme } } : {}),
      description: desc,
      url: storeUrl,
      // Only send kind for landing — a store request stays byte-identical to today.
      ...(kind === "landing" ? { kind: "landing" as const } : {}),
    });
    // Save under the RESOLVED template (the AI's recommendation when none was picked).
    await api.saveWebsite(cfg.template, cfg);
  };

  // PRIMARY: bring the whole store across. Fire startImport + generate in the SAME
  // tick; the draft gates the reveal, the import finishes (in)visibly in the editor.
  const bringAcross = async () => {
    const link = url.trim().slice(0, MAX_URL);
    if (!link || !owns) return;
    setError(null);
    setImportStartError(null);
    setJobId(null);
    setMode("import");
    setStepIdx(0);
    setBuilding(true);

    // Lane B — kick off the import; on start-failure the building screen degrades
    // to a CSV recovery card (§1.5) while Lane A keeps running.
    const importPromise = api
      .startImport(link)
      .then((j) => { setJobId(j.id); return j.id; })
      .catch((e) => { setImportStartError((e as Error).message); return null; });

    // Lane A — the draft. Derive a name; never block the import on a typed one.
    const name = (businessName.trim() || wsName || prettyHost(link) || "My store").slice(0, MAX_NAME);
    try {
      await runDraft(name, description.trim(), link, businessName.trim().length > 0);
      await importPromise; // let startImport settle (fast); a CSV recovery may replace it
      // Read the LATEST job id from the ref so a CSV uploaded during the build window
      // (after a URL-start failure) still rides along to the editor reveal (§1.5).
      const jid = importJobIdRef.current;
      const q = jid ? `?import=${encodeURIComponent(jid)}` : "?welcome=1";
      router.replace(`/website/editor${q}`);
    } catch (e) {
      setError((e as Error).message);
      setBuilding(false);
    }
  };

  // SECONDARY: describe the business — today's exact generate() path (no import).
  const startScratch = async () => {
    const name = businessName.trim().slice(0, MAX_NAME);
    if (!name) return;
    setError(null);
    setJobId(null);
    setMode("scratch");
    setStepIdx(0);
    setBuilding(true);
    try {
      await runDraft(name, description.trim(), undefined, true, siteKind);
      router.replace("/website/editor?welcome=1");
    } catch (e) {
      setError((e as Error).message);
      setBuilding(false);
    }
  };

  // CSV recovery — the URL import couldn't start / failed; import from an export file
  // instead. The new job flows through the same lane and rides along on the reveal.
  const onCsv = async (file: File) => {
    try {
      setImportStartError(null);
      const j = await api.startImportCSV(file);
      setJobId(j.id);
    } catch (e) {
      setImportStartError((e as Error).message);
    }
  };

  if (building) {
    const name = (mode === "import" ? businessName.trim() || wsName || prettyHost(url) : businessName.trim()) || "your business";
    return (
      <BuildingScreen
        businessName={name}
        stepIdx={stepIdx}
        mode={mode}
        landing={siteKind === "landing"}
        lane={lane}
        importStarted={importJobId != null}
        importStartError={importStartError}
        onCsv={onCsv}
      />
    );
  }

  const field = "mt-2 w-full rounded-xl px-4 py-3 focus:outline-none";
  const fieldStyle = { backgroundColor: "var(--input-bg)", color: "var(--text-primary)", border: "1px solid var(--input-border)" };
  const canImport = url.trim().length > 0 && owns;

  // Collapsed summary for the style disclosure — reflects any explicit pick.
  const tplName = pickedTemplate ? gallery?.templates.find((t) => t.id === pickedTemplate)?.name : null;
  const themeName = pickedTheme ? gallery?.themes.find((t) => t.id === pickedTheme)?.name : null;
  const styleSummary = tplName || themeName
    ? `Design: ${tplName ?? "SmartSeller picks"} · Colours: ${themeName ?? "SmartSeller picks"}`
    : "SmartSeller picks a design and colours that fit your business.";

  return (
    <div className="min-h-screen" style={{ backgroundColor: "var(--bg-app)" }}>
      <div
        className="sticky top-0 z-10 flex items-center justify-between px-6 py-4"
        style={{ backgroundColor: "var(--bg-sidebar)", borderBottom: "1px solid var(--border)" }}
      >
        <span className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Build your website</span>
        <button onClick={() => router.push("/website")} className="text-sm font-medium" style={{ color: "var(--text-muted)" }}>
          Cancel
        </button>
      </div>

      <div className="mx-auto max-w-2xl px-5 py-10 sm:px-6 sm:py-12 animate-fade-up">
        <h1 className="text-2xl font-bold sm:text-3xl" style={{ color: "var(--text-primary)" }}>
          {siteKind === "landing" ? "Let's build your website ✨" : "Let's get your store online ✨"}
        </h1>
        <p className="mt-2 text-sm leading-relaxed" style={{ color: "var(--text-muted)" }}>
          {siteKind === "landing"
            ? "A simple one-page site to showcase your business — SmartSeller designs, writes and lays it out, with a clear button that sends customers straight to your WhatsApp."
            : "Already selling somewhere? Bring it across in one step. Starting fresh? Just describe your business — SmartSeller designs, writes and stocks a complete store for you."}
        </p>

        {error && (
          <div className="mt-6 rounded-xl px-4 py-3 text-sm text-red-300" style={{ backgroundColor: "rgba(248,113,113,0.1)", border: "1px solid rgba(248,113,113,0.2)" }}>
            {error}
          </div>
        )}

        {/* ── Site type: one extra tap (Online store vs Simple website) ─────── */}
        <div className="mt-8">
          <p className="text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>What are you building?</p>
          <div className="mt-2 grid grid-cols-1 gap-2 sm:grid-cols-2" role="radiogroup" aria-label="Site type">
            <PickCard
              selected={siteKind === ""}
              onClick={() => setSiteKind("")}
              title="Online store"
              caption="Sell products with a cart & checkout"
              badge="Default"
            />
            <PickCard
              selected={siteKind === "landing"}
              onClick={() => setSiteKind("landing")}
              title="Simple website — a landing page"
              caption="Showcase your business and get enquiries on WhatsApp — no products or cart"
            />
          </div>
        </div>

        {/* ── PRIMARY: bring your store across (store only — landing has no catalogue) ── */}
        {siteKind === "" && (
        <div
          className="mt-5 rounded-2xl p-5 sm:p-6"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--brand)", boxShadow: "0 10px 40px -20px var(--brand-glow)" }}
        >
          <div className="flex items-center gap-2">
            <span className="rounded-md px-2 py-0.5 text-[10px] font-bold uppercase tracking-wider text-white" style={{ backgroundColor: "var(--brand)" }}>Fastest</span>
            <h2 className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>Bring your store across</h2>
          </div>
          <p className="mt-1.5 text-sm leading-relaxed" style={{ color: "var(--text-secondary)" }}>
            Paste your existing store link — SmartSeller reads your products (names, prices, photos, variants)
            and designs a fresh store around them: sections, colours and copy. You can change anything after.
          </p>

          <label className="mt-4 block text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Your store link</label>
          <input
            value={url}
            onChange={(e) => setUrl(e.target.value.slice(0, MAX_URL))}
            inputMode="url"
            placeholder="https://yourstore.myshopify.com"
            className={`${field} text-base`}
            style={fieldStyle}
            onKeyDown={(e) => { if (e.key === "Enter" && canImport) bringAcross(); }}
          />

          <label className="mt-4 flex cursor-pointer items-start gap-2.5 rounded-xl px-4 py-3" style={{ backgroundColor: "var(--brand-soft)", border: "1px solid var(--border)" }}>
            <input type="checkbox" checked={owns} onChange={(e) => setOwns(e.target.checked)} className="mt-0.5 h-4 w-4 cursor-pointer accent-[var(--brand)]" />
            <span className="text-sm" style={{ color: "var(--text-secondary)" }}>
              This is my store and I have the right to import these products.
            </span>
          </label>

          <button
            onClick={bringAcross}
            disabled={!canImport}
            className="mt-4 w-full rounded-xl py-4 text-base font-semibold text-white transition-all disabled:opacity-40"
            style={{ backgroundColor: "var(--brand)" }}
          >
            Bring my store across →
          </button>
          <p className="mt-2.5 text-center text-xs" style={{ color: "var(--text-muted)" }}>
            Re-importing later updates existing items and adds new ones — it never deletes anything.
          </p>
        </div>
        )}

        {/* ── SECONDARY: start from scratch (landing's primary path) ─────────── */}
        <div
          className="mt-5 rounded-2xl p-5 sm:p-6"
          style={siteKind === "landing"
            ? { backgroundColor: "var(--bg-card)", border: "1px solid var(--brand)", boxShadow: "0 10px 40px -20px var(--brand-glow)" }
            : { backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
          <h2 className="text-base font-bold" style={{ color: "var(--text-primary)" }}>
            {siteKind === "landing" ? "Tell us about your business" : "Start from scratch"}
          </h2>
          <p className="mt-1 text-sm" style={{ color: "var(--text-muted)" }}>
            {siteKind === "landing"
              ? "SmartSeller will design a one-page website — sections, colours and copy — from your description, with a strong button that opens WhatsApp. You can change anything after."
              : "No store yet? SmartSeller will design your store — sections, colours and copy — from your description. Products come from your Products page — add them any time and they'll appear on your site automatically."}
          </p>

          <div className="mt-4">
            <label className="text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Business name</label>
            <input
              value={businessName}
              onChange={(e) => setBusinessName(e.target.value.slice(0, MAX_NAME))}
              maxLength={MAX_NAME}
              placeholder="e.g. Glow Family Salon"
              className={`${field} text-base font-semibold`}
              style={fieldStyle}
            />
          </div>

          <div className="mt-4">
            <div className="flex items-center justify-between">
              <label className="text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Describe your business</label>
              <span className="text-xs tabular-nums" style={{ color: description.length > 900 ? "var(--brand)" : "var(--text-muted)" }}>{description.length}/{MAX_DESC}</span>
            </div>
            <div className="mt-2 flex items-start gap-3">
              <textarea
                value={description}
                onChange={(e) => setDescription(e.target.value.slice(0, MAX_DESC))}
                rows={4}
                maxLength={MAX_DESC}
                placeholder="e.g. We're a family salon in Jaipur — 12 years of bridal makeup and hair styling. Warm, friendly, affordable."
                className="flex-1 rounded-xl px-4 py-3 text-base focus:outline-none"
                style={fieldStyle}
              />
              <VoiceInput onResult={(t) => setDescription((d) => (d ? d.trim() + " " + t : t).slice(0, MAX_DESC))} />
            </div>
          </div>

          <button
            onClick={startScratch}
            disabled={!businessName.trim()}
            className="mt-5 w-full rounded-xl py-3.5 text-sm font-semibold transition-all disabled:opacity-40"
            style={siteKind === "landing"
              ? { backgroundColor: "var(--brand)", color: "#fff" }
              : { backgroundColor: "var(--bg-hover)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
          >
            {siteKind === "landing" ? "Build my website →" : "Build from scratch"}
          </button>
        </div>

        {/* ── OPTIONAL: choose a style yourself (SmartSeller designs it by default) ── */}
        <div className="mt-5 rounded-2xl" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
          <button
            onClick={toggleStyle}
            aria-expanded={styleOpen}
            className="flex min-h-11 w-full items-center justify-between gap-3 rounded-2xl px-5 py-4 text-left"
          >
            <span className="min-w-0">
              <span className="block text-sm font-semibold" style={{ color: "var(--text-primary)" }}>
                Choose a style yourself <span className="font-normal" style={{ color: "var(--text-muted)" }}>(optional)</span>
              </span>
              <span className="mt-0.5 block text-xs" style={{ color: "var(--text-muted)" }}>{styleSummary}</span>
            </span>
            <span
              aria-hidden
              className="shrink-0 text-xs transition-transform"
              style={{ color: "var(--text-muted)", transform: styleOpen ? "rotate(180deg)" : undefined }}
            >
              ▼
            </span>
          </button>

          {styleOpen && (
            <div className="px-5 pb-5" style={{ borderTop: "1px solid var(--border)" }}>
              {!gallery ? (
                <div className="flex items-center gap-2.5 py-4 text-sm" style={{ color: "var(--text-muted)" }}>
                  {galleryErr ? (
                    <span>Styles couldn&apos;t load right now — SmartSeller will design it for you.</span>
                  ) : (
                    <>
                      <span className="h-4 w-4 shrink-0 animate-spin rounded-full" style={{ border: "2px solid var(--border)", borderTopColor: "var(--brand)" }} />
                      <span>Loading styles…</span>
                    </>
                  )}
                </div>
              ) : (
                <>
                  <p className="mt-4 text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Design</p>
                  <div className="mt-2 grid grid-cols-1 gap-2 sm:grid-cols-2" role="radiogroup" aria-label="Design">
                    <PickCard
                      selected={pickedTemplate === null}
                      onClick={() => setPickedTemplate(null)}
                      title="SmartSeller picks for me"
                      caption="Matched to your business"
                      badge="Default"
                    />
                    {gallery.templates.map((t) => (
                      <PickCard
                        key={t.id}
                        selected={pickedTemplate === t.id}
                        onClick={() => setPickedTemplate(t.id)}
                        title={t.name}
                        caption={t.best_for?.[0] ?? t.description}
                      />
                    ))}
                  </div>

                  <p className="mt-5 text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Colours</p>
                  <div className="mt-2 flex flex-wrap gap-2" role="radiogroup" aria-label="Colours">
                    <Swatch selected={pickedTheme === null} onClick={() => setPickedTheme(null)} name="SmartSeller picks" />
                    {gallery.themes.map((th) => (
                      <Swatch
                        key={th.id}
                        selected={pickedTheme === th.id}
                        onClick={() => setPickedTheme(th.id)}
                        name={th.name}
                        primary={th.primary}
                        accent={th.accent}
                      />
                    ))}
                  </div>

                  <p className="mt-4 text-xs" style={{ color: "var(--text-muted)" }}>
                    Your picks always win — and you can change the design and colours anytime in the editor.
                  </p>
                </>
              )}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

// PickCard — one option in the "Design" radio gallery (≥44px target).
function PickCard({
  selected,
  onClick,
  title,
  caption,
  badge,
}: {
  selected: boolean;
  onClick: () => void;
  title: string;
  caption?: string;
  badge?: string;
}) {
  return (
    <button
      type="button"
      role="radio"
      aria-checked={selected}
      onClick={onClick}
      className="min-h-11 rounded-xl px-3.5 py-2.5 text-left transition-all"
      style={{
        backgroundColor: selected ? "var(--brand-soft)" : "var(--bg-app)",
        border: `1px solid ${selected ? "var(--brand)" : "var(--border)"}`,
      }}
    >
      <span className="flex items-center gap-2">
        <span className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{title}</span>
        {badge && (
          <span className="rounded-md px-1.5 py-0.5 text-[10px] font-bold uppercase tracking-wider text-white" style={{ backgroundColor: "var(--brand)" }}>
            {badge}
          </span>
        )}
        {selected && <span className="ml-auto text-xs font-bold" style={{ color: "var(--brand)" }}>✓</span>}
      </span>
      {caption && <span className="mt-0.5 block text-xs" style={{ color: "var(--text-muted)" }}>{caption}</span>}
    </button>
  );
}

// Swatch — one option in the "Colours" radio row. The two dots are DATA from the
// server's theme presets (api.websiteTemplates), not design constants.
function Swatch({
  selected,
  onClick,
  name,
  primary,
  accent,
}: {
  selected: boolean;
  onClick: () => void;
  name: string;
  primary?: string;
  accent?: string;
}) {
  return (
    <button
      type="button"
      role="radio"
      aria-checked={selected}
      onClick={onClick}
      className="flex min-h-11 items-center gap-2 rounded-xl px-3 py-2 text-sm transition-all"
      style={{
        backgroundColor: selected ? "var(--brand-soft)" : "var(--bg-app)",
        border: `1px solid ${selected ? "var(--brand)" : "var(--border)"}`,
        color: "var(--text-secondary)",
      }}
    >
      {primary ? (
        <span className="flex -space-x-1" aria-hidden>
          <span className="h-4 w-4 rounded-full" style={{ backgroundColor: primary, border: "1px solid var(--border)" }} />
          <span className="h-4 w-4 rounded-full" style={{ backgroundColor: accent, border: "1px solid var(--border)" }} />
        </span>
      ) : (
        <span aria-hidden>✨</span>
      )}
      {name}
      {selected && <span className="text-xs font-bold" style={{ color: "var(--brand)" }}>✓</span>}
    </button>
  );
}

// ── Building screen (two lanes) ───────────────────────────────────────────────
// Lane A "Designing your store" = the BUILD_STEPS ticker (both paths). Lane B
// "Bringing your products across" (import path only) reflects the live job.
function BuildingScreen({
  businessName,
  stepIdx,
  mode,
  landing,
  lane,
  importStarted,
  importStartError,
  onCsv,
}: {
  businessName: string;
  stepIdx: number;
  mode: Mode;
  landing: boolean;
  lane: ImportLane;
  importStarted: boolean;
  importStartError: string | null;
  onCsv: (file: File) => void;
}) {
  const twoLane = mode === "import";
  const steps = landing ? LANDING_BUILD_STEPS : BUILD_STEPS;
  return (
    <div className="grid min-h-screen place-items-center px-5 py-10 sm:px-6" style={{ backgroundColor: "var(--bg-app)" }}>
      <div className="w-full max-w-3xl animate-fade-up">
        <div className="mb-8 text-center">
          <div className="mx-auto mb-6 w-full max-w-xs overflow-hidden rounded-2xl shadow-2xl" style={{ border: "1px solid var(--border)" }}>
            <div className="h-14 animate-pulse" style={{ background: "var(--brand-gradient)" }} />
            <div className="space-y-2.5 bg-white p-4">
              <div className="mx-auto h-3 w-2/3 animate-pulse rounded-full bg-slate-200" />
              <div className="mx-auto h-2 w-1/2 animate-pulse rounded-full bg-slate-100" />
              <div className="grid grid-cols-3 gap-2 pt-2">
                {[0, 1, 2].map((i) => <div key={i} className="h-12 animate-pulse rounded-lg bg-slate-100" />)}
              </div>
            </div>
          </div>
          <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>
            Building {businessName}&apos;s {landing ? "website" : "store"}…
          </h1>
          <p className="mt-1 text-sm" style={{ color: "var(--text-muted)" }}>Hang tight — this takes about 10–20 seconds.</p>
        </div>

        <div className={`grid gap-4 ${twoLane ? "md:grid-cols-2" : "max-w-md mx-auto"}`}>
          {/* Lane A — designing */}
          <LaneCard title={landing ? "Designing your website" : "Designing your store"} icon="🎨">
            <div className="space-y-2.5 text-left">
              {steps.map((s, i) => {
                const done = i < stepIdx;
                const active = i === stepIdx;
                return (
                  <div key={s} className="flex items-center gap-2.5 text-sm transition-all" style={{ opacity: i <= stepIdx ? 1 : 0.35 }}>
                    <StepDot done={done} active={active} />
                    <span style={{ color: i <= stepIdx ? "var(--text-secondary)" : "var(--text-muted)" }}>{s}{active ? "…" : ""}</span>
                  </div>
                );
              })}
            </div>
          </LaneCard>

          {/* Lane B — importing (import path only) */}
          {twoLane && (
            <LaneCard title="Bringing your products across" icon="📦">
              <ImportLaneBody lane={lane} importStarted={importStarted} importStartError={importStartError} onCsv={onCsv} />
            </LaneCard>
          )}
        </div>
      </div>
    </div>
  );
}

function LaneCard({ title, icon, children }: { title: string; icon: string; children: React.ReactNode }) {
  return (
    <div className="rounded-2xl p-5" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      <div className="mb-3 flex items-center gap-2">
        <span className="text-base" aria-hidden>{icon}</span>
        <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{title}</h2>
      </div>
      {children}
    </div>
  );
}

function StepDot({ done, active }: { done: boolean; active: boolean }) {
  return (
    <span
      className="grid h-5 w-5 shrink-0 place-items-center rounded-full text-[11px] font-bold"
      style={done
        ? { backgroundColor: "var(--emerald)", color: "#fff" }
        : active
          ? { border: "2px solid var(--brand)", color: "var(--brand)" }
          : { border: "1px solid var(--border)", color: "var(--text-muted)" }}
    >
      {done ? "✓" : ""}
    </span>
  );
}

// ImportLaneBody renders Lane B from the live job status, with a currency decision
// card (§1.6) and a CSV recovery card (§1.5) — neither ever blocks Lane A.
function ImportLaneBody({
  lane,
  importStarted,
  importStartError,
  onCsv,
}: {
  lane: ImportLane;
  importStarted: boolean;
  importStartError: string | null;
  onCsv: (file: File) => void;
}) {
  const { job, needsCurrency, confirmKeep, skipProducts } = lane;

  // Start failed (unsupported/blocked/rate-limited) OR the job failed → CSV recovery.
  if (importStartError || lane.failed) {
    return <CsvRecovery reason={importStartError || job?.error || "We couldn't read that store."} onCsv={onCsv} />;
  }

  // Currency mismatch — the only interrupt (Lane A keeps running behind it).
  if (needsCurrency) {
    const code = job?.warnings?.find((w) => w.code === "currency")?.value?.toUpperCase() || "another currency";
    return (
      <div className="space-y-3">
        <p className="text-sm leading-relaxed" style={{ color: "var(--text-secondary)" }}>
          Your prices look like <span className="font-semibold" style={{ color: "var(--text-primary)" }}>{code}</span>, not ₹.
          We import the numbers exactly as they are — <span className="font-semibold" style={{ color: "var(--text-primary)" }}>we never convert them</span>. Fix any price later on Products.
        </p>
        <div className="flex flex-col gap-2 sm:flex-row">
          <button onClick={confirmKeep} className="min-h-11 rounded-xl px-4 py-3 text-sm font-semibold text-white" style={{ backgroundColor: "var(--brand)" }}>
            Import the numbers as-is
          </button>
          <button onClick={skipProducts} className="min-h-11 rounded-xl px-4 py-3 text-sm font-medium" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>
            Skip products for now
          </button>
        </div>
      </div>
    );
  }

  if (lane.skipped) {
    return <LaneLine icon="•" text="Skipped — add products any time on the Products page; they'll appear on your site automatically." muted />;
  }

  // Progress narration.
  const status = job?.status;
  const source = job?.source ? job.source.toUpperCase() : "";
  let text: string;
  let spinning = true;
  if (!importStarted || status === "pending" || status === "fetching") {
    text = source ? `${source} store found — reading your products…` : "Detecting your store…";
  } else if (status === "preview_ready") {
    text = job && job.total > 0 ? `Found ${job.total} products — adding them…` : "Preparing your products…";
  } else if (status === "importing") {
    text = `Re-hosting your photos… ${lane.imported} of ${lane.total || "…"}`;
  } else if (status === "done") {
    spinning = false;
    text = `${lane.imported} product${lane.imported === 1 ? "" : "s"} ready${lane.failedCount > 0 ? ` · ${lane.failedCount} skipped` : ""}`;
  } else {
    text = "Reading your products…";
  }

  return (
    <div className="space-y-3">
      <LaneLine icon={spinning ? "spin" : "✓"} text={text} done={status === "done"} />
      {status === "importing" && lane.total > 0 && (
        <div className="h-2 w-full overflow-hidden rounded-full" style={{ backgroundColor: "var(--bg-hover)" }}>
          <div className="h-full rounded-full transition-all" style={{ width: `${Math.round(((lane.imported + lane.failedCount) / lane.total) * 100)}%`, background: "var(--brand-gradient)" }} />
        </div>
      )}
      <p className="text-xs" style={{ color: "var(--text-muted)" }}>
        You can keep going — anything still loading finishes in your editor.
      </p>
    </div>
  );
}

function LaneLine({ icon, text, done, muted }: { icon: string; text: string; done?: boolean; muted?: boolean }) {
  return (
    <div className="flex items-center gap-2.5 text-sm">
      {icon === "spin" ? (
        <span className="h-4 w-4 shrink-0 animate-spin rounded-full" style={{ border: "2px solid var(--border)", borderTopColor: "var(--brand)" }} />
      ) : (
        <span className="grid h-5 w-5 shrink-0 place-items-center rounded-full text-[11px] font-bold" style={done ? { backgroundColor: "var(--emerald)", color: "#fff" } : { color: "var(--text-muted)" }}>{icon}</span>
      )}
      <span style={{ color: muted ? "var(--text-muted)" : "var(--text-secondary)" }}>{text}</span>
    </div>
  );
}

function CsvRecovery({ reason, onCsv }: { reason: string; onCsv: (file: File) => void }) {
  return (
    <div className="space-y-3">
      <p className="text-sm leading-relaxed" style={{ color: "var(--text-secondary)" }}>
        {reason}{" "}No problem — upload a product export instead and we&apos;ll bring them in. Your store is still being built.
      </p>
      <div className="flex flex-wrap items-center gap-3">
        <label className="inline-flex min-h-11 cursor-pointer items-center rounded-xl px-4 py-3 text-sm font-semibold text-white transition-all" style={{ backgroundColor: "var(--brand)" }}>
          Upload CSV
          <input
            type="file"
            accept=".csv,text/csv"
            className="hidden"
            onChange={(e) => { const f = e.target.files?.[0]; if (f) onCsv(f); }}
          />
        </label>
        <a href="/samples/products-sample.csv" download className="text-xs font-semibold hover:underline" style={{ color: "var(--brand)" }}>Download sample CSV</a>
      </div>
      <p className="text-xs" style={{ color: "var(--text-muted)" }}>A Shopify products export works out of the box (max 5MB). You can also import later from the Products page.</p>
    </div>
  );
}
