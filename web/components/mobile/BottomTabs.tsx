"use client";

// Bottom tabs on phones and tablets (below lg), MOBILE_APP_UI_SPEC §5. The tab list lives in
// lib/nav.ts (MOBILE_TABS); "More" opens the same drawer as the desktop sidebar. Counts, the
// bot and the WhatsApp lock come from what the Sidebar already loaded (SidebarContext).
//
// Visibility and --tabbar-h are CSS (globals.css, "Phone bottom tabs"): this bar sets
// `data-tabbar` on <html> while mounted and `data-kbd` while a text field has focus; the
// stylesheet hides the bar and zeroes --tabbar-h on a full-screen view or with the keyboard up.

import Link from "next/link";
import { useEffect } from "react";
import { usePathname } from "next/navigation";
import { MENU_BUTTON_ID, useSidebar, type ShellData } from "@/components/SidebarContext";
import { useVertical } from "@/components/VerticalProvider";
import { IconCustomers, IconDashboard, IconOrders } from "@/components/nav/NavIcons";
import { IconChat, IconMore, IconPawPrint, IconReceipt, IconToday } from "@/components/pets/PetIcons";
import { SETUP_HREF } from "@/lib/config";
import { capBadge, hotLeadsLabel, MOBILE_TABS, needsReplyLabel, type MobileTab, type MobileTabKey } from "@/lib/nav";

/** <html> attributes the stylesheet reads. */
const TABBAR_ATTR = "data-tabbar";
const KEYBOARD_ATTR = "data-kbd";
/** Show the bar again this long after the last text field loses focus (§5.3). */
const SHOW_AFTER_BLUR_MS = 150;

// Sized to 24px by TabFace (`[&_svg]:h-6`), whatever each icon's own default.
const ICONS: Record<MobileTabKey, React.ReactNode> = {
  home: <IconDashboard />,
  inbox: <IconChat />,
  leads: <IconOrders />,
  customers: <IconCustomers />,
  pet_today: <IconToday />,
  pet_bill: <IconReceipt />,
  pet_customers: <IconPawPrint />,
  more: <IconMore />,
};

const NON_TEXT_INPUTS = new Set(["checkbox", "radio", "range", "button", "submit", "reset", "file", "color", "image", "hidden"]);

/** True for an element that raises the on-screen keyboard. */
function isEditable(el: EventTarget | null): boolean {
  if (!(el instanceof HTMLElement)) return false;
  if (el instanceof HTMLInputElement) return !NON_TEXT_INPUTS.has(el.type);
  return el instanceof HTMLTextAreaElement || el instanceof HTMLSelectElement || el.isContentEditable;
}

/** Mark <html> while the bar is mounted, and while the keyboard is (likely) up. */
function useTabbarRootFlags(): void {
  useEffect(() => {
    const root = document.documentElement;
    root.setAttribute(TABBAR_ATTR, "");
    let timer: ReturnType<typeof setTimeout> | undefined;
    const clearLater = () => {
      clearTimeout(timer);
      timer = setTimeout(() => {
        if (!isEditable(document.activeElement)) root.removeAttribute(KEYBOARD_ATTR);
      }, SHOW_AFTER_BLUR_MS);
    };
    // A focused field removed from the page fires no focusout in Safari or Firefox, so focus
    // landing anywhere that is not a field also clears the flag.
    const onIn = (e: FocusEvent) => {
      if (!isEditable(e.target)) return clearLater();
      clearTimeout(timer);
      root.setAttribute(KEYBOARD_ATTR, "");
    };
    const onOut = clearLater;
    if (isEditable(document.activeElement)) root.setAttribute(KEYBOARD_ATTR, "");
    document.addEventListener("focusin", onIn);
    document.addEventListener("focusout", onOut);
    return () => {
      clearTimeout(timer);
      document.removeEventListener("focusin", onIn);
      document.removeEventListener("focusout", onOut);
      root.removeAttribute(TABBAR_ATTR);
      root.removeAttribute(KEYBOARD_ATTR);
    };
  }, []);
}

function tabHref(t: MobileTab, d: ShellData): string {
  if (!t.bot) return t.href ?? "/";
  if (d.whatsappLocked) return "/billing";
  return d.botId ? `/bots/${d.botId}/${t.bot}` : SETUP_HREF;
}

function isActive(t: MobileTab, path: string): boolean {
  if (t.bot) {
    const seg = path.split("/");
    if (seg[1] === "bots" && seg[3] === t.bot) return true;
  } else if (t.href) {
    if (t.exact ? path === t.href : path === t.href || path.startsWith(`${t.href}/`)) return true;
  }
  return !!t.activePrefix?.some((p) => path.startsWith(p));
}

function badgeFor(t: MobileTab, d: ShellData): { count: number; tone: string; sr: string } | null {
  if (t.badge === "needs_reply" && d.needsReply > 0) {
    return { count: d.needsReply, tone: "var(--badge-brand)", sr: needsReplyLabel(d.needsReply) };
  }
  if (t.badge === "hot_leads" && d.hotLeads > 0) {
    return { count: d.hotLeads, tone: "var(--badge-danger)", sr: hotLeadsLabel(d.hotLeads) };
  }
  return null;
}

const TAB_CLS =
  "group flex min-h-14 min-w-0 flex-1 flex-col items-center justify-center gap-0.5 text-[11px] leading-[14px] outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-(--brand)";

function TabFace({ icon, label, active, badge }: { icon: React.ReactNode; label: string; active: boolean; badge?: { count: number; tone: string } | null }) {
  return (
    <>
      <span
        className="relative grid h-7 w-14 place-items-center rounded-full transition-transform duration-100 group-active:scale-[0.92] motion-reduce:transition-none motion-reduce:group-active:scale-100 [&_svg]:h-6 [&_svg]:w-6"
        style={active ? { backgroundColor: "var(--tabbar-pill)" } : undefined}
      >
        {icon}
        {badge && (
          <span
            aria-hidden
            className="absolute -top-1 left-[calc(50%+4px)] grid h-4 min-w-4 place-items-center rounded-full px-1 text-[10px] font-bold leading-none tabular-nums text-white"
            style={{ backgroundColor: badge.tone, boxShadow: "0 0 0 2px var(--tabbar-bg)" }}
          >
            {capBadge(badge.count)}
          </span>
        )}
      </span>
      <span className={`whitespace-nowrap ${active ? "font-semibold" : "font-medium"}`}>{label}</span>
    </>
  );
}

export default function BottomTabs() {
  useTabbarRootFlags();
  const pathname = usePathname() || "/";
  const { mobileOpen, setMobileOpen, shellData } = useSidebar();
  const { vertical, isPet } = useVertical();
  const tabs = MOBILE_TABS[vertical ?? "standard"];
  const routeTabs = tabs.filter((t) => t.key !== "more");
  const anyActive = routeTabs.some((t) => isActive(t, pathname));

  return (
    <nav
      aria-label="Main"
      data-tabbar-root
      className={`fixed inset-x-0 bottom-0 z-30 flex lg:hidden ${isPet ? "pet-shadow-float" : ""}`}
      style={{
        backgroundColor: "var(--tabbar-bg)",
        borderTop: "1px solid var(--tabbar-border)",
        paddingBottom: "env(safe-area-inset-bottom)",
        paddingLeft: "env(safe-area-inset-left)",
        paddingRight: "env(safe-area-inset-right)",
      }}
    >
      {tabs.map((t) => {
        if (t.key === "more") {
          const active = mobileOpen || !anyActive;
          return (
            <button
              key={t.key}
              id={MENU_BUTTON_ID}
              type="button"
              onClick={() => setMobileOpen(true)}
              aria-expanded={mobileOpen}
              aria-label="More: open the full menu"
              className={TAB_CLS}
              style={{ color: active ? "var(--tabbar-fg-active)" : "var(--tabbar-fg)" }}
            >
              <TabFace icon={ICONS.more} label={t.label} active={active} />
            </button>
          );
        }
        const active = isActive(t, pathname);
        const badge = badgeFor(t, shellData);
        return (
          <Link
            key={t.key}
            href={tabHref(t, shellData)}
            aria-current={active ? "page" : undefined}
            aria-label={badge ? `${t.label}, ${badge.sr}` : undefined}
            className={TAB_CLS}
            style={{ color: active ? "var(--tabbar-fg-active)" : "var(--tabbar-fg)" }}
          >
            <TabFace icon={ICONS[t.key]} label={t.label} active={active} badge={badge} />
          </Link>
        );
      })}
    </nav>
  );
}
