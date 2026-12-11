"use client";

import type { AdminUser, Entitlement, WhatsAppUsage } from "@/lib/api";
import { isPaid, trialDaysLeft, USAGE_WARN_SHARE, WHATSAPP_SKU } from "@/lib/adminStatus";
import { isLiveState, isPetTrial, whatsappPlan } from "@/lib/entitlements";
import { ALL_ACCESS, PET_SHOP_SKU, planDisplayName } from "@/lib/products";
import { dayMonth, daysLeftLabel } from "@/lib/pets/format";

const n = (v: number) => v.toLocaleString("en-IN");

function Fact({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="min-w-0 rounded-xl px-3 py-2" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border-soft)" }}>
      <dt className="text-[11px] font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>{label}</dt>
      <dd className="mt-0.5 text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{children}</dd>
    </div>
  );
}

/** "Live · free (admin)" / "Live · paid" / "Live · included in SmartSeller Pets" / "Not live". */
function waFact(ents: Entitlement[]): string {
  const plan = whatsappPlan(ents);
  if (plan.via === null) return "Not live";
  if (plan.state === "past_due") return "Live · renewal due";
  if (plan.via === PET_SHOP_SKU) return `Live · included in ${planDisplayName(PET_SHOP_SKU)}`;
  if (plan.via === "all_access") return `Live · ${ALL_ACCESS.name}`;
  return isPaid(ents.find((e) => e.sku === WHATSAPP_SKU)) ? "Live · paid" : "Live · free (admin)";
}

/** The three facts under the business header: WhatsApp, messages this month, trial. */
export default function SummaryFacts({
  user,
  ents,
  entsFailed,
  usage,
  usageFailed,
}: {
  user: AdminUser;
  ents: Entitlement[] | null;
  entsFailed: boolean;
  usage: WhatsAppUsage | null;
  usageFailed: boolean;
}) {
  const petRow = ents?.find((e) => e.sku === PET_SHOP_SKU);
  const petTrial = isPetTrial(petRow) ? petRow : undefined;
  const trialEnd = petTrial?.current_period_end || (user.pet_trial_ends_at ?? "");
  const trialRunning = !!trialEnd && isLiveState(petTrial?.state ?? user.pet_tools) && new Date(trialEnd).getTime() > Date.now();
  const trialLeft = trialRunning ? trialDaysLeft(trialEnd) : null;
  const usagePct = usage && usage.limit > 0 ? Math.min(100, Math.round((usage.used / usage.limit) * 100)) : 0;

  return (
    <dl className="mt-3 grid grid-cols-1 gap-2 sm:grid-cols-3">
      <Fact label="WhatsApp">{ents ? waFact(ents) : entsFailed ? "Couldn't load" : "…"}</Fact>
      <Fact label="Messages this month">
        {usage ? (
          <>
            {n(usage.used)} of {n(usage.limit)}
            <span className="mt-1.5 block h-1 rounded-full overflow-hidden" style={{ backgroundColor: "var(--bg-hover)" }} aria-hidden>
              <span
                className="block h-full rounded-full"
                style={{ width: `${usagePct}%`, backgroundColor: usage.remaining <= 0 ? "var(--danger)" : usagePct >= USAGE_WARN_SHARE * 100 ? "var(--warn)" : "var(--success)" }}
              />
            </span>
          </>
        ) : usageFailed ? "Couldn't load" : "…"}
      </Fact>
      <Fact label="Trial">
        {trialRunning ? `Ends ${dayMonth(trialEnd)}${trialLeft !== null ? ` · ${daysLeftLabel(trialLeft)}` : ""}` : trialEnd ? `Ended ${dayMonth(trialEnd)}` : "—"}
      </Fact>
    </dl>
  );
}
