"use client";

import { Fragment, useState } from "react";
import Alert from "@/components/Alert";
import type { MarketingTemplate } from "@/lib/api";
import type { PetTemplateSample } from "@/lib/petApi";
import { templateTitle } from "@/lib/pets/templateNames";
import { PetCard, ToneChip } from "./ui";

// "Pet shop samples" on /broadcasts/templates (pet mode): ready-made owner templates from
// GET /api/pet/templates/samples, one card per purpose with an English / Hinglish choice.
// Review opens the page's template builder prefilled. A purpose the owner has saved (either
// language, matched by name) leaves this list: it lives under "Your templates" with its
// status and actions, so it is never listed twice.


const VARIANTS: { value: PetTemplateSample["variant"]; label: string }[] = [
  { value: "en", label: "English" },
  { value: "hinglish", label: "Hinglish" },
];

const CATEGORY_LABEL: Record<PetTemplateSample["category"], string> = { utility: "Utility", marketing: "Marketing" };

/** The body with each {{n}} shown as its meaning, e.g. "[Customer name]". */
function Preview({ s }: { s: PetTemplateSample }) {
  const parts = s.body.split(/(\{\{\s*\d+\s*\}\})/g);
  return (
    <p className="line-clamp-3 text-sm" style={{ color: "var(--text-secondary)" }}>
      {parts.map((p, i) => {
        const m = p.match(/^\{\{\s*(\d+)\s*\}\}$/);
        if (!m) return <Fragment key={i}>{p}</Fragment>;
        const v = s.variables.find((x) => x.index === Number(m[1]));
        return (
          <span key={i} className="rounded px-1 text-[13px] font-medium" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-primary)" }}>
            {v?.label ?? p}
          </span>
        );
      })}
    </p>
  );
}

export default function PetTemplateSamples({
  samples,
  loadErr,
  onRetry,
  templates,
  onReview,
}: {
  samples: PetTemplateSample[] | null;
  loadErr: boolean;
  onRetry: () => void;
  /** The owner's templates: a purpose with a saved sample is not offered again. */
  templates: MarketingTemplate[] | null;
  onReview: (s: PetTemplateSample) => void;
}) {
  const [variant, setVariant] = useState<Record<string, PetTemplateSample["variant"]>>({});
  const saved = new Set((templates ?? []).map((t) => t.name));
  const purposes = [...new Set((samples ?? []).map((s) => s.purpose))].filter(
    (p) => !(samples ?? []).some((s) => s.purpose === p && saved.has(s.name)),
  );
  // Nothing left to offer (all saved, or an empty list): no empty card.
  if (samples && purposes.length === 0) return null;

  return (
    <section className="space-y-3" aria-labelledby="pet-samples-title">
      <div>
        <h2 id="pet-samples-title" className="text-base font-semibold" style={{ color: "var(--text-primary)" }}>Pet shop samples</h2>
        <p className="mt-1 text-sm" style={{ color: "var(--text-muted)" }}>
          Ready-made messages for chats older than 24 hours. Review one, change the wording if you like, and send it to WhatsApp for approval.
        </p>
      </div>

      {loadErr ? (
        <Alert variant="error" size="sm" action={{ label: "Try again", onClick: onRetry }}>
          Couldn&apos;t load the samples.
        </Alert>
      ) : !samples ? (
        <PetCard className="space-y-3 p-4 sm:p-5" aria-busy="true">
          {[0, 1, 2].map((i) => (
            <div key={i} className="skeleton-line h-20 w-full" />
          ))}
        </PetCard>
      ) : (
        <PetCard className="divide-y">
          {purposes.map((purpose) => {
            const v = variant[purpose] ?? "en";
            const s = samples.find((x) => x.purpose === purpose && x.variant === v) ?? samples.find((x) => x.purpose === purpose)!;
            // The card keeps the English sample's title whichever language is picked.
            const title = templateTitle((samples.find((x) => x.purpose === purpose && x.variant === "en") ?? s).name);
            return (
              <div key={purpose} className="grid grid-cols-1 gap-3 p-4 sm:p-5" style={{ borderColor: "var(--border-soft)" }}>
                <div className="flex min-w-0 flex-wrap items-center gap-2">
                  <h3 className="min-w-0 text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{title}</h3>
                  <ToneChip tone="neutral">{CATEGORY_LABEL[s.category] ?? s.category}</ToneChip>
                </div>
                <Preview s={s} />
                <div className="flex flex-wrap items-center justify-between gap-3">
                  <div className="pet-seg grid grid-cols-2" role="radiogroup" aria-label={`${title} language`}>
                    {VARIANTS.map((x) => (
                      <button
                        key={x.value}
                        type="button"
                        role="radio"
                        aria-checked={v === x.value}
                        onClick={() => setVariant((p) => ({ ...p, [purpose]: x.value }))}
                        className="min-h-11 rounded-full px-4 text-sm font-semibold sm:min-h-9"
                        style={{ color: v === x.value ? "var(--text-primary)" : "var(--text-secondary)" }}
                      >
                        {x.label}
                      </button>
                    ))}
                  </div>
                  <button type="button" onClick={() => onReview(s)} className="pet-btn-secondary min-h-11 rounded-xl px-4 text-sm font-semibold">
                    Review
                  </button>
                </div>
              </div>
            );
          })}
        </PetCard>
      )}
    </section>
  );
}
