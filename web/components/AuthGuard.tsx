"use client";

import { useEffect, useState } from "react";
import { usePathname, useRouter } from "next/navigation";
import { supabase } from "@/lib/supabase";
import { safeAppPath } from "@/lib/appPath";
import { forgetThisBrowser } from "@/components/pwa/pushClient";

/** Query key /login reads to send the owner back after sign-in (a push tap's deep link). */
export const NEXT_PARAM = "next";

/** /login?next=<the page the owner was on>, same-origin paths only. */
export function loginHref(): string {
  const here = safeAppPath(window.location.pathname + window.location.search + window.location.hash);
  return here && here !== "/" ? `/login?${NEXT_PARAM}=${encodeURIComponent(here)}` : "/login";
}

// AuthGuard redirects to /login unless there's a Supabase session. The /login
// route renders without the guard. Losing the session also stops this browser's pings
// (the account's push subscription must not outlive the sign-in).
export default function AuthGuard({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  const router = useRouter();
  const [ready, setReady] = useState(false);

  useEffect(() => {
    if (pathname === "/login") {
      setReady(true);
      return;
    }
    let active = true;
    const signedOut = () => {
      void forgetThisBrowser();
      router.replace(loginHref());
    };
    supabase.auth.getSession().then(({ data }) => {
      if (!active) return;
      if (!data.session) signedOut();
      else setReady(true);
    });
    const { data: sub } = supabase.auth.onAuthStateChange((_e, session) => {
      if (!session && pathname !== "/login") signedOut();
    });
    return () => {
      active = false;
      sub.subscription.unsubscribe();
    };
  }, [pathname, router]);

  if (pathname === "/login") return <>{children}</>;
  if (!ready)
    return <div className="p-8 text-sm text-neutral-500">Loading…</div>;
  return <>{children}</>;
}
