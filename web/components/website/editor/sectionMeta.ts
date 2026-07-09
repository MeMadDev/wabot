// sectionMeta.ts — editor-only metadata for the section tree + add-section drawer
// (WEBSITE_V4_S5). These maps are NOT part of the Go↔TS registry contract: they are
// copy + ordering + sample data that live only in the console (the spec keeps the
// blurb client-side for S5 to avoid a mid-freeze contract change; it may graduate to a
// Go `SectionDef.Description` later — see the spec §6 FLAG).

import type { Product, WebsiteSection, WebsiteSectionDef } from "@/lib/api";
import { seedSectionSettings } from "@/components/website/editor/controls";

// SECTION_BLURBS — a one-line, benefit-first description per section type (SmartSeller
// as the doer) plus search keywords. Shown under the section label in the add drawer
// and searched alongside the label/type. Any type without an entry falls back to "".
export const SECTION_BLURBS: Record<string, { description: string; keywords?: string[] }> = {
  hero: { description: "A bold headline, image and button — your first impression.", keywords: ["banner", "header", "headline", "cover"] },
  services: { description: "Show your best products in a shoppable grid.", keywords: ["products", "shop", "catalogue", "featured", "grid", "menu of items"] },
  "price-list": { description: "A tidy menu of your services and prices.", keywords: ["menu", "prices", "rate card", "services", "salon", "tariff"] },
  "google-reviews": { description: "Your live Google star reviews, front and centre.", keywords: ["reviews", "stars", "ratings", "testimonial", "google", "reputation"] },
  "whatsapp-banner": { description: "A big “Message us on WhatsApp” band.", keywords: ["whatsapp", "chat", "message", "contact", "enquiry"] },
  "booking-cta": { description: "Let customers book an appointment on WhatsApp.", keywords: ["book", "booking", "appointment", "reserve", "slot", "whatsapp"] },
  "hours-location": { description: "Opening hours, address and a map.", keywords: ["map", "timings", "hours", "address", "location", "directions", "open"] },
  "trust-strip": { description: "Badges that reassure: UPI, COD, secure checkout.", keywords: ["badges", "upi", "cod", "secure", "trust", "payment", "returns"] },
  "offer-festival": { description: "Highlight a festival offer with an honest countdown.", keywords: ["sale", "offer", "diwali", "festival", "countdown", "discount", "coupon"] },
  gallery: { description: "A photo grid of your work or products.", keywords: ["photos", "images", "portfolio", "work", "grid"] },
  about: { description: "Tell your story with a photo and a few lines.", keywords: ["about", "story", "who we are", "bio"] },
  testimonials: { description: "Quote happy customers in their own words.", keywords: ["reviews", "quotes", "customers", "words", "feedback"] },
  contact: { description: "Invite customers to call, message or visit.", keywords: ["contact", "call", "phone", "email", "reach"] },
  cta: { description: "One clear prompt to chat, book or buy.", keywords: ["call to action", "cta", "button", "prompt"] },
  flex: { description: "Mix text, photos, buttons and video in your own columns.", keywords: ["custom", "layout", "columns", "grid", "rows", "blocks", "builder", "flex"] },
};

// ADD_ORDER — India-P0 first: the order sections appear in the add drawer. Types not
// listed fall to the end in registry order (so a new registry type is never hidden).
export const ADD_ORDER: string[] = [
  "hero",
  "services",
  "price-list",
  "google-reviews",
  "whatsapp-banner",
  "booking-cta",
  "hours-location",
  "trust-strip",
  "offer-festival",
  "gallery",
  "about",
  "testimonials",
  "contact",
  "cta",
];

// orderSections returns the registry defs sorted by ADD_ORDER (stable for the rest).
export function orderSections(defs: WebsiteSectionDef[]): WebsiteSectionDef[] {
  const rank = (t: string) => {
    const i = ADD_ORDER.indexOf(t);
    return i === -1 ? ADD_ORDER.length : i;
  };
  return [...defs].sort((a, b) => rank(a.type) - rank(b.type));
}

// A neutral light placeholder image so sample cards render without a network fetch.
const PLACEHOLDER_IMG =
  "data:image/svg+xml;utf8," +
  encodeURIComponent(
    "<svg xmlns='http://www.w3.org/2000/svg' width='120' height='120'><rect width='120' height='120' fill='#eceaf3'/><path d='M30 84l24-26 16 16 12-12 18 22z' fill='#d6d2e4'/><circle cx='44' cy='42' r='10' fill='#d6d2e4'/></svg>",
  );

// SAMPLE_PRODUCTS — three placeholders used ONLY for the drawer previews when the
// merchant's catalogue is empty (so the services/gallery mini-render shows real shape,
// not an empty box). Negative ids can never collide with a real product id.
export const SAMPLE_PRODUCTS: Product[] = [
  { id: -1, name: "Sample product", price: "₹499", image_url: PLACEHOLDER_IMG, category: "Popular", kind: "product" },
  { id: -2, name: "Bestseller", price: "₹799", mrp: "₹999", image_url: PLACEHOLDER_IMG, category: "Popular", kind: "product" },
  { id: -3, name: "New arrival", price: "₹1,299", image_url: PLACEHOLDER_IMG, category: "Popular", kind: "product" },
];

// buildSectionFromPreset seeds a full, non-empty section from a def's first preset —
// the SINGLE source shared by the page's "Add section" and the drawer's live preview
// card (so the added section is byte-identical to its preview). It writes into the
// def's STORAGE SHAPE (settingBinding): a legacy section gets flat core fields +
// Section.items rows; a new-type (S4) section gets Section.settings + typed
// Section.blocks — exactly what the storefront renderer reads.
export function buildSectionFromPreset(def: WebsiteSectionDef): WebsiteSection {
  const preset = def.presets?.[0];
  const s: WebsiteSection = { type: def.type, visible: true };
  const { flat, settings, colorScheme } = seedSectionSettings(def, preset?.settings ?? {});
  Object.assign(s, flat);
  if (colorScheme) s.color_scheme = colorScheme;
  if (Object.keys(settings).length) s.settings = settings;
  if (preset?.blocks?.length) {
    if (def.legacy) s.items = preset.blocks.map((b) => ({ ...(b.settings ?? {}) }));
    else s.blocks = preset.blocks.map((b) => ({ type: b.type, settings: { ...(b.settings ?? {}) } }));
  }
  return s;
}
