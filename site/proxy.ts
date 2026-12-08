import { NextResponse, type NextRequest } from "next/server";
import { PETS_URL } from "@/lib/config";
import { isMainHost, isPetsHost } from "@/lib/host";

// pets.smartseller.in is served by this app from the app/(pets)/pets/* routes.
// On the pets host every path p is rewritten to /pets{p}; on the production main
// hosts (apex + www) the internal /pets/* URLs 308 to the subdomain so there is one
// canonical address. Other hosts (localhost, Vercel previews) serve /pets directly.
// The redirect target host is a constant, so this can never open-redirect.

const PETS_PREFIX = "/pets";

export function proxy(request: NextRequest) {
  const { pathname, search } = request.nextUrl;

  const host = request.headers.get("host");
  if (isPetsHost(host)) {
    const url = request.nextUrl.clone();
    url.pathname = pathname === "/" ? PETS_PREFIX : `${PETS_PREFIX}${pathname}`;
    return NextResponse.rewrite(url);
  }

  if (isMainHost(host) && (pathname === PETS_PREFIX || pathname.startsWith(`${PETS_PREFIX}/`))) {
    const rest = pathname.slice(PETS_PREFIX.length) || "/";
    return NextResponse.redirect(`${PETS_URL}${rest}${search}`, 308);
  }

  return NextResponse.next();
}

export const config = {
  // Skip Next internals, API routes and any file-like path (robots.txt, images, media).
  matcher: ["/((?!_next/|api/|.*\\.).*)"],
};
