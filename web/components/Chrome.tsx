"use client";

import { usePathname } from "next/navigation";
import AuthGuard from "@/components/AuthGuard";
import Sidebar from "@/components/Sidebar";
import ProductBootstrap from "@/components/ProductBootstrap";
import PaywallModal from "@/components/PaywallModal";
import RenewBanner from "@/components/RenewBanner";
import MessageLimitModal from "@/components/MessageLimitModal";
import MeeraAssistant from "@/components/MeeraAssistant";
import SetupGuide from "@/components/onboarding/SetupGuide";
import { isComposerPage } from "@/lib/floating";
import { SidebarProvider, useSidebar } from "@/components/SidebarContext";
import { BrandMark } from "@/components/Logo";
import AdminShell from "@/components/AdminShell";

// Chrome renders the CRM shell. Public /chat/* pages bypass it entirely.
// Auth pages (login, signup, password recovery) render full-screen without the sidebar.
const AUTH_PAGES = new Set(["/login", "/signup", "/forgot-password", "/reset-password"]);

export default function Chrome({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();

  // Public chat widget + public storefront + review landing — no chrome, no auth
  if (pathname?.startsWith("/chat/")) return <>{children}</>;
  if (pathname?.startsWith("/storefront/")) return <>{children}</>;
  if (pathname?.startsWith("/review/")) return <>{children}</>;

  // Platform admin — its own dedicated panel with a separate left sidebar
  // (opened in its own tab from the CRM). The is_admin gate lives in
  // app/admin/layout.tsx. See AdminShell + ADMIN_TASKS_LOGGING_PLAN.md.
  if (pathname?.startsWith("/admin")) return <AdminShell>{children}</AdminShell>;

  // Auth pages — centered full-screen, no sidebar, no auth-guard
  if (pathname && AUTH_PAGES.has(pathname)) {
    return <>{children}</>;
  }

  // Website builder — full-screen immersive flow (auth-guarded, no sidebar).
  // PaywallModal is mounted here too so a 402 on Publish (free trial) opens the
  // upgrade modal → Subscriptions, instead of silently doing nothing.
  if (pathname === "/website/new" || pathname === "/website/editor" || pathname === "/website/preview") {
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
      <Shell>{children}</Shell>
    </SidebarProvider>
  );
}

function Shell({ children }: { children: React.ReactNode }) {
  const { mobileOpen, setMobileOpen } = useSidebar();
  const pathname = usePathname();
  const composer = isComposerPage(pathname);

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
            the end of a page (chat/test pages manage their own composer edge). */}
        <main className={`min-w-0 flex-1 overflow-y-auto ${composer ? "" : "pb-20 sm:has-[#setup-guide-pill]:pb-32"}`}>
          <AuthGuard>
            <ProductBootstrap />
            <PaywallModal />
            <RenewBanner />
            {/* /billing has its own usage + Add messages card — no popup over it. */}
            {!pathname?.startsWith("/billing") && <MessageLimitModal />}
            <SetupGuide />
            <MeeraAssistant />
            {children}
          </AuthGuard>
        </main>
      </div>
    </div>
  );
}

// MobileTopBar shows only below lg — a hamburger to open the drawer + the brand.
function MobileTopBar() {
  const { setMobileOpen } = useSidebar();
  return (
    <header
      className="sticky top-0 z-30 flex items-center gap-3 px-4 py-3 lg:hidden"
      style={{ backgroundColor: "var(--bg-sidebar)", borderBottom: "1px solid rgba(255,255,255,0.06)" }}
    >
      {/* h-11/w-11 = 44px tap target; -m-1 absorbs the extra 8px so the top bar's
          height and the icon's visual position are exactly as before. */}
      <button
        onClick={() => setMobileOpen(true)}
        aria-label="Open menu"
        className="-m-1 grid h-11 w-11 place-items-center rounded-lg text-slate-300 transition-colors hover:bg-white/5"
      >
        <svg className="h-5 w-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
          <path strokeLinecap="round" strokeLinejoin="round" d="M4 6h16M4 12h16M4 18h16" />
        </svg>
      </button>
      <div className="flex items-center gap-2">
        <BrandMark className="h-7 w-7" />
        <span className="text-sm font-bold text-white" style={{ letterSpacing: "-0.02em" }}>
          SmartSeller
        </span>
      </div>
    </header>
  );
}
