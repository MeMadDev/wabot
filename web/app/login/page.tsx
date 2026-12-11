"use client";

import { use, useState } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { supabase } from "@/lib/supabase";
import { safeAppPath } from "@/lib/appPath";
import { NEXT_PARAM } from "@/components/AuthGuard";
import { SUPPORT_EMAIL } from "@/lib/config";
import { activateSignupVertical } from "@/lib/petApi";
import { applyVertical, authHref, PET_VERTICAL, VERTICAL_QUERY, verticalFromQuery } from "@/lib/vertical";
import AuthShell, {
  AuthCard,
  AuthFooterLines,
  AuthNotice,
  authFgStyle,
  authInputClass,
  authInputStyle,
  authLabelClass,
  authLinkClass,
  authTapClass,
  authMutedStyle,
  authPrimaryButtonClass,
  brandFillStyle,
  brandStyle,
} from "@/components/AuthShell";

type SearchParams = Promise<Record<string, string | string[] | undefined>>;

/** How long login waits to turn on a pets signup's look before going in anyway
 *  (VerticalBootstrap finishes the job on a slow API). */
const LOGIN_ACTIVATE_MS = 4000;

export default function Login({ searchParams }: { searchParams: SearchParams }) {
  const router = useRouter();
  // ?vertical=pet_shop (pets landing): the SmartSeller Pets look only — nothing is written.
  const sp = use(searchParams);
  const vertical = verticalFromQuery(sp[VERTICAL_QUERY]);
  const pets = vertical === PET_VERTICAL;
  // /reset-password lands here with ?reset=1 after a successful password change.
  const resetDone = sp.reset === "1";
  // AuthGuard's ?next= (e.g. a push tap while signed out): back there after sign-in.
  const nextRaw = sp[NEXT_PARAM];
  const nextPath = safeAppPath(typeof nextRaw === "string" ? nextRaw : undefined);
  const next = !nextPath || /^\/login(?:[/?#]|$)/.test(nextPath) ? "/" : nextPath;
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    const { data, error } = await supabase.auth.signInWithPassword({ email, password });
    if (error) { setBusy(false); setError(error.message); return; }
    // A pets signup's first login: turn the look on before the CRM paints (capped; the
    // button stays "Logging in…"). Standard users return at once. `needs_admin` (the
    // workspace has Products data) is not settled, so VerticalBootstrap re-asks on the CRM's
    // first load and shows the server's message there as a dismissible banner.
    const { outcome, vertical: activated } = await activateSignupVertical(data.user, LOGIN_ACTIVATE_MS);
    if (outcome === "activated" && activated) applyVertical(activated);
    router.replace(next);
  };

  return (
    <AuthShell
      vertical={vertical}
      footer={<AuthFooterLines pets={pets} lines={[
        <>
          New here?{" "}
          <Link href={authHref("/signup", vertical)} className={authLinkClass} style={brandStyle}>
            Create a free account →
          </Link>
        </>,
        <>
          Need help?{" "}
          <a href={`mailto:${SUPPORT_EMAIL}`} className={authTapClass} style={brandStyle}>{SUPPORT_EMAIL}</a>
        </>,
      ]} />}
    >
      <AuthCard>
        <div className="text-center">
          <h1 className={`${pets ? "text-2xl" : "text-xl"} font-bold`} style={authFgStyle}>Welcome back</h1>
          <p className="text-sm mt-1" style={authMutedStyle}>
            {pets ? "Log in to SmartSeller Pets." : <>Sign in — SmartSeller&apos;s been minding the shop.</>}
          </p>
        </div>

        {resetDone && !error && (
          <AuthNotice variant="success">Password updated. {pets ? "Log in" : "Sign in"} with your new password.</AuthNotice>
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
              <Link href={authHref("/forgot-password", vertical)} className={`${authTapClass} pl-3 text-xs font-semibold`} style={brandStyle}>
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
            {pets ? (busy ? "Logging in…" : "Log in") : busy ? "Signing in…" : "Sign in →"}
          </button>
        </form>
      </AuthCard>
    </AuthShell>
  );
}
