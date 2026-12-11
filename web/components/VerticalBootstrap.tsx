"use client";

import { useEffect, useRef, useState } from "react";
import { supabase } from "@/lib/supabase";
import { SUPPORT_EMAIL } from "@/lib/config";
import { activateSignupVertical, adminSwitchDismissedKey } from "@/lib/petApi";
import { useVertical } from "@/components/VerticalProvider";
import Alert from "@/components/Alert";

// Twin of ProductBootstrap, and the fallback for login's own activation: a signup from the
// pets landing stored `vertical` in user_metadata; once per user, turn pet mode (the look)
// on, then tell VerticalProvider to re-read. Never touches entitlements.
// PET_MODE_PLAN App. A §(d).
// A workspace that already has Products data gets 409 `admin_switch_required`: show the
// server's message until the owner dismisses it (remembered per user; later loads then skip
// the call) or the admin switches the workspace (the vertical is set and this stops running). Otherwise renders nothing.
export default function VerticalBootstrap() {
  const { vertical, loading } = useVertical();
  const ran = useRef(false);
  const [notice, setNotice] = useState<{ message: string; userId: string } | null>(null);

  useEffect(() => {
    // Wait for the status call; a workspace already in a vertical has nothing to do.
    if (loading || vertical || ran.current) return;
    ran.current = true;
    (async () => {
      // getSession reads the stored session (no network), so standard users pay nothing.
      const { data } = await supabase.auth.getSession();
      const user = data.session?.user;
      const { outcome, message } = await activateSignupVertical(user);
      if (outcome === "activated") window.dispatchEvent(new Event("vertical:updated"));
      // A dismissed notice never gets here: activateSignupVertical skips the call then.
      if (outcome === "needs_admin" && user && message) setNotice({ message, userId: user.id });
    })();
  }, [loading, vertical]);

  if (!notice || vertical) return null;

  const dismiss = () => {
    try {
      localStorage.setItem(adminSwitchDismissedKey(notice.userId), "1");
    } catch {
      /* ignore */
    }
    setNotice(null);
  };

  return (
    <div className="px-4 pt-4 sm:px-6">
      <Alert
        variant="info"
        dismissible
        onDismiss={dismiss}
        action={{ label: "Email support", href: `mailto:${SUPPORT_EMAIL}` }}
      >
        {notice.message}
      </Alert>
    </div>
  );
}
