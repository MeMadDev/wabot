"use client";

import type { WebsiteConfig, WebsiteProductTemplate, WebsiteProductTemplateControls } from "@/lib/api";
import { fieldClass as field, fieldStyle } from "@/components/website/editor/controls";
import { Labeled } from "@/components/website/editor/panels";

// ProductTemplatePanel — the "Product details (core)" settings for the ONE shared product
// page (WEBSITE_V4 S9 §5). Every /p/<handle> renders through this: related on/off + its
// heading, reviews on/off, the trust-row badges, and the SEO title pattern. The appended
// marketing rows are edited in the section tree (not here). Because ProductTemplate is a
// pointer on the backend (nil = defaults), the panel always writes the FULL effective
// template so a toggle never silently flips another field to its zero value.

const TRUST_LABEL: Record<string, string> = {
  secure: "Secure checkout",
  whatsapp: "WhatsApp support",
  delivery: "Ships across India",
  returns: "Easy returns",
  cod: "Cash on Delivery",
};

export default function ProductTemplatePanel({
  config, controls, onChange,
}: {
  config: WebsiteConfig;
  controls?: WebsiteProductTemplateControls;
  onChange: (patch: Partial<WebsiteProductTemplate>) => void;
}) {
  const t = config.product_template;
  const has = !!t;
  const defaults = controls?.defaults ?? { show_related: true, show_reviews: true, related_heading: "You may also like", trust: ["secure", "whatsapp", "delivery"] };
  const badges = controls?.trust_badges ?? ["secure", "whatsapp", "delivery", "returns", "cod"];

  // Effective values: the defaults until the owner customises the template, then the
  // stored values (an absent bool = the owner's explicit OFF once the template exists).
  const eff: Required<Pick<WebsiteProductTemplate, "show_related" | "show_reviews" | "related_heading" | "trust" | "seo_title_pattern">> = {
    show_related: has ? !!t!.show_related : (defaults.show_related ?? true),
    show_reviews: has ? !!t!.show_reviews : (defaults.show_reviews ?? true),
    related_heading: t?.related_heading || defaults.related_heading || "You may also like",
    trust: (t?.trust && t.trust.length ? t.trust : defaults.trust) ?? [],
    seo_title_pattern: t?.seo_title_pattern ?? "",
  };

  // commit ALWAYS writes the full effective template + the patch, so toggling one field
  // never zeroes another (the backend omitempty + pointer tri-state would otherwise flip
  // an unset default OFF).
  const commit = (patch: Partial<WebsiteProductTemplate>) => onChange({ ...eff, ...patch });

  const toggleBadge = (id: string) => {
    const on = eff.trust.includes(id);
    const trust = on ? eff.trust.filter((x) => x !== id) : [...eff.trust, id];
    commit({ trust });
  };

  return (
    <div className="space-y-4">
      <div>
        <h3 className="text-sm font-bold" style={{ color: "var(--text-primary)" }}>Product page</h3>
        <p className="mt-1 text-xs leading-relaxed" style={{ color: "var(--text-muted)" }}>
          These settings apply to every product&apos;s page. Add extra marketing rows (trust strip, FAQ, related banner) in the section list on the left.
        </p>
      </div>

      <label className="flex items-center justify-between gap-3 rounded-lg px-3 py-2.5" style={{ backgroundColor: "var(--bg-card-alt)", border: "1px solid var(--border)" }}>
        <span className="text-sm" style={{ color: "var(--text-secondary)" }}>Show &ldquo;you may also like&rdquo;</span>
        <input type="checkbox" checked={eff.show_related} onChange={(e) => commit({ show_related: e.target.checked })} />
      </label>
      {eff.show_related && (
        <Labeled label="Related heading">
          <input className={field} style={fieldStyle} maxLength={80} value={eff.related_heading} onChange={(e) => commit({ related_heading: e.target.value })} />
        </Labeled>
      )}

      <label className="flex items-center justify-between gap-3 rounded-lg px-3 py-2.5" style={{ backgroundColor: "var(--bg-card-alt)", border: "1px solid var(--border)" }}>
        <span className="text-sm" style={{ color: "var(--text-secondary)" }}>Show reviews &amp; ratings</span>
        <input type="checkbox" checked={eff.show_reviews} onChange={(e) => commit({ show_reviews: e.target.checked })} />
      </label>

      <div>
        <label className="mb-1.5 block text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Trust badges</label>
        <div className="flex flex-wrap gap-2">
          {badges.map((id) => {
            const on = eff.trust.includes(id);
            return (
              <button
                key={id}
                onClick={() => toggleBadge(id)}
                className="rounded-full border px-3 py-1.5 text-xs font-semibold transition-colors"
                style={on ? { backgroundColor: "var(--brand)", borderColor: "var(--brand)", color: "#fff" } : { borderColor: "var(--border)", color: "var(--text-secondary)" }}
              >
                {TRUST_LABEL[id] ?? id}
              </button>
            );
          })}
        </div>
      </div>

      <Labeled label="SEO title pattern">
        <input className={field} style={fieldStyle} maxLength={70} placeholder="{product} — {store}" value={eff.seo_title_pattern} onChange={(e) => commit({ seo_title_pattern: e.target.value })} />
        <p className="mt-1 text-[11px]" style={{ color: "var(--text-muted)" }}>Use <span className="font-mono">{"{product}"}</span> and <span className="font-mono">{"{store}"}</span>. Leave blank for the product name.</p>
      </Labeled>
    </div>
  );
}
