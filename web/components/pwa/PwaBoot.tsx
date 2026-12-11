"use client";

// Mounted once in the CRM shell: registers the service worker (CRM host only, never a
// storefront), follows a notification tap the worker hands to an open tab, and shows the
// install / push cards.

import { useEffect } from "react";
import { useRouter } from "next/navigation";
import PhonePrompts from "./PhonePrompts";
import { safeAppPath } from "@/lib/appPath";
import { startPwa } from "./pushClient";

export default function PwaBoot() {
  const router = useRouter();
  useEffect(() => {
    startPwa();
    if (!("serviceWorker" in navigator)) return;
    const onMessage = (e: MessageEvent) => {
      const path = e.data?.type === "open" ? safeAppPath(e.data.url) : null;
      if (path) router.push(path);
    };
    navigator.serviceWorker.addEventListener("message", onMessage);
    return () => navigator.serviceWorker.removeEventListener("message", onMessage);
  }, [router]);
  return <PhonePrompts />;
}
