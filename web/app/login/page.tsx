"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { supabase } from "@/lib/supabase";
import { SUPPORT_EMAIL } from "@/lib/config";
import { BrandMark } from "@/components/Logo";

export default function Login() {
  const router = useRouter();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    const { error } = await supabase.auth.signInWithPassword({ email, password });
    setBusy(false);
    if (error) { setError(error.message); return; }
    router.replace("/");
  };

  return (
    <div
      className="relative min-h-screen overflow-hidden flex items-center justify-center p-6"
      style={{ backgroundColor: "var(--bg-sidebar)" }}
    >
      {/* Background blobs matching site hero */}
      <div className="absolute top-1/3 -left-48 w-96 h-96 rounded-full blur-3xl pointer-events-none" style={{ backgroundColor: "rgba(84, 72, 217,0.08)" }} />
      <div className="absolute bottom-1/4 -right-48 w-96 h-96 rounded-full blur-3xl pointer-events-none" style={{ backgroundColor: "rgba(59,130,246,0.06)" }} />

      <div className="relative w-full max-w-sm">
        {/* Logo */}
        <div className="flex items-center justify-center gap-2.5 mb-8">
          <BrandMark className="h-10 w-10" />
          <span className="text-2xl font-bold text-white" style={{ letterSpacing: "-0.02em" }}>
            SmartSeller
          </span>
        </div>

        {/* Card */}
        <div
          className="rounded-2xl p-7 space-y-5"
          style={{ backgroundColor: "rgba(255,255,255,0.04)", border: "1px solid rgba(255,255,255,0.08)" }}
        >
          <div className="text-center">
            <h1 className="text-xl font-bold text-white">Welcome back</h1>
            <p className="text-sm mt-1" style={{ color: "rgba(255,255,255,0.55)" }}>Sign in — SmartSeller&apos;s been minding the shop.</p>
          </div>

          {error && (
            <div
              className="rounded-xl px-4 py-3 text-sm text-red-300"
              style={{ backgroundColor: "rgba(248,113,113,0.1)", border: "1px solid rgba(248,113,113,0.2)" }}
            >
              {error}
            </div>
          )}

          <form onSubmit={submit} className="space-y-4">
            <div>
              <label className="block text-xs font-semibold uppercase tracking-wider mb-1.5" style={{ color: "rgba(255,255,255,0.55)" }}>
                Email
              </label>
              <input
                type="email"
                className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none transition-all"
                style={{ backgroundColor: "rgba(255,255,255,0.05)", color: "#fff", border: "1px solid rgba(255,255,255,0.08)" }}
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                autoComplete="email"
                required
              />
            </div>
            <div>
              <label className="block text-xs font-semibold uppercase tracking-wider mb-1.5" style={{ color: "rgba(255,255,255,0.55)" }}>
                Password
              </label>
              <input
                type="password"
                className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none transition-all"
                style={{ backgroundColor: "rgba(255,255,255,0.05)", color: "#fff", border: "1px solid rgba(255,255,255,0.08)" }}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                autoComplete="current-password"
                required
              />
            </div>
            <button
              type="submit"
              disabled={busy}
              className="w-full rounded-xl py-3 text-sm font-semibold text-white transition-all disabled:opacity-50 hover:opacity-90"
              style={{ backgroundColor: "var(--brand)" }}
            >
              {busy ? "Signing in…" : "Sign in →"}
            </button>
          </form>
        </div>

        <p className="mt-4 text-center text-xs" style={{ color: "rgba(255,255,255,0.55)" }}>
          New here?{" "}
          <a href="/signup" className="-my-3 inline-block py-3 font-semibold" style={{ color: "var(--brand)" }}>
            Create a free account →
          </a>
          <br />
          Need help?{" "}
          <a href={`mailto:${SUPPORT_EMAIL}`} className="-my-3 inline-block py-3" style={{ color: "var(--brand)" }}>{SUPPORT_EMAIL}</a>
        </p>
      </div>
    </div>
  );
}
