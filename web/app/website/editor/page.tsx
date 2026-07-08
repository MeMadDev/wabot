"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import {
  api,
  storeUrl,
  type EditableSite,
  type Product,
  type WebsiteConfig,
  type WebsitePage,
  type WebsiteRegistry,
  type WebsiteSection,
  type WebsiteSectionItem,
  type WebsiteTemplate,
  type WebsiteVersion,
} from "@/lib/api";
import SiteRenderer, { StorePageContent, renderPageSections, buildSharedSectionProps } from "@/components/website/SiteRenderer";
import ProductPage from "@/components/website/ProductPage";
import SectionPanel from "@/components/website/editor/SectionPanel";
import SectionTree from "@/components/website/editor/SectionTree";
import PageSwitcher from "@/components/website/editor/PageSwitcher";
import ProductTemplatePanel from "@/components/website/editor/ProductTemplatePanel";
import { SAMPLE_PRODUCTS } from "@/components/website/editor/sectionMeta";
import AddSectionDrawer from "@/components/website/editor/AddSectionDrawer";
import ThemePanel from "@/components/website/editor/ThemePanel";
import HistoryDrawer from "@/components/website/editor/HistoryDrawer";
import PublishModal from "@/components/website/editor/PublishModal";
import AssistantPanel from "@/components/website/editor/AssistantPanel";
import CssPanel from "@/components/website/editor/CssPanel";
import { BusinessEditor, SeoEditor, CheckoutEditor } from "@/components/website/editor/panels";
import { assertRegistryContract, type ControlCtx } from "@/components/website/editor/controls";
import { buildSectionFromPreset } from "@/components/website/editor/sectionMeta";
import { useEditorHistory } from "@/components/website/editor/useEditorHistory";
import { useAssistant } from "@/components/website/editor/useAssistant";
import { useCssPreview } from "@/components/website/editor/useCssPreview";
import { BRAND } from "@/lib/config";
import { useImportJob } from "@/components/import/useImportJob";
import { ImportReveal, GoLiveCard } from "@/components/website/editor/OnboardingReveal";
import Celebrate from "@/components/Celebrate";

type Tab = "section" | "business" | "theme" | "seo" | "checkout" | "assist" | "product-core" | "css";
type MobileView = "edit" | "preview" | "theme" | "ask";
const AUTOSAVE_MS = 30_000;

// EditorSurface — which page the section tree / panel / preview edit (S9). "home" =
// Config.sections (the freeze anchor); "page" = Config.pages[i].sections; "product" =
// Config.product_template.sections (the appended rows below the product core). ONE set of
// section handlers routes to the selected surface, so all the S5 machinery works per-page.
export type EditorSurface = { kind: "home" } | { kind: "page"; index: number } | { kind: "product" };

// The one-shot scroll+pulse the assistant plays on the section it just changed. Injected
// once (the editor never touches globals.css); tokens are the CRM vars. The animated ring
// uses `outline` (with a negative offset it paints OVER the section) so a full-width
// section highlights cleanly; the class is removed after it plays (no persistent ring).
// Reduced motion falls back to a static ring (.ss-assist-flash), honoured by the page's
// highlight effect. data-ss-edit-idx exists ONLY in the editor preview (SiteRenderer).
const ASSIST_PULSE_CSS =
  "@keyframes ssAssistPulse{0%{outline-color:var(--brand)}100%{outline-color:transparent}}" +
  ".ss-assist-pulse{outline:3px solid var(--brand);outline-offset:-3px;animation:ssAssistPulse 1.25s ease-out}" +
  ".ss-assist-flash{outline:3px solid var(--brand);outline-offset:-3px}";

export default function WebsiteEditor() {
  const router = useRouter();
  const [site, setSite] = useState<EditableSite | null>(null);
  const [registry, setRegistry] = useState<WebsiteRegistry | null>(null);
  const [products, setProducts] = useState<Product[]>([]);
  const [templates, setTemplates] = useState<WebsiteTemplate[]>([]);
  const [selected, setSelected] = useState<number | null>(0);
  const [selectedBlock, setSelectedBlock] = useState<number | null>(null);
  const [blockNonce, setBlockNonce] = useState(0);
  const [tab, setTab] = useState<Tab>("theme");
  const [surface, setSurface] = useState<EditorSurface>({ kind: "home" });
  const [dirty, setDirty] = useState(false);
  const [saving, setSaving] = useState(false);
  const [saveHint, setSaveHint] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [showPublish, setShowPublish] = useState(false);
  const [showHistory, setShowHistory] = useState(false);
  const [showAdd, setShowAdd] = useState(false);
  const [versions, setVersions] = useState<WebsiteVersion[]>([]);
  const [versionsLoading, setVersionsLoading] = useState(false);
  // Mobile (<lg): a bottom tab bar (Edit / Preview / Theme); "edit" shows the section
  // tree, and tapping a section pushes its settings full-width (mobileFocus).
  const [mobileView, setMobileView] = useState<MobileView>("edit");
  const [mobileFocus, setMobileFocus] = useState(false);

  // ── Onboarding reveal (WEBSITE_V4 S7): ?import=<jobId> keeps the import running
  // in the editor (non-blocking pill); ?welcome=1 or ?import both show the one-time
  // "your store is ready" strip. Read from location once (freeze-safe, no Suspense).
  const [importJobId, setImportJobId] = useState<string | null>(null);
  const [showReady, setShowReady] = useState(false);
  const [celebrateGoLive, setCelebrateGoLive] = useState(false);
  const [goLive, setGoLive] = useState<{ business: string; slug: string } | null>(null);
  const importLane = useImportJob(importJobId);
  useEffect(() => {
    const q = new URLSearchParams(window.location.search);
    const jid = q.get("import");
    if (jid) setImportJobId(jid);
    if (jid || q.get("welcome")) setShowReady(true);
    if (jid || q.has("welcome")) {
      // Clean the query so a refresh/back doesn't re-trigger the reveal.
      window.history.replaceState(null, "", window.location.pathname);
    }
  }, []);

  // The working config lives in the undo/redo history: every edit routes through
  // history.update(); undo/redo/reset flow back out as `config`. Marking dirty on each
  // change re-arms autosave (so an undone state persists) — the stack is in-memory only
  // and is never cleared by save/publish/autosave.
  const markDirty = useCallback(() => { setDirty(true); setSaveHint(""); }, []);
  const { config, update, reset: resetConfig, undo, redo, canUndo, canRedo } = useEditorHistory(null, markDirty);

  // Custom CSS (S10): the RAW box text (custom_css_source — the owner's input, NOT the
  // server-derived custom_css) → the ONE server sanitizer (debounced). Drives the centre
  // preview (sanitized) + the "we adjusted N things" surface. No-ops when empty.
  const cssPreview = useCssPreview(config?.custom_css_source ?? "");

  const configRef = useRef<WebsiteConfig | null>(null);
  configRef.current = config;

  const bumpBlockFocus = () => setBlockNonce((n) => n + 1);

  useEffect(() => {
    api.getWebsite().then((s) => {
      if (!s.exists) { router.replace("/website/new"); return; }
      setSite(s);
      resetConfig(s.config);
    }).catch((e) => setError(e.message));
    api.getWebsiteRegistry().then((r) => { setRegistry(r); assertRegistryContract(r); }).catch(() => {});
    api.listCatalogue().then(setProducts).catch(() => {});
    api.websiteTemplates().then((d) => setTemplates(d.templates)).catch(() => {});
  }, [router, resetConfig]);

  // ── S9 surface routing: the CURRENT sections array + a writer back to the right place
  // in the config (Home / a Page / the Product template). Every section handler below goes
  // through these, so all S5 machinery (drag/eye/add/undo) works on whichever page is
  // selected — no duplication.
  const currentPage = surface.kind === "page" ? config?.pages?.[surface.index] : undefined;
  const currentSections: WebsiteSection[] =
    surface.kind === "home" ? (config?.sections ?? [])
      : surface.kind === "product" ? (config?.product_template?.sections ?? [])
        : (currentPage?.sections ?? []);
  const surfaceKey = surface.kind === "page" ? `page${surface.index}` : surface.kind;
  const writeSections = (cfg: WebsiteConfig, sections: WebsiteSection[]): WebsiteConfig => {
    if (surface.kind === "home") return { ...cfg, sections };
    if (surface.kind === "product") return { ...cfg, product_template: { ...(cfg.product_template ?? {}), sections } };
    const pages = [...(cfg.pages ?? [])];
    if (!pages[surface.index]) return cfg;
    pages[surface.index] = { ...pages[surface.index], sections };
    return { ...cfg, pages };
  };
  // selectSurface switches the edited page and resets the selection into its tree.
  const selectSurface = (s: EditorSurface) => {
    setSurface(s);
    setSelected(null);
    setSelectedBlock(null);
    setMobileFocus(false);
    setTab(s.kind === "product" ? "product-core" : "section");
  };

  // ── section / block editing (all routed through history.update, on currentSections) ──
  const updateSection = (i: number, patch: Partial<WebsiteSection>, coalesceField?: string) => {
    if (!config) return;
    update(
      writeSections(config, currentSections.map((s, idx) => (idx === i ? { ...s, ...patch } : s))),
      coalesceField ? `${surfaceKey}:sec:${i}:${coalesceField}` : undefined,
    );
  };
  const toggleVisible = (i: number) => {
    if (!config) return;
    const visible = currentSections[i]?.visible !== false;
    update(writeSections(config, currentSections.map((s, idx) => (idx === i ? { ...s, visible: !visible } : s))));
  };
  const removeSection = (i: number) => {
    if (!config) return;
    update(writeSections(config, currentSections.filter((_, idx) => idx !== i)));
    setSelected(null);
    setSelectedBlock(null);
    setMobileFocus(false);
  };
  const reorderSection = (from: number, to: number) => {
    if (!config || from === to) return;
    const n = currentSections.length;
    if (from < 0 || to < 0 || from >= n || to >= n) return;
    const sections = [...currentSections];
    const [moved] = sections.splice(from, 1);
    sections.splice(to, 0, moved);
    update(writeSections(config, sections));
    setSelected(to);
    setSelectedBlock(null);
  };
  const reorderBlock = (si: number, from: number, to: number) => {
    if (!config || from === to) return;
    const sec = currentSections[si];
    if (!sec) return;
    const legacy = registry?.sections.find((d) => d.type === sec.type)?.legacy;
    let nextSec: WebsiteSection;
    if (legacy) {
      const arr = [...(sec.items ?? [])];
      if (from < 0 || to < 0 || from >= arr.length || to >= arr.length) return;
      const [m] = arr.splice(from, 1);
      arr.splice(to, 0, m);
      nextSec = { ...sec, items: arr };
    } else {
      const arr = [...(sec.blocks ?? [])];
      if (from < 0 || to < 0 || from >= arr.length || to >= arr.length) return;
      const [m] = arr.splice(from, 1);
      arr.splice(to, 0, m);
      nextSec = { ...sec, blocks: arr };
    }
    update(writeSections(config, currentSections.map((s, idx) => (idx === si ? nextSec : s))));
    setSelected(si);
    setSelectedBlock(to);
    bumpBlockFocus();
  };
  // addBlock — the shared handler (parallels SectionPanel's inline add): seed a block's
  // registry defaults, respect its max, select + pulse-jump to the new card.
  const addBlock = (si: number, blockType: string) => {
    if (!config) return;
    const sec = currentSections[si];
    if (!sec) return;
    const def = registry?.sections.find((d) => d.type === sec.type);
    const bd = def?.blocks?.find((b) => b.type === blockType);
    if (!def || !bd) return;
    const seed: Record<string, unknown> = {};
    for (const s of bd.settings) if (s.default !== undefined) seed[s.id] = s.default;
    let nextSec: WebsiteSection;
    let newIndex: number;
    if (def.legacy) {
      const items = sec.items ?? [];
      if (bd.max > 0 && items.length >= bd.max) return;
      newIndex = items.length;
      nextSec = { ...sec, items: [...items, seed as unknown as WebsiteSectionItem] };
    } else {
      const blocks = sec.blocks ?? [];
      if (bd.max > 0 && blocks.filter((b) => b.type === blockType).length >= bd.max) return;
      newIndex = blocks.length;
      nextSec = { ...sec, blocks: [...blocks, { type: blockType, settings: seed }] };
    }
    update(writeSections(config, currentSections.map((s, idx) => (idx === si ? nextSec : s))));
    setSelected(si);
    setTab("section");
    setMobileFocus(true);
    setSelectedBlock(newIndex);
    bumpBlockFocus();
  };
  // addSection seeds a full section from its registry preset (never an empty grey box) —
  // shared with the add-drawer's preview via buildSectionFromPreset.
  const addSection = (type: string) => {
    if (!config) return;
    const def = registry?.sections.find((d) => d.type === type);
    if (!def) return;
    update(writeSections(config, [...currentSections, buildSectionFromPreset(def)]));
    setSelected(currentSections.length);
    setSelectedBlock(null);
    setTab("section");
    setMobileFocus(true);
  };

  // ── S9 page management (Config.pages) ────────────────────────────────────────
  // addPage seeds a fresh page from a backend preset (About/Contact/policies), respecting
  // maxPages(12). Pages are locked to the preset set (spec §7) — there is no "blank" page,
  // because only presets map to a served route (About/Contact = fixed, policies = generic
  // /policies/<handle>); a routeless page would 404 on the live store. A duplicate handle
  // gets a numeric suffix so it survives the validator (which drops dup handles).
  const addPage = (presetId: string) => {
    if (!config) return;
    const pages = config.pages ?? [];
    if (pages.length >= 12) { alert("You've reached the maximum of 12 pages."); return; }
    const preset = registry?.page_presets?.find((p) => p.id === presetId);
    if (!preset) return; // unknown id → no-op (never create a routeless page)
    let page: WebsitePage = { handle: preset.handle, title: preset.title, kind: preset.kind, nav: preset.nav, sections: preset.sections };
    // De-dup the handle (validator drops duplicates).
    const taken = new Set(pages.map((p) => p.handle));
    if (taken.has(page.handle)) {
      let n = 2;
      while (taken.has(`${page.handle}-${n}`)) n++;
      page = { ...page, handle: `${page.handle}-${n}` };
    }
    const index = pages.length;
    update({ ...config, pages: [...pages, page] });
    selectSurface({ kind: "page", index });
  };
  const deletePage = (index: number) => {
    if (!config) return;
    const pages = [...(config.pages ?? [])];
    if (!pages[index]) return;
    pages.splice(index, 1);
    update({ ...config, pages });
    selectSurface({ kind: "home" });
  };
  const updatePage = (index: number, patch: Partial<WebsitePage>) => {
    if (!config) return;
    const pages = [...(config.pages ?? [])];
    if (!pages[index]) return;
    pages[index] = { ...pages[index], ...patch };
    update({ ...config, pages });
  };
  const updateProductTemplate = (patch: Partial<NonNullable<WebsiteConfig["product_template"]>>) => {
    if (!config) return;
    update({ ...config, product_template: { ...(config.product_template ?? {}), ...patch } });
  };

  // After undo/redo (or a delete/reorder) clamp the selection into the CURRENT surface so
  // it never points at a removed section/block; a removed page falls back to Home.
  useEffect(() => {
    if (!config) return;
    if (surface.kind === "page" && !config.pages?.[surface.index]) {
      setSurface({ kind: "home" }); setSelected(null); setSelectedBlock(null); return;
    }
    const n = currentSections.length;
    if (selected != null && selected >= n) {
      setSelected(n > 0 ? n - 1 : null);
      setSelectedBlock(null);
      return;
    }
    if (selected != null && selectedBlock != null) {
      const sec = currentSections[selected];
      const count = sec ? (sec.blocks?.length ?? sec.items?.length ?? 0) : 0;
      if (selectedBlock >= count) setSelectedBlock(null);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [config, selected, selectedBlock, surface]);

  // ── "Ask SmartSeller" assist (S8): a launchable mode of the right settings panel + a
  // mobile "Ask" tab. openAssist opens it (left-rail pill / Cmd-J / mobile tab) and
  // focuses the composer; composerFocusedRef lets the global ⌘Z fall through to native
  // text-undo while the composer is focused (editor-internal UI — NOT the frozen nav). ──
  const composerFocusedRef = useRef(false);
  const setComposerFocused = useCallback((v: boolean) => { composerFocusedRef.current = v; }, []);
  const [assistFocusNonce, setAssistFocusNonce] = useState(0);
  const openAssist = useCallback(() => {
    setTab("assist");
    setMobileView("ask");
    setAssistFocusNonce((n) => n + 1);
  }, []);

  // Undo/redo keyboard shortcuts (SUPPRESSED while a drawer/modal is open, so their own
  // Esc/typing isn't hijacked).
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (showPublish || showHistory || showAdd) return;
      const k = e.key.toLowerCase();
      // Cmd/Ctrl+J opens (or re-focuses) the assistant — works everywhere.
      if ((e.metaKey || e.ctrlKey) && k === "j") { e.preventDefault(); openAssist(); return; }
      // While typing in the assistant composer, let ⌘Z be the browser's native text-undo.
      if (composerFocusedRef.current) return;
      if (!(e.metaKey || e.ctrlKey)) return;
      if (k === "z" && !e.shiftKey) { e.preventDefault(); undo(); }
      else if ((k === "z" && e.shiftKey) || k === "y") { e.preventDefault(); redo(); }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [showPublish, showHistory, showAdd, undo, redo, openAssist]);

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

  // Autosave ~30s after the last edit (draft only — never publishes). It touches only
  // setSite/setDirty, NEVER the config/history, so undo survives an autosave.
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
    const firstGoLive = !!site && !site.published; // was offline before this publish
    if (dirty) { const s = await saveDraft(); if (!s) throw new Error("Could not save your changes"); }
    const s = await api.publishWebsite(slug);
    setSite(s);
    setDirty(false);
    setShowPublish(false);
    setShowReady(false);
    setSaveHint("Published ✓");
    // Moment A (§2.3): celebrate the FIRST go-live at the moment (the backend emits the
    // `published` milestone in publishWebsite); ack it so the server signal won't replay
    // it on the dashboard/next visit. Once-only is server-authoritative — no localStorage.
    if (firstGoLive) {
      setCelebrateGoLive(true);
      setGoLive({ business: s.config.business.name || "Your store", slug: s.slug });
      api.ackActivation("published").catch(() => {});
    }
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
      resetConfig(es.config);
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
    resetConfig(es.config);
    setDirty(false);
    setShowHistory(false);
    setSaveHint("Restored to a draft — review, then Publish");
  };

  const ctx: ControlCtx = useMemo(
    () => ({ products, schemes: config?.theme.schemes ?? [], onManageSchemes: () => { setTab("theme"); setMobileView("theme"); } }),
    [products, config?.theme.schemes],
  );

  // ── assist apply + highlight (S8 §0/§4) ──
  // An AI edit is JUST history.update(): applyAssist commits ONE undo step (no coalesce),
  // selects the changed section (so the scope + a later "Fine-tune" follow it), then
  // requests the preview scroll+pulse. clarify/refuse/error never reach here (the hook
  // calls onApply only on a validated `applied`). requestHighlight targets the section's
  // data-ss-edit-idx in WHICHEVER preview is on screen (desktop centre pane always;
  // mobile only after "See it →").
  const highlightNonceRef = useRef(0);
  const [highlightReq, setHighlightReq] = useState<{ idx: number; n: number } | null>(null);
  const requestHighlight = useCallback((idx?: number) => {
    if (idx == null || idx < 0) return;
    setHighlightReq({ idx, n: ++highlightNonceRef.current });
  }, []);
  const applyAssist = useCallback((next: WebsiteConfig, changedIdx?: number) => {
    setSurface({ kind: "home" }); // the assistant edits Home (Config.sections) — show it
    update(next); // ONE discrete undo step — NO coalesce key
    if (changedIdx != null && changedIdx >= 0) { setSelected(changedIdx); setSelectedBlock(null); }
    requestHighlight(changedIdx);
  }, [update, requestHighlight]);
  const seeItInPreview = useCallback((idx: number) => { setMobileView("preview"); requestHighlight(idx); }, [requestHighlight]);
  const fineTune = useCallback((idx: number) => {
    setSelected(idx); setSelectedBlock(null); setTab("section"); setMobileFocus(true); setMobileView("edit");
  }, []);
  const clearScope = useCallback(() => { setSelected(null); setSelectedBlock(null); }, []);

  // The assistant edits Home (Config.sections); scope only the selection when Home is the
  // current surface, so a page/product-template selection never mis-targets a home op.
  const assistant = useAssistant({ config, scope: surface.kind === "home" ? selected : null, onApply: applyAssist, onAdd: addSection, onUndo: undo });

  // Scroll+pulse the changed section in the visible preview. Runs AFTER the new config
  // commits (the section + its data-ss-edit-idx exist by then). Honours reduced motion
  // (static ring, no animation). No-ops when no preview is on screen (mobile "Ask" tab) —
  // "See it →" re-fires it once the preview is shown.
  useEffect(() => {
    if (!highlightReq) return;
    const els = Array.from(document.querySelectorAll<HTMLElement>(`[data-ss-edit-idx="${highlightReq.idx}"]`));
    const el = els.find((e) => e.getClientRects().length > 0);
    if (!el) return;
    const reduce = typeof window !== "undefined" && !!window.matchMedia?.("(prefers-reduced-motion: reduce)").matches;
    try { el.scrollIntoView({ block: "center", behavior: reduce ? "auto" : "smooth" }); } catch { el.scrollIntoView(); }
    const cls = reduce ? "ss-assist-flash" : "ss-assist-pulse";
    el.classList.remove(cls); void el.offsetWidth; el.classList.add(cls);
    const t = setTimeout(() => el.classList.remove(cls), 1300);
    return () => clearTimeout(t);
  }, [highlightReq]);

  if (error && !config) return <div className="p-8 text-sm text-red-400">{error}</div>;
  if (!config || !site) return <div className="p-8 text-sm" style={{ color: "var(--text-muted)" }}>Loading your site…</div>;

  const isLive = site.published && !site.has_draft && !dirty;
  const hasUnpublished = site.published && (dirty || site.has_draft);
  const def = selected != null ? registry?.sections.find((d) => d.type === currentSections[selected]?.type) : undefined;

  // ── Custom CSS (S10) live-preview substitution ──────────────────────────────
  // The centre preview renders the SERVER-SANITIZED CSS (never the raw box text) so what the
  // owner sees == what publishes. Substitute the LIVE sanitized output of the raw source into
  // a preview-only config. Gate on EITHER field being non-empty: raw source (being edited) OR
  // the saved custom_css — so clearing the box (source empties before the next save round-trip)
  // still drops the CSS from the preview. When both are empty the config passes through
  // UNCHANGED (same reference) → the preview DOM stays byte-identical to today.
  const hasCustomCss = (config.custom_css_source ?? "") !== "" || (config.custom_css ?? "") !== "";
  const previewConfig: WebsiteConfig =
    hasCustomCss ? { ...config, custom_css: cssPreview.sanitized } : config;
  // The Expand overlay's right pane reuses the SAME sanitized preview (WYSIWYG both places).
  const cssOverlayPreview = (
    <div className="h-full overflow-y-auto" style={{ backgroundColor: "#e5e7eb" }}>
      <div className="mx-auto my-4 max-w-3xl overflow-hidden rounded-xl bg-white shadow-2xl">
        <SiteRenderer config={previewConfig} products={products} interactive={false} editorPreview />
      </div>
    </div>
  );

  // ── shared renderers ────────────────────────────────────────────────────────
  const navBtn = (id: Tab, label: string) => (
    <button
      onClick={() => { setTab(id); setSelected(null); setSelectedBlock(null); setMobileFocus(true); }}
      className="w-full rounded-lg px-2.5 py-2 text-left text-sm"
      style={{ backgroundColor: tab === id ? "var(--brand-soft)" : "transparent", color: "var(--text-secondary)" }}
    >
      {label}
    </button>
  );

  const leftNav = (
    <>
      <button
        onClick={openAssist}
        className="mb-3 flex w-full items-center gap-2 rounded-xl px-3 py-2.5 text-sm font-semibold transition-opacity hover:opacity-90"
        style={{
          background: tab === "assist" ? "var(--brand-gradient)" : "var(--brand-soft)",
          color: tab === "assist" ? "#fff" : "var(--brand)",
        }}
      >
        <span aria-hidden>✨</span>
        <span>Ask {BRAND}</span>
        <span className="ml-auto text-[10px] font-medium opacity-70">⌘J</span>
      </button>

      {/* S9 page switcher — Home / Product template / About / Contact / Policies. */}
      <PageSwitcher
        config={config}
        registry={registry}
        surface={surface}
        onSelect={selectSurface}
        onAddPage={addPage}
        onDeletePage={deletePage}
        onUpdatePage={updatePage}
      />

      {/* Product template: a fixed "core" node above the appended-sections tree. */}
      {surface.kind === "product" && (
        <button
          onClick={() => { setTab("product-core"); setSelected(null); setSelectedBlock(null); setMobileFocus(true); }}
          className="mb-1 flex w-full items-center rounded-lg px-2.5 text-sm transition-colors"
          style={{ minHeight: 40, backgroundColor: tab === "product-core" ? "var(--brand-soft)" : "transparent", boxShadow: tab === "product-core" ? "inset 2px 0 0 0 var(--brand)" : undefined, color: tab === "product-core" ? "var(--brand)" : "var(--text-secondary)" }}
        >
          Product details (core)
        </button>
      )}

      <SectionTree
        sections={currentSections}
        registry={registry}
        selected={tab === "section" ? selected : null}
        selectedBlock={selectedBlock}
        onSelectSection={(i) => { setSelected(i); setSelectedBlock(null); setTab("section"); setMobileFocus(true); }}
        onSelectBlock={(si, bi) => { setSelected(si); setSelectedBlock(bi); setTab("section"); setMobileFocus(true); bumpBlockFocus(); }}
        onToggleVisible={toggleVisible}
        onDeleteSection={removeSection}
        onReorderSection={reorderSection}
        onReorderBlock={reorderBlock}
        onAddBlock={addBlock}
        onAddSection={() => setShowAdd(true)}
      />

      <div className="mt-4 space-y-1 border-t pt-3" style={{ borderColor: "var(--border)" }}>
        {navBtn("theme", "⚙ Theme (colours, fonts, style)")}
        {navBtn("business", "Business info")}
        {surface.kind !== "product" && navBtn("seo", surface.kind === "page" ? "SEO (this page)" : "SEO (Google)")}
        {navBtn("checkout", "Checkout & delivery")}
        {/* Deepest layer — for the power user; sits LAST, marked with a code glyph. */}
        <div className="mt-1 border-t pt-1" style={{ borderColor: "var(--border-soft)" }}>
          {navBtn("css", "</> Custom CSS")}
        </div>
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
    if (tab === "product-core") return <ProductTemplatePanel config={config} controls={registry?.product_template} onChange={updateProductTemplate} />;
    if (tab === "section") {
      if (selected != null && currentSections[selected] && def) {
        return (
          <SectionPanel
            def={def}
            section={currentSections[selected]}
            ctx={ctx}
            onChange={(p, key) => updateSection(selected, p, key)}
            onDelete={() => removeSection(selected)}
            focusBlock={selectedBlock ?? undefined}
            focusNonce={blockNonce}
          />
        );
      }
      return <p className="text-sm" style={{ color: "var(--text-muted)" }}>Select a section to edit it.</p>;
    }
    if (tab === "business") return <BusinessEditor config={config} onChange={update} />;
    if (tab === "theme") return registry ? <ThemePanel config={config} theme={registry.theme} templates={templates} onChange={update} /> : null;
    if (tab === "seo") {
      if (surface.kind === "page" && currentPage) {
        const path = currentPage.kind === "policy" ? `/policies/${currentPage.handle}` : `/${currentPage.handle}`;
        return <SeoEditor config={config} slug={site.slug} onChange={update} page={{ title: currentPage.title, path, seo: currentPage.seo ?? {}, onChange: (seo) => updatePage(surface.index, { seo }) }} />;
      }
      return <SeoEditor config={config} slug={site.slug} onChange={update} />;
    }
    if (tab === "checkout") return <CheckoutEditor config={config} onChange={update} />;
    if (tab === "css") {
      return (
        <CssPanel
          value={config.custom_css_source ?? ""}
          // The box binds to custom_css_source (RAW — lossless round-trip); the server derives
          // custom_css (rendered) from it. Writing rides the SAME history.update as every edit:
          // coalesced keystrokes = one undo step; Clear is discrete (no coalesce key). Lands in
          // the draft, autosaves, publishes only on Publish — no second save path.
          onChange={(css, discrete) => update({ ...config, custom_css_source: css }, discrete ? undefined : "css")}
          onUndo={undo}
          preview={cssPreview}
          previewSlot={cssOverlayPreview}
          // The @import/@font-face note offers a jump to Theme → Fonts (the curated font list).
          onGoToTheme={() => { setTab("theme"); setMobileView("theme"); }}
        />
      );
    }
    return null;
  })();

  // The preview renders the SELECTED surface: Home (today's SiteRenderer), a standalone
  // page (chrome + its sections), or the Product template (a real product page seeded with
  // the first catalogue product / a sample). All use editorPreview so the assist pulse
  // (data-ss-edit-idx) targets the current page's sections.
  const previewShared = buildSharedSectionProps(config, products, { interactive: true, onProductClick: openPreview, editorPreview: true });
  const sampleProduct = products[0] ?? SAMPLE_PRODUCTS[0];
  const preview = (
    <main className="h-full overflow-y-auto" style={{ backgroundColor: "#e5e7eb" }}>
      <div className="mx-auto mt-4 max-w-3xl px-4 text-center">
        <span className="text-xs" style={{ color: "var(--text-muted)" }}>
          {surface.kind === "home" ? "Visual preview — click a product or the cart to open the full interactive preview." : surface.kind === "product" ? "Product page preview — the shared layout every product uses." : `Preview — ${currentPage?.title ?? "page"}`}
        </span>
      </div>
      <div className="mx-auto my-4 max-w-3xl overflow-hidden rounded-xl bg-white shadow-2xl">
        {surface.kind === "home" && (
          <SiteRenderer config={previewConfig} products={products} interactive editorPreview cartCount={0} onCartClick={openPreview} onProductClick={openPreview} />
        )}
        {surface.kind === "page" && currentPage && (
          <StorePageContent config={previewConfig} interactive={false} editorPreview>
            {renderPageSections(currentPage.sections ?? [], previewShared)}
          </StorePageContent>
        )}
        {surface.kind === "product" && (
          <StorePageContent config={previewConfig} interactive={false} editorPreview>
            <ProductPage
              product={sampleProduct}
              related={products.slice(1, 5)}
              rating={{ avg: 0, count: 0 }}
              reviews={[]}
              primary={config.theme?.primary || "#b45309"}
              slug=""
              basePath=""
              productHref={() => "#"}
              waNumber={config.business.whatsapp || config.business.phone}
              businessName={config.business.name}
              template={{ ...(config.product_template ?? { show_related: true, show_reviews: true }) }}
              appendedSections={renderPageSections(config.product_template?.sections ?? [], previewShared)}
              canReview={false}
              previewInline
              onAdd={() => {}}
              onBuyNow={() => {}}
            />
          </StorePageContent>
        )}
      </div>
    </main>
  );

  // One AssistantPanel element reused by the desktop right-panel and the mobile "Ask"
  // tab. React mounts an instance per position, but the session state lives in the single
  // useAssistant() above, so the transcript is shared and survives tab switches. aria-live
  // is a SINGLE region in the root (below) — never duplicated per instance.
  const assistPanelEl = (
    <AssistantPanel
      assistant={assistant}
      config={config}
      selected={surface.kind === "home" ? selected : null}
      registry={registry}
      products={products}
      onClearScope={clearScope}
      onUndo={undo}
      onFineTune={fineTune}
      onSeeIt={seeItInPreview}
      focusNonce={assistFocusNonce}
      onComposerFocusChange={setComposerFocused}
    />
  );

  const undoRedo = (
    <div className="flex items-center gap-0.5">
      <button onClick={undo} disabled={!canUndo} title="Undo (Ctrl/⌘Z)" aria-label="Undo" className="rounded-lg px-2.5 py-2 text-base leading-none disabled:opacity-30" style={{ backgroundColor: "var(--bg-card)", color: "var(--text-secondary)", border: "1px solid var(--border)", minHeight: 40 }}>↶</button>
      <button onClick={redo} disabled={!canRedo} title="Redo (Ctrl/⌘⇧Z)" aria-label="Redo" className="rounded-lg px-2.5 py-2 text-base leading-none disabled:opacity-30" style={{ backgroundColor: "var(--bg-card)", color: "var(--text-secondary)", border: "1px solid var(--border)", minHeight: 40 }}>↷</button>
    </div>
  );

  return (
    <div className="flex h-screen flex-col" style={{ backgroundColor: "var(--bg-app)" }}>
      <style>{ASSIST_PULSE_CSS}</style>
      {/* Single assistant announcer (never duplicated across panel instances). */}
      <div aria-live="polite" className="sr-only">{assistant.liveMessage}</div>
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
          {undoRedo}
          <button onClick={openPreview} className="hidden rounded-lg px-3 py-2 text-sm font-medium sm:block" style={{ backgroundColor: "var(--bg-card)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>Preview ↗</button>
          {site.published && site.slug && (
            <a href={storeUrl(site.slug)} target="_blank" rel="noreferrer" className="hidden rounded-lg px-3 py-2 text-sm font-medium lg:block" style={{ backgroundColor: "var(--bg-card)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>View live ↗</a>
          )}
          <button onClick={openHistory} title="Version history" className="rounded-lg px-2.5 py-2 text-sm font-medium" style={{ backgroundColor: "var(--bg-card)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>↺<span className="hidden sm:inline"> History</span></button>
          <button onClick={saveDraft} disabled={saving || !dirty} className="rounded-lg px-3 py-2 text-sm font-medium transition-all disabled:opacity-40 sm:px-4" style={{ backgroundColor: "var(--bg-card)", color: "var(--text-primary)", border: "1px solid var(--border)" }}>{saving ? "Saving…" : "Save draft"}</button>
          <button onClick={() => setShowPublish(true)} className="rounded-lg px-3 py-2 text-sm font-semibold text-white sm:px-4" style={{ backgroundColor: "var(--brand)" }}>Publish</button>
        </div>
      </div>

      {/* Onboarding reveal: import pill + one-time "your store is ready" strip */}
      <ImportReveal
        jobId={importJobId}
        lane={importLane}
        showReady={showReady}
        onDismissReady={() => setShowReady(false)}
        onPublish={() => setShowPublish(true)}
        onPreview={openPreview}
      />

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
        <aside className="w-80 shrink-0" style={{ borderLeft: "1px solid var(--border)" }}>
          {tab === "assist" ? assistPanelEl : <div className="h-full overflow-y-auto p-4">{panel}</div>}
        </aside>
      </div>

      {/* Mobile single-pane (<lg) + bottom tab bar */}
      <div className="min-h-0 flex-1 overflow-hidden lg:hidden">
        {mobileView === "preview" && preview}
        {mobileView === "ask" && <div className="h-full">{assistPanelEl}</div>}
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
        {([["edit", "Edit"], ["preview", "Preview"], ["theme", "Theme"], ["ask", "✨ Ask"]] as [MobileView, string][]).map(([v, label]) => (
          <button
            key={v}
            onClick={() => { setMobileView(v); if (v === "theme") setTab("theme"); if (v === "ask") setTab("assist"); if (v === "edit") setMobileFocus(false); }}
            className="flex-1 py-3 text-xs font-semibold"
            style={{ color: mobileView === v ? "var(--brand)" : "var(--text-muted)" }}
          >
            {label}
          </button>
        ))}
      </nav>

      {/* Go-live celebration (§2.3 Moment A): confetti + share card, once per store. */}
      <Celebrate fire={celebrateGoLive} onDone={() => setCelebrateGoLive(false)} />
      {goLive && <GoLiveCard business={goLive.business} slug={goLive.slug} onClose={() => setGoLive(null)} />}

      {showPublish && <PublishModal site={site} onClose={() => setShowPublish(false)} onPublish={doPublish} onUnpublish={doUnpublish} />}
      {showHistory && <HistoryDrawer versions={versions} loading={versionsLoading} onClose={() => setShowHistory(false)} onRestore={restoreVersion} />}
      {showAdd && registry && (
        <AddSectionDrawer
          registry={registry}
          config={config}
          products={products}
          onAdd={(type) => { addSection(type); setShowAdd(false); }}
          onClose={() => setShowAdd(false)}
        />
      )}
    </div>
  );
}
