"use client";

import { usePathname } from "next/navigation";
import AuthGuard from "@/components/AuthGuard";
import Sidebar from "@/components/Sidebar";

// Chrome renders the CRM shell. Public /chat/* pages bypass it entirely.
// /login renders full-screen without the sidebar.
export default function Chrome({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();

  // Public chat widget + public storefront — no chrome, no auth
  if (pathname?.startsWith("/chat/")) return <>{children}</>;
  if (pathname?.startsWith("/storefront/")) return <>{children}</>;

  // Login page — centered full-screen, no sidebar
  if (pathname === "/login") {
    return <>{children}</>;
  }

  // Website builder — full-screen immersive flow (auth-guarded, no sidebar)
  if (pathname === "/website/new" || pathname === "/website/editor" || pathname === "/website/preview") {
    return <AuthGuard>{children}</AuthGuard>;
  }

  // CRM shell — sidebar + content area
  return (
    <div className="flex min-h-screen">
      <Sidebar />
      <main className="flex-1 min-w-0 overflow-y-auto">
        <AuthGuard>{children}</AuthGuard>
      </main>
    </div>
  );
}
