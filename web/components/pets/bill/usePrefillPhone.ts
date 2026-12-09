"use client";

import { useEffect } from "react";
import { localDigits } from "@/lib/pets/format";

/** "New bill for them" (Customers & pets) opens the bill with ?phone=. Once useBillSend
 *  knows whether an unsent bill came back (`restored`), fill the number — only when none
 *  did, an unsent bill wins — and drop the param so a reload or the next bill starts empty. */
export function usePrefillPhone(restored: boolean | null, setPhoneText: (s: string) => void) {
  useEffect(() => {
    if (restored === null) return;
    const url = new URL(window.location.href);
    const pre = url.searchParams.get("phone");
    if (pre == null) return;
    url.searchParams.delete("phone");
    window.history.replaceState(window.history.state, "", url.pathname + url.search + url.hash);
    if (!restored && pre) setPhoneText(localDigits(pre));
  }, [restored, setPhoneText]);
}
