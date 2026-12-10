// The CRM sidebar menu as data (PET_MODE_PLAN §(c), ruling 6). Sidebar.tsx renders each
// entry through a renderer keyed by `key`; the item markup lives there, the order + labels
// live here. STANDARD must stay exactly today's menu — a non-pet workspace sees no change.
import type { Vertical } from "./vertical";
import { PET_BILL, PET_CUSTOMERS, PET_HOME, PET_REMINDERS } from "./pets";

/** Keys of the menu's real items (rendered by Sidebar's renderer map). */
export type NavItemKey =
  // shared
  | "dashboard"
  | "products"
  | "orders"
  | "customers"
  | "connections"
  | "website"
  | "reviews"
  | "whatsapp"
  | "instagram"
  | "marketing"
  | "admin"
  | "billing"
  | "settings"
  | "help"
  // pet mode
  | "pet_today"
  | "pet_bill"
  | "pet_customers"
  | "pet_reminders";

/** A menu item. `href` is absent for collapsible sections (website, reviews, whatsapp, …). */
export type NavItemEntry = {
  key: NavItemKey;
  label: string;
  href?: string;
  /** Highlight only on the exact path (not on child routes). */
  exact?: boolean;
  /** Small mono status chip beside the label, e.g. "Soon". */
  chip?: string;
  /** A pet tool: shown locked until the pilot grant (the page itself explains). */
  tool?: boolean;
};

export type NavEntry = NavItemEntry | { key: "divider" } | { key: "heading"; label: string };

export type NavConfig = "standard" | Vertical;

const STANDARD: NavEntry[] = [
  { key: "dashboard", label: "Dashboard", href: "/", exact: true },
  { key: "products", label: "Products", href: "/products", exact: true },
  { key: "orders", label: "Orders", href: "/orders", exact: true },
  { key: "customers", label: "Customers", href: "/customers" },
  { key: "connections", label: "Connections", href: "/connector" },
  { key: "website", label: "Website" },
  { key: "reviews", label: "Reviews" },
  { key: "whatsapp", label: "WhatsApp" },
  { key: "instagram", label: "Instagram" },
  { key: "marketing", label: "Marketing" },
  { key: "divider" },
  { key: "admin", label: "Admin Panel", href: "/admin" },
  { key: "billing", label: "Subscriptions", href: "/billing", exact: true },
  { key: "settings", label: "Settings", href: "/settings" },
  { key: "help", label: "Help", href: "/help" },
];

// App. B §2.3 (founder's order). Website, Reviews, Connections, Instagram, Marketing and the
// Dashboard are left out — their routes still work behind their own entitlements.
const PET_SHOP: NavEntry[] = [
  { key: "heading", label: "Counter" },
  { key: "pet_today", label: "Today", href: PET_HOME, exact: true },
  { key: "pet_bill", label: "Counter bill", href: PET_BILL, tool: true },
  { key: "pet_customers", label: "Customers & pets", href: PET_CUSTOMERS, tool: true },
  { key: "pet_reminders", label: "Reminders", href: PET_REMINDERS, tool: true },
  { key: "heading", label: "WhatsApp" },
  { key: "whatsapp", label: "WhatsApp inbox" },
  { key: "heading", label: "Shop" },
  { key: "products", label: "Products", href: "/products", exact: true },
  { key: "orders", label: "Orders", href: "/orders", exact: true },
  { key: "divider" },
  { key: "admin", label: "Admin Panel", href: "/admin" },
  { key: "billing", label: "Billing", href: "/billing", exact: true },
  { key: "settings", label: "Settings", href: "/settings" },
  { key: "help", label: "Help", href: "/help" },
];

export const NAV: Record<NavConfig, NavEntry[]> = {
  standard: STANDARD,
  pet_shop: PET_SHOP,
};

/** A menu item's label by its href in a menu ("/billing" → "Billing" in pet mode,
 *  "Subscriptions" in the standard CRM). Page headers and tab titles read it from here. */
export function navLabel(config: NavConfig, href: string): string | undefined {
  for (const e of NAV[config]) {
    if ("href" in e && e.href === href) return e.label;
  }
  return undefined;
}

/** The bot's settings page (/bots/[id]/settings) by menu: pet mode drops the jargon. */
export const BOT_SETTINGS_LABEL: Record<NavConfig, string> = {
  standard: "Configuration",
  pet_shop: "WhatsApp settings",
};
