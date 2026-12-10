"use client";

import { createContext, useCallback, useContext, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { getPetStatus, type PetEntitlement } from "@/lib/petApi";
import { applyVertical, isVertical, PET_VERTICAL, readCachedVertical, type Vertical } from "@/lib/vertical";

// The workspace's vertical (pet mode = look + nav) and whether its pet tools are granted.
// Mounted once in Chrome's Shell. The cached vertical (localStorage, also read by the
// anti-flash head script) renders immediately; GET /api/pet/status confirms it once per
// full page load and again on `entitlements:updated` / `vertical:updated`. A failed fetch
// keeps the cache; with no cache the standard CRM shows. See PET_MODE_PLAN §(a).

export type VerticalState = {
  vertical: Vertical | null;
  isPet: boolean;
  /** The cached vertical has been read (before first paint). Until then `vertical` is unknown. */
  ready: boolean;
  /** Pet tools usable (admin grant: free trial, Setup mode or active). False until the status call answers. */
  granted: boolean;
  live: boolean;
  entitlement: PetEntitlement;
  /** "trial" when the pet tools are a free trial, running or ended. */
  period: "" | "trial";
  /** The trial's end (RFC 3339); "" unless `period` is "trial". */
  endsAt: string;
  /** True until the first status call settles (success or failure). */
  loading: boolean;
  refresh: () => void;
};

type Grant = { granted: boolean; live: boolean; entitlement: PetEntitlement; period: "" | "trial"; endsAt: string };
const NO_GRANT: Grant = { granted: false, live: false, entitlement: "", period: "", endsAt: "" };

const Ctx = createContext<VerticalState | null>(null);

const STANDARD: VerticalState = {
  vertical: null,
  isPet: false,
  ready: true,
  ...NO_GRANT,
  loading: false,
  refresh: () => {},
};

/** Outside the provider (auth pages, admin) this is the standard CRM. */
export function useVertical(): VerticalState {
  return useContext(Ctx) ?? STANDARD;
}

export function VerticalProvider({ children }: { children: React.ReactNode }) {
  const [vertical, setVertical] = useState<Vertical | null>(null);
  const [ready, setReady] = useState(false);
  const [grant, setGrant] = useState<Grant>(NO_GRANT);
  const [loading, setLoading] = useState(true);
  const lastCall = useRef(0);

  // Read the cache before the first paint so the nav never flips visibly. The head script
  // has normally stamped <html> already; re-applying covers a client-side entry from a
  // page it skips. No cache = standard CRM = nothing touched.
  useLayoutEffect(() => {
    const cached = readCachedVertical();
    if (cached) applyVertical(cached);
    setVertical(cached);
    setReady(true);
  }, []);

  const refresh = useCallback(() => {
    // Last call wins: an older response landing after a newer one is ignored.
    const call = ++lastCall.current;
    getPetStatus()
      .then((s) => {
        if (call !== lastCall.current) return;
        const v = isVertical(s.vertical) ? s.vertical : null;
        applyVertical(v);
        setVertical(v);
        setGrant({
          granted: !!s.granted,
          live: !!s.live,
          entitlement: s.entitlement ?? "",
          period: s.period === "trial" ? "trial" : "",
          endsAt: s.ends_at ?? "",
        });
      })
      .catch(() => {
        /* keep the cached vertical (or the standard CRM when there is none) */
      })
      .finally(() => {
        if (call === lastCall.current) setLoading(false);
      });
  }, []);

  useEffect(() => {
    refresh();
    window.addEventListener("entitlements:updated", refresh);
    window.addEventListener("vertical:updated", refresh);
    return () => {
      window.removeEventListener("entitlements:updated", refresh);
      window.removeEventListener("vertical:updated", refresh);
    };
  }, [refresh]);

  const value = useMemo<VerticalState>(
    () => ({ vertical, isPet: vertical === PET_VERTICAL, ready, ...grant, loading, refresh }),
    [vertical, ready, grant, loading, refresh],
  );
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}
