"use client";

import { useEffect, useLayoutEffect, useState } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { supabase } from "@/lib/supabase";
import { removeAllDevices } from "@/components/pwa/pushClient";
import { MIN_PASSWORD_LENGTH } from "@/lib/config";
import { authHref, PET_VERTICAL, readResetVertical, rememberResetVertical, type Vertical } from "@/lib/vertical";
import AuthShell, {
  AuthCard,
  AuthNotice,
  authFgStyle,
  authInputClass,
  authInputStyle,
  authLabelClass,
  authLinkClass,
  authMutedStyle,
  authPrimaryButtonClass,
  brandFillStyle,
  brandStyle,
} from "@/components/AuthShell";

// How long after clicking the email link the recovery session may set a password.
const RECOVERY_WINDOW_SECONDS = 60 * 60;

type LinkState = "checking" | "ready" | "invalid";

type AmrEntry = { method?: string; timestamp?: number };
type Claims = { amr?: AmrEntry[] };

// The URL as the page was opened, captured before supabase-js clears the link's
// hash (it does so after its async token check). Only the URL is kept — the
// recovery decision itself is re-made on every mount.
const LANDING_URL = typeof window !== "undefined" ? window.location.href : "";

function jwtClaims(token: string): Claims | null {
  try {
    const part = token.split(".")[1].replace(/-/g, "+").replace(/_/g, "/");
    return JSON.parse(atob(part.padEnd(part.length + ((4 - (part.length % 4)) % 4), "=")));
  } catch {
    return null;
  }
}

function urlParams(href: string): { hash: URLSearchParams; query: URLSearchParams } {
  const url = new URL(href);
  return { hash: new URLSearchParams(url.hash.replace(/^#/, "")), query: url.searchParams };
}

// The ONLY gate to the form. All three must hold:
//   (a) the landing URL carried type=recovery (the emailed link),
//   (b) the session's newest amr method is "otp" or "recovery" — GoTrue's implicit
//       flow mints the recovery session with amr "otp" (only PKCE says "recovery"),
//   (c) that amr entry is at most RECOVERY_WINDOW_SECONDS old.
// CRM sessions are password logins, so "otp" can only come from an emailed link; a
// signed-in user pasting their own tokens into #…&type=recovery still carries
// "password" and is rejected.
//
// Cases (web has no test runner):
//   newest amr "password", fresh, type=recovery      → false
//   newest amr "otp", fresh (< 60 min), type=recovery → true
//   newest amr "recovery", fresh, type=recovery      → true
//   newest amr "otp", 61 min old, type=recovery      → false
//   newest amr "otp", fresh, no type=recovery in URL → false
//   no amr / undecodable token                       → false
function isRecoverySession(claims: Claims | null, nowSec: number, landingHasRecoveryType: boolean): boolean {
  if (!landingHasRecoveryType) return false;
  const newest = (claims?.amr ?? []).reduce<AmrEntry | null>(
    (best, e) => (best && (best.timestamp ?? 0) >= (e.timestamp ?? 0) ? best : e),
    null,
  );
  if (!newest || (newest.method !== "otp" && newest.method !== "recovery")) return false;
  const age = nowSec - (newest.timestamp ?? 0);
  return age >= 0 && age <= RECOVERY_WINDOW_SECONDS;
}

async function checkRecoverySession(): Promise<LinkState> {
  const landing = urlParams(LANDING_URL.includes("/reset-password") ? LANDING_URL : window.location.href);
  const current = urlParams(window.location.href);
  if ([landing, current].some(({ hash, query }) => hash.get("error_description") || query.get("error_description"))) {
    window.history.replaceState(window.history.state, "", window.location.pathname);
    return "invalid";
  }
  const landingHasRecoveryType =
    landing.hash.get("type") === "recovery" || landing.query.get("type") === "recovery";

  // getSession() waits for supabase-js to finish exchanging the link's tokens.
  const { data } = await supabase.auth.getSession();
  const token = data.session?.access_token;
  if (!token) return "invalid";

  return isRecoverySession(jwtClaims(token), Math.floor(Date.now() / 1000), landingHasRecoveryType)
    ? "ready"
    : "invalid";
}

export default function ResetPassword() {
  const router = useRouter();
  const [state, setState] = useState<LinkState>("checking");
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [devicesNote, setDevicesNote] = useState(false);
  // The emailed link carries no query; forgot-password left a short-lived look hint.
  const [vertical, setVertical] = useState<Vertical | null>(null);
  // Read before the first paint so neither look flashes into the other.
  const [hintRead, setHintRead] = useState(false);
  const pets = vertical === PET_VERTICAL;

  useLayoutEffect(() => {
    setVertical(readResetVertical());
    setHintRead(true);
  }, []);

  useEffect(() => {
    let active = true;
    checkRecoverySession()
      .catch(() => "invalid" as const)
      .then((s) => {
        if (active) setState(s);
      });
    return () => {
      active = false;
    };
  }, []);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (password.length < MIN_PASSWORD_LENGTH) {
      setError(`Password must be at least ${MIN_PASSWORD_LENGTH} characters.`);
      return;
    }
    if (password !== confirm) {
      setError("The two passwords don't match.");
      return;
    }
    setBusy(true);
    const { error: updateError } = await supabase.auth.updateUser({ password });
    if (updateError) {
      setBusy(false);
      setError(updateError.message);
      return;
    }
    // Sign out everywhere so any session that may have been compromised ends too. First,
    // while the session still exists, every phone stops getting this account's pings.
    const devicesRemoved = await removeAllDevices();
    const { error: signOutError } = await supabase.auth.signOut();
    if (signOutError) {
      setBusy(false);
      setError(`Your password was changed, but we couldn't sign you out everywhere (${signOutError.message}). Please try signing out from the menu.`);
      return;
    }
    rememberResetVertical(null);
    if (!devicesRemoved) {
      // Stay here so the owner reads the note; the login link below continues.
      setBusy(false);
      setDevicesNote(true);
      return;
    }
    router.replace(authHref("/login?reset=1", vertical));
  };

  if (!hintRead) return <div className="min-h-screen" />;

  return (
    <AuthShell
      vertical={vertical}
      footer={
        <Link href={authHref("/login", vertical)} className={authLinkClass} style={brandStyle}>
          {pets ? "Back to log in →" : "Back to sign in →"}
        </Link>
      }
    >
      <AuthCard>
        {state === "checking" && (
          <p className="text-center text-sm" style={authMutedStyle} role="status">
            Checking your reset link…
          </p>
        )}

        {state === "invalid" && (
          <div className="space-y-4 text-center">
            <h1 className="text-xl font-bold" style={authFgStyle}>Link expired or invalid</h1>
            <p className="text-sm" style={authMutedStyle}>
              Password reset links work once and expire after about an hour. Request a new one and open it from
              the latest email.
            </p>
            <Link href={authHref("/forgot-password", vertical)} className={`block text-center ${authPrimaryButtonClass}`} style={brandFillStyle}>
              Request a new link
            </Link>
          </div>
        )}

        {state === "ready" && devicesNote && (
          <div className="space-y-4 text-center">
            <h1 className="text-xl font-bold" style={authFgStyle}>Password changed</h1>
            <AuthNotice variant="error">
              We couldn&apos;t switch off notifications on your other phones. Remove them in Settings → Notifications.
            </AuthNotice>
            <Link href={authHref("/login?reset=1", vertical)} className={`block text-center ${authPrimaryButtonClass}`} style={brandFillStyle}>
              {pets ? "Log in" : "Sign in"}
            </Link>
          </div>
        )}

        {state === "ready" && !devicesNote && (
          <>
            <div className="text-center">
              <h1 className="text-xl font-bold" style={authFgStyle}>Set a new password</h1>
              <p className="text-sm mt-1" style={authMutedStyle}>
                Choose a password with at least {MIN_PASSWORD_LENGTH} characters.
              </p>
            </div>

            {error && <AuthNotice variant="error">{error}</AuthNotice>}

            <form onSubmit={submit} className="space-y-4">
              <div>
                <label htmlFor="new-password" className={`${authLabelClass} mb-1.5`} style={authMutedStyle}>
                  New password
                </label>
                <input
                  id="new-password"
                  type="password"
                  className={authInputClass}
                  style={authInputStyle}
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  autoComplete="new-password"
                  minLength={MIN_PASSWORD_LENGTH}
                  autoFocus
                  required
                />
              </div>
              <div>
                <label htmlFor="confirm-password" className={`${authLabelClass} mb-1.5`} style={authMutedStyle}>
                  Confirm password
                </label>
                <input
                  id="confirm-password"
                  type="password"
                  className={authInputClass}
                  style={authInputStyle}
                  value={confirm}
                  onChange={(e) => setConfirm(e.target.value)}
                  autoComplete="new-password"
                  minLength={MIN_PASSWORD_LENGTH}
                  required
                />
              </div>
              <button type="submit" disabled={busy} className={authPrimaryButtonClass} style={brandFillStyle}>
                {busy ? "Saving…" : "Save new password"}
              </button>
            </form>
          </>
        )}
      </AuthCard>
    </AuthShell>
  );
}
