"use client";

import { type Commerce, type Coupon, type WebsiteConfig } from "@/lib/api";
import { ROOT_DOMAIN, storefrontHost } from "@/lib/config";
import { fieldClass as field, fieldStyle } from "@/components/website/editor/controls";

// panels.tsx — the non-section editor panels (Business info, SEO, Checkout & delivery).
// These edit store-level config that isn't a section setting, so they stay hand-built
// (not registry-driven). Carried over from the v1 editor unchanged in behaviour.

export function Labeled({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div>
      <label className="mb-1.5 block text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>{label}</label>
      {children}
    </div>
  );
}

export function BusinessEditor({ config, onChange }: { config: WebsiteConfig; onChange: (c: WebsiteConfig) => void }) {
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
      <SiteTypeControl config={config} onChange={onChange} />
    </div>
  );
}

// SiteTypeControl flips the site between an online store and a landing page. It rides the
// same onChange (the editor's undo/draft/publish) as every other field — one edit. The
// flip is honest per the plan: landing→store = "Turn on selling" (additive, no warning);
// store→landing warns (the cart/checkout hide) but keeps any orders/CRM history.
function SiteTypeControl({ config, onChange }: { config: WebsiteConfig; onChange: (c: WebsiteConfig) => void }) {
  const kind: "" | "landing" = config.kind === "landing" ? "landing" : "";
  const setKind = (next: "" | "landing") => {
    if (next === kind) return;
    if (next === "landing" && !confirm(
      "Switch to a landing page?\n\nYour cart and checkout will be hidden and the page will send customers to WhatsApp instead. Any existing orders stay in your Orders inbox — you can turn selling back on anytime.",
    )) return;
    onChange({ ...config, kind: next });
  };
  return (
    <div className="space-y-2 border-t pt-4" style={{ borderColor: "var(--border)" }}>
      <h4 className="text-xs font-bold uppercase tracking-wider" style={{ color: "var(--text-secondary)" }}>Site type</h4>
      <p className="text-[11px] leading-relaxed" style={{ color: "var(--text-muted)" }}>
        An online store sells products with a cart &amp; checkout. A landing page is a one-page site with
        no cart — it sends customers straight to your WhatsApp.
      </p>
      <div className="grid grid-cols-1 gap-2 sm:grid-cols-2" role="radiogroup" aria-label="Site type">
        <SiteTypeOption selected={kind === ""} onClick={() => setKind("")} title="Online store" caption="Cart, checkout & orders" />
        <SiteTypeOption selected={kind === "landing"} onClick={() => setKind("landing")} title="Landing page" caption="No cart — enquiries via WhatsApp" />
      </div>
      {kind === "landing" && (
        <p className="rounded-lg px-3 py-2 text-[11px] leading-relaxed" style={{ backgroundColor: "var(--brand-soft)", color: "var(--text-secondary)" }}>
          Selling is off. Choose <span className="font-semibold" style={{ color: "var(--text-primary)" }}>Online store</span> to turn it back on — your products and orders are still here.
        </p>
      )}
    </div>
  );
}

function SiteTypeOption({ selected, onClick, title, caption }: { selected: boolean; onClick: () => void; title: string; caption: string }) {
  return (
    <button
      type="button"
      role="radio"
      aria-checked={selected}
      onClick={onClick}
      className="min-h-11 rounded-xl px-3.5 py-2.5 text-left transition-all"
      style={{ backgroundColor: selected ? "var(--brand-soft)" : "var(--bg-app)", border: `1px solid ${selected ? "var(--brand)" : "var(--border)"}` }}
    >
      <span className="flex items-center gap-2">
        <span className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{title}</span>
        {selected && <span className="ml-auto text-xs font-bold" style={{ color: "var(--brand)" }}>✓</span>}
      </span>
      <span className="mt-0.5 block text-xs" style={{ color: "var(--text-muted)" }}>{caption}</span>
    </button>
  );
}

// SeoEditor edits store-level SEO by default, or a single S9 page's SEO when `page` is
// passed (page-aware, WEBSITE_V4 S9 §5) — same UI, scoped writes + honest placeholders.
export function SeoEditor({ config, slug, onChange, page }: {
  config: WebsiteConfig;
  slug?: string;
  onChange: (c: WebsiteConfig) => void;
  page?: { title: string; path: string; seo: NonNullable<WebsiteConfig["pages"]>[number]["seo"]; onChange: (seo: NonNullable<WebsiteConfig["pages"]>[number]["seo"]) => void };
}) {
  const seo = (page ? page.seo : config.seo) || {};
  const setSeo = (patch: Partial<typeof seo>) => (page ? page.onChange({ ...seo, ...patch }) : onChange({ ...config, seo: { ...seo, ...patch } }));
  const host = slug ? storefrontHost(slug) : `yourshop.${ROOT_DOMAIN}`;
  const liveUrl = page ? `${host}${page.path}` : host;
  const title = seo.title || (page ? page.title : config.business.name);
  const desc = seo.description || config.business.tagline || config.business.about?.slice(0, 150) || "";

  return (
    <div className="space-y-4">
      <h3 className="text-sm font-bold" style={{ color: "var(--text-primary)" }}>{page ? `SEO — ${page.title}` : "SEO — get found on Google"}</h3>
      <p className="text-xs leading-relaxed" style={{ color: "var(--text-muted)" }}>
        {page ? "How this page appears in Google search." : "This controls how your store appears in Google search. A clear title + description helps customers find you."}
      </p>

      <Labeled label="Page title">
        <input className={field} style={fieldStyle} maxLength={60} placeholder={page ? page.title : config.business.name} value={seo.title ?? ""} onChange={(e) => setSeo({ title: e.target.value })} />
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

// CheckoutEditor — Tier 2 commerce (delivery, GST, min order, coupons). Owners enter
// rupees; we store paise (the order pipeline's unit). Empty/0 = the feature is off.
export function CheckoutEditor({ config, onChange }: { config: WebsiteConfig; onChange: (c: WebsiteConfig) => void }) {
  const cm: Commerce = config.commerce ?? {};
  const setCm = (patch: Partial<Commerce>) => onChange({ ...config, commerce: { ...cm, ...patch } });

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

      <div className="space-y-2 border-t pt-4" style={{ borderColor: "var(--border)" }}>
        <h4 className="text-xs font-bold uppercase tracking-wider" style={{ color: "var(--text-secondary)" }}>Minimum order</h4>
        <Labeled label="Minimum order value (₹)">
          <input className={field} style={fieldStyle} inputMode="numeric" placeholder="e.g. 200 — blank for no minimum"
            value={toRupees(cm.min_order)} onChange={(e) => setCm({ min_order: toPaise(e.target.value) })} />
        </Labeled>
      </div>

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
