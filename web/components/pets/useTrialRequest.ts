"use client";

import { useCallback, useEffect, useState } from "react";
import { getTrialRequest, type TrialRequest } from "@/lib/petApi";

/** The workspace's latest free-trial request (GET /api/pet/trial-request), fetched on
 *  mount so "Request sent" survives a reload. `loading` stays true until it settles; a
 *  failed read is treated as "no request" (the POST answers 409 if one is open). */
export function useTrialRequest(enabled = true) {
  const [request, setRequest] = useState<TrialRequest | null>(null);
  const [loading, setLoading] = useState(enabled);

  const reload = useCallback(() => {
    return getTrialRequest()
      .then(setRequest)
      .catch(() => {})
      .finally(() => setLoading(false));
  }, []);

  useEffect(() => {
    if (enabled) void reload();
  }, [enabled, reload]);

  return { request, loading, reload, setRequest };
}
