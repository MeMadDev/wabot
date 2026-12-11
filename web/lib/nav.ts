// The CRM sidebar menu as data (PET_MODE_PLAN §(c), ruling 6). Sidebar.tsx renders each
// entry through a renderer keyed by `key`; the item markup lives there, the order + labels
// live here. STANDARD must stay exactly today's menu — a non-pet workspace sees no change.
import type { Vertical } from "./vertical";
import { PET_BILL, PET_CUSTOMERS, PET_HOME, PET_REMINDERS, PET_TEMPLATES } from "./pets";

export { PET_TEMPLATES };

/** Routes that light the pet WhatsApp inbox (sidebar item and phone Inbox tab): the bot's
 *  pages only. /broadcasts is not here: pets reach templates through their own item. */
export const PET_INBOX_PREFIXES = ["/bots/"];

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
  | "pet_reminders"
  | "pet_templates";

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
  { key: "pet_templates", label: "Message templates", href: PET_TEMPLATES },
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

/** A phone bottom tab (MOBILE_APP_UI_SPEC §5.1). The tabs are shortcuts into the menu above;
 *  "More" opens the same drawer, so there is no second menu to keep in sync. */
export type MobileTabKey = "home" | "inbox" | "leads" | "customers" | "pet_today" | "pet_bill" | "pet_customers" | "more";

export type MobileTab = {
  key: MobileTabKey;
  label: string;
  /** A fixed route. Absent on bot tabs (`bot`) and on More (opens the drawer). */
  href?: string;
  /** The primary bot's page: /bots/{id}/{bot}. No bot yet → /setup; WhatsApp locked → /billing. */
  bot?: "chats" | "orders";
  /** Active only on the exact path (otherwise on the path and its children). */
  exact?: boolean;
  /** Extra path prefixes that also make the tab active. */
  activePrefix?: string[];
  /** A count from the dashboard stats shown on the icon. */
  badge?: "needs_reply" | "hot_leads";
};

/** A tab's route and match rule, taken from the menu item it shortcuts to. */
function fromMenu(menu: NavEntry[], key: NavItemKey): Pick<MobileTab, "href" | "exact"> {
  const e = menu.find((x): x is NavItemEntry => x.key === key);
  return { href: e?.href, exact: e?.exact };
}

export const MOBILE_TABS: Record<NavConfig, MobileTab[]> = {
  standard: [
    { key: "home", label: "Home", ...fromMenu(STANDARD, "dashboard") },
    { key: "inbox", label: "Inbox", bot: "chats", badge: "needs_reply" },
    { key: "leads", label: "Leads", bot: "orders", badge: "hot_leads" },
    { key: "customers", label: "Customers", ...fromMenu(STANDARD, "customers") },
    { key: "more", label: "More" },
  ],
  pet_shop: [
    { key: "pet_today", label: "Today", ...fromMenu(PET_SHOP, "pet_today") },
    { key: "pet_bill", label: "Bill", ...fromMenu(PET_SHOP, "pet_bill") },
    { key: "inbox", label: "Inbox", bot: "chats", activePrefix: PET_INBOX_PREFIXES, badge: "needs_reply" },
    { key: "pet_customers", label: "Customers", ...fromMenu(PET_SHOP, "pet_customers") },
    { key: "more", label: "More" },
  ],
};

/** A menu or tab count badge, capped so a busy inbox never widens the pill. */
export const capBadge = (n: number): string => (n > 99 ? "99+" : String(n));
/** What the needs-reply badge means, for its tooltip and screen readers. */
export const needsReplyLabel = (n: number): string => `${n} ${n === 1 ? "chat needs" : "chats need"} a reply`;
/** What the hot-leads badge means, for its tooltip and screen readers. */
export const hotLeadsLabel = (n: number): string => `${n} hot ${n === 1 ? "lead" : "leads"} waiting`;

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
