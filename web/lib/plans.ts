// Single source of truth for the CRM settings plan list. Prices/plan names must
// stay in sync with the marketing site (site/lib/plans.ts) — separate Next app.
// See TEAM.md R1 (single source of truth).

export type PlanInfo = { plan: string; price: string; features: string };

export const PLANS: PlanInfo[] = [
  { plan: "Starter", price: "₹999/mo", features: "1 WhatsApp bot, 500 messages/day, Basic AI" },
  { plan: "Growth", price: "₹2,499/mo", features: "3 bots, 2,000 messages/day, Instagram automation" },
  { plan: "Pro", price: "₹4,999/mo", features: "Unlimited bots, Digital marketing suite, Priority support" },
];
