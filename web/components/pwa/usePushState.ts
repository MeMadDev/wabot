"use client";

// "This phone" state (MOBILE_APP_UI_SPEC §3.4), shared by the Settings card and the bell
// footer. Derived from the browser (permission, subscription) and the server's device list.

import { useCallback, useEffect, useState } from "react";
import type { NotifyDevice, NotifySettingsView } from "@/lib/api";
import { currentSubscription, detectPlatform, IOS_PUSH_MIN, pushSupported, storedDevice, turnedOffHere } from "./pushClient";

export type PushState =
  | "loading"
  | "on" // a live device row for this browser that has received a ping
  | "registered" // a live device row, no ping delivered yet: not claimed as "on"
  | "off"
  | "stopped"
  | "blocked"
  | "ios_install"
  | "ios_old"
  | "unsupported"
  | "unavailable"; // switched off platform-wide

export type PushInfo = { state: PushState; device: NotifyDevice | null; refresh: () => void };

/** `view` null = not loaded yet; `unavailable` = the API answered 503 or enabled:false. */
export function usePushState(view: NotifySettingsView | null, unavailable = false): PushInfo {
  const [state, setState] = useState<PushState>("loading");
  const [device, setDevice] = useState<NotifyDevice | null>(null);
  const [tick, setTick] = useState(0);
  const refresh = useCallback(() => setTick((t) => t + 1), []);

  useEffect(() => {
    let live = true;
    (async () => {
      const p = detectPlatform();
      if (p.ios && !p.standalone) return p.iosVersion && p.iosVersion < IOS_PUSH_MIN ? "ios_old" : "ios_install";
      if (!pushSupported()) return p.ios && p.iosVersion && p.iosVersion < IOS_PUSH_MIN ? "ios_old" : "unsupported";
      if (unavailable || (view && !view.enabled)) return "unavailable";
      if (!view) return "loading";
      const perm = Notification.permission;
      if (perm === "denied") return "blocked";
      if (perm === "default") return "off";
      const stored = storedDevice();
      const sub = await currentSubscription().catch(() => null);
      const row = stored && sub && sub.endpoint === stored.endpoint ? view.devices.find((d) => d.id === stored.id) : undefined;
      if (live) setDevice(row ?? null);
      if (row && !row.disabled_at) return row.last_success_at ? "on" : "registered";
      return turnedOffHere() ? "off" : "stopped";
    })().then((s) => {
      if (live) setState(s as PushState);
    });
    return () => {
      live = false;
    };
  }, [view, unavailable, tick]);

  return { state, device, refresh };
}
