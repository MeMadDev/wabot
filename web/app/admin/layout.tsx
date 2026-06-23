"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { api } from "@/lib/api";

const TABS = [
  { href: "/admin", label: "Overview", exact: true },
  { href: "/admin/users", label: "Users" },
  { href: "/admin/workspaces", label: "Workspaces" },
  { href: "/admin/bots", label: "Bots" },
  { href: "/admin/tasks", label: "Tasks" },
  { href: "/admin/pricing", label: "Pricing" },
  { href: "/admin/reviews", label: "Reviews" },
];

function AdminTabs() {
  const pathname = usePathname();
  return (
    <nav className="flex gap-1 overflow-x-auto -mb-px">
      {TABS.map((t) => {
        const active = t.exact ? pathname === t.href : pathname.startsWith(t.href);
        return (
          <Link
            key={t.href}
            href={t.href}
            className="shrink-0 rounded-t-lg px-3.5 py-2.5 text-sm font-medium transition-colors"
            style={{
              color: active ? "var(--brand)" : "var(--text-muted)",
              borderBottom: `2px solid ${active ? "var(--brand)" : "transparent"}`,
            }}
          >
            {t.label}
          </Link>
        );
      })}
    </nav>
  );
}

export default function AdminLayout({ children }: { children: React.ReactNode }) {
  const [checked, setChecked] = useState(false);
  const [allowed, setAllowed] = useState(false);

  useEffect(() => {
    api.adminMe()
      .then((me) => {
        setAllowed(me.is_admin);
        setChecked(true);
      })
      .catch(() => setChecked(true));
  }, []);

  if (!checked) {
    return (
      <div className="flex min-h-64 items-center justify-center p-8">
        <p className="text-sm" style={{ color: "var(--text-muted)" }}>Checking access…</p>
      </div>
    );
  }

  if (!allowed) {
    return (
      <div className="mx-auto mt-16 max-w-md p-4 text-center sm:p-6 lg:p-8">
        <div
          className="rounded-2xl p-8"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
          <div className="mb-4 text-4xl">🔒</div>
          <h1 className="mb-2 text-xl font-bold" style={{ color: "var(--text-primary)" }}>
            Admin access only
          </h1>
          <p className="text-sm" style={{ color: "var(--text-muted)" }}>
            Your account does not have platform admin privileges. Contact the system
            administrator if you believe this is an error.
          </p>
        </div>
      </div>
    );
  }

  return (
    <div>
      {/* Admin toolbar — unifies the section */}
      <div
        className="sticky top-0 z-20"
        style={{ backgroundColor: "var(--bg-app)", borderBottom: "1px solid var(--border)" }}
      >
        <div className="mx-auto max-w-7xl px-4 pt-4 sm:px-6 lg:px-8">
          <div className="flex items-center gap-2.5">
            <div
              className="grid h-8 w-8 place-items-center rounded-lg shrink-0"
              style={{ backgroundColor: "rgba(84, 72, 217,0.12)" }}
            >
              <svg className="h-4.5 w-4.5 text-orange-400" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                <path strokeLinecap="round" strokeLinejoin="round" d="M9 12l2 2 4-4m5.618-4.016A11.955 11.955 0 0112 2.944a11.955 11.955 0 01-8.618 3.04A12.02 12.02 0 003 9c0 5.591 3.824 10.29 9 11.622 5.176-1.332 9-6.03 9-11.622 0-1.042-.133-2.052-.382-3.016z" />
              </svg>
            </div>
            <span className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Platform Admin</span>
            <span
              className="rounded-full px-2 py-0.5 text-[11px] font-semibold"
              style={{ backgroundColor: "rgba(84, 72, 217,0.12)", color: "var(--brand)" }}
            >
              Admin
            </span>
            <Link
              href="/"
              className="ml-auto text-xs font-medium transition-colors hover:opacity-80"
              style={{ color: "var(--text-muted)" }}
            >
              ← Back to app
            </Link>
          </div>
          <div className="mt-3">
            <AdminTabs />
          </div>
        </div>
      </div>

      {children}
    </div>
  );
}
