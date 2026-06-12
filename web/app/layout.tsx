import type { Metadata } from "next";
import { headers } from "next/headers";
import "./globals.css";
import Chrome from "@/components/Chrome";

export const metadata: Metadata = {
  title: "SmartSeller — CRM Dashboard",
  description: "Manage your WhatsApp AI bot, products, orders, and conversations.",
};

const RESERVED = new Set(["app", "www", "api", "admin", "mail", "static", "assets"]);

// A customer storefront is served from <slug>.smartseller.in. On those hosts we
// render the page WITHOUT the CRM chrome/auth-guard (the middleware has rewritten
// the path to /storefront/<slug>, but usePathname() still reads "/", so the
// layout must decide by HOST, server-side — no flash of the dashboard).
function isStorefrontHost(host: string): boolean {
  const h = host.split(":")[0].toLowerCase();
  if (!h.endsWith(".smartseller.in")) return false;
  const sub = h.slice(0, h.length - ".smartseller.in".length);
  return !!sub && !sub.includes(".") && !RESERVED.has(sub);
}

export default async function RootLayout({
  children,
}: Readonly<{ children: React.ReactNode }>) {
  const host = (await headers()).get("host") ?? "";
  const storefront = isStorefrontHost(host);

  return (
    <html lang="en" suppressHydrationWarning>
      <head>
        {/* Anti-flash: apply saved theme before first paint */}
        <script
          dangerouslySetInnerHTML={{
            __html: `try{var t=localStorage.getItem('od-theme')||'dark';document.documentElement.setAttribute('data-theme',t);}catch(e){}`,
          }}
        />
      </head>
      <body className="min-h-screen antialiased" style={{ backgroundColor: "var(--bg-app)", color: "var(--text-primary)" }}>
        {storefront ? children : <Chrome>{children}</Chrome>}
      </body>
    </html>
  );
}
