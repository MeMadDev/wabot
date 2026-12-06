"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { supabase } from "@/lib/supabase";
import { PRODUCTS, PRODUCT_MAP, parseProductSkus, fetchLiveStatuses, type ProductSku, type ProductStatus } from "@/lib/products";
import { MIN_PASSWORD_LENGTH } from "@/lib/config";
import AuthShell, { AuthCard, AuthNotice, authInputStyle, authLabelClass, authMutedStyle } from "@/components/AuthShell";

// Auth pages render outside the CRM theme provider, so they use the always-dark
// --auth-* tokens (not CRM theme tokens, which default to light and made text invisible).
const SURFACE_BORDER = "var(--auth-border)";
const MUTED = "var(--auth-muted)";

export default function Signup() {
  const router = useRouter();
  const [businessName, setBusinessName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [selected, setSelected] = useState<Set<ProductSku>>(new Set());
  // Live status from the admin price book (seeded with code defaults so the list
  // renders instantly, then corrected). Keeps signup consistent with Pricing/CRM.
  const [statuses, setStatuses] = useState<Record<string, ProductStatus>>({});
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState(false);

  const statusOf = (sku: ProductSku): ProductStatus => statuses[sku] ?? PRODUCT_MAP[sku].status;

  useEffect(() => {
    let alive = true;
    fetchLiveStatuses().then((s) => {
      if (alive) setStatuses(s);
    });
    return () => {
      alive = false;
    };
  }, []);

  // Preselect only genuinely-live products from the deep link; re-run once the
  // live statuses arrive so a product that's since gone coming-soon is dropped.
  useEffect(() => {
    const raw = new URLSearchParams(window.location.search).get("products");
    const skus = parseProductSkus(raw).filter((sku) => statusOf(sku) === "live");
    setSelected(new Set(skus));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [statuses]);

  const toggle = (sku: ProductSku) =>
    setSelected((prev) => {
      const next = new Set(prev);
      next.has(sku) ? next.delete(sku) : next.add(sku);
      return next;
    });

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (password.length < MIN_PASSWORD_LENGTH) {
      setError(`Password must be at least ${MIN_PASSWORD_LENGTH} characters.`);
      return;
    }
    if (password !== confirmPassword) {
      setError("Passwords do not match.");
      return;
    }
    setBusy(true);
    setError(null);
    const { error } = await supabase.auth.signUp({
      email,
      password,
      options: {
        data: {
          business_name: businessName.trim(),
          selected_products: Array.from(selected),
        },
      },
    });
    setBusy(false);
    if (error) {
      setError(error.message);
      return;
    }
    setDone(true);
  };

  const inputStyle = authInputStyle;

  return (
    <AuthShell wide>
        {done ? (
          /* Confirmation state */
          <div className="mx-auto max-w-md">
          <AuthCard className="p-8 text-center space-y-3">
            <div className="w-12 h-12 rounded-full flex items-center justify-center mx-auto text-2xl" style={{ backgroundColor: "rgba(16,185,129,0.15)" }}>
              ✉️
            </div>
            <h1 className="text-xl font-bold text-white">Check your inbox</h1>
            <p className="text-sm" style={{ color: MUTED }}>
              We sent a confirmation link to <span className="text-white font-medium">{email}</span>.
              Click it to activate your account, then sign in.
            </p>
            <Link
              href="/login"
              className="inline-block mt-2 rounded-xl px-5 py-2.5 text-sm font-semibold text-white transition-all hover:opacity-90"
              style={{ backgroundColor: "var(--brand)" }}
            >
              Go to sign in
            </Link>
          </AuthCard>
          </div>
        ) : (
          <div className="grid gap-6 lg:grid-cols-[1.1fr_1fr] items-start">
            {/* LEFT — product selection */}
            <AuthCard className="p-6 sm:p-7">
              <h1 className="text-xl font-bold text-white">Pick what you want to try</h1>
              <p className="text-sm mt-1" style={{ color: MUTED }}>
                Every product is free to try. Pay only when you go live.
              </p>

              <div className="mt-5 space-y-2.5">
                {PRODUCTS.filter((p) => statusOf(p.sku) !== "hidden").map((p) => {
                  const soon = statusOf(p.sku) === "coming_soon";
                  const on = selected.has(p.sku);
                  return (
                    <button
                      type="button"
                      key={p.sku}
                      onClick={() => !soon && toggle(p.sku)}
                      disabled={soon}
                      aria-pressed={on}
                      className="w-full flex items-center gap-3 rounded-xl px-4 py-3 text-left transition-all"
                      style={{
                        backgroundColor: on ? "rgba(84, 72, 217,0.14)" : "rgba(255,255,255,0.03)",
                        border: `1px solid ${on ? "var(--brand)" : SURFACE_BORDER}`,
                        opacity: soon ? 0.45 : 1,
                        cursor: soon ? "not-allowed" : "pointer",
                      }}
                    >
                      <span className="text-2xl shrink-0" aria-hidden>{p.icon}</span>
                      <span className="flex-1 min-w-0">
                        <span className="block text-sm font-semibold text-white">{p.name}</span>
                        <span className="block text-xs truncate" style={{ color: MUTED }}>
                          {soon ? "Coming soon" : p.tagline}
                        </span>
                      </span>
                      {soon ? (
                        <span className="text-xs font-semibold px-2 py-0.5 rounded-full shrink-0" style={{ color: MUTED, backgroundColor: "rgba(255,255,255,0.06)" }}>
                          Soon
                        </span>
                      ) : (
                        <span
                          className="w-5 h-5 rounded-md flex items-center justify-center shrink-0 transition-all"
                          style={{ border: `1px solid ${on ? "var(--brand)" : "rgba(255,255,255,0.25)"}`, backgroundColor: on ? "var(--brand)" : "transparent" }}
                        >
                          {on && (
                            <svg className="w-3 h-3 text-white" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={3}>
                              <path strokeLinecap="round" strokeLinejoin="round" d="M5 13l4 4L19 7" />
                            </svg>
                          )}
                        </span>
                      )}
                    </button>
                  );
                })}
              </div>
              <p className="mt-4 text-xs" style={{ color: MUTED }}>
                You can add or remove products anytime from your dashboard.
              </p>
            </AuthCard>

            {/* RIGHT — account form */}
            <AuthCard className="p-6 sm:p-7">
              <h2 className="text-xl font-bold text-white">Create your account</h2>
              <p className="text-sm mt-1" style={{ color: MUTED }}>No credit card needed.</p>

              {error && (
                <AuthNotice variant="error" className="mt-4">{error}</AuthNotice>
              )}

              <form onSubmit={submit} className="mt-5 space-y-4">
                <Field label="Business name">
                  <input type="text" className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none" style={inputStyle}
                    value={businessName} onChange={(e) => setBusinessName(e.target.value)} placeholder="e.g. Glow Family Salon" autoComplete="organization" required />
                </Field>
                <Field label="Email">
                  <input type="email" className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none" style={inputStyle}
                    value={email} onChange={(e) => setEmail(e.target.value)} autoComplete="email" required />
                </Field>
                <Field label="Password">
                  <input type="password" className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none" style={inputStyle}
                    value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="new-password" placeholder={`At least ${MIN_PASSWORD_LENGTH} characters`} required />
                </Field>
                <Field label="Confirm password">
                  <input type="password" className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none" style={inputStyle}
                    value={confirmPassword} onChange={(e) => setConfirmPassword(e.target.value)} autoComplete="new-password" placeholder="Re-enter your password" required />
                </Field>
                <button type="submit" disabled={busy}
                  className="w-full rounded-xl py-3 text-sm font-semibold text-white transition-all disabled:opacity-50 hover:opacity-90"
                  style={{ backgroundColor: "var(--brand)" }}>
                  {busy ? "Creating account…" : "Try free →"}
                </button>
              </form>

              <p className="mt-4 text-center text-xs" style={{ color: MUTED }}>
                Already have an account? <Link href="/login" className="-my-3 inline-block px-1 py-3 font-semibold" style={{ color: "var(--brand)" }}>Login</Link>
              </p>
            </AuthCard>
          </div>
        )}
    </AuthShell>
  );
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div>
      <label className={`${authLabelClass} mb-1.5`} style={authMutedStyle}>
        {label}
      </label>
      {children}
    </div>
  );
}
