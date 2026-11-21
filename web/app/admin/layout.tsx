"use client";

import { useEffect, useState } from "react";
import { api } from "@/lib/api";
import AIHealthBanner from "@/components/AIHealthBanner";

// The admin chrome (left sidebar, brand, back-to-CRM) is rendered by AdminShell
// via Chrome for any /admin path. This layout only enforces the is_admin gate.
export default function AdminLayout({ children }: { children: React.ReactNode }) {
  const [checked, setChecked] = useState(false);
  const [allowed, setAllowed] = useState(false);

  useEffect(() => {
    api.adminMe()
      .then((me) => { setAllowed(me.is_admin); setChecked(true); })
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
        <div className="rounded-2xl p-8" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
          <div className="mb-4 text-4xl">🔒</div>
          <h1 className="mb-2 text-xl font-bold" style={{ color: "var(--text-primary)" }}>Admin access only</h1>
          <p className="text-sm" style={{ color: "var(--text-muted)" }}>
            Your account does not have platform admin privileges. Contact the system
            administrator if you believe this is an error.
          </p>
        </div>
      </div>
    );
  }

  return (
    <>
      <AIHealthBanner />
      {children}
    </>
  );
}
