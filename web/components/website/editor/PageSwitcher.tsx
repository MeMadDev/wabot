"use client";

import { useState } from "react";
import type { WebsiteConfig, WebsitePage, WebsiteRegistry } from "@/lib/api";
import type { EditorSurface } from "@/app/website/editor/page";

// PageSwitcher — the editor's page selector (WEBSITE_V4 S9 §5). It sits atop the section
// tree and chooses which page the tree / panel / preview edit: Home · Product template ·
// About · Contact · Policies. "+ Add page" seeds a backend preset (respecting maxPages);
// the selected page gets an inline settings card (rename + nav toggles + delete). Home and
// the Product template are fixed (not deletable). All colour/spacing come from CRM tokens.

// slugifyHandle mirrors the backend page-slug rule (^[a-z0-9-]{1,40}$) so the editor never
// offers a handle the validator would drop.
function slugifyHandle(s: string): string {
  return s.toLowerCase().trim().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 40);
}
const RESERVED = new Set(["p", "cart", "account", "checkout", "storefront", "api", "_next", "policies", ""]);
function validHandle(h: string): boolean {
  return /^[a-z0-9]([a-z0-9-]{0,38}[a-z0-9])?$/.test(h) && !RESERVED.has(h);
}

function Row({ label, sub, active, onClick, children }: { label: string; sub?: string; active: boolean; onClick: () => void; children?: React.ReactNode }) {
  return (
    <div
      onClick={onClick}
      role="button"
      tabIndex={0}
      onKeyDown={(e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); onClick(); } }}
      className="flex cursor-pointer items-center gap-2 rounded-lg px-2.5 text-sm transition-colors"
      style={{ minHeight: 40, backgroundColor: active ? "var(--brand-soft)" : "transparent", boxShadow: active ? "inset 2px 0 0 0 var(--brand)" : undefined, color: active ? "var(--brand)" : "var(--text-secondary)" }}
      onMouseEnter={(e) => { if (!active) e.currentTarget.style.backgroundColor = "var(--bg-hover)"; }}
      onMouseLeave={(e) => { if (!active) e.currentTarget.style.backgroundColor = "transparent"; }}
    >
      <span className="min-w-0 flex-1 truncate">{label}{sub && <span className="ml-1 text-[11px] font-normal" style={{ color: "var(--text-muted)" }}>/{sub}</span>}</span>
      {children}
    </div>
  );
}

export default function PageSwitcher({
  config, registry, surface, onSelect, onAddPage, onDeletePage, onUpdatePage,
}: {
  config: WebsiteConfig;
  registry: WebsiteRegistry | null;
  surface: EditorSurface;
  onSelect: (s: EditorSurface) => void;
  onAddPage: (presetId: string) => void;
  onDeletePage: (index: number) => void;
  onUpdatePage: (index: number, patch: Partial<WebsitePage>) => void;
}) {
  const pages = config.pages ?? [];
  const [adding, setAdding] = useState(false);
  const [confirmDel, setConfirmDel] = useState(false);

  const contentPages = pages.map((p, i) => ({ p, i })).filter(({ p }) => p.kind !== "policy");
  const policyPages = pages.map((p, i) => ({ p, i })).filter(({ p }) => p.kind === "policy");
  const existingHandles = new Set(pages.map((p) => p.handle));
  // "Add page" chooser: presets not already added by handle (policies can repeat until the
  // 4 defaults exist), plus a Blank page.
  const presets = registry?.page_presets ?? [];
  const choosable = presets.filter((pr) => !existingHandles.has(pr.handle));

  const selIndex = surface.kind === "page" ? surface.index : -1;
  const sel = selIndex >= 0 ? pages[selIndex] : undefined;

  return (
    <div className="mb-3">
      <p className="px-1 pb-2 text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Pages</p>

      <Row label="Home" active={surface.kind === "home"} onClick={() => onSelect({ kind: "home" })} />
      <Row label="Product template" active={surface.kind === "product"} onClick={() => onSelect({ kind: "product" })} />

      {contentPages.map(({ p, i }) => (
        <Row key={p.handle} label={p.title || p.handle} sub={p.handle} active={selIndex === i} onClick={() => onSelect({ kind: "page", index: i })} />
      ))}

      {policyPages.length > 0 && (
        <>
          <p className="px-2.5 pb-1 pt-2 text-[11px] font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Policies</p>
          {policyPages.map(({ p, i }) => (
            <Row key={p.handle} label={p.title || p.handle} sub={p.handle} active={selIndex === i} onClick={() => onSelect({ kind: "page", index: i })} />
          ))}
        </>
      )}

      {/* + Add page */}
      <div className="relative mt-1">
        <button
          onClick={() => setAdding((v) => !v)}
          disabled={pages.length >= 12}
          className="flex w-full items-center gap-1.5 rounded-lg px-2.5 text-sm font-semibold transition-colors disabled:opacity-40"
          style={{ minHeight: 38, color: "var(--brand)" }}
          onMouseEnter={(e) => { if (pages.length < 12) e.currentTarget.style.backgroundColor = "var(--bg-hover)"; }}
          onMouseLeave={(e) => (e.currentTarget.style.backgroundColor = "transparent")}
        >
          + Add page{pages.length >= 12 ? " (max 12)" : ""}
        </button>
        {adding && (
          <>
            <div className="fixed inset-0 z-30" onClick={() => setAdding(false)} />
            <div role="menu" className="absolute left-0 z-40 mt-1 w-56 overflow-hidden rounded-lg py-1 shadow-xl" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
              {choosable.length === 0 && <div className="px-3 py-2 text-xs" style={{ color: "var(--text-muted)" }}>All starter pages added.</div>}
              {choosable.map((pr) => (
                <button key={pr.id} role="menuitem" onClick={() => { setAdding(false); onAddPage(pr.id); }} className="block w-full px-3 py-2.5 text-left text-sm transition-colors" style={{ color: "var(--text-secondary)", minHeight: 44 }} onMouseEnter={(e) => (e.currentTarget.style.backgroundColor = "var(--bg-hover)")} onMouseLeave={(e) => (e.currentTarget.style.backgroundColor = "transparent")}>
                  {pr.name}
                </button>
              ))}
              {/* No "Blank page": pages are locked to product + About/Contact/Policy (spec §7),
                  and a blank page has no route (About/Contact resolve by fixed handle,
                  policies via /policies/<handle>) → it would 404 on the live store. */}
            </div>
          </>
        )}
      </div>

      {/* Selected page settings (rename + nav + delete) — Home/Product template have none. */}
      {sel && (
        <div className="mt-3 rounded-xl p-3" style={{ backgroundColor: "var(--bg-card-alt)", border: "1px solid var(--border)" }}>
          <p className="mb-2 text-[11px] font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Page settings</p>
          <label className="block text-[11px] font-medium" style={{ color: "var(--text-muted)" }}>Title</label>
          <input
            value={sel.title}
            onChange={(e) => onUpdatePage(selIndex, { title: e.target.value })}
            className="mt-1 w-full rounded-lg px-2.5 py-2 text-sm"
            style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)", color: "var(--text-primary)" }}
          />
          <label className="mt-2 block text-[11px] font-medium" style={{ color: "var(--text-muted)" }}>Address (handle)</label>
          {sel.kind === "policy" ? (
            // Policy pages are served by the generic /policies/<handle> route, so the handle
            // is freely editable (a rename only breaks OLD links → warn-only, spec §5).
            <>
              <input
                value={sel.handle}
                onChange={(e) => onUpdatePage(selIndex, { handle: slugifyHandle(e.target.value) })}
                className="mt-1 w-full rounded-lg px-2.5 py-2 font-mono text-xs"
                style={{ backgroundColor: "var(--bg-card)", border: `1px solid ${validHandle(sel.handle) ? "var(--border)" : "#f59e0b"}`, color: "var(--text-primary)" }}
              />
              <p className="mt-1 text-[11px]" style={{ color: validHandle(sel.handle) ? "var(--text-muted)" : "#d97706" }}>
                {validHandle(sel.handle) ? `/policies/${sel.handle} — changing the address can break existing links.` : "Enter a valid address (letters, numbers, hyphens)."}
              </p>
            </>
          ) : (
            // About/Contact resolve by a FIXED route (/about, /contact). Renaming the handle
            // would 404 both the old and new path, so the address is locked (read-only).
            <>
              <div className="mt-1 w-full rounded-lg px-2.5 py-2 font-mono text-xs" style={{ backgroundColor: "var(--bg-card-alt)", border: "1px solid var(--border)", color: "var(--text-muted)" }}>
                /{sel.handle}
              </div>
              <p className="mt-1 text-[11px]" style={{ color: "var(--text-muted)" }}>This is a fixed page address.</p>
            </>
          )}
          <div className="mt-3 flex flex-wrap gap-3">
            <label className="flex items-center gap-1.5 text-xs" style={{ color: "var(--text-secondary)" }}>
              <input type="checkbox" checked={!!sel.nav?.in_header} onChange={(e) => onUpdatePage(selIndex, { nav: { ...sel.nav, in_header: e.target.checked } })} /> Header
            </label>
            <label className="flex items-center gap-1.5 text-xs" style={{ color: "var(--text-secondary)" }}>
              <input type="checkbox" checked={!!sel.nav?.in_footer} onChange={(e) => onUpdatePage(selIndex, { nav: { ...sel.nav, in_footer: e.target.checked } })} /> Footer
            </label>
          </div>
          <div className="mt-3 border-t pt-2" style={{ borderColor: "var(--border)" }}>
            {confirmDel ? (
              <div className="flex items-center gap-2 text-xs">
                <span style={{ color: "var(--text-secondary)" }}>Delete this page?</span>
                <button onClick={() => { setConfirmDel(false); onDeletePage(selIndex); }} className="rounded px-2 py-1 font-semibold text-red-400">Delete</button>
                <button onClick={() => setConfirmDel(false)} className="rounded px-2 py-1" style={{ color: "var(--text-muted)" }}>Cancel</button>
              </div>
            ) : (
              <button onClick={() => setConfirmDel(true)} className="text-xs font-medium text-red-400">Delete page</button>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
