import type { Metadata, Viewport } from "next";
import { headers } from "next/headers";
import { Bricolage_Grotesque, Inter, JetBrains_Mono, Plus_Jakarta_Sans } from "next/font/google";
import "./globals.css";
import Chrome from "@/components/Chrome";
import { isStorefrontHost } from "@/lib/host";
import { BRAND } from "@/lib/config";
import { LIGHT_ONLY_VERTICALS, NO_VERTICAL_PREFIXES, THEME_KEY, VERTICAL_ATTR, VERTICAL_CACHE_KEY, VERTICALS } from "@/lib/vertical";

const inter = Inter({ subsets: ["latin"], variable: "--font-inter" });

// Pet mode faces (PET_MODE_PLAN App. B §1.3). preload:false + referenced only under
// [data-vertical="pet_shop"] in globals.css, so a standard workspace downloads none of them.
const petDisplay = Bricolage_Grotesque({
  subsets: ["latin"],
  axes: ["opsz"],
  variable: "--font-pet-display-face",
  display: "swap",
  preload: false,
});
const petBody = Plus_Jakarta_Sans({
  subsets: ["latin"],
  variable: "--font-pet-body-face",
  display: "swap",
  preload: false,
});
const petMono = JetBrains_Mono({
  subsets: ["latin"],
  weight: ["500", "600"],
  variable: "--font-pet-mono-face",
  display: "swap",
  preload: false,
});

const BASE_METADATA: Metadata = {
  title: { default: "SmartSeller", template: "%s · SmartSeller" },
  description: "Manage your WhatsApp AI bot, products, orders, and conversations.",
};

// The installable app (MOBILE_APP_UI_SPEC §7.1): manifest + iOS Home Screen tags on CRM
// hosts only. A storefront (<slug>.smartseller.in) gets neither.
export async function generateMetadata(): Promise<Metadata> {
  const host = (await headers()).get("host") ?? "";
  if (isStorefrontHost(host)) return BASE_METADATA;
  return {
    ...BASE_METADATA,
    manifest: "/manifest.webmanifest",
    appleWebApp: { capable: true, title: BRAND, statusBarStyle: "black-translucent" },
    // Next 16 emits only the standard `mobile-web-app-capable` for `capable`; older iOS
    // versions (still in the field, 16.4–17) read the apple-prefixed tag.
    other: { "apple-mobile-web-app-capable": "yes" },
  };
}

// The CRM's mobile top bar colour = --bg-sidebar in app/globals.css (the same in light and
// dark: the sidebar stays dark). A <meta> cannot read a CSS variable, so it is mirrored here.
const SHELL_BAR_COLOR = "#0C0A16";

// CRM hosts draw edge to edge (viewport-fit=cover) so an installed app / webview fills the
// screen; the top bar, drawer, sheets and bottom bars pad themselves with
// env(safe-area-inset-*), and <body> pads the left/right insets (landscape notch).
// Storefronts (<slug>.smartseller.in) keep the browser default viewport, unchanged.
export async function generateViewport(): Promise<Viewport> {
  const host = (await headers()).get("host") ?? "";
  if (isStorefrontHost(host)) return { width: "device-width", initialScale: 1 };
  return { width: "device-width", initialScale: 1, viewportFit: "cover", themeColor: SHELL_BAR_COLOR };
}

// Anti-flash: light is the default (stamped statically on <html> so SSR HTML never
// paints the :root dark values); this corrects to the saved preference before first paint.
const THEME_SCRIPT = `try{var t=localStorage.getItem('${THEME_KEY}')||'light';document.documentElement.setAttribute('data-theme',t);}catch(e){}`;

// CRM hosts also stamp the cached vertical (lib/vertical.ts, VerticalProvider) so pet mode
// paints coral from the first frame. A light-only vertical forces data-theme light without
// touching the saved theme. Pages without VerticalProvider (NO_VERTICAL_PREFIXES: admin,
// public, auth, website builder) never get a vertical.
const CRM_SCRIPT =
  `try{var d=document.documentElement,p=location.pathname,t=localStorage.getItem('${THEME_KEY}')||'light',` +
  `v=localStorage.getItem('${VERTICAL_CACHE_KEY}');` +
  `if(${JSON.stringify(VERTICALS)}.indexOf(v)>=0&&!${JSON.stringify(NO_VERTICAL_PREFIXES)}.some(function(x){return p.indexOf(x)===0})){` +
  `d.setAttribute('${VERTICAL_ATTR}',v);if(${JSON.stringify(LIGHT_ONLY_VERTICALS)}.indexOf(v)>=0)t='light';}` +
  `d.setAttribute('data-theme',t);}catch(e){}`;

// A customer storefront is served from <slug>.smartseller.in. On those hosts we
// render the page WITHOUT the CRM chrome/auth-guard (the middleware has rewritten
// the path to /storefront/<slug>, but usePathname() still reads "/", so the
// layout must decide by HOST, server-side — no flash of the dashboard).
export default async function RootLayout({
  children,
}: Readonly<{ children: React.ReactNode }>) {
  const host = (await headers()).get("host") ?? "";
  const storefront = isStorefrontHost(host);
  const fontVars = storefront
    ? inter.variable
    : `${inter.variable} ${petDisplay.variable} ${petBody.variable} ${petMono.variable}`;

  return (
    <html lang="en" suppressHydrationWarning className={fontVars} data-theme="light">
      <head>
        <script dangerouslySetInnerHTML={{ __html: storefront ? THEME_SCRIPT : CRM_SCRIPT }} />
      </head>
      <body
        className={`min-h-screen antialiased ${storefront ? "" : "pl-[env(safe-area-inset-left)] pr-[env(safe-area-inset-right)]"}`}
        style={{ backgroundColor: "var(--bg-app)", color: "var(--text-primary)" }}
      >
        {storefront ? children : <Chrome>{children}</Chrome>}
      </body>
    </html>
  );
}
