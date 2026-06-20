"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { supabase } from "@/lib/supabase";
import { PRODUCTS, parseProductSkus, type ProductSku } from "@/lib/products";

export default function Signup() {
  const router = useRouter();
  const [businessName, setBusinessName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [selected, setSelected] = useState<Set<ProductSku>>(new Set());
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState(false);

  // Preselect products from the marketing-site deep link (?products=website,whatsapp).
  useEffect(() => {
    const raw = new URLSearchParams(window.location.search).get("products");
    const skus = parseProductSkus(raw).filter(
      (sku) => PRODUCTS.find((p) => p.sku === sku)?.status === "live",
    );
    if (skus.length) setSelected(new Set(skus));
  }, []);

  const toggle = (sku: ProductSku) =>
    setSelected((prev) => {
      const next = new Set(prev);
      next.has(sku) ? next.delete(sku) : next.add(sku);
      return next;
    });

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (password.length < 8) {
      setError("Password must be at least 8 characters.");
      return;
    }
    if (password !== confirmPassword) {
      setError("Passwords do not match.");
      return;
    }
    setBusy(true);
    setError(null);
    // Stash the business name in user metadata; the dashboard seeds the workspace
    // name from it on first sign-in (shown on the dashboard + the website).
    const { error } = await supabase.auth.signUp({
      email,
      password,
      options: {
        data: {
          business_name: businessName.trim(),
          // The CRM seeds these as free "test" products on first sign-in.
          selected_products: Array.from(selected),
        },
      },
    });
    setBusy(false);
    if (error) {
      setError(error.message);
      return;
    }
    // Supabase sends a confirmation email. Show the "check your inbox" state.
    setDone(true);
  };

  return (
    <div
      className="min-h-screen flex items-center justify-center p-6"
      style={{ backgroundColor: "var(--bg-sidebar)" }}
    >
      {/* Background blobs */}
      <div className="absolute top-1/3 -left-48 w-96 h-96 rounded-full blur-3xl pointer-events-none" style={{ backgroundColor: "rgba(249,115,22,0.08)" }} />
      <div className="absolute bottom-1/4 -right-48 w-96 h-96 rounded-full blur-3xl pointer-events-none" style={{ backgroundColor: "rgba(59,130,246,0.06)" }} />

      <div className="relative w-full max-w-md">
        {/* Logo */}
        <div className="flex items-center justify-center gap-2.5 mb-8">
          <div className="w-9 h-9 rounded-xl flex items-center justify-center" style={{ backgroundColor: "var(--brand)" }}>
            <svg className="w-5 h-5 text-white" fill="currentColor" viewBox="0 0 24 24">
              <path d="M17.472 14.382c-.297-.149-1.758-.867-2.03-.967-.273-.099-.471-.148-.67.15-.197.297-.767.966-.94 1.164-.173.199-.347.223-.644.075-.297-.15-1.255-.463-2.39-1.475-.883-.788-1.48-1.761-1.653-2.059-.173-.297-.018-.458.13-.606.134-.133.298-.347.446-.52.149-.174.198-.298.298-.497.099-.198.05-.371-.025-.52-.075-.149-.669-1.612-.916-2.207-.242-.579-.487-.5-.669-.51-.173-.008-.371-.01-.57-.01-.198 0-.52.074-.792.372-.272.297-1.04 1.016-1.04 2.479 0 1.462 1.065 2.875 1.213 3.074.149.198 2.096 3.2 5.077 4.487.709.306 1.262.489 1.694.625.712.227 1.36.195 1.871.118.571-.085 1.758-.719 2.006-1.413.248-.694.248-1.289.173-1.413-.074-.124-.272-.198-.57-.347m-5.421 7.403h-.004a9.87 9.87 0 01-5.031-1.378l-.361-.214-3.741.982.998-3.648-.235-.374a9.86 9.86 0 01-1.51-5.26c.001-5.45 4.436-9.884 9.888-9.884 2.64 0 5.122 1.03 6.988 2.898a9.825 9.825 0 012.893 6.994c-.003 5.45-4.437 9.884-9.885 9.884m8.413-18.297A11.815 11.815 0 0012.05 0C5.495 0 .16 5.335.157 11.892c0 2.096.547 4.142 1.588 5.945L.057 24l6.305-1.654a11.882 11.882 0 005.683 1.448h.005c6.554 0 11.89-5.335 11.893-11.893a11.821 11.821 0 00-3.48-8.413z" />
            </svg>
          </div>
          <span className="text-2xl font-bold text-white">
            Smart<span style={{ color: "var(--brand)" }}>Seller</span>
          </span>
        </div>

        {/* Card */}
        <div
          className="rounded-2xl p-7 space-y-5"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
          {done ? (
            /* Confirmation state */
            <div className="text-center space-y-3 py-2">
              <div
                className="w-12 h-12 rounded-full flex items-center justify-center mx-auto text-2xl"
                style={{ backgroundColor: "rgba(16,185,129,0.12)" }}
              >
                ✉️
              </div>
              <h1 className="text-xl font-bold text-white">Check your inbox</h1>
              <p className="text-sm" style={{ color: "var(--text-muted)" }}>
                We sent a confirmation link to <span className="text-white font-medium">{email}</span>.
                Click it to activate your account, then come back to sign in.
              </p>
              <Link
                href="/login"
                className="inline-block mt-2 rounded-xl px-5 py-2.5 text-sm font-semibold text-white transition-all hover:opacity-90"
                style={{ backgroundColor: "var(--brand)" }}
              >
                Go to sign in
              </Link>
            </div>
          ) : (
            /* Sign-up form */
            <>
              <div className="text-center">
                <h1 className="text-xl font-bold text-white">Try SmartSeller free</h1>
                <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>
                  Pick the products you want, create your account — no card needed.
                </p>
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
                  <label className="block text-xs font-semibold uppercase tracking-wider mb-2" style={{ color: "var(--text-muted)" }}>
                    Products to try — free
                  </label>
                  <div className="space-y-2">
                    {PRODUCTS.map((p) => {
                      const soon = p.status === "coming_soon";
                      const on = selected.has(p.sku);
                      return (
                        <button
                          type="button"
                          key={p.sku}
                          onClick={() => !soon && toggle(p.sku)}
                          disabled={soon}
                          className="w-full flex items-center gap-3 rounded-xl px-3 py-2.5 text-left transition-all disabled:opacity-50"
                          style={{
                            backgroundColor: on ? "var(--brand-soft)" : "var(--bg-app)",
                            border: `1px solid ${on ? "var(--brand)" : "var(--border)"}`,
                          }}
                        >
                          <span className="text-lg" aria-hidden>{p.icon}</span>
                          <span className="flex-1 min-w-0">
                            <span className="block text-sm font-semibold text-white truncate">{p.name}</span>
                            <span className="block text-xs truncate" style={{ color: "var(--text-muted)" }}>
                              {soon ? "Coming soon" : p.tagline}
                            </span>
                          </span>
                          {!soon && (
                            <span
                              className="w-5 h-5 rounded-md flex items-center justify-center shrink-0"
                              style={{ border: `1px solid ${on ? "var(--brand)" : "var(--border)"}`, backgroundColor: on ? "var(--brand)" : "transparent" }}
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
                  <p className="mt-1.5 text-xs" style={{ color: "var(--text-muted)" }}>
                    Free to try. Pay only when you go live.
                  </p>
                </div>
                <div>
                  <label className="block text-xs font-semibold uppercase tracking-wider mb-1.5" style={{ color: "var(--text-muted)" }}>
                    Business name
                  </label>
                  <input
                    type="text"
                    className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none transition-all"
                    style={{ backgroundColor: "var(--bg-app)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
                    value={businessName}
                    onChange={(e) => setBusinessName(e.target.value)}
                    placeholder="e.g. Glow Family Salon"
                    autoComplete="organization"
                    required
                  />
                </div>
                <div>
                  <label className="block text-xs font-semibold uppercase tracking-wider mb-1.5" style={{ color: "var(--text-muted)" }}>
                    Email
                  </label>
                  <input
                    type="email"
                    className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none transition-all"
                    style={{ backgroundColor: "var(--bg-app)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
                    value={email}
                    onChange={(e) => setEmail(e.target.value)}
                    autoComplete="email"
                    required
                  />
                </div>
                <div>
                  <label className="block text-xs font-semibold uppercase tracking-wider mb-1.5" style={{ color: "var(--text-muted)" }}>
                    Password
                  </label>
                  <input
                    type="password"
                    className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none transition-all"
                    style={{ backgroundColor: "var(--bg-app)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                    autoComplete="new-password"
                    placeholder="At least 8 characters"
                    required
                  />
                </div>
                <div>
                  <label className="block text-xs font-semibold uppercase tracking-wider mb-1.5" style={{ color: "var(--text-muted)" }}>
                    Confirm password
                  </label>
                  <input
                    type="password"
                    className="w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none transition-all"
                    style={{ backgroundColor: "var(--bg-app)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
                    value={confirmPassword}
                    onChange={(e) => setConfirmPassword(e.target.value)}
                    autoComplete="new-password"
                    placeholder="Re-enter your password"
                    required
                  />
                </div>
                <button
                  type="submit"
                  disabled={busy}
                  className="w-full rounded-xl py-3 text-sm font-semibold text-white transition-all disabled:opacity-50 hover:opacity-90"
                  style={{ backgroundColor: "var(--brand)" }}
                >
                  {busy ? "Creating account…" : "Try free →"}
                </button>
              </form>
            </>
          )}
        </div>

        {!done && (
          <p className="mt-4 text-center text-xs" style={{ color: "var(--text-muted)" }}>
            Already have an account?{" "}
            <Link href="/login" style={{ color: "var(--brand)" }}>Login</Link>
          </p>
        )}
      </div>
    </div>
  );
}
