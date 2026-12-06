import { BrandMark } from "@/components/Logo";
import { BRAND } from "@/lib/config";

// Shared frame for the auth pages (login, signup, forgot/reset password). These
// render outside the CRM shell and are always dark, so they use the --auth-*
// tokens from globals.css rather than the theme-switching CRM tokens.

export const authInputClass = "w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none transition-all";
export const authInputStyle = {
  backgroundColor: "var(--auth-input-bg)",
  color: "#fff",
  border: "1px solid var(--auth-border)",
} as const;
export const authLabelClass = "block text-xs font-semibold uppercase tracking-wider";
export const authMutedStyle = { color: "var(--auth-muted)" } as const;
export const authPrimaryButtonClass =
  "w-full rounded-xl py-3 text-sm font-semibold text-white transition-all disabled:opacity-50 hover:opacity-90";
export const authLinkClass = "-my-3 inline-block py-3 font-semibold";
export const brandStyle = { color: "var(--brand)" } as const;
export const brandFillStyle = { backgroundColor: "var(--brand)" } as const;

export default function AuthShell({
  children,
  footer,
  wide = false,
}: {
  children: React.ReactNode;
  footer?: React.ReactNode;
  /** Signup's two-column layout; every other auth page is a single narrow card. */
  wide?: boolean;
}) {
  return (
    <div
      className={`relative min-h-screen overflow-hidden flex items-center justify-center ${wide ? "p-4 sm:p-6" : "p-6"}`}
      style={{ backgroundColor: "var(--bg-sidebar)" }}
    >
      <div className="absolute top-1/3 -left-48 w-96 h-96 rounded-full blur-3xl pointer-events-none" style={{ backgroundColor: "var(--auth-glow-brand)" }} />
      <div className="absolute bottom-1/4 -right-48 w-96 h-96 rounded-full blur-3xl pointer-events-none" style={{ backgroundColor: "var(--auth-glow-blue)" }} />

      <div className={`relative w-full ${wide ? "max-w-5xl py-8" : "max-w-sm"}`}>
        <div className="flex items-center justify-center gap-2.5 mb-8">
          <BrandMark className="h-10 w-10" />
          <span className="text-2xl font-bold text-white" style={{ letterSpacing: "-0.02em" }}>
            {BRAND}
          </span>
        </div>

        {children}

        {footer && (
          <p className="mt-4 text-center text-xs" style={authMutedStyle}>
            {footer}
          </p>
        )}
      </div>
    </div>
  );
}

/** The translucent auth card. Pass padding/spacing via className. */
export function AuthCard({ children, className = "p-7 space-y-5" }: { children: React.ReactNode; className?: string }) {
  return (
    <div
      className={`rounded-2xl ${className}`}
      style={{ backgroundColor: "var(--auth-surface)", border: "1px solid var(--auth-border)" }}
    >
      {children}
    </div>
  );
}

/** Inline error / success message on the dark auth pages. */
export function AuthNotice({
  variant,
  children,
  className = "",
}: {
  variant: "error" | "success";
  children: React.ReactNode;
  className?: string;
}) {
  const error = variant === "error";
  return (
    <div
      role={error ? "alert" : "status"}
      className={`rounded-xl px-4 py-3 text-sm ${error ? "text-red-300" : "text-emerald-300"} ${className}`}
      style={{
        backgroundColor: error ? "var(--auth-danger-soft)" : "var(--auth-success-soft)",
        border: `1px solid ${error ? "var(--auth-danger-border)" : "var(--auth-success-border)"}`,
      }}
    >
      {children}
    </div>
  );
}
