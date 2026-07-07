import { NextResponse } from "next/server";
import type { NextRequest } from "next/server";
import { storefrontSlug } from "@/lib/host";

// Wildcard-subdomain routing: a customer storefront lives at
// <slug>.smartseller.in and is served by the SAME Next app as the CRM (which is
// on app.smartseller.in). This middleware rewrites any <slug>.smartseller.in
// request to the internal /storefront/<slug> route. Reserved subdomains (app,
// www, api, …) and any non-smartseller.in host (localhost, *.vercel.app) pass
// through untouched, so dev + the CRM are unaffected.

export function middleware(req: NextRequest) {
  const slug = storefrontSlug(req.headers.get("host") ?? "");
  const path = req.nextUrl.pathname;
  if (slug && !path.startsWith("/storefront/")) {
    // Path-PRESERVING rewrite (S9 multi-page): `/`→home, `/p/<handle>`, `/about`,
    // `/contact`, `/policies/<handle>` all carry through to /storefront/<slug>/… so
    // each maps to its own SSR route (crawlable HTML + share cards). Requests already
    // under /storefront/* (e.g. the generated opengraph-image asset) pass through.
    const url = req.nextUrl.clone();
    url.pathname = `/storefront/${slug}${path === "/" ? "" : path}`;
    return NextResponse.rewrite(url);
  }
  return NextResponse.next();
}

// Skip Next internals + static assets (files with an extension).
export const config = {
  matcher: ["/((?!_next/|api/|.*\\.).*)"],
};
