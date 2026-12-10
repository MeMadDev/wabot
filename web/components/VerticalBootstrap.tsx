"use client";

import { useEffect, useRef } from "react";
import { supabase } from "@/lib/supabase";
import { activateSignupVertical } from "@/lib/petApi";
import { useVertical } from "@/components/VerticalProvider";

// Twin of ProductBootstrap, and the fallback for login's own activation: a signup from the
// pets landing stored `vertical` in user_metadata; once per user, turn pet mode (the look)
// on, then tell VerticalProvider to re-read. Never touches entitlements. Renders nothing.
// PET_MODE_PLAN App. A §(d).
export default function VerticalBootstrap() {
  const { vertical, loading } = useVertical();
  const ran = useRef(false);

  useEffect(() => {
    // Wait for the status call; a workspace already in a vertical has nothing to do.
    if (loading || vertical || ran.current) return;
    ran.current = true;
    (async () => {
      // getSession reads the stored session (no network), so standard users pay nothing.
      const { data } = await supabase.auth.getSession();
      const { outcome } = await activateSignupVertical(data.session?.user);
      if (outcome === "activated") window.dispatchEvent(new Event("vertical:updated"));
    })();
  }, [loading, vertical]);

  return null;
}
