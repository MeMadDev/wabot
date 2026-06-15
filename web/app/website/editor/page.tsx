"use client";

import { useEffect, useMemo, useState } from "react";
import { useRouter } from "next/navigation";
import {
  api,
  storeUrl,
  type Product,
  type Site,
  type WebsiteConfig,
  type WebsiteSection,
  type WebsiteSectionType,
  type ThemePreset,
  type WebsiteTemplate,
  type Commerce,
  type Coupon,
} from "@/lib/api";
import { ROOT_DOMAIN, storefrontHost } from "@/lib/config";
import SiteRenderer from "@/components/website/SiteRenderer";
import ImageUpload from "@/components/website/ImageUpload";
import { recommendTemplateId } from "@/components/website/templateStyles";

const ADD_TYPES: { type: WebsiteSectionType; label: string }[] = [
  { type: "hero", label: "Hero" },
  { type: "services", label: "Products / Services" },
  { type: "gallery", label: "Gallery" },
  { type: "about", label: "About" },
  { type: "testimonials", label: "Testimonials" },
  { type: "contact", label: "Contact" },
  { type: "cta", label: "Call to action" },
];

const field = "w-full rounded-lg px-3 py-2 text-sm focus:outline-none";
const fieldStyle = { backgroundColor: "var(--bg-app)", color: "var(--text-primary)", border: "1px solid var(--border)" };

export default function WebsiteEditor() {
  const router = useRouter();
  const [site, setSite] = useState<Site | null>(null);
  const [config, setConfig] = useState<WebsiteConfig | null>(null);
  const [products, setProducts] = useState<Product[]>([]);
  const [themes, setThemes] = useState<ThemePreset[]>([]);
  const [templates, setTemplates] = useState<WebsiteTemplate[]>([]);
  const [selected, setSelected] = useState<number | null>(0);
  const [dirty, setDirty] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [showPublish, setShowPublish] = useState(false);
  // Open on "Style & colours" first — owners refine the look (template + colours)
  // right after generation; sections/content are one click away.
  const [tab, setTab] = useState<"section" | "business" | "theme" | "seo" | "checkout">("theme");

  useEffect(() => {
    api.getWebsite().then((s) => {
      if (!s.exists) {
        router.replace("/website/new");
        return;
      }
      setSite(s);
      setConfig(s.config);
    }).catch((e) => setError(e.message));
    api.listCatalogue().then(setProducts).catch(() => {});
    api.websiteTemplates().then((d) => { setThemes(d.themes); setTemplates(d.templates); }).catch(() => {});
  }, [router]);

  const update = (next: WebsiteConfig) => {
    setConfig(next);
    setDirty(true);
  };
  const updateSection = (i: number, patch: Partial<WebsiteSection>) => {
    if (!config) return;
    const sections = config.sections.map((s, idx) => (idx === i ? { ...s, ...patch } : s));
    update({ ...config, sections });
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
  };
  const addSection = (type: WebsiteSectionType) => {
    if (!config) return;
    const s: WebsiteSection = { type, heading: defaultHeading(type), visible: true };
    update({ ...config, sections: [...config.sections, s] });
    setSelected(config.sections.length);
    setTab("section");
  };

  const save = async () => {
    if (!config) return;
    setSaving(true);
    setError(null);
    try {
      const s = await api.saveWebsite(config.template, config);
      setSite(s);
      setConfig(s.config);
      setDirty(false);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setSaving(false);
    }
  };

  // Save (if needed) then open the full interactive preview tab.
  const openPreview = async () => {
    if (dirty) await save();
    window.open("/website/preview", "_blank");
  };

  if (error && !config) {
    return <div className="p-8 text-sm text-red-400">{error}</div>;
  }
  if (!config) {
    return <div className="p-8 text-sm" style={{ color: "var(--text-muted)" }}>Loading your site…</div>;
  }

  return (
    <div className="flex h-screen flex-col" style={{ backgroundColor: "var(--bg-app)" }}>
      {/* Top bar */}
      <div
        className="flex items-center justify-between gap-3 px-5 py-3"
        style={{ backgroundColor: "var(--bg-sidebar)", borderBottom: "1px solid var(--border)" }}
      >
        <div className="flex items-center gap-3">
          <button onClick={() => router.push("/website")} className="text-sm" style={{ color: "var(--text-muted)" }}>← Exit</button>
          <span className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{config.business.name}</span>
          {dirty && <span className="text-xs" style={{ color: "var(--brand)" }}>● Unsaved</span>}
        </div>
        <div className="flex items-center gap-2">
          <button
            onClick={openPreview}
            className="rounded-lg px-3 py-2 text-sm font-medium"
            style={{ backgroundColor: "var(--bg-card)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
          >
            Preview ↗
          </button>
          {site?.published && site.slug && (
            <a
              href={storeUrl(site.slug)}
              target="_blank"
              rel="noreferrer"
              className="rounded-lg px-3 py-2 text-sm font-medium"
              style={{ backgroundColor: "var(--bg-card)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
            >
              View live ↗
            </a>
          )}
          <button
            onClick={save}
            disabled={saving || !dirty}
            className="rounded-lg px-4 py-2 text-sm font-medium transition-all disabled:opacity-40"
            style={{ backgroundColor: "var(--bg-card)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
          >
            {saving ? "Saving…" : "Save"}
          </button>
          <button
            onClick={() => setShowPublish(true)}
            className="rounded-lg px-4 py-2 text-sm font-semibold text-white"
            style={{ backgroundColor: "var(--brand)" }}
          >
            {site?.published ? "Published ✓" : "Publish ▸"}
          </button>
        </div>
      </div>

      {error && <div className="px-5 py-2 text-sm text-red-400">{error}</div>}

      <div className="flex min-h-0 flex-1">
        {/* Left — sections */}
        <aside className="w-56 shrink-0 overflow-y-auto p-3" style={{ borderRight: "1px solid var(--border)" }}>
          <p className="px-1 pb-2 text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Sections</p>
          <div className="space-y-1">
            {config.sections.map((s, i) => (
              <div
                key={i}
                onClick={() => { setSelected(i); setTab("section"); }}
                className="group flex items-center gap-2 rounded-lg px-2.5 py-2 text-sm transition-all cursor-pointer"
                style={{
                  backgroundColor: selected === i && tab === "section" ? "var(--brand-soft)" : "transparent",
                  color: s.visible === false ? "var(--text-muted)" : "var(--text-secondary)",
                }}
              >
                <span className="flex-1 capitalize">{s.type}</span>
                <button onClick={(e) => { e.stopPropagation(); moveSection(i, -1); }} className="opacity-0 group-hover:opacity-100" title="Move up" style={{ color: "var(--text-muted)" }}>↑</button>
                <button onClick={(e) => { e.stopPropagation(); moveSection(i, 1); }} className="opacity-0 group-hover:opacity-100" title="Move down" style={{ color: "var(--text-muted)" }}>↓</button>
              </div>
            ))}
          </div>

          <div className="mt-3">
            <p className="px-1 pb-1.5 text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Add section</p>
            <div className="flex flex-wrap gap-1.5">
              {ADD_TYPES.map((t) => (
                <button
                  key={t.type}
                  onClick={() => addSection(t.type)}
                  className="rounded-md px-2 py-1 text-xs transition-all"
                  style={{ backgroundColor: "var(--bg-card)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
                >
                  + {t.label}
                </button>
              ))}
            </div>
          </div>

          <div className="mt-4 space-y-1 border-t pt-3" style={{ borderColor: "var(--border)" }}>
            <button onClick={() => setTab("theme")} className="w-full rounded-lg px-2.5 py-2 text-left text-sm" style={{ backgroundColor: tab === "theme" ? "var(--brand-soft)" : "transparent", color: "var(--text-secondary)" }}>Style & colours</button>
            <button onClick={() => setTab("business")} className="w-full rounded-lg px-2.5 py-2 text-left text-sm" style={{ backgroundColor: tab === "business" ? "var(--brand-soft)" : "transparent", color: "var(--text-secondary)" }}>Business info</button>
            <button onClick={() => setTab("seo")} className="w-full rounded-lg px-2.5 py-2 text-left text-sm" style={{ backgroundColor: tab === "seo" ? "var(--brand-soft)" : "transparent", color: "var(--text-secondary)" }}>SEO (Google)</button>
            <button onClick={() => setTab("checkout")} className="w-full rounded-lg px-2.5 py-2 text-left text-sm" style={{ backgroundColor: tab === "checkout" ? "var(--brand-soft)" : "transparent", color: "var(--text-secondary)" }}>Checkout &amp; delivery</button>
          </div>

          <div className="mt-4 border-t pt-3" style={{ borderColor: "var(--border)" }}>
            <button
              onClick={async () => {
                if (!confirm("Delete this website and start over with a new template? This can't be undone.")) return;
                try { await api.deleteWebsite(); router.replace("/website/new"); }
                catch (e) { alert((e as Error).message); }
              }}
              className="w-full rounded-lg px-2.5 py-2 text-left text-sm font-medium text-red-400 transition-all hover:bg-red-400/10"
            >
              Start over (delete &amp; pick a new template)
            </button>
          </div>
        </aside>

        {/* Center — live preview. Cards/cart open the full interactive Preview tab. */}
        <main className="flex-1 overflow-y-auto" style={{ backgroundColor: "#e5e7eb" }}>
          <div className="mx-auto mt-4 max-w-3xl px-4 text-center">
            <span className="text-xs" style={{ color: "var(--text-muted)" }}>
              Visual preview — click a product or the cart to open the full interactive preview.
            </span>
          </div>
          <div className="mx-auto my-4 max-w-3xl overflow-hidden rounded-xl bg-white shadow-2xl">
            <SiteRenderer
              config={config}
              products={products}
              interactive
              cartCount={0}
              onCartClick={openPreview}
              onProductClick={openPreview}
            />
          </div>
        </main>

        {/* Right — edit panel */}
        <aside className="w-80 shrink-0 overflow-y-auto p-4" style={{ borderLeft: "1px solid var(--border)" }}>
          {tab === "section" && selected !== null && config.sections[selected] && (
            <SectionEditor
              section={config.sections[selected]}
              products={products}
              onChange={(patch) => updateSection(selected, patch)}
              onDelete={() => removeSection(selected)}
            />
          )}
          {tab === "section" && (selected === null || !config.sections[selected]) && (
            <p className="text-sm" style={{ color: "var(--text-muted)" }}>Select a section to edit it.</p>
          )}
          {tab === "business" && (
            <BusinessEditor config={config} onChange={update} />
          )}
          {tab === "theme" && (
            <ThemeEditor config={config} templates={templates} themes={themes} onChange={update} />
          )}
          {tab === "seo" && (
            <SeoEditor config={config} slug={site?.slug} onChange={update} />
          )}
          {tab === "checkout" && (
            <CheckoutEditor config={config} onChange={update} />
          )}
        </aside>
      </div>

      {showPublish && site && (
        <PublishModal
          site={site}
          onClose={() => setShowPublish(false)}
          onPublished={(s) => { setSite(s); setShowPublish(false); }}
          onUnpublished={(s) => { setSite(s); setShowPublish(false); }}
          dirty={dirty}
          onSaveFirst={save}
        />
      )}
    </div>
  );
}

function defaultHeading(t: WebsiteSectionType): string {
  return { hero: "Welcome", services: "Our products", gallery: "Gallery", about: "About us", testimonials: "What customers say", contact: "Get in touch", cta: "Ready to start?" }[t];
}

/* ── Section editor ───────────────────────────────────────────────────────── */
function SectionEditor({
  section,
  products,
  onChange,
  onDelete,
}: {
  section: WebsiteSection;
  products: Product[];
  onChange: (patch: Partial<WebsiteSection>) => void;
  onDelete: () => void;
}) {
  const usesProducts = section.type === "services" || section.type === "gallery";
  const usesItems = section.type === "testimonials";
  const usesBody = section.type === "about";
  const usesSub = section.type === "hero" || section.type === "services" || section.type === "contact";
  const usesCTA = section.type === "hero" || section.type === "cta";
  const usesImage = section.type === "hero" || section.type === "about";

  const toggleProduct = (id?: number) => {
    if (!id) return;
    const ids = new Set(section.product_ids ?? []);
    ids.has(id) ? ids.delete(id) : ids.add(id);
    onChange({ product_ids: Array.from(ids) });
  };

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <h3 className="text-sm font-bold capitalize" style={{ color: "var(--text-primary)" }}>{section.type}</h3>
        <label className="flex items-center gap-1.5 text-xs" style={{ color: "var(--text-muted)" }}>
          <input type="checkbox" checked={section.visible !== false} onChange={(e) => onChange({ visible: e.target.checked })} />
          Visible
        </label>
      </div>

      <Labeled label="Heading">
        <input className={field} style={fieldStyle} value={section.heading ?? ""} onChange={(e) => onChange({ heading: e.target.value })} />
      </Labeled>
      {usesSub && (
        <Labeled label="Subheading">
          <input className={field} style={fieldStyle} value={section.subheading ?? ""} onChange={(e) => onChange({ subheading: e.target.value })} />
        </Labeled>
      )}
      {usesBody && (
        <Labeled label="Text">
          <textarea rows={6} className={field} style={fieldStyle} value={section.body ?? ""} onChange={(e) => onChange({ body: e.target.value })} />
        </Labeled>
      )}
      {usesCTA && (
        <Labeled label="Button text">
          <input className={field} style={fieldStyle} value={section.cta ?? ""} onChange={(e) => onChange({ cta: e.target.value })} />
        </Labeled>
      )}
      {usesImage && (
        <Labeled label={section.type === "hero" ? "Background image (optional)" : "Photo (optional)"}>
          <ImageUpload value={section.image} onChange={(url) => onChange({ image: url })} />
        </Labeled>
      )}

      {usesProducts && (
        <Labeled label="Featured products">
          <div className="max-h-64 space-y-1.5 overflow-y-auto rounded-lg p-2" style={{ border: "1px solid var(--border)" }}>
            {products.length === 0 && <p className="text-xs" style={{ color: "var(--text-muted)" }}>No products yet — add some in Products.</p>}
            {products.map((p) => (
              <label key={p.id} className="flex items-center gap-2 text-sm" style={{ color: "var(--text-secondary)" }}>
                <input type="checkbox" checked={(section.product_ids ?? []).includes(p.id!)} onChange={() => toggleProduct(p.id)} />
                <span className="truncate">{p.name}</span>
              </label>
            ))}
          </div>
        </Labeled>
      )}

      {usesItems && (
        <Labeled label="Testimonials">
          <div className="space-y-3">
            {(section.items ?? []).map((it, i) => (
              <div key={i} className="space-y-1.5 rounded-lg p-2" style={{ border: "1px solid var(--border)" }}>
                <textarea rows={2} placeholder="Review" className={field} style={fieldStyle} value={it.body ?? ""} onChange={(e) => {
                  const items = [...(section.items ?? [])];
                  items[i] = { ...items[i], body: e.target.value };
                  onChange({ items });
                }} />
                <input placeholder="Author" className={field} style={fieldStyle} value={it.author ?? ""} onChange={(e) => {
                  const items = [...(section.items ?? [])];
                  items[i] = { ...items[i], author: e.target.value };
                  onChange({ items });
                }} />
                <button className="text-xs text-red-400" onClick={() => onChange({ items: (section.items ?? []).filter((_, idx) => idx !== i) })}>Remove</button>
              </div>
            ))}
            <button className="text-xs font-medium" style={{ color: "var(--brand)" }} onClick={() => onChange({ items: [...(section.items ?? []), { body: "", author: "" }] })}>+ Add testimonial</button>
          </div>
        </Labeled>
      )}


      <button onClick={onDelete} className="mt-2 text-xs font-medium text-red-400">Delete this section</button>
    </div>
  );
}

/* ── Business editor ──────────────────────────────────────────────────────── */
function BusinessEditor({ config, onChange }: { config: WebsiteConfig; onChange: (c: WebsiteConfig) => void }) {
  const b = config.business;
  const set = (patch: Partial<typeof b>) => onChange({ ...config, business: { ...b, ...patch } });
  return (
    <div className="space-y-4">
      <h3 className="text-sm font-bold" style={{ color: "var(--text-primary)" }}>Business info</h3>
      <Labeled label="Name"><input className={field} style={fieldStyle} value={b.name} onChange={(e) => set({ name: e.target.value })} /></Labeled>
      <Labeled label="Tagline"><input className={field} style={fieldStyle} value={b.tagline ?? ""} onChange={(e) => set({ tagline: e.target.value })} /></Labeled>
      <Labeled label="About"><textarea rows={4} className={field} style={fieldStyle} value={b.about ?? ""} onChange={(e) => set({ about: e.target.value })} /></Labeled>
      <Labeled label="WhatsApp number"><input className={field} style={fieldStyle} placeholder="+91…" value={b.whatsapp ?? ""} onChange={(e) => set({ whatsapp: e.target.value })} /></Labeled>
      <Labeled label="Phone"><input className={field} style={fieldStyle} value={b.phone ?? ""} onChange={(e) => set({ phone: e.target.value })} /></Labeled>
      <Labeled label="Email"><input className={field} style={fieldStyle} value={b.email ?? ""} onChange={(e) => set({ email: e.target.value })} /></Labeled>
      <Labeled label="Address"><input className={field} style={fieldStyle} value={b.address ?? ""} onChange={(e) => set({ address: e.target.value })} /></Labeled>
      <Labeled label="Hours"><input className={field} style={fieldStyle} value={b.hours ?? ""} onChange={(e) => set({ hours: e.target.value })} /></Labeled>
    </div>
  );
}

/* ── Theme editor ─────────────────────────────────────────────────────────── */
function ThemeEditor({ config, templates, themes, onChange }: { config: WebsiteConfig; templates: WebsiteTemplate[]; themes: ThemePreset[]; onChange: (c: WebsiteConfig) => void }) {
  const current = config.template || "classic-store";
  const recommended = recommendTemplateId(
    `${config.business.name} ${config.business.tagline ?? ""} ${config.business.about ?? ""}`,
  );
  return (
    <div className="space-y-5">
      {/* Style / template — switching is an instant 0-token re-skin (W-B1 made the
          template purely presentational), so the owner can try each look on their
          own content and keep all their copy. */}
      {templates.length > 0 && (
        <div>
          <h3 className="text-sm font-bold" style={{ color: "var(--text-primary)" }}>Style</h3>
          <p className="mt-0.5 text-xs" style={{ color: "var(--text-muted)" }}>
            Switch the look instantly — your content stays the same.
          </p>
          <div className="mt-3 grid grid-cols-2 gap-2">
            {[...templates].sort((a, b) => (a.id === recommended ? -1 : b.id === recommended ? 1 : 0)).map((t) => {
              const active = current === t.id;
              const isReco = t.id === recommended;
              return (
                <button
                  key={t.id}
                  onClick={() => onChange({ ...config, template: t.id })}
                  className="relative rounded-lg p-3 text-left transition-all"
                  style={{
                    border: active ? "2px solid var(--brand)" : "1px solid var(--border)",
                    backgroundColor: active ? "var(--brand-soft)" : "transparent",
                  }}
                >
                  <div className="text-xs font-semibold" style={{ color: "var(--text-primary)" }}>{t.name}</div>
                  {t.best_for?.[0] && (
                    <div className="mt-0.5 text-[10px] leading-tight" style={{ color: "var(--text-muted)" }}>{t.best_for[0]}</div>
                  )}
                  {active ? (
                    <span className="absolute right-1.5 top-1.5 text-[9px] font-bold" style={{ color: "var(--brand)" }}>Active</span>
                  ) : isReco ? (
                    <span className="absolute right-1.5 top-1.5 text-[9px] font-bold" style={{ color: "var(--brand)" }}>✨ Suggested</span>
                  ) : null}
                </button>
              );
            })}
          </div>
          {recommended !== current && (
            <button
              onClick={() => onChange({ ...config, template: recommended })}
              className="mt-2 text-xs font-medium"
              style={{ color: "var(--brand)" }}
            >
              ✨ Use the suggested style for your business
            </button>
          )}
        </div>
      )}

      <div className="space-y-4 border-t pt-4" style={{ borderColor: "var(--border)" }}>
        <h3 className="text-sm font-bold" style={{ color: "var(--text-primary)" }}>Colours</h3>
        <div className="grid grid-cols-2 gap-2">
        {themes.map((th) => (
          <button
            key={th.id}
            onClick={() => onChange({ ...config, theme: { preset: th.id, primary: th.primary, accent: th.accent, font: th.font } })}
            className="rounded-lg p-3 text-left transition-all"
            style={{ border: config.theme.preset === th.id ? "2px solid var(--brand)" : "1px solid var(--border)" }}
          >
            <div className="flex gap-1.5">
              <span className="h-6 w-6 rounded-full" style={{ backgroundColor: th.primary }} />
              <span className="h-6 w-6 rounded-full" style={{ backgroundColor: th.accent }} />
            </div>
            <div className="mt-1.5 text-xs font-medium" style={{ color: "var(--text-secondary)" }}>{th.name}</div>
          </button>
        ))}
      </div>
      <Labeled label="Primary colour">
        <input type="color" value={config.theme.primary ?? "#b45309"} onChange={(e) => onChange({ ...config, theme: { ...config.theme, primary: e.target.value, preset: "" } })} className="h-9 w-full rounded-lg" />
      </Labeled>
        <Labeled label="Accent colour">
          <input type="color" value={config.theme.accent ?? "#f59e0b"} onChange={(e) => onChange({ ...config, theme: { ...config.theme, accent: e.target.value, preset: "" } })} className="h-9 w-full rounded-lg" />
        </Labeled>
      </div>

      <div className="space-y-2 border-t pt-4" style={{ borderColor: "var(--border)" }}>
        <h3 className="text-sm font-bold" style={{ color: "var(--text-primary)" }}>Announcement bar</h3>
        <p className="text-xs" style={{ color: "var(--text-muted)" }}>A banner across the top of your store — great for offers. Leave blank to hide it.</p>
        <input className={field} style={fieldStyle} placeholder="e.g. Festive sale — 20% off everything!" value={config.announcement ?? ""} onChange={(e) => onChange({ ...config, announcement: e.target.value })} />
      </div>
    </div>
  );
}

/* ── Publish modal ────────────────────────────────────────────────────────── */
function PublishModal({
  site,
  onClose,
  onPublished,
  onUnpublished,
  dirty,
  onSaveFirst,
}: {
  site: Site;
  onClose: () => void;
  onPublished: (s: Site) => void;
  onUnpublished: (s: Site) => void;
  dirty: boolean;
  onSaveFirst: () => Promise<void>;
}) {
  const suggested = useMemo(
    () => site.slug || site.config.business.name.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/(^-|-$)/g, "").slice(0, 40),
    [site],
  );
  const [slug, setSlug] = useState(suggested);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  const publish = async () => {
    setBusy(true);
    setErr(null);
    try {
      if (dirty) await onSaveFirst();
      const s = await api.publishWebsite(slug);
      onPublished(s);
    } catch (e) {
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };
  const unpublish = async () => {
    setBusy(true);
    try {
      await api.unpublishWebsite();
      onUnpublished({ ...site, published: false });
    } catch (e) {
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center p-4" style={{ backgroundColor: "rgba(0,0,0,0.7)" }} onClick={onClose}>
      <div className="w-full max-w-md space-y-4 rounded-2xl p-6" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }} onClick={(e) => e.stopPropagation()}>
        <h2 className="text-base font-bold" style={{ color: "var(--text-primary)" }}>Publish your website</h2>
        <p className="text-sm" style={{ color: "var(--text-muted)" }}>Your site will be live at this address:</p>
        <div className="flex items-center rounded-xl px-3 py-2" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
          <input
            value={slug}
            onChange={(e) => setSlug(e.target.value.toLowerCase())}
            className="flex-1 bg-transparent text-sm focus:outline-none"
            style={{ color: "var(--text-primary)" }}
          />
          <span className="text-sm" style={{ color: "var(--text-muted)" }}>.{ROOT_DOMAIN}</span>
        </div>
        {err && <p className="text-sm text-red-400">{err}</p>}
        {site.published && site.slug && (
          <a href={storeUrl(site.slug)} target="_blank" rel="noreferrer" className="block text-sm" style={{ color: "var(--brand)" }}>
            View live site ↗
          </a>
        )}
        <div className="flex items-center justify-between gap-3 pt-2">
          {site.published ? (
            <button onClick={unpublish} disabled={busy} className="text-sm font-medium text-red-400 disabled:opacity-40">Unpublish</button>
          ) : <span />}
          <div className="flex gap-2">
            <button onClick={onClose} className="rounded-lg px-4 py-2 text-sm font-medium" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>Cancel</button>
            <button onClick={publish} disabled={busy} className="rounded-lg px-4 py-2 text-sm font-semibold text-white disabled:opacity-40" style={{ backgroundColor: "var(--brand)" }}>
              {busy ? "Publishing…" : site.published ? "Update address" : "Publish"}
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}

/* ── SEO editor ───────────────────────────────────────────────────────────── */
function SeoEditor({ config, slug, onChange }: { config: WebsiteConfig; slug?: string; onChange: (c: WebsiteConfig) => void }) {
  const seo = config.seo || {};
  const setSeo = (patch: Partial<typeof seo>) => onChange({ ...config, seo: { ...seo, ...patch } });
  const liveUrl = slug ? storefrontHost(slug) : `yourshop.${ROOT_DOMAIN}`;
  const title = seo.title || config.business.name;
  const desc = seo.description || config.business.tagline || config.business.about?.slice(0, 150) || "";

  return (
    <div className="space-y-4">
      <h3 className="text-sm font-bold" style={{ color: "var(--text-primary)" }}>SEO — get found on Google</h3>
      <p className="text-xs leading-relaxed" style={{ color: "var(--text-muted)" }}>
        This controls how your store appears in Google search. A clear title + description helps customers find you.
      </p>

      <Labeled label="Page title">
        <input className={field} style={fieldStyle} maxLength={60} placeholder={config.business.name} value={seo.title ?? ""} onChange={(e) => setSeo({ title: e.target.value })} />
        <p className="mt-1 text-[11px]" style={{ color: "var(--text-muted)" }}>{(seo.title ?? "").length}/60 — include your business + what you sell (e.g. “Glow Salon — Bridal Makeup in Jaipur”).</p>
      </Labeled>

      <Labeled label="Meta description">
        <textarea rows={3} className={field} style={fieldStyle} maxLength={160} placeholder="A short, inviting line about your business (shown under the title on Google)." value={seo.description ?? ""} onChange={(e) => setSeo({ description: e.target.value })} />
        <p className="mt-1 text-[11px]" style={{ color: "var(--text-muted)" }}>{(seo.description ?? "").length}/160</p>
      </Labeled>

      <Labeled label="Keywords (comma separated)">
        <input className={field} style={fieldStyle} placeholder="bridal makeup, hair salon, jaipur" value={(seo.keywords ?? []).join(", ")} onChange={(e) => setSeo({ keywords: e.target.value.split(",").map((k) => k.trim()).filter(Boolean) })} />
      </Labeled>

      {/* Google result preview */}
      <div>
        <p className="mb-2 text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Google preview</p>
        <div className="rounded-xl bg-white p-3" style={{ border: "1px solid var(--border)" }}>
          <div className="text-xs text-[#202124]">{liveUrl}</div>
          <div className="mt-0.5 truncate text-[15px] leading-tight text-[#1a0dab]">{title || "Your store title"}</div>
          <div className="mt-0.5 line-clamp-2 text-xs text-[#4d5156]">{desc || "Your store description will appear here…"}</div>
        </div>
      </div>

      {/* Search Console tip */}
      <div className="rounded-xl p-3" style={{ backgroundColor: "var(--brand-soft)", border: "1px solid var(--border)" }}>
        <p className="text-xs font-semibold" style={{ color: "var(--text-primary)" }}>📈 Get listed on Google faster</p>
        <p className="mt-1 text-[11px] leading-relaxed" style={{ color: "var(--text-secondary)" }}>
          After you publish, add your store to{" "}
          <a href="https://search.google.com/search-console" target="_blank" rel="noreferrer" style={{ color: "var(--brand)" }}>Google Search Console</a>{" "}
          and submit your sitemap: <span className="font-mono" style={{ color: "var(--text-primary)" }}>https://{liveUrl}/sitemap.xml</span>. Your store is already indexable with rich product data built in.
        </p>
      </div>
    </div>
  );
}

/* ── Checkout & delivery editor (Tier 2 commerce) ─────────────────────────────
   Owners enter rupees; we store paise (the order pipeline's unit). Empty/0 = the
   feature is off, so a store with no settings checks out exactly as before. */
function CheckoutEditor({ config, onChange }: { config: WebsiteConfig; onChange: (c: WebsiteConfig) => void }) {
  const cm: Commerce = config.commerce ?? {};
  const setCm = (patch: Partial<Commerce>) => onChange({ ...config, commerce: { ...cm, ...patch } });

  // ₹ (UI) ↔ paise (stored). Blank input → undefined (feature off).
  const toRupees = (paise?: number) => (paise && paise > 0 ? String(Math.round(paise / 100)) : "");
  const toPaise = (v: string): number | undefined => {
    const n = Math.round(parseFloat(v.replace(/[^\d.]/g, "")) * 100);
    return Number.isFinite(n) && n > 0 ? n : undefined;
  };

  const coupons = cm.coupons ?? [];
  const setCoupon = (i: number, patch: Partial<Coupon>) =>
    setCm({ coupons: coupons.map((c, idx) => (idx === i ? { ...c, ...patch } : c)) });
  const addCoupon = () => setCm({ coupons: [...coupons, { code: "", percent: 10, active: true }] });
  const removeCoupon = (i: number) => setCm({ coupons: coupons.filter((_, idx) => idx !== i) });

  return (
    <div className="space-y-5">
      <div>
        <h3 className="text-sm font-bold" style={{ color: "var(--text-primary)" }}>Checkout &amp; delivery</h3>
        <p className="mt-1 text-xs leading-relaxed" style={{ color: "var(--text-muted)" }}>
          Optional. Set delivery charges, GST, a minimum order, and discount codes. The total is always
          calculated securely on our server. Leave a field blank to turn it off.
        </p>
      </div>

      {/* Delivery */}
      <div className="space-y-2 border-t pt-4" style={{ borderColor: "var(--border)" }}>
        <h4 className="text-xs font-bold uppercase tracking-wider" style={{ color: "var(--text-secondary)" }}>Delivery</h4>
        <Labeled label="Delivery charge (₹)">
          <input className={field} style={fieldStyle} inputMode="numeric" placeholder="e.g. 50 — blank for free/none"
            value={toRupees(cm.delivery_fee)} onChange={(e) => setCm({ delivery_fee: toPaise(e.target.value) })} />
        </Labeled>
        <Labeled label="Free delivery over (₹)">
          <input className={field} style={fieldStyle} inputMode="numeric" placeholder="e.g. 500 — blank to always charge"
            value={toRupees(cm.free_delivery_over)} onChange={(e) => setCm({ free_delivery_over: toPaise(e.target.value) })} />
        </Labeled>
        <p className="text-[11px]" style={{ color: "var(--text-muted)" }}>Delivery applies to product orders only — services/bookings never carry it.</p>
      </div>

      {/* Minimum order */}
      <div className="space-y-2 border-t pt-4" style={{ borderColor: "var(--border)" }}>
        <h4 className="text-xs font-bold uppercase tracking-wider" style={{ color: "var(--text-secondary)" }}>Minimum order</h4>
        <Labeled label="Minimum order value (₹)">
          <input className={field} style={fieldStyle} inputMode="numeric" placeholder="e.g. 200 — blank for no minimum"
            value={toRupees(cm.min_order)} onChange={(e) => setCm({ min_order: toPaise(e.target.value) })} />
        </Labeled>
      </div>

      {/* Tax / GST */}
      <div className="space-y-2 border-t pt-4" style={{ borderColor: "var(--border)" }}>
        <h4 className="text-xs font-bold uppercase tracking-wider" style={{ color: "var(--text-secondary)" }}>Tax / GST</h4>
        <div className="grid grid-cols-2 gap-2">
          <Labeled label="Tax %">
            <input className={field} style={fieldStyle} inputMode="decimal" placeholder="e.g. 5"
              value={cm.tax_percent ? String(cm.tax_percent) : ""}
              onChange={(e) => { const n = parseFloat(e.target.value); setCm({ tax_percent: Number.isFinite(n) && n > 0 ? n : undefined }); }} />
          </Labeled>
          <Labeled label="Label">
            <input className={field} style={fieldStyle} placeholder="GST" value={cm.tax_label ?? ""} onChange={(e) => setCm({ tax_label: e.target.value })} />
          </Labeled>
        </div>
        <p className="text-[11px]" style={{ color: "var(--text-muted)" }}>Applied to the subtotal after any discount.</p>
      </div>

      {/* Coupons */}
      <div className="space-y-3 border-t pt-4" style={{ borderColor: "var(--border)" }}>
        <div className="flex items-center justify-between">
          <h4 className="text-xs font-bold uppercase tracking-wider" style={{ color: "var(--text-secondary)" }}>Discount codes</h4>
          <button onClick={addCoupon} className="text-xs font-semibold" style={{ color: "var(--brand)" }}>+ Add code</button>
        </div>
        {coupons.length === 0 && <p className="text-[11px]" style={{ color: "var(--text-muted)" }}>No codes yet. Add one like “WELCOME10” for 10% off.</p>}
        {coupons.map((c, i) => {
          const isAmount = (c.amount ?? 0) > 0 && !(c.percent ?? 0);
          return (
            <div key={i} className="space-y-2 rounded-xl p-3" style={{ border: "1px solid var(--border)" }}>
              <div className="flex items-center gap-2">
                <input className={field} style={fieldStyle} placeholder="CODE" value={c.code}
                  onChange={(e) => setCoupon(i, { code: e.target.value.toUpperCase().replace(/\s/g, "") })} />
                <button onClick={() => removeCoupon(i)} className="shrink-0 text-sm text-red-400" aria-label="Remove code">✕</button>
              </div>
              <div className="flex gap-2">
                <select className={field} style={fieldStyle} value={isAmount ? "amount" : "percent"}
                  onChange={(e) => setCoupon(i, e.target.value === "amount" ? { percent: undefined, amount: c.amount ?? 5000 } : { amount: undefined, percent: c.percent ?? 10 })}>
                  <option value="percent">% off</option>
                  <option value="amount">₹ off</option>
                </select>
                {isAmount ? (
                  <input className={field} style={fieldStyle} inputMode="numeric" placeholder="₹ off"
                    value={toRupees(c.amount)} onChange={(e) => setCoupon(i, { amount: toPaise(e.target.value) })} />
                ) : (
                  <input className={field} style={fieldStyle} inputMode="decimal" placeholder="% off"
                    value={c.percent ? String(c.percent) : ""} onChange={(e) => { const n = parseFloat(e.target.value); setCoupon(i, { percent: Number.isFinite(n) ? n : undefined }); }} />
                )}
              </div>
              <div className="flex items-center justify-between gap-2">
                <input className={field} style={fieldStyle} inputMode="numeric" placeholder="Min order ₹ (optional)"
                  value={toRupees(c.min_order)} onChange={(e) => setCoupon(i, { min_order: toPaise(e.target.value) })} />
                <label className="flex shrink-0 items-center gap-1.5 text-xs" style={{ color: "var(--text-secondary)" }}>
                  <input type="checkbox" checked={c.active} onChange={(e) => setCoupon(i, { active: e.target.checked })} /> Active
                </label>
              </div>
            </div>
          );
        })}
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
