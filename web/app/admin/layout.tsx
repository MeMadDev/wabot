"use client";

import { useEffect, useState } from "react";
import { api } from "@/lib/api";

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
      <div className="p-8 flex items-center justify-center min-h-64">
        <p className="text-sm" style={{ color: "var(--text-muted)" }}>Checking access…</p>
      </div>
    );
  }

  if (!allowed) {
    return (
      <div className="p-4 sm:p-6 lg:p-8 max-w-md mx-auto mt-16 text-center">
        <div
          className="rounded-2xl p-8"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
          <div className="text-4xl mb-4">🔒</div>
          <h1 className="text-xl font-bold mb-2" style={{ color: "var(--text-primary)" }}>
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

  return <>{children}</>;
}
