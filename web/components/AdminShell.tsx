"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import AuthGuard from "@/components/AuthGuard";
import { BrandMark } from "@/components/Logo";

/* ── Per-section icons ─────────────────────────────────────────────────────── */
function IOverview() {
  return <svg className="w-5 h-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={1.8}><path strokeLinecap="round" strokeLinejoin="round" d="M4 5a1 1 0 011-1h5v7H4V5zm10-1h5a1 1 0 011 1v4h-6V4zm0 8h6v7a1 1 0 01-1 1h-5v-8zm-10 3h6v5H5a1 1 0 01-1-1v-4z" /></svg>;
}
function IUsers() {
  return <svg className="w-5 h-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={1.8}><path strokeLinecap="round" strokeLinejoin="round" d="M17 20h5v-2a4 4 0 00-3-3.87M9 20H4v-2a4 4 0 013-3.87m6-1.13a4 4 0 10-4-4 4 4 0 004 4zm6 0a3 3 0 10-2-5.24" /></svg>;
}
function IWorkspaces() {
  return <svg className="w-5 h-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={1.8}><path strokeLinecap="round" strokeLinejoin="round" d="M19 21V5a2 2 0 00-2-2H7a2 2 0 00-2 2v16m14 0H5m14 0h2M5 21H3m6-14h6M9 11h6m-6 4h6" /></svg>;
}
function IBots() {
  return <svg className="w-5 h-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={1.8}><path strokeLinecap="round" strokeLinejoin="round" d="M12 3v2m-5 4h10a2 2 0 012 2v6a2 2 0 01-2 2H7a2 2 0 01-2-2v-6a2 2 0 012-2zM9 14h.01M15 14h.01M4 12H2m20 0h-2" /></svg>;
}
function ITasks() {
  return <svg className="w-5 h-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={1.8}><path strokeLinecap="round" strokeLinejoin="round" d="M9 5H7a2 2 0 00-2 2v12a2 2 0 002 2h10a2 2 0 002-2V7a2 2 0 00-2-2h-2M9 5a2 2 0 002 2h2a2 2 0 002-2M9 5a2 2 0 012-2h2a2 2 0 012 2m-6 9l2 2 4-4" /></svg>;
}
function ILogs() {
  return <svg className="w-5 h-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={1.8}><path strokeLinecap="round" strokeLinejoin="round" d="M9 19v-6m4 6V9m4 10v-3M5 21h14a2 2 0 002-2V5a2 2 0 00-2-2H5a2 2 0 00-2 2v14a2 2 0 002 2z" /></svg>;
}
function IPricing() {
  return <svg className="w-5 h-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={1.8}><path strokeLinecap="round" strokeLinejoin="round" d="M7 7h.01M7 3h5a1.99 1.99 0 011.41.59l7 7a2 2 0 010 2.82l-5 5a2 2 0 01-2.82 0l-7-7A2 2 0 014 9.5V5a2 2 0 012-2z" /></svg>;
}
function IReviews() {
  return <svg className="w-5 h-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={1.8}><path strokeLinecap="round" strokeLinejoin="round" d="M11.48 3.5l2.07 4.2 4.63.67-3.35 3.27.79 4.61-4.14-2.18-4.14 2.18.79-4.61L4.8 8.37l4.63-.67 2.05-4.2z" /></svg>;
}
function IBack() {
  return <svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}><path strokeLinecap="round" strokeLinejoin="round" d="M10 19l-7-7m0 0l7-7m-7 7h18" /></svg>;
}
function IIntel() {
  return <svg className="w-5 h-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={1.8}><path strokeLinecap="round" strokeLinejoin="round" d="M12 3a4 4 0 00-4 4c0 1.1.4 2 1 2.7V11a2 2 0 002 2h2a2 2 0 002-2V9.7c.6-.7 1-1.6 1-2.7a4 4 0 00-4-4zM9 17h6m-5 3h4" /></svg>;
}
function IDevFlow() {
  return <svg className="w-5 h-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={1.8}><path strokeLinecap="round" strokeLinejoin="round" d="M5 7a2 2 0 100-4 2 2 0 000 4zm0 0v10a2 2 0 002 2h2m10-2a2 2 0 11-4 0 2 2 0 014 0zm-2-2V9a2 2 0 00-2-2h-4" /></svg>;
}

// Admin nav, grouped into clear sections so every tab is mapped to a purpose.
const NAV_SECTIONS = [
  {
    title: "Platform",
    items: [
      { href: "/admin", label: "Overview", icon: <IOverview />, exact: true, desc: "Platform snapshot" },
      { href: "/admin/users", label: "Users", icon: <IUsers />, desc: "All accounts & plans" },
      { href: "/admin/workspaces", label: "Workspaces", icon: <IWorkspaces />, desc: "Tenants & channels" },
      { href: "/admin/bots", label: "Bots", icon: <IBots />, desc: "Every WhatsApp bot" },
    ],
  },
  {
    title: "Intelligence",
    items: [
      { href: "/admin/agents", label: "Agents", icon: <IIntel />, desc: "The Brain — default skills" },
    ],
  },
  {
    title: "Operations",
    items: [
      { href: "/admin/tasks", label: "Tasks", icon: <ITasks />, desc: "Roadmap & to-dos" },
      { href: "/admin/dev-flow", label: "Dev Flow", icon: <IDevFlow />, desc: "Agent ticket hand-offs" },
      { href: "/admin/logs", label: "Logs & Analytics", icon: <ILogs />, desc: "Requests · AI · webhooks" },
    ],
  },
  {
    title: "Commerce",
    items: [
      { href: "/admin/pricing", label: "Pricing", icon: <IPricing />, desc: "Price book" },
      { href: "/admin/reviews", label: "Reviews", icon: <IReviews />, desc: "Per-client reputation" },
    ],
  },
];
const NAV = NAV_SECTIONS.flatMap((s) => s.items); // flat list for the mobile bar

function NavLink({ href, label, icon, exact, desc }: (typeof NAV)[number]) {
  const pathname = usePathname();
  const active = exact ? pathname === href : pathname === href || pathname.startsWith(href + "/");
  return (
    <Link
      href={href}
      title={label}
      className="group flex items-center gap-3 rounded-xl px-3 py-2.5 transition-all duration-150"
      style={active
        ? { backgroundColor: "var(--brand-soft)", color: "var(--brand)" }
        : { color: "var(--text-muted)" }}
    >
      <span style={{ color: active ? "var(--brand)" : "var(--text-muted)" }}>{icon}</span>
      <span className="min-w-0 flex-1">
        <span className="block text-sm font-semibold leading-tight" style={{ color: active ? "var(--brand)" : "var(--text-secondary)" }}>{label}</span>
        <span className="block text-[11px] leading-tight truncate" style={{ color: "var(--text-muted)" }}>{desc}</span>
      </span>
    </Link>
  );
}

// AdminShell is the dedicated admin panel chrome — its own left sidebar (separate
// from the CRM sidebar), opened in its own browser tab from the CRM. The is_admin
// gate stays in app/admin/layout.tsx; this is purely the frame.
export default function AdminShell({ children }: { children: React.ReactNode }) {
  return (
    <AuthGuard>
      <div className="flex min-h-screen" style={{ backgroundColor: "var(--bg-app)" }}>
        {/* Desktop sidebar */}
        <aside className="hidden lg:flex w-64 shrink-0 flex-col sticky top-0 h-screen"
          style={{ backgroundColor: "var(--bg-card)", borderRight: "1px solid var(--border)" }}>
          <div className="flex items-center gap-2.5 px-4 h-16 shrink-0" style={{ borderBottom: "1px solid var(--border)" }}>
            <BrandMark className="h-7 w-7" />
            <div>
              <p className="text-sm font-bold leading-tight" style={{ color: "var(--text-primary)" }}>SmartSeller</p>
              <p className="text-[10px] font-semibold uppercase tracking-wider" style={{ color: "var(--brand)" }}>Admin Panel</p>
            </div>
          </div>
          <nav className="flex-1 overflow-y-auto p-3 space-y-4">
            {NAV_SECTIONS.map((section) => (
              <div key={section.title} className="space-y-1">
                <p className="px-3 pb-1 text-[10px] font-bold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>{section.title}</p>
                {section.items.map((n) => <NavLink key={n.href} {...n} />)}
              </div>
            ))}
          </nav>
          <div className="p-3" style={{ borderTop: "1px solid var(--border)" }}>
            <Link href="/" className="flex items-center gap-2 rounded-xl px-3 py-2.5 text-sm font-medium transition-colors"
              style={{ color: "var(--text-muted)", border: "1px solid var(--border)" }}>
              <IBack /> Back to CRM
            </Link>
          </div>
        </aside>

        {/* Content + mobile top nav */}
        <div className="flex min-w-0 flex-1 flex-col">
          <div className="lg:hidden sticky top-0 z-20" style={{ backgroundColor: "var(--bg-card)", borderBottom: "1px solid var(--border)" }}>
            <div className="flex items-center gap-2 px-4 h-14">
              <BrandMark className="h-6 w-6" />
              <span className="text-sm font-bold" style={{ color: "var(--text-primary)" }}>Admin</span>
              <Link href="/" className="ml-auto text-xs font-medium" style={{ color: "var(--text-muted)" }}>← CRM</Link>
            </div>
            <div className="flex gap-1 overflow-x-auto px-3 pb-2">
              {NAV.map((n) => <MobileLink key={n.href} {...n} />)}
            </div>
          </div>
          <main className="min-w-0 flex-1 overflow-y-auto">{children}</main>
        </div>
      </div>
    </AuthGuard>
  );
}

function MobileLink({ href, label, exact }: (typeof NAV)[number]) {
  const pathname = usePathname();
  const active = exact ? pathname === href : pathname === href || pathname.startsWith(href + "/");
  return (
    <Link href={href} className="shrink-0 rounded-lg px-3 py-1.5 text-xs font-semibold whitespace-nowrap"
      style={active
        ? { backgroundColor: "var(--brand-soft)", color: "var(--brand)" }
        : { color: "var(--text-muted)", border: "1px solid var(--border)" }}>
      {label}
    </Link>
  );
}
