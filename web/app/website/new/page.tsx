"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { api, type WebsiteTheme } from "@/lib/api";
import VoiceInput from "@/components/website/VoiceInput";
import { recommendTemplateId } from "@/components/website/templateStyles";
import ImportModal from "@/components/import/ImportModal";

// Cap the description so it stays cheap for the AI (it's the one generation input).
const MAX_DESC = 1000;

// A fitting STARTER colour per template (the owner refines instantly in the editor's
// Style tab — a 0-token re-skin). Keeps the first impression on-brand.
const DEFAULT_THEME: Record<string, string> = {
  "classic-store": "warm-rose",
  "modern-grid": "ocean-blue",
  "elegant": "midnight-gold",
  "minimal": "royal-indigo",
  "bold-shop": "warm-rose",
  "warm-craft": "coral-blush",
  "fresh-market": "emerald-fresh",
  "studio-folio": "midnight-gold",
  "care-clinic": "ocean-blue",
  "boutique-luxe": "midnight-gold",
};

// Steps shown in the "building" animation (visual only — they advance on a timer
// while the single generation call runs).
const BUILD_STEPS = [
  "Understanding your business",
  "Choosing the best design",
  "Writing your headline & copy",
  "Laying out your shop",
  "Adding your products",
  "Applying your colours",
  "Polishing the details",
];

export default function NewWebsite() {
  const router = useRouter();
  const [businessName, setBusinessName] = useState("");
  const [description, setDescription] = useState("");
  const [url, setUrl] = useState("");
  const [building, setBuilding] = useState(false);
  const [stepIdx, setStepIdx] = useState(0);
  const [error, setError] = useState<string | null>(null);
  const [showImport, setShowImport] = useState(false);

  useEffect(() => {
    // Pre-fill the business name (workspace → bot) so the form is never blank.
    api.getWorkspace().then((ws) => { if (ws.name) setBusinessName((n) => n || ws.name); }).catch(() => {});
    api.listBots().then((bots) => {
      const b = bots.find((x) => !x.disabled) ?? bots[0];
      if (b?.name) setBusinessName((n) => n || b.name);
    }).catch(() => {});
  }, []);

  // Advance the build checklist while generating (purely visual).
  useEffect(() => {
    if (!building) return;
    const id = setInterval(() => setStepIdx((i) => Math.min(i + 1, BUILD_STEPS.length - 1)), 2600);
    return () => clearInterval(id);
  }, [building]);

  const generate = async () => {
    const name = businessName.trim();
    if (!name) return;
    setError(null);
    setBuilding(true);
    setStepIdx(0);
    try {
      // Save the name to the workspace (authoritative everywhere); don't block on it.
      api.updateWorkspace(name).catch(() => {});
      // No manual template/colour step — recommend the best-fit template from the
      // description + a fitting starter colour. The owner refines both in the editor.
      const template = recommendTemplateId(`${name} ${description}`);
      const theme: WebsiteTheme = { preset: DEFAULT_THEME[template] ?? "warm-rose" };
      const cfg = await api.generateWebsite({ business_name: name, template, theme, description, url: url.trim() || undefined });
      await api.saveWebsite(template, cfg);
      router.replace("/website/editor");
    } catch (e) {
      setError((e as Error).message);
      setBuilding(false);
    }
  };

  if (building) return <BuildingScreen businessName={businessName.trim() || "your business"} stepIdx={stepIdx} />;

  const field = "mt-2 w-full rounded-xl px-4 py-3 focus:outline-none";
  const fieldStyle = { backgroundColor: "var(--bg-card)", color: "var(--text-primary)", border: "1px solid var(--border)" };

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

      <div className="mx-auto max-w-2xl px-6 py-12 animate-fade-up">
        <h1 className="text-3xl font-bold" style={{ color: "var(--text-primary)" }}>Let&apos;s build your website ✨</h1>
        <p className="mt-2 text-sm leading-relaxed" style={{ color: "var(--text-muted)" }}>
          Just tell us about your business — we&apos;ll design, write and lay out a complete online store for
          you in seconds. You can change the design, colours and everything else right after.
        </p>

        {error && (
          <div className="mt-6 rounded-xl px-4 py-3 text-sm text-red-300" style={{ backgroundColor: "rgba(248,113,113,0.1)", border: "1px solid rgba(248,113,113,0.2)" }}>
            {error}
          </div>
        )}

        <div className="mt-8">
          <label className="text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Business name *</label>
          <input
            value={businessName}
            onChange={(e) => setBusinessName(e.target.value)}
            placeholder="e.g. Glow Family Salon"
            className={`${field} text-base font-semibold`}
            style={fieldStyle}
          />
        </div>

        <div className="mt-5">
          <div className="flex items-center justify-between">
            <label className="text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Describe your business</label>
            <span className="text-xs tabular-nums" style={{ color: description.length > 900 ? "var(--brand)" : "var(--text-muted)" }}>{description.length}/{MAX_DESC}</span>
          </div>
          <div className="mt-2 flex items-start gap-3">
            <textarea
              value={description}
              onChange={(e) => setDescription(e.target.value.slice(0, MAX_DESC))}
              rows={5}
              maxLength={MAX_DESC}
              placeholder="e.g. We're a family salon in Jaipur — 12 years of bridal makeup and hair styling. Warm, friendly, affordable."
              className="flex-1 rounded-xl px-4 py-3 text-sm focus:outline-none"
              style={fieldStyle}
            />
            <VoiceInput onResult={(t) => setDescription((d) => (d ? d.trim() + " " + t : t).slice(0, MAX_DESC))} />
          </div>
          <p className="mt-1.5 text-xs" style={{ color: "var(--text-muted)" }}>
            The more you say (what you sell, your city, your style), the more personal your site feels.
          </p>
        </div>

        <div className="mt-5">
          <label className="text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Have a website already? (optional)</label>
          <input
            value={url}
            onChange={(e) => setUrl(e.target.value)}
            placeholder="https://yourbusiness.com — we'll read it for facts"
            className={`${field} text-sm`}
            style={fieldStyle}
          />
        </div>

        {/* Import entry — stock the new site from an existing store in one step. */}
        <div className="mt-5 flex flex-wrap items-center justify-between gap-3 rounded-xl px-4 py-3.5" style={{ backgroundColor: "var(--brand-soft)", border: "1px solid var(--border)" }}>
          <p className="text-sm" style={{ color: "var(--text-secondary)" }}>
            <span className="font-semibold" style={{ color: "var(--text-primary)" }}>Already selling online?</span>{" "}
            Import your products so your new site is stocked from day one.
          </p>
          <button
            onClick={() => setShowImport(true)}
            className="shrink-0 rounded-lg px-3.5 py-2 text-sm font-semibold transition-all"
            style={{ backgroundColor: "var(--bg-card)", color: "var(--brand)", border: "1px solid var(--border)" }}
          >
            Import products
          </button>
        </div>

        <button
          onClick={generate}
          disabled={!businessName.trim()}
          className="mt-8 w-full rounded-xl py-4 text-base font-semibold text-white transition-all disabled:opacity-40"
          style={{ backgroundColor: "var(--brand)" }}
        >
          ✨ Generate my website
        </button>
        <p className="mt-3 text-center text-xs" style={{ color: "var(--text-muted)" }}>
          Your products are added automatically — and if you haven&apos;t added any yet, we&apos;ll start you with samples you can edit.
        </p>
      </div>

      {showImport && <ImportModal context="website" onClose={() => setShowImport(false)} />}
    </div>
  );
}

// BuildingScreen — a personalised, graphical "we're crafting your site" moment: a
// shimmering site skeleton + a step checklist that ticks through while the single
// generation call runs.
function BuildingScreen({ businessName, stepIdx }: { businessName: string; stepIdx: number }) {
  return (
    <div className="grid min-h-screen place-items-center px-6" style={{ backgroundColor: "var(--bg-app)" }}>
      <div className="w-full max-w-lg animate-fade-up text-center">
        <div className="mx-auto mb-8 w-full max-w-xs overflow-hidden rounded-2xl shadow-2xl" style={{ border: "1px solid var(--border)" }}>
          <div className="h-16 animate-pulse" style={{ background: "linear-gradient(135deg, var(--brand), #7b42e5)" }} />
          <div className="space-y-2.5 bg-white p-4">
            <div className="mx-auto h-3 w-2/3 animate-pulse rounded-full bg-slate-200" />
            <div className="mx-auto h-2 w-1/2 animate-pulse rounded-full bg-slate-100" />
            <div className="grid grid-cols-3 gap-2 pt-2">
              {[0, 1, 2].map((i) => <div key={i} className="h-12 animate-pulse rounded-lg bg-slate-100" />)}
            </div>
          </div>
        </div>
        <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>
          Designing {businessName}&apos;s website…
        </h1>
        <p className="mt-1 text-sm" style={{ color: "var(--text-muted)" }}>Hang tight — this takes about 10–20 seconds.</p>
        <div className="mx-auto mt-6 max-w-xs space-y-2.5 text-left">
          {BUILD_STEPS.map((s, i) => {
            const done = i < stepIdx;
            const active = i === stepIdx;
            return (
              <div key={s} className="flex items-center gap-2.5 text-sm transition-all" style={{ opacity: i <= stepIdx ? 1 : 0.35 }}>
                <span
                  className="grid h-5 w-5 shrink-0 place-items-center rounded-full text-[11px] font-bold"
                  style={done
                    ? { backgroundColor: "var(--brand)", color: "#fff" }
                    : active
                      ? { border: "2px solid var(--brand)", color: "var(--brand)" }
                      : { border: "1px solid var(--border)", color: "var(--text-muted)" }}
                >
                  {done ? "✓" : ""}
                </span>
                <span style={{ color: i <= stepIdx ? "var(--text-secondary)" : "var(--text-muted)" }}>
                  {s}{active ? "…" : ""}
                </span>
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
}
