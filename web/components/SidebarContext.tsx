"use client";

import { createContext, useContext, useEffect, useState } from "react";
import { usePathname } from "next/navigation";

// SidebarContext holds the two pieces of shell UI state shared between the
// Sidebar, the mobile top bar, and the backdrop:
//   - collapsed: desktop icon-rail mode (persisted in localStorage)
//   - mobileOpen: off-canvas drawer open on phones/tablets (< lg)
// The drawer auto-closes on route change so tapping any nav link dismisses it
// without each link needing an explicit handler.

type SidebarState = {
  collapsed: boolean;
  toggleCollapsed: () => void;
  expand: () => void;
  mobileOpen: boolean;
  setMobileOpen: (v: boolean) => void;
  // isDesktop drives behaviour-only decisions (e.g. should a rail click expand
  // vs toggle a section). It is NOT used for rendering — visual show/hide stays
  // CSS-driven (lg:) so SSR and first paint never mismatch.
  isDesktop: boolean;
};

const Ctx = createContext<SidebarState | null>(null);

const STORAGE_KEY = "od-sidebar-collapsed";

/** DOM id of the mobile top bar's hamburger: the drawer returns focus to it on close. */
export const MENU_BUTTON_ID = "crm-menu-button";

export function useSidebar(): SidebarState {
  const c = useContext(Ctx);
  if (!c) throw new Error("useSidebar must be used within <SidebarProvider>");
  return c;
}

export function SidebarProvider({ children }: { children: React.ReactNode }) {
  const [collapsed, setCollapsed] = useState(false);
  const [mobileOpen, setMobileOpen] = useState(false);
  const [isDesktop, setIsDesktop] = useState(false);
  const pathname = usePathname();

  // Restore the persisted desktop collapse preference once on mount.
  useEffect(() => {
    try {
      if (localStorage.getItem(STORAGE_KEY) === "1") setCollapsed(true);
    } catch {}
  }, []);

  // Track the lg breakpoint (1024px) for behaviour-only decisions.
  useEffect(() => {
    const mq = window.matchMedia("(min-width: 1024px)");
    const apply = () => setIsDesktop(mq.matches);
    apply();
    mq.addEventListener("change", apply);
    return () => mq.removeEventListener("change", apply);
  }, []);

  // Close the mobile drawer whenever the route changes (link tap, back, etc.).
  useEffect(() => {
    setMobileOpen(false);
  }, [pathname]);

  const persist = (v: boolean) => {
    try {
      localStorage.setItem(STORAGE_KEY, v ? "1" : "0");
    } catch {}
  };

  const toggleCollapsed = () =>
    setCollapsed((c) => {
      const next = !c;
      persist(next);
      return next;
    });

  const expand = () => {
    setCollapsed(false);
    persist(false);
  };

  return (
    <Ctx.Provider value={{ collapsed, toggleCollapsed, expand, mobileOpen, setMobileOpen, isDesktop }}>
      {children}
    </Ctx.Provider>
  );
}
