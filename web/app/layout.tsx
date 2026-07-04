import type { Metadata } from "next";
import { headers } from "next/headers";
import { Inter } from "next/font/google";
import "./globals.css";
import Chrome from "@/components/Chrome";
import { isStorefrontHost } from "@/lib/host";

const inter = Inter({ subsets: ["latin"], variable: "--font-inter" });

export const metadata: Metadata = {
  title: "SmartSeller — CRM Dashboard",
  description: "Manage your WhatsApp AI bot, products, orders, and conversations.",
};

// A customer storefront is served from <slug>.smartseller.in. On those hosts we
// render the page WITHOUT the CRM chrome/auth-guard (the middleware has rewritten
// the path to /storefront/<slug>, but usePathname() still reads "/", so the
// layout must decide by HOST, server-side — no flash of the dashboard).
export default async function RootLayout({
  children,
}: Readonly<{ children: React.ReactNode }>) {
  const host = (await headers()).get("host") ?? "";
  const storefront = isStorefrontHost(host);

  return (
    <html lang="en" suppressHydrationWarning className={inter.variable} data-theme="light">
      <head>
        {/* Anti-flash: light is the default (stamped statically above so SSR HTML
            never paints the :root dark values); this script corrects to the saved
            preference before first paint for users who chose dark. */}
        <script
          dangerouslySetInnerHTML={{
            __html: `try{var t=localStorage.getItem('od-theme')||'light';document.documentElement.setAttribute('data-theme',t);}catch(e){}`,
          }}
        />
      </head>
      <body className="min-h-screen antialiased" style={{ backgroundColor: "var(--bg-app)", color: "var(--text-primary)" }}>
        {storefront ? children : <Chrome>{children}</Chrome>}
      </body>
    </html>
  );
}
