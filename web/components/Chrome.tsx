"use client";

import Link from "next/link";
import { useLayoutEffect } from "react";
import { usePathname } from "next/navigation";
import AuthGuard from "@/components/AuthGuard";
import Sidebar from "@/components/Sidebar";
import ProductBootstrap from "@/components/ProductBootstrap";
import VerticalBootstrap from "@/components/VerticalBootstrap";
import PaywallModal from "@/components/PaywallModal";
import RenewBanner from "@/components/RenewBanner";
import MessageLimitModal from "@/components/MessageLimitModal";
import MeeraAssistant from "@/components/MeeraAssistant";
import SetupGuide from "@/components/onboarding/SetupGuide";
import NotificationBell from "@/components/pwa/NotificationBell";
import PwaBoot from "@/components/pwa/PwaBoot";
import { OPEN_MEERA_EVENT, useFullHeightPage } from "@/lib/floating";
import { usePageTitle } from "@/lib/pageTitle";
import { MENU_BUTTON_ID, SidebarProvider, useSidebar } from "@/components/SidebarContext";
import { BrandMark } from "@/components/Logo";
import AdminShell from "@/components/AdminShell";
import { VerticalProvider, useVertical } from "@/components/VerticalProvider";
import { PetMark, PetWordmark } from "@/components/pets/PetMark";
import { IconReceipt } from "@/components/pets/PetIcons";
import { PET_BILL } from "@/lib/pets";
import {
  ADMIN_PREFIX,
  AUTH_PATHS,
  FULLSCREEN_PATHS,
  isNoVerticalPath,
  PUBLIC_PREFIXES,
  unstampVertical,
} from "@/lib/vertical";

// Chrome renders the CRM shell. Public /chat/* pages bypass it entirely.
// Auth pages (login, signup, password recovery) render full-screen without the sidebar.
// The route lists live in lib/vertical.ts, shared with the anti-flash head script.
const isOneOf = (list: readonly string[], p: string) => list.includes(p);

export default function Chrome({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  const isPublic = !!pathname && PUBLIC_PREFIXES.some((p) => pathname.startsWith(p));
  const inShell =
    !!pathname && !isPublic && !pathname.startsWith(ADMIN_PREFIX) && !isOneOf(AUTH_PATHS, pathname) && !isOneOf(FULLSCREEN_PATHS, pathname);
  // Tab title outside the CRM shell (the shell sets its own, branded by vertical). Public
  // pages keep their own metadata.
  usePageTitle(isPublic || inShell ? null : pathname, "standard");

  // Pages outside the shell never carry a vertical's look (the head script skips them
  // too); on a client-side move there, drop it. VerticalProvider re-stamps on return.
  useLayoutEffect(() => {
    if (isNoVerticalPath(pathname)) unstampVertical();
  }, [pathname]);

  // Public chat widget + public storefront + review landing — no chrome, no auth
  if (isPublic) return <>{children}</>;

  // Platform admin — its own dedicated panel with a separate left sidebar
  // (opened in its own tab from the CRM). AdminShell owns the
  // is_admin gate. See AdminShell + ADMIN_TASKS_LOGGING_PLAN.md.
  if (pathname?.startsWith(ADMIN_PREFIX)) return <AdminShell>{children}</AdminShell>;

  // Auth pages — centered full-screen, no sidebar, no auth-guard
  if (pathname && isOneOf(AUTH_PATHS, pathname)) {
    return <>{children}</>;
  }

  // Website builder — full-screen immersive flow (auth-guarded, no sidebar).
  // PaywallModal is mounted here too so a 402 on Publish (free trial) opens the
  // upgrade modal → Subscriptions, instead of silently doing nothing.
  if (pathname && isOneOf(FULLSCREEN_PATHS, pathname)) {
    return (
      <AuthGuard>
        <PaywallModal />
        {children}
      </AuthGuard>
    );
  }

  // CRM shell — collapsible sidebar (desktop) / drawer (mobile) + content area
  return (
    <SidebarProvider>
      <VerticalProvider>
        <Shell>{children}</Shell>
      </VerticalProvider>
    </SidebarProvider>
  );
}

function Shell({ children }: { children: React.ReactNode }) {
  const { mobileOpen, setMobileOpen } = useSidebar();
  const pathname = usePathname();
  const fullHeight = useFullHeightPage();
  const { isPet, vertical } = useVertical();
  usePageTitle(pathname, vertical ?? "standard");

  return (
    <div className="flex min-h-screen">
      <Sidebar />

      {/* Mobile drawer backdrop */}
      {mobileOpen && (
        <button
          aria-label="Close menu"
          onClick={() => setMobileOpen(false)}
          className="fixed inset-0 z-40 bg-black/50 backdrop-blur-sm lg:hidden"
        />
      )}

      <div className="flex min-w-0 flex-1 flex-col">
        <MobileTopBar />
        {/* Bottom padding = the floating Ask Meera / Setup guide stack, so it never covers
            the end of a page (the counter bill pads its own panes: it is full height). */}
        {/* Pet mode keeps the two buttons on one row (or in the top bar), so one row of room. */}
        {/* data-shell-main: globals.css drops the bottom padding under lg while a full-screen
            view (data-float-hide) hides the floating buttons. */}
        <main data-shell-main className={`min-w-0 flex-1 overflow-y-auto ${fullHeight ? "" : isPet ? "pb-20" : "pb-20 sm:has-[#setup-guide-pill]:pb-32"}`}>
          <AuthGuard>
            <ProductBootstrap />
            <VerticalBootstrap />
            <PaywallModal />
            <RenewBanner />
            {/* /billing has its own usage + Add messages card — no popup over it. */}
            {!pathname?.startsWith("/billing") && <MessageLimitModal />}
            <SetupGuide />
            <MeeraAssistant />
            <PwaBoot />
            {children}
          </AuthGuard>
        </main>
      </div>
    </div>
  );
}

// MobileTopBar shows only below lg — a hamburger to open the drawer + the brand. Its top
// padding clears the notch / status bar (viewport-fit=cover, app/layout.tsx).
// Pet mode: the SmartSeller Pets lockup + a compact "New bill" pill (App. B §2.4).
function MobileTopBar() {
  const { setMobileOpen } = useSidebar();
  const { isPet, granted } = useVertical();
  const pathname = usePathname();
  // Not on the bill itself.
  const showNewBill = isPet && granted && pathname !== PET_BILL;
  return (
    <header
      className={`sticky top-0 z-30 flex items-center gap-3 px-4 lg:hidden ${
        isPet ? "pb-2 pt-[max(0.5rem,env(safe-area-inset-top))] on-ink" : "pb-3 pt-[max(0.75rem,env(safe-area-inset-top))]"
      }`}
      style={{ backgroundColor: "var(--bg-sidebar)", borderBottom: "1px solid rgba(255,255,255,0.06)" }}
    >
      {/* h-11/w-11 = 44px tap target; -m-1 absorbs the extra 8px so the top bar's
          height and the icon's visual position are exactly as before. */}
      <button
        id={MENU_BUTTON_ID}
        onClick={() => setMobileOpen(true)}
        aria-label="Open menu"
        className="-m-1 grid h-11 w-11 shrink-0 place-items-center rounded-lg text-slate-300 transition-colors hover:bg-white/5"
      >
        <svg className="h-5 w-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
          <path strokeLinecap="round" strokeLinejoin="round" d="M4 6h16M4 12h16M4 18h16" />
        </svg>
      </button>
      {isPet ? (
        <div className="flex min-w-0 items-center gap-2">
          <PetMark className="h-7 w-7" />
          {/* Wordmark from 430px: below that Meera + New bill + the bell leave no room. */}
          <PetWordmark className="text-sm max-[429px]:hidden" />
        </div>
      ) : (
        <div data-shell-vertical="standard" className="flex items-center gap-2">
          <BrandMark className="h-7 w-7" />
          <span className="text-sm font-bold text-white" style={{ letterSpacing: "-0.02em" }}>
            SmartSeller
          </span>
        </div>
      )}
      {isPet && (
        <button
          type="button"
          onClick={() => window.dispatchEvent(new Event(OPEN_MEERA_EVENT))}
          aria-label="Ask Meera for help"
          className="-my-1 ml-auto grid h-11 w-11 shrink-0 place-items-center rounded-full text-white transition-colors hover:bg-white/10"
        >
          <span aria-hidden className="grid h-7 w-7 place-items-center rounded-full text-sm font-semibold" style={{ backgroundColor: "var(--brand)" }}>
            M
          </span>
        </button>
      )}
      {showNewBill && (
        <Link
          href={PET_BILL}
          aria-label="New bill"
          className="pet-btn-primary -my-1 inline-flex h-11 shrink-0 items-center gap-1.5 rounded-full px-4 text-sm font-semibold max-[359px]:px-3"
        >
          <IconReceipt className="h-4 w-4" />
          <span className="max-[359px]:hidden">New bill</span>
        </Link>
      )}
      <div className={isPet ? "-mr-1" : "-mr-1 ml-auto"}>
        <NotificationBell placement="bar" />
      </div>
    </header>
  );
}
