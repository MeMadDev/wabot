"use client";

import { useEffect, useState, type ReactNode } from "react";
import { useRouter } from "next/navigation";
import {
  api,
  type WebsiteTemplate,
  type ThemePreset,
  type WebsiteTheme,
} from "@/lib/api";
import VoiceInput from "@/components/website/VoiceInput";

type Step = 1 | 2 | 3 | 4;

// Cap the description so it stays cheap for the AI (it's the one generation input).
const MAX_DESC = 1000;

export default function NewWebsite() {
  const router = useRouter();
  const [step, setStep] = useState<Step>(1);
  const [templates, setTemplates] = useState<WebsiteTemplate[]>([]);
  const [themes, setThemes] = useState<ThemePreset[]>([]);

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
              Every style is a full online store and works for any business — the tags show what each one
              is especially good for. You can change everything later.
            </p>
            <div className="mt-6 grid gap-4 sm:grid-cols-2">
              {templates.map((t) => (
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
                  {t.best_for?.length > 0 && (
                    <div className="mt-3">
                      <span className="text-[10px] font-bold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>
                        Great for
                      </span>
                      <div className="mt-1.5 flex flex-wrap gap-1.5">
                        {t.best_for.map((b) => (
                          <span
                            key={b}
                            className="rounded-full px-2 py-0.5 text-[11px] font-medium"
                            style={{ backgroundColor: "var(--brand-soft)", color: "var(--brand)" }}
                          >
                            {b}
                          </span>
                        ))}
                      </div>
                    </div>
                  )}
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

            <div className="mt-4 flex items-center justify-between">
              <label className="block text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>
                Describe your business
              </label>
              <span className="text-xs tabular-nums" style={{ color: description.length > 900 ? "var(--brand)" : "var(--text-muted)" }}>
                {description.length}/{MAX_DESC}
              </span>
            </div>
            <div className="mt-2 flex items-start gap-3">
              <textarea
                value={description}
                onChange={(e) => setDescription(e.target.value.slice(0, MAX_DESC))}
                rows={5}
                maxLength={MAX_DESC}
                placeholder="e.g. We're a family salon in Jaipur, 12 years of bridal makeup and hair styling, warm and friendly."
                className="flex-1 rounded-xl px-4 py-3 text-sm focus:outline-none"
                style={{ backgroundColor: "var(--bg-card)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
              />
              <VoiceInput onResult={(t) => setDescription((d) => (d ? d.trim() + " " + t : t).slice(0, MAX_DESC))} />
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

// TemplateThumb is an abstract preview so the gallery feels visual without shipping
// screenshots. Each template renders a DISTINCT mini-layout (header height, grid
// density, spacing) so the owner can see the difference at a glance — not just a
// recoloured copy of the same sketch. (W-B replaces these with the real, distinct
// template layouts; the sketches hint at that character today.)
function TemplateThumb({ id }: { id: string }) {
  const palettes: Record<string, [string, string]> = {
    "classic-store": ["#b45309", "#f59e0b"],
    "modern-grid": ["#e11d48", "#fb7185"],
    "elegant": ["#1e293b", "#eab308"],
    "minimal": ["#4338ca", "#818cf8"],
    "bold-shop": ["#ea580c", "#f59e0b"],
    "warm-craft": ["#9a3412", "#fbbf24"],
  };
  const [p, a] = palettes[id] || ["#64748b", "#94a3b8"];
  const tile = (h = "h-8") => <div className={`${h} rounded-md`} style={{ backgroundColor: "#f1f5f9" }} />;
  const line = (w: string, op: number, color = p) => (
    <div className="h-1.5 rounded-full" style={{ width: w, backgroundColor: color, opacity: op }} />
  );

  const headerH = id === "bold-shop" ? "h-20" : id === "elegant" ? "h-16" : id === "minimal" ? "h-7" : "h-12";
  let body: ReactNode;
  switch (id) {
    case "bold-shop": // food/bold: big banner + image tiles
      body = (
        <div className="space-y-1.5 p-3">
          <div className="grid grid-cols-3 gap-1.5">
            {[0, 1, 2].map((i) => <div key={i} className="h-7 rounded-md" style={{ backgroundColor: `${a}40` }} />)}
          </div>
        </div>
      );
      break;
    case "warm-craft": // homely: centred title + 2 soft cards
      body = (
        <div className="space-y-2 px-4 py-3">
          <div className="mx-auto">{line("50%", 0.6)}</div>
          <div className="grid grid-cols-2 gap-2 pt-1">
            <div className="h-9 rounded-xl" style={{ backgroundColor: "#f1f5f9" }} />
            <div className="h-9 rounded-xl" style={{ backgroundColor: "#f1f5f9" }} />
          </div>
        </div>
      );
      break;
    case "modern-grid": // product-forward: dense image grid
      body = (
        <div className="space-y-1.5 p-3">
          {line("40%", 0.7)}
          <div className="grid grid-cols-3 gap-1.5 pt-0.5">
            {[0, 1, 2, 3, 4, 5].map((i) => (
              <div key={i} className="h-6 rounded-md" style={{ backgroundColor: i % 2 ? `${a}33` : "#f1f5f9" }} />
            ))}
          </div>
        </div>
      );
      break;
    case "elegant": // editorial: centred, airy, 2 spaced cards
      body = (
        <div className="space-y-2 px-4 py-3">
          <div className="mx-auto">{line("55%", 0.6)}</div>
          <div className="mx-auto">{line("70%", 0.3)}</div>
          <div className="grid grid-cols-2 gap-3 pt-1">{tile("h-9")}{tile("h-9")}</div>
        </div>
      );
      break;
    case "minimal": // one-pager: lots of whitespace, single row
      body = (
        <div className="space-y-2 px-5 py-4">
          <div className="mx-auto">{line("40%", 0.7)}</div>
          <div className="mx-auto">{line("60%", 1, "#e2e8f0")}</div>
          <div className="pt-2">{tile("h-6")}</div>
        </div>
      );
      break;
    default: // classic-store: balanced hero + 3-col grid
      body = (
        <div className="space-y-1.5 p-3">
          {line("66%", 0.7)}
          <div className="grid grid-cols-3 gap-1.5 pt-1">{tile()}{tile()}{tile()}</div>
        </div>
      );
  }

  return (
    <div className="overflow-hidden rounded-xl" style={{ border: "1px solid var(--border)" }}>
      <div className={headerH} style={{ background: `linear-gradient(135deg, ${p}, ${a})` }} />
      <div style={{ backgroundColor: "#fff" }}>{body}</div>
    </div>
  );
}
