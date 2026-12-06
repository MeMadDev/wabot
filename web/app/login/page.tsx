"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { supabase } from "@/lib/supabase";
import { SUPPORT_EMAIL } from "@/lib/config";
import AuthShell, {
  AuthCard,
  AuthNotice,
  authInputClass,
  authInputStyle,
  authLabelClass,
  authLinkClass,
  authMutedStyle,
  authPrimaryButtonClass,
  brandFillStyle,
  brandStyle,
} from "@/components/AuthShell";

export default function Login() {
  const router = useRouter();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  // /reset-password lands here with ?reset=1 after a successful password change.
  const [resetDone, setResetDone] = useState(false);

  useEffect(() => {
    setResetDone(new URLSearchParams(window.location.search).get("reset") === "1");
  }, []);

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
    <AuthShell
      footer={
        <>
          New here?{" "}
          <Link href="/signup" className={authLinkClass} style={brandStyle}>
            Create a free account →
          </Link>
          <br />
          Need help?{" "}
          <a href={`mailto:${SUPPORT_EMAIL}`} className="-my-3 inline-block py-3" style={brandStyle}>{SUPPORT_EMAIL}</a>
        </>
      }
    >
      <AuthCard>
        <div className="text-center">
          <h1 className="text-xl font-bold text-white">Welcome back</h1>
          <p className="text-sm mt-1" style={authMutedStyle}>Sign in — SmartSeller&apos;s been minding the shop.</p>
        </div>

        {resetDone && !error && (
          <AuthNotice variant="success">Password updated. Sign in with your new password.</AuthNotice>
        )}

        {error && <AuthNotice variant="error">{error}</AuthNotice>}

        <form onSubmit={submit} className="space-y-4">
          <div>
            <label htmlFor="login-email" className={`${authLabelClass} mb-1.5`} style={authMutedStyle}>
              Email
            </label>
            <input
              id="login-email"
              type="email"
              className={authInputClass}
              style={authInputStyle}
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              autoComplete="email"
              required
            />
          </div>
          <div>
            <div className="mb-1.5 flex items-center justify-between">
              <label htmlFor="login-password" className={authLabelClass} style={authMutedStyle}>
                Password
              </label>
              <Link href="/forgot-password" className="-my-3 inline-block py-3 pl-3 text-xs font-semibold" style={brandStyle}>
                Forgot password?
              </Link>
            </div>
            <input
              id="login-password"
              type="password"
              className={authInputClass}
              style={authInputStyle}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              autoComplete="current-password"
              required
            />
          </div>
          <button type="submit" disabled={busy} className={authPrimaryButtonClass} style={brandFillStyle}>
            {busy ? "Signing in…" : "Sign in →"}
          </button>
        </form>
      </AuthCard>
    </AuthShell>
  );
}
