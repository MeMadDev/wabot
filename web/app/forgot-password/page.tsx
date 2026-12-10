"use client";

import { use, useState } from "react";
import Link from "next/link";
import { supabase } from "@/lib/supabase";
import { SUPPORT_EMAIL } from "@/lib/config";
import { authHref, PET_VERTICAL, rememberResetVertical, VERTICAL_QUERY, verticalFromQuery } from "@/lib/vertical";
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

export default function ForgotPassword({ searchParams }: { searchParams: SearchParams }) {
  // ?vertical=pet_shop: the pets look here, and remembered for the reset page the email opens.
  const vertical = verticalFromQuery(use(searchParams)[VERTICAL_QUERY]);
  const pets = vertical === PET_VERTICAL;
  const [email, setEmail] = useState("");
  const [busy, setBusy] = useState(false);
  const [sent, setSent] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    const networkError = "Couldn't reach the server. Check your connection and try again.";
    rememberResetVertical(vertical);
    try {
      const { error } = await supabase.auth.resetPasswordForEmail(email.trim(), {
        redirectTo: `${window.location.origin}/reset-password`,
      });
      // Every API answer — including a 429, which only an existing account can
      // trigger — gets the identical neutral confirmation so this form never reveals
      // whether an account exists. Only network failures / outages are surfaced.
      const status = error?.status ?? 0;
      if (error && (status === 0 || status >= 500)) setError(networkError);
      else setSent(true);
    } catch {
      setError(networkError);
    } finally {
      setBusy(false);
    }
  };

  return (
    <AuthShell
      vertical={vertical}
      footer={<AuthFooterLines pets={pets} lines={[
        <>
          Remembered it?{" "}
          <Link href={authHref("/login", vertical)} className={authLinkClass} style={brandStyle}>
            {pets ? "Back to log in →" : "Back to sign in →"}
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
          <h1 className="text-xl font-bold" style={authFgStyle}>Reset your password</h1>
          <p className="text-sm mt-1" style={authMutedStyle}>
            Enter your login email and we&apos;ll send you a link to set a new password.
          </p>
        </div>

        {sent ? (
          <AuthNotice variant="success">
            If an account exists for <strong style={authFgStyle}>{email.trim()}</strong>, we&apos;ve sent a link to
            reset the password. It expires in about an hour — check your spam folder if you don&apos;t see it.
            {" "}If you asked recently, you may need to wait a minute before requesting another.
          </AuthNotice>
        ) : (
          <>
            {error && <AuthNotice variant="error">{error}</AuthNotice>}

            <form onSubmit={submit} className="space-y-4">
              <div>
                <label htmlFor="forgot-email" className={`${authLabelClass} mb-1.5`} style={authMutedStyle}>
                  Email
                </label>
                <input
                  id="forgot-email"
                  type="email"
                  className={authInputClass}
                  style={authInputStyle}
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  autoComplete="email"
                  autoFocus
                  required
                />
              </div>
              <button type="submit" disabled={busy} className={authPrimaryButtonClass} style={brandFillStyle}>
                {busy ? "Sending…" : "Send reset link"}
              </button>
            </form>
          </>
        )}
      </AuthCard>
    </AuthShell>
  );
}
