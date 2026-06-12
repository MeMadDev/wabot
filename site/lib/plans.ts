// Single source of truth for the marketing pricing plans. Edit prices/features here
// only. Prices/plan names must stay in sync with the CRM settings list
// (web/lib/plans.ts) — separate Next app. See TEAM.md R1.
import { SIGNUP_URL, SUPPORT_MAILTO } from "./config";

export type Plan = {
  name: string;
  price: string;
  period: string;
  description: string;
  highlight: boolean;
  cta: string;
  ctaHref: string;
  included: string[];
  notIncluded: string[];
};

export const PLANS: Plan[] = [
  {
    name: "Starter",
    price: "₹999",
    period: "/month",
    description: "Perfect for getting started. WhatsApp AI that handles enquiries automatically.",
    highlight: false,
    cta: "Start Free Trial",
    ctaHref: SIGNUP_URL,
    included: [
      "WhatsApp AI chatbot",
      "Product catalog (up to 50 items)",
      "500 AI conversations/month",
      "Staff inbox + manual reply",
      "Basic website storefront",
      "Email support",
    ],
    notIncluded: ["Instagram automation", "Digital marketing", "Multi-staff access"],
  },
  {
    name: "Growth",
    price: "₹2,499",
    period: "/month",
    description: "The full platform. WhatsApp + website + Instagram + CRM, all working together.",
    highlight: true,
    cta: "Start Free Trial",
    ctaHref: SIGNUP_URL,
    included: [
      "Everything in Starter",
      "2,000 AI conversations/month",
      "Instagram DM automation",
      "Comment-to-DM funnels",
      "Full CRM (customer history)",
      "Broadcast campaigns",
      "Priority support",
    ],
    notIncluded: ["Digital marketing management"],
  },
  {
    name: "Pro",
    price: "₹4,999",
    period: "/month",
    description: "Unlimited conversations, multi-staff, and marketing — for serious growth.",
    highlight: false,
    cta: "Contact Us",
    ctaHref: SUPPORT_MAILTO,
    included: [
      "Everything in Growth",
      "Unlimited AI conversations",
      "Multi-staff access",
      "Digital marketing dashboard",
      "WhatsApp broadcast campaigns",
      "Dedicated account manager",
      "Custom domain support",
    ],
    notIncluded: [],
  },
];
