"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import {
  api,
  type WebsiteTemplate,
  type ThemePreset,
  type WebsiteTheme,
} from "@/lib/api";
import VoiceInput from "@/components/website/VoiceInput";

type Step = 1 | 2 | 3 | 4;

const businessChips = [
  { key: "salon", label: "Salon / Spa" },
  { key: "boutique", label: "Boutique / Retail" },
  { key: "food", label: "Food / Café" },
  { key: "generic", label: "Other" },
];

export default function NewWebsite() {
  const router = useRouter();
  const [step, setStep] = useState<Step>(1);
  const [templates, setTemplates] = useState<WebsiteTemplate[]>([]);
  const [themes, setThemes] = useState<ThemePreset[]>([]);
  const [filter, setFilter] = useState<string>("all");

  const [template, setTemplate] = useState<string>("");
  const [theme, setTheme] = useState<ThemePreset | null>(null);
  const [businessName, setBusinessName] = useState("");
  const [description, setDescription] = useState("");
  const [url, setUrl] = useState("");

  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api.websiteTemplates().then((d) => {
      setTemplates(d.templates);
      setThemes(d.themes);
    }).catch((e) => setError(e.message));
    // Pre-fill the business name from the workspace, falling back to the bot name,
    // so the site feels personal from the first screen (never blank).
    api.getWorkspace().then((ws) => {
      if (ws.name) setBusinessName((n) => n || ws.name);
    }).catch(() => {});
    api.listBots().then((bots) => {
      const b = bots.find((x) => !x.disabled) ?? bots[0];
      if (b?.name) setBusinessName((n) => n || b.name);
    }).catch(() => {});
  }, []);

  const shownTemplates =
    filter === "all" ? templates : templates.filter((t) => t.business_type === filter);

  const generate = async () => {
    if (!template || !theme) return;
    setStep(4);
    setError(null);
    const themePayload: WebsiteTheme = { preset: theme.id };
    const name = businessName.trim();
    try {
      // Save the business name to the workspace so it shows on the dashboard and
      // is the authoritative name everywhere (don't block generation if it fails).
      if (name) api.updateWorkspace(name).catch(() => {});
      const cfg = await api.generateWebsite({
        business_name: name,
        template,
        theme: themePayload,
        description,
        url: url.trim() || undefined,
      });
      // Persist the draft so the editor loads it, then go to the editor.
      await api.saveWebsite(template, cfg);
      router.replace("/website/editor");
    } catch (e) {
      setError((e as Error).message);
      setStep(3); // back to the last decision so they can retry
    }
  };

  return (
    <div className="min-h-screen" style={{ backgroundColor: "var(--bg-app)" }}>
      {/* Top progress bar */}
      <div
        className="sticky top-0 z-10 flex items-center justify-between px-6 py-4"
        style={{ backgroundColor: "var(--bg-sidebar)", borderBottom: "1px solid var(--border)" }}
      >
        <div className="flex items-center gap-2">
          {[1, 2, 3, 4].map((n) => (
            <div
              key={n}
              className="h-2 w-10 rounded-full transition-all"
              style={{ backgroundColor: n <= step ? "var(--brand)" : "var(--border)" }}
            />
          ))}
        </div>
        <span className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>
          Build your website
        </span>
        <button
          onClick={() => router.push("/website")}
          className="text-sm font-medium"
          style={{ color: "var(--text-muted)" }}
        >
          Save & exit
        </button>
      </div>

      <div className="mx-auto max-w-4xl px-6 py-10 animate-fade-up">
        {error && (
          <div
            className="mb-6 rounded-xl px-4 py-3 text-sm text-red-300"
            style={{ backgroundColor: "rgba(248,113,113,0.1)", border: "1px solid rgba(248,113,113,0.2)" }}
          >
            {error}
          </div>
        )}

        {/* STEP 1 — choose a style */}
        {step === 1 && (
          <div>
            <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Choose a style</h1>
            <p className="mt-1 text-sm" style={{ color: "var(--text-muted)" }}>
              Pick a template — you can change everything later.
            </p>
            <div className="mt-5 flex flex-wrap gap-2">
              {[{ key: "all", label: "All" }, ...businessChips].map((c) => (
                <button
                  key={c.key}
                  onClick={() => setFilter(c.key)}
                  className="rounded-full px-3.5 py-1.5 text-sm font-medium transition-all"
                  style={
                    filter === c.key
                      ? { backgroundColor: "var(--brand)", color: "#fff" }
                      : { backgroundColor: "var(--bg-card)", color: "var(--text-secondary)", border: "1px solid var(--border)" }
                  }
                >
                  {c.label}
                </button>
              ))}
            </div>
            <div className="mt-6 grid gap-4 sm:grid-cols-2">
              {shownTemplates.map((t) => (
                <button
                  key={t.id}
                  onClick={() => setTemplate(t.id)}
                  className="rounded-2xl p-5 text-left transition-all"
                  style={{
                    backgroundColor: "var(--bg-card)",
                    border: template === t.id ? "2px solid var(--brand)" : "1px solid var(--border)",
                  }}
                >
                  <TemplateThumb id={t.id} />
                  <div className="mt-4 flex items-center justify-between">
                    <span className="font-semibold" style={{ color: "var(--text-primary)" }}>{t.name}</span>
                    {template === t.id && (
                      <span className="text-xs font-bold" style={{ color: "var(--brand)" }}>Selected ✓</span>
                    )}
                  </div>
                  <p className="mt-1 text-xs leading-relaxed" style={{ color: "var(--text-muted)" }}>{t.description}</p>
                </button>
              ))}
            </div>
            <StepNav onNext={() => setStep(2)} nextDisabled={!template} />
          </div>
        )}

        {/* STEP 2 — describe */}
        {step === 2 && (
          <div>
            <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Tell us about your business</h1>
            <p className="mt-1 text-sm" style={{ color: "var(--text-muted)" }}>
              We&apos;ll use this to make the site feel truly yours. Your products are added automatically.
            </p>

            <div className="mt-5">
              <label className="text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>
                Business name *
              </label>
              <input
                value={businessName}
                onChange={(e) => setBusinessName(e.target.value)}
                placeholder="e.g. Glow Family Salon"
                className="mt-2 w-full rounded-xl px-4 py-3 text-base font-semibold focus:outline-none"
                style={{ backgroundColor: "var(--bg-card)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
              />
            </div>

            <label className="mt-4 block text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>
              Describe your business
            </label>
            <div className="mt-2 flex items-start gap-3">
              <textarea
                value={description}
                onChange={(e) => setDescription(e.target.value)}
                rows={5}
                placeholder="e.g. We're a family salon in Jaipur, 12 years of bridal makeup and hair styling, warm and friendly."
                className="flex-1 rounded-xl px-4 py-3 text-sm focus:outline-none"
                style={{ backgroundColor: "var(--bg-card)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
              />
              <VoiceInput onResult={(t) => setDescription((d) => (d ? d.trim() + " " + t : t))} />
            </div>
            <div className="mt-4">
              <label className="text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>
                Have a site already? (optional)
              </label>
              <input
                value={url}
                onChange={(e) => setUrl(e.target.value)}
                placeholder="https://yourbusiness.com — we'll read it for facts"
                className="mt-2 w-full rounded-xl px-4 py-3 text-sm focus:outline-none"
                style={{ backgroundColor: "var(--bg-card)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
              />
            </div>
            <StepNav onBack={() => setStep(1)} onNext={() => setStep(3)} nextDisabled={!businessName.trim()} />
          </div>
        )}

        {/* STEP 3 — colours */}
        {step === 3 && (
          <div>
            <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Pick your colours</h1>
            <p className="mt-1 text-sm" style={{ color: "var(--text-muted)" }}>One tap — you can fine-tune later.</p>
            <div className="mt-6 grid gap-4 sm:grid-cols-3">
              {themes.map((th) => (
                <button
                  key={th.id}
                  onClick={() => setTheme(th)}
                  className="rounded-2xl p-5 text-left transition-all"
                  style={{
                    backgroundColor: "var(--bg-card)",
                    border: theme?.id === th.id ? "2px solid var(--brand)" : "1px solid var(--border)",
                  }}
                >
                  <div className="flex gap-2">
                    <span className="h-10 w-10 rounded-full" style={{ backgroundColor: th.primary }} />
                    <span className="h-10 w-10 rounded-full" style={{ backgroundColor: th.accent }} />
                  </div>
                  <div className="mt-3 font-semibold" style={{ color: "var(--text-primary)" }}>{th.name}</div>
                  <div className="text-xs" style={{ color: "var(--text-muted)", fontFamily: th.font }}>{th.font}</div>
                </button>
              ))}
            </div>
            <StepNav onBack={() => setStep(2)} onNext={generate} nextLabel="✨ Generate my website" nextDisabled={!theme} />
          </div>
        )}

        {/* STEP 4 — generating */}
        {step === 4 && (
          <div className="py-20 text-center">
            <div className="mx-auto mb-8 h-16 w-16 animate-spin rounded-full border-4" style={{ borderColor: "var(--border)", borderTopColor: "var(--brand)" }} />
            <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Building your website…</h1>
            <p className="mt-2 text-sm" style={{ color: "var(--text-muted)" }}>
              Writing your copy, laying out your services, adding your products. This takes 10–20 seconds.
            </p>
          </div>
        )}
      </div>
    </div>
  );
}

function StepNav({
  onBack,
  onNext,
  nextLabel = "Continue →",
  nextDisabled,
}: {
  onBack?: () => void;
  onNext: () => void;
  nextLabel?: string;
  nextDisabled?: boolean;
}) {
  return (
    <div className="mt-10 flex items-center justify-between">
      {onBack ? (
        <button onClick={onBack} className="text-sm font-medium" style={{ color: "var(--text-muted)" }}>
          ← Back
        </button>
      ) : (
        <span />
      )}
      <button
        onClick={onNext}
        disabled={nextDisabled}
        className="rounded-xl px-6 py-3 text-sm font-semibold text-white transition-all disabled:opacity-40"
        style={{ backgroundColor: "var(--brand)" }}
      >
        {nextLabel}
      </button>
    </div>
  );
}

// TemplateThumb is a tiny abstract preview so the gallery feels visual without
// shipping screenshots. Each template id gets a distinct mini-layout.
function TemplateThumb({ id }: { id: string }) {
  const palettes: Record<string, [string, string]> = {
    "salon-elegant": ["#b45309", "#f59e0b"],
    "boutique-grid": ["#e11d48", "#fb7185"],
    "food-menu": ["#047857", "#10b981"],
    "simple-one-page": ["#4338ca", "#818cf8"],
  };
  const [p, a] = palettes[id] || ["#64748b", "#94a3b8"];
  return (
    <div className="overflow-hidden rounded-xl" style={{ border: "1px solid var(--border)" }}>
      <div className="h-12" style={{ background: `linear-gradient(135deg, ${p}, ${a})` }} />
      <div className="space-y-1.5 p-3" style={{ backgroundColor: "#fff" }}>
        <div className="h-2 w-2/3 rounded-full" style={{ backgroundColor: p, opacity: 0.7 }} />
        <div className="grid grid-cols-3 gap-1.5 pt-1">
          {[0, 1, 2].map((i) => (
            <div key={i} className="h-8 rounded-md" style={{ backgroundColor: "#f1f5f9" }} />
          ))}
        </div>
      </div>
    </div>
  );
}
