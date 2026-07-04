"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import {
  api,
  storeUrl,
  type EditableSite,
  type Product,
  type WebsiteConfig,
  type WebsiteRegistry,
  type WebsiteSection,
  type WebsiteTemplate,
  type WebsiteVersion,
} from "@/lib/api";
import SiteRenderer from "@/components/website/SiteRenderer";
import SectionPanel from "@/components/website/editor/SectionPanel";
import ThemePanel from "@/components/website/editor/ThemePanel";
import HistoryDrawer from "@/components/website/editor/HistoryDrawer";
import PublishModal from "@/components/website/editor/PublishModal";
import { BusinessEditor, SeoEditor, CheckoutEditor } from "@/components/website/editor/panels";
import { assertRegistryContract, seedSectionSettings, type ControlCtx } from "@/components/website/editor/controls";

type Tab = "section" | "business" | "theme" | "seo" | "checkout";
type MobileView = "edit" | "preview" | "theme";
const AUTOSAVE_MS = 30_000;

export default function WebsiteEditor() {
  const router = useRouter();
  const [site, setSite] = useState<EditableSite | null>(null);
  const [config, setConfig] = useState<WebsiteConfig | null>(null);
  const [registry, setRegistry] = useState<WebsiteRegistry | null>(null);
  const [products, setProducts] = useState<Product[]>([]);
  const [templates, setTemplates] = useState<WebsiteTemplate[]>([]);
  const [selected, setSelected] = useState<number | null>(0);
  const [tab, setTab] = useState<Tab>("theme");
  const [dirty, setDirty] = useState(false);
  const [saving, setSaving] = useState(false);
  const [saveHint, setSaveHint] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [showPublish, setShowPublish] = useState(false);
  const [showHistory, setShowHistory] = useState(false);
  const [versions, setVersions] = useState<WebsiteVersion[]>([]);
  const [versionsLoading, setVersionsLoading] = useState(false);
  // Mobile (<lg): a bottom tab bar (Edit / Preview / Theme); "edit" shows the section
  // list, and tapping a section pushes its settings full-width (mobileFocus).
  const [mobileView, setMobileView] = useState<MobileView>("edit");
  const [mobileFocus, setMobileFocus] = useState(false);

  const configRef = useRef<WebsiteConfig | null>(null);
  configRef.current = config;

  useEffect(() => {
    api.getWebsite().then((s) => {
      if (!s.exists) { router.replace("/website/new"); return; }
      setSite(s);
      setConfig(s.config);
    }).catch((e) => setError(e.message));
    api.getWebsiteRegistry().then((r) => { setRegistry(r); assertRegistryContract(r); }).catch(() => {});
    api.listCatalogue().then(setProducts).catch(() => {});
    api.websiteTemplates().then((d) => setTemplates(d.templates)).catch(() => {});
  }, [router]);

  const update = useCallback((next: WebsiteConfig) => {
    setConfig(next);
    setDirty(true);
    setSaveHint("");
  }, []);
  const updateSection = (i: number, patch: Partial<WebsiteSection>) => {
    if (!config) return;
    update({ ...config, sections: config.sections.map((s, idx) => (idx === i ? { ...s, ...patch } : s)) });
  };
  const moveSection = (i: number, dir: -1 | 1) => {
    if (!config) return;
    const j = i + dir;
    if (j < 0 || j >= config.sections.length) return;
    const sections = [...config.sections];
    [sections[i], sections[j]] = [sections[j], sections[i]];
    update({ ...config, sections });
    setSelected(j);
  };
  const removeSection = (i: number) => {
    if (!config) return;
    update({ ...config, sections: config.sections.filter((_, idx) => idx !== i) });
    setSelected(null);
    setMobileFocus(false);
  };
  // Add a section seeded from its registry preset (never an empty grey box). The seed
  // uses the section's STORAGE SHAPE (settingBinding): a legacy section gets flat core
  // fields + Section.items rows; a new-type (S4) section gets Section.settings + typed
  // Section.blocks — exactly what the storefront renderer reads (so it's never empty).
  const addSection = (type: string) => {
    if (!config) return;
    const def = registry?.sections.find((d) => d.type === type);
    const preset = def?.presets?.[0];
    const s: WebsiteSection = { type, visible: true };
    if (def) {
      const { flat, settings, colorScheme } = seedSectionSettings(def, preset?.settings ?? {});
      Object.assign(s, flat);
      if (colorScheme) s.color_scheme = colorScheme;
      if (Object.keys(settings).length) s.settings = settings;
      if (preset?.blocks?.length) {
        if (def.legacy) s.items = preset.blocks.map((b) => ({ ...(b.settings ?? {}) }));
        else s.blocks = preset.blocks.map((b) => ({ type: b.type, settings: { ...(b.settings ?? {}) } }));
      }
    }
    update({ ...config, sections: [...config.sections, s] });
    setSelected(config.sections.length);
    setTab("section");
    setMobileFocus(true);
  };

  // ── draft / publish / autosave ──────────────────────────────────────────────
  const saveDraft = useCallback(async (): Promise<EditableSite | null> => {
    const cfg = configRef.current;
    if (!cfg) return null;
    setSaving(true);
    setError(null);
    try {
      const s = await api.saveWebsite(cfg.template, cfg);
      setSite(s);
      setDirty(false);
      setSaveHint("Saved ✓");
      return s;
    } catch (e) {
      setError((e as Error).message);
      return null;
    } finally {
      setSaving(false);
    }
  }, []);

  // Autosave ~30s after the last edit (draft only — never publishes).
  useEffect(() => {
    if (!dirty || saving) return;
    const id = setTimeout(async () => {
      const cfg = configRef.current;
      if (!cfg) return;
      try {
        const s = await api.autosaveWebsite(cfg.template, cfg);
        setSite(s);
        setDirty(false);
        setSaveHint("Saved · just now");
      } catch { /* stay dirty; a manual save still works */ }
    }, AUTOSAVE_MS);
    return () => clearTimeout(id);
  }, [config, dirty, saving]);

  const openPreview = async () => {
    if (dirty) await saveDraft();
    window.open("/website/preview", "_blank");
  };

  const doPublish = async (slug: string) => {
    if (dirty) { const s = await saveDraft(); if (!s) throw new Error("Could not save your changes"); }
    const s = await api.publishWebsite(slug);
    setSite(s);
    setDirty(false);
    setShowPublish(false);
    setSaveHint("Published ✓");
  };
  const doUnpublish = async () => {
    await api.unpublishWebsite();
    setSite((s) => (s ? { ...s, published: false } : s));
    setShowPublish(false);
  };

  // Discard unpublished changes → revert the working copy to the live published site.
  const discard = async () => {
    if (!site) return;
    if (!confirm("Discard your unpublished changes and go back to the live version?")) return;
    setSaving(true);
    setError(null);
    try {
      let es: EditableSite;
      if (site.has_draft) {
        const { versions: vs } = await api.listWebsiteVersions();
        const pub = vs.find((v) => v.kind === "publish");
        es = pub ? await api.restoreWebsiteVersion(pub.id) : await api.getWebsite();
      } else {
        es = await api.getWebsite();
      }
      setSite(es);
      setConfig(es.config);
      setDirty(false);
      setSaveHint("");
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setSaving(false);
    }
  };

  const openHistory = async () => {
    setShowHistory(true);
    setVersionsLoading(true);
    try {
      const { versions: vs } = await api.listWebsiteVersions();
      setVersions(vs);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setVersionsLoading(false);
    }
  };
  const restoreVersion = async (id: string) => {
    const es = await api.restoreWebsiteVersion(id);
    setSite(es);
    setConfig(es.config);
    setDirty(false);
    setShowHistory(false);
    setSaveHint("Restored to a draft — review, then Publish");
  };

  const ctx: ControlCtx = useMemo(
    () => ({ products, schemes: config?.theme.schemes ?? [], onManageSchemes: () => { setTab("theme"); setMobileView("theme"); } }),
    [products, config?.theme.schemes],
  );

  if (error && !config) return <div className="p-8 text-sm text-red-400">{error}</div>;
  if (!config || !site) return <div className="p-8 text-sm" style={{ color: "var(--text-muted)" }}>Loading your site…</div>;

  const isLive = site.published && !site.has_draft && !dirty;
  const hasUnpublished = site.published && (dirty || site.has_draft);
  const def = selected != null ? registry?.sections.find((d) => d.type === config.sections[selected]?.type) : undefined;

  // ── shared renderers ────────────────────────────────────────────────────────
  const navBtn = (id: Tab, label: string) => (
    <button
      onClick={() => { setTab(id); setSelected(null); setMobileFocus(true); }}
      className="w-full rounded-lg px-2.5 py-2 text-left text-sm"
      style={{ backgroundColor: tab === id ? "var(--brand-soft)" : "transparent", color: "var(--text-secondary)" }}
    >
      {label}
    </button>
  );

  const leftNav = (
    <>
      <p className="px-1 pb-2 text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Sections</p>
      <div className="space-y-1">
        {config.sections.map((s, i) => {
          const label = registry?.sections.find((d) => d.type === s.type)?.label ?? s.type;
          return (
            <div
              key={i}
              onClick={() => { setSelected(i); setTab("section"); setMobileFocus(true); }}
              className="group flex items-center gap-2 rounded-lg px-2.5 py-2 text-sm transition-all cursor-pointer"
              style={{
                backgroundColor: selected === i && tab === "section" ? "var(--brand-soft)" : "transparent",
                color: s.visible === false ? "var(--text-muted)" : "var(--text-secondary)",
              }}
            >
              <span className="flex-1 truncate">{label}{s.visible === false && " · hidden"}</span>
              <button onClick={(e) => { e.stopPropagation(); moveSection(i, -1); }} className="opacity-0 group-hover:opacity-100" title="Move up" style={{ color: "var(--text-muted)" }}>↑</button>
              <button onClick={(e) => { e.stopPropagation(); moveSection(i, 1); }} className="opacity-0 group-hover:opacity-100" title="Move down" style={{ color: "var(--text-muted)" }}>↓</button>
            </div>
          );
        })}
      </div>

      <div className="mt-3">
        <p className="px-1 pb-1.5 text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Add section</p>
        <div className="flex flex-wrap gap-1.5">
          {(registry?.sections ?? []).map((d) => (
            <button key={d.type} onClick={() => addSection(d.type)} className="rounded-md px-2 py-1 text-xs transition-all" style={{ backgroundColor: "var(--bg-card)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>
              + {d.label}
            </button>
          ))}
        </div>
      </div>

      <div className="mt-4 space-y-1 border-t pt-3" style={{ borderColor: "var(--border)" }}>
        {navBtn("theme", "⚙ Theme (colours, fonts, style)")}
        {navBtn("business", "Business info")}
        {navBtn("seo", "SEO (Google)")}
        {navBtn("checkout", "Checkout & delivery")}
      </div>

      <div className="mt-4 border-t pt-3" style={{ borderColor: "var(--border)" }}>
        <button
          onClick={async () => {
            if (!confirm("Delete this website and start over with a new template? This can't be undone.")) return;
            try { await api.deleteWebsite(); router.replace("/website/new"); } catch (e) { alert((e as Error).message); }
          }}
          className="w-full rounded-lg px-2.5 py-2 text-left text-sm font-medium text-red-400 transition-all hover:bg-red-400/10"
        >
          Start over (delete &amp; pick a new template)
        </button>
      </div>
    </>
  );

  const panel = (() => {
    if (tab === "section") {
      if (selected != null && config.sections[selected] && def) {
        return <SectionPanel def={def} section={config.sections[selected]} ctx={ctx} onChange={(p) => updateSection(selected, p)} onDelete={() => removeSection(selected)} />;
      }
      return <p className="text-sm" style={{ color: "var(--text-muted)" }}>Select a section to edit it.</p>;
    }
    if (tab === "business") return <BusinessEditor config={config} onChange={update} />;
    if (tab === "theme") return registry ? <ThemePanel config={config} theme={registry.theme} templates={templates} onChange={update} /> : null;
    if (tab === "seo") return <SeoEditor config={config} slug={site.slug} onChange={update} />;
    if (tab === "checkout") return <CheckoutEditor config={config} onChange={update} />;
    return null;
  })();

  const preview = (
    <main className="h-full overflow-y-auto" style={{ backgroundColor: "#e5e7eb" }}>
      <div className="mx-auto mt-4 max-w-3xl px-4 text-center">
        <span className="text-xs" style={{ color: "var(--text-muted)" }}>Visual preview — click a product or the cart to open the full interactive preview.</span>
      </div>
      <div className="mx-auto my-4 max-w-3xl overflow-hidden rounded-xl bg-white shadow-2xl">
        <SiteRenderer config={config} products={products} interactive editorPreview cartCount={0} onCartClick={openPreview} onProductClick={openPreview} />
      </div>
    </main>
  );

  return (
    <div className="flex h-screen flex-col" style={{ backgroundColor: "var(--bg-app)" }}>
      {/* Top bar */}
      <div className="flex items-center justify-between gap-3 px-4 py-2.5 sm:px-5" style={{ backgroundColor: "var(--bg-sidebar)", borderBottom: "1px solid var(--border)" }}>
        <div className="flex min-w-0 items-center gap-2 sm:gap-3">
          <button onClick={() => router.push("/website")} className="text-sm" style={{ color: "var(--text-muted)" }}>←<span className="hidden sm:inline"> Exit</span></button>
          <span className="truncate text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{config.business.name}</span>
          <span className="shrink-0 rounded-full px-2 py-0.5 text-[11px] font-semibold" style={isLive ? { backgroundColor: "rgba(35,180,134,0.15)", color: "var(--emerald)" } : { backgroundColor: "rgba(245,158,11,0.15)", color: "#f59e0b" }}>
            {isLive ? "Live" : "Draft"}
          </span>
          {saveHint && <span className="hidden text-xs md:inline" style={{ color: "var(--text-muted)" }}>{saveHint}</span>}
        </div>
        <div className="flex shrink-0 items-center gap-1.5 sm:gap-2">
          <button onClick={openPreview} className="hidden rounded-lg px-3 py-2 text-sm font-medium sm:block" style={{ backgroundColor: "var(--bg-card)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>Preview ↗</button>
          {site.published && site.slug && (
            <a href={storeUrl(site.slug)} target="_blank" rel="noreferrer" className="hidden rounded-lg px-3 py-2 text-sm font-medium lg:block" style={{ backgroundColor: "var(--bg-card)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>View live ↗</a>
          )}
          <button onClick={openHistory} title="Version history" className="rounded-lg px-2.5 py-2 text-sm font-medium" style={{ backgroundColor: "var(--bg-card)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>↺<span className="hidden sm:inline"> History</span></button>
          <button onClick={saveDraft} disabled={saving || !dirty} className="rounded-lg px-3 py-2 text-sm font-medium transition-all disabled:opacity-40 sm:px-4" style={{ backgroundColor: "var(--bg-card)", color: "var(--text-primary)", border: "1px solid var(--border)" }}>{saving ? "Saving…" : "Save draft"}</button>
          <button onClick={() => setShowPublish(true)} className="rounded-lg px-3 py-2 text-sm font-semibold text-white sm:px-4" style={{ backgroundColor: "var(--brand)" }}>Publish</button>
        </div>
      </div>

      {/* Unpublished-changes strip (the safety net) */}
      {hasUnpublished && (
        <div className="flex items-center justify-between gap-2 px-4 py-2 sm:px-5" style={{ backgroundColor: "var(--bg-card-alt)", borderBottom: "1px solid var(--border)" }}>
          <span className="text-xs" style={{ color: "var(--text-secondary)" }}>You have unpublished changes.</span>
          <div className="flex items-center gap-3">
            <button onClick={discard} className="text-xs font-medium text-red-400">Discard</button>
            <button onClick={() => setShowPublish(true)} className="rounded-lg px-3 py-1.5 text-xs font-semibold text-white" style={{ backgroundColor: "var(--brand)" }}>Publish changes</button>
          </div>
        </div>
      )}

      {error && <div className="px-5 py-2 text-sm text-red-400">{error}</div>}

      {/* Desktop three-pane (lg+) */}
      <div className="hidden min-h-0 flex-1 lg:flex">
        <aside className="w-56 shrink-0 overflow-y-auto p-3" style={{ borderRight: "1px solid var(--border)" }}>{leftNav}</aside>
        <div className="min-w-0 flex-1">{preview}</div>
        <aside className="w-80 shrink-0 overflow-y-auto p-4" style={{ borderLeft: "1px solid var(--border)" }}>{panel}</aside>
      </div>

      {/* Mobile single-pane (<lg) + bottom tab bar */}
      <div className="min-h-0 flex-1 overflow-hidden lg:hidden">
        {mobileView === "preview" && preview}
        {mobileView === "theme" && (
          <div className="h-full overflow-y-auto p-4">{registry && <ThemePanel config={config} theme={registry.theme} templates={templates} onChange={update} />}</div>
        )}
        {mobileView === "edit" && (
          <div className="h-full overflow-y-auto p-4">
            {mobileFocus ? (
              <div>
                <button onClick={() => setMobileFocus(false)} className="mb-3 flex items-center gap-1 text-sm" style={{ color: "var(--text-muted)" }}>‹ Back</button>
                {panel}
              </div>
            ) : leftNav}
          </div>
        )}
      </div>
      <nav className="flex shrink-0 items-stretch lg:hidden" style={{ backgroundColor: "var(--bg-sidebar)", borderTop: "1px solid var(--border)" }}>
        {([["edit", "Edit"], ["preview", "Preview"], ["theme", "Theme"]] as [MobileView, string][]).map(([v, label]) => (
          <button
            key={v}
            onClick={() => { setMobileView(v); if (v === "theme") setTab("theme"); if (v === "edit") setMobileFocus(false); }}
            className="flex-1 py-3 text-xs font-semibold"
            style={{ color: mobileView === v ? "var(--brand)" : "var(--text-muted)" }}
          >
            {label}
          </button>
        ))}
      </nav>

      {showPublish && <PublishModal site={site} onClose={() => setShowPublish(false)} onPublish={doPublish} onUnpublish={doUnpublish} />}
      {showHistory && <HistoryDrawer versions={versions} loading={versionsLoading} onClose={() => setShowHistory(false)} onRestore={restoreVersion} />}
    </div>
  );
}
