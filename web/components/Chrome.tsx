"use client";

import { usePathname } from "next/navigation";
import AuthGuard from "@/components/AuthGuard";
import Sidebar from "@/components/Sidebar";
import ProductBootstrap from "@/components/ProductBootstrap";
import PaywallModal from "@/components/PaywallModal";
import RenewBanner from "@/components/RenewBanner";
import { SidebarProvider, useSidebar } from "@/components/SidebarContext";

// Chrome renders the CRM shell. Public /chat/* pages bypass it entirely.
// /login and /signup render full-screen without the sidebar.
export default function Chrome({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();

  // Public chat widget + public storefront + review landing — no chrome, no auth
  if (pathname?.startsWith("/chat/")) return <>{children}</>;
  if (pathname?.startsWith("/storefront/")) return <>{children}</>;
  if (pathname?.startsWith("/review/")) return <>{children}</>;

  // Auth pages — centered full-screen, no sidebar, no auth-guard
  if (pathname === "/login" || pathname === "/signup") {
    return <>{children}</>;
  }

  // Website builder — full-screen immersive flow (auth-guarded, no sidebar).
  // PaywallModal is mounted here too so a 402 on Publish (free trial) opens the
  // upgrade modal → Plans & Products, instead of silently doing nothing.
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
        <main className="min-w-0 flex-1 overflow-y-auto">
          <AuthGuard>
            <ProductBootstrap />
            <PaywallModal />
            <RenewBanner />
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
      <button
        onClick={() => setMobileOpen(true)}
        aria-label="Open menu"
        className="grid h-9 w-9 place-items-center rounded-lg text-slate-300 transition-colors hover:bg-white/5"
      >
        <svg className="h-5 w-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
          <path strokeLinecap="round" strokeLinejoin="round" d="M4 6h16M4 12h16M4 18h16" />
        </svg>
      </button>
      <div className="flex items-center gap-2">
        <div className="grid h-7 w-7 place-items-center rounded-lg" style={{ backgroundColor: "var(--brand)" }}>
          <svg className="h-4 w-4 text-white" fill="currentColor" viewBox="0 0 24 24">
            <path d="M17.472 14.382c-.297-.149-1.758-.867-2.03-.967-.273-.099-.471-.148-.67.15-.197.297-.767.966-.94 1.164-.173.199-.347.223-.644.075-.297-.15-1.255-.463-2.39-1.475-.883-.788-1.48-1.761-1.653-2.059-.173-.297-.018-.458.13-.606.134-.133.298-.347.446-.52.149-.174.198-.298.298-.497.099-.198.05-.371-.025-.52-.075-.149-.669-1.612-.916-2.207-.242-.579-.487-.5-.669-.51-.173-.008-.371-.01-.57-.01-.198 0-.52.074-.792.372-.272.297-1.04 1.016-1.04 2.479 0 1.462 1.065 2.875 1.213 3.074.149.198 2.096 3.2 5.077 4.487.709.306 1.262.489 1.694.625.712.227 1.36.195 1.871.118.571-.085 1.758-.719 2.006-1.413.248-.694.248-1.289.173-1.413-.074-.124-.272-.198-.57-.347m-5.421 7.403h-.004a9.87 9.87 0 01-5.031-1.378l-.361-.214-3.741.982.998-3.648-.235-.374a9.86 9.86 0 01-1.51-5.26c.001-5.45 4.436-9.884 9.888-9.884 2.64 0 5.122 1.03 6.988 2.898a9.825 9.825 0 012.893 6.994c-.003 5.45-4.437 9.884-9.885 9.884m8.413-18.297A11.815 11.815 0 0012.05 0C5.495 0 .16 5.335.157 11.892c0 2.096.547 4.142 1.588 5.945L.057 24l6.305-1.654a11.882 11.882 0 005.683 1.448h.005c6.554 0 11.89-5.335 11.893-11.893a11.821 11.821 0 00-3.48-8.413z" />
          </svg>
        </div>
        <span className="text-sm font-bold text-white">
          Smart<span style={{ color: "var(--brand)" }}>Seller</span>
        </span>
      </div>
    </header>
  );
}
