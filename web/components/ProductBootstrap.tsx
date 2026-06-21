"use client";

import { useEffect } from "react";
import { supabase } from "@/lib/supabase";
import { api } from "@/lib/api";

// Seeds the products the user picked at signup (stored in Supabase user metadata)
// as free "test" entitlements — once per user. Renders nothing.
export default function ProductBootstrap() {
  useEffect(() => {
    (async () => {
      const { data } = await supabase.auth.getUser();
      const user = data.user;
      if (!user) return;
      const flag = `od-products-seeded-${user.id}`;
      try {
        if (localStorage.getItem(flag)) return;
      } catch {
        /* ignore */
      }
      const skus = (user.user_metadata?.selected_products as string[] | undefined) ?? [];
      try {
        if (skus.length) {
          await api.seedMyProducts(skus);
          // Tell the sidebar (and other entitlement readers) to re-fetch, so the
          // just-seeded pillars unlock immediately instead of after a refresh.
          window.dispatchEvent(new Event("entitlements:updated"));
        }
        localStorage.setItem(flag, "1");
      } catch {
        /* transient — will retry on next load */
      }
    })();
  }, []);
  return null;
}
