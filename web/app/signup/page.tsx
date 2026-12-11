"use client";

import { use, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { supabase } from "@/lib/supabase";
import { PRODUCTS, PRODUCT_MAP, VERTICAL_PLAN_SKUS, parseProductSkus, fetchLiveStatuses, type ProductSku, type ProductStatus } from "@/lib/products";
import { BRAND, MIN_PASSWORD_LENGTH } from "@/lib/config";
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
import { PetStatusRows, StatusPill } from "@/components/pets/StatusPill";
import { PETS_BRAND } from "@/lib/pets";
import { authHref, PET_VERTICAL, VERTICAL_QUERY, verticalFromQuery } from "@/lib/vertical";

// Auth pages render outside the CRM theme provider, so they use the always-dark
// --auth-* tokens (not CRM theme tokens, which default to light and made text invisible).
const SURFACE_BORDER = "var(--auth-border)";
const MUTED = "var(--auth-muted)";

type SearchParams = Promise<Record<string, string | string[] | undefined>>;

/** Pets signup tries the vertical's own plan (WhatsApp); pet_shop is never a SKU here. */
const PETS_PRODUCTS: ProductSku[] = [...(VERTICAL_PLAN_SKUS.pet_shop ?? [])];

export default function Signup({ searchParams }: { searchParams: SearchParams }) {
  const router = useRouter();
  // ?vertical=pet_shop (pets landing, allow-listed): the pets look, WhatsApp fixed, and the
  // hint saved in user_metadata for VerticalBootstrap. It grants nothing by itself.
  const sp = use(searchParams);
  const vertical = verticalFromQuery(sp[VERTICAL_QUERY]);
  const pets = vertical === PET_VERTICAL;
  const productsParam = typeof sp.products === "string" ? sp.products : null;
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
    const skus = parseProductSkus(productsParam).filter((sku) => statusOf(sku) === "live");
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
          selected_products: pets ? PETS_PRODUCTS : Array.from(selected),
          ...(pets ? { vertical } : {}),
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
  const logIn = pets ? "Log in" : "Login";

  const loginLink = (
    <p className="mt-4 text-center text-xs" style={{ color: MUTED }}>
      Already have an account? <Link href={authHref("/login", vertical)} className={`${authLinkClass} px-1`} style={brandStyle}>{logIn}</Link>
    </p>
  );

  const accountForm = (submitLabel: string, placeholder: string) => (
    <>
      {error && (
        <AuthNotice variant="error" className="mt-4">{error}</AuthNotice>
      )}

      <form onSubmit={submit} className="mt-5 space-y-4">
        <Field label="Business name">
          <input type="text" className={authInputClass} style={inputStyle}
            value={businessName} onChange={(e) => setBusinessName(e.target.value)} placeholder={placeholder} autoComplete="organization" required />
        </Field>
        <Field label="Email">
          <input type="email" className={authInputClass} style={inputStyle}
            value={email} onChange={(e) => setEmail(e.target.value)} autoComplete="email" required />
        </Field>
        <Field label="Password">
          <input type="password" className={authInputClass} style={inputStyle}
            value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="new-password" placeholder={`At least ${MIN_PASSWORD_LENGTH} characters`} required />
        </Field>
        <Field label="Confirm password">
          <input type="password" className={authInputClass} style={inputStyle}
            value={confirmPassword} onChange={(e) => setConfirmPassword(e.target.value)} autoComplete="new-password" placeholder="Re-enter your password" required />
        </Field>
        <button type="submit" disabled={busy} className={authPrimaryButtonClass} style={brandFillStyle}>
          {busy ? "Creating account…" : submitLabel}
        </button>
      </form>

      {loginLink}
    </>
  );

  return (
    <AuthShell wide vertical={vertical}>
        {done ? (
          /* Confirmation state */
          <div className="mx-auto max-w-md">
          <AuthCard className="p-8 text-center space-y-3">
            {pets ? (
              <div className="w-12 h-12 rounded-full flex items-center justify-center mx-auto" style={{ backgroundColor: "var(--success-soft)", color: "var(--success)" }}>
                <svg className="h-6 w-6" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2} aria-hidden="true">
                  <rect x="3" y="5" width="18" height="14" rx="2" />
                  <path strokeLinecap="round" strokeLinejoin="round" d="m3 7 9 6 9-6" />
                </svg>
              </div>
            ) : (
              <div className="w-12 h-12 rounded-full flex items-center justify-center mx-auto text-2xl" style={{ backgroundColor: "rgba(16,185,129,0.15)" }}>
                ✉️
              </div>
            )}
            <h1 className="text-xl font-bold" style={authFgStyle}>Check your inbox</h1>
            <p className="text-sm" style={{ color: MUTED }}>
              We sent a confirmation link to <span className="font-medium" style={authFgStyle}>{email}</span>.
              Click it to activate your account, then {pets ? "log in" : "sign in"}.
            </p>
            <Link
              href={authHref("/login", vertical)}
              className="auth-pill inline-block mt-2 rounded-xl px-5 py-2.5 text-sm font-semibold text-white transition-all hover:opacity-90"
              style={{ backgroundColor: "var(--brand)" }}
            >
              {pets ? "Log in" : "Go to sign in"}
            </Link>
          </AuthCard>
          </div>
        ) : pets ? (
          <div className="grid grid-cols-1 gap-10 lg:grid-cols-[1fr_440px] lg:items-center">
            {/* LEFT (wide only) — the status story, as on the pets landing */}
            <div className="hidden lg:block">
              <p className="pet-mono" style={{ color: "var(--brand)" }}>{BRAND} {PETS_BRAND}</p>
              <h2 className="mt-3 text-[32px] font-bold leading-tight" style={{ color: "var(--text-primary)" }}>
                Your pet shop, on WhatsApp.
              </h2>
              <PetStatusRows className="mt-6" />
              <p className="mt-6 text-[15px]" style={{ color: "var(--text-secondary)" }}>
                The pet-shop tools start with a free trial. Ask for it inside the app.
              </p>
            </div>

            {/* RIGHT — the account form (WhatsApp preselected, no product picker) */}
            <div className="mx-auto w-full max-w-[440px]">
              <AuthCard className="p-6 sm:p-7">
                <h1 className="text-2xl font-bold" style={authFgStyle}>Start free</h1>
                <p className="text-sm mt-1" style={{ color: MUTED }}>
                  Try SmartSeller with your own products. Pay only when you go live on WhatsApp.
                </p>
                <p className="mt-4 flex flex-wrap items-center gap-x-2 gap-y-1 rounded-xl px-3 py-2.5 text-sm" style={{ backgroundColor: "var(--success-soft)", color: "var(--text-primary)" }}>
                  <StatusPill status="live" />
                  <span>WhatsApp replies</span>
                </p>
                <p className="mt-2 text-xs lg:hidden" style={{ color: MUTED }}>
                  The pet-shop tools start with a free trial. Ask for it inside the app.
                </p>
                {accountForm("Start free →", "e.g. Happy Paws Pet Shop")}
              </AuthCard>
            </div>
          </div>
        ) : (
          <div className="grid grid-cols-1 gap-6 lg:grid-cols-[1.1fr_1fr] items-start">
            {/* LEFT — product selection */}
            <AuthCard className="p-6 sm:p-7">
              <h1 className="text-xl font-bold" style={authFgStyle}>Pick what you want to try</h1>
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
              <h2 className="text-xl font-bold" style={authFgStyle}>Create your account</h2>
              <p className="text-sm mt-1" style={{ color: MUTED }}>No credit card needed.</p>

              {accountForm("Try free →", "e.g. Glow Family Salon")}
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
