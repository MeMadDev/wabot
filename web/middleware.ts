import { NextResponse } from "next/server";
import type { NextRequest } from "next/server";

// Wildcard-subdomain routing: a customer storefront lives at
// <slug>.smartseller.in and is served by the SAME Next app as the CRM (which is
// on app.smartseller.in). This middleware rewrites any <slug>.smartseller.in
// request to the internal /storefront/<slug> route. Reserved subdomains (app,
// www, api, …) and any non-smartseller.in host (localhost, *.vercel.app) pass
// through untouched, so dev + the CRM are unaffected.

const ROOT = "smartseller.in";
const RESERVED = new Set(["app", "www", "api", "admin", "mail", "static", "assets"]);

export function middleware(req: NextRequest) {
  const host = (req.headers.get("host") ?? "").split(":")[0].toLowerCase();

  // Only handle <sub>.smartseller.in (one label deep, not the apex/www).
  if (host.endsWith("." + ROOT)) {
    const sub = host.slice(0, host.length - (ROOT.length + 1));
    if (sub && !sub.includes(".") && !RESERVED.has(sub)) {
      const url = req.nextUrl.clone();
      // Always render the storefront home for this slug (the store is a client
      // SPA, so sub-paths are handled in-app — map them all to the store).
      url.pathname = `/storefront/${sub}`;
      return NextResponse.rewrite(url);
    }
  }
  return NextResponse.next();
}

// Skip Next internals + static assets (files with an extension).
export const config = {
  matcher: ["/((?!_next/|api/|.*\\.).*)"],
};
