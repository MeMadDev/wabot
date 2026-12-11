"use client";

import MetaBillingNote from "@/components/MetaBillingNote";
import { useEffect, useRef, useState } from "react";
import { api, apiErrorText, type ApiError } from "@/lib/api";
import { SUPPORT_EMAIL } from "@/lib/config";
import { invalidateConnectWhatsApp } from "@/lib/connectWhatsApp";

const BOT_ID_CONFLICT = "We couldn't add the number to this mode's bot just now. Please try again in a moment.";

// One-click "Connect WhatsApp" via Meta Embedded Signup. Renders only when the
// backend reports it's configured (META_APP_ID + META_CONFIG_ID + WHATSAPP_APP_SECRET).
// Flow: load the FB SDK → FB.login(config_id) opens Meta's popup (business + number +
// OTP + PIN) → we capture the code + waba_id/phone_number_id → POST to the backend,
// which exchanges the code, subscribes our app, registers the number, and stores the
// token encrypted on this bot. No manual token paste.

declare global {
  interface Window {
    FB?: {
      init: (o: Record<string, unknown>) => void;
      login: (cb: (r: FBLoginResponse) => void, o: Record<string, unknown>) => void;
    };
    fbAsyncInit?: () => void;
  }
}
type FBLoginResponse = { authResponse?: { code?: string } | null; status?: string };

function loadFB(appId: string): Promise<void> {
  return new Promise((resolve) => {
    if (window.FB) {
      resolve();
      return;
    }
    window.fbAsyncInit = () => {
      window.FB!.init({ appId, autoLogAppEvents: true, xfbml: false, version: "v21.0" });
      resolve();
    };
    if (!document.getElementById("facebook-jssdk")) {
      const js = document.createElement("script");
      js.id = "facebook-jssdk";
      js.src = "https://connect.facebook.net/en_US/sdk.js";
      js.async = true;
      js.defer = true;
      document.body.appendChild(js);
    }
  });
}

export default function EmbeddedSignup({ botId, onConnected }: { botId?: string; onConnected?: () => void }) {
  const [cfg, setCfg] = useState<{ enabled: boolean; app_id: string; config_id: string; entitled?: boolean } | null>(null);
  const [status, setStatus] = useState<"idle" | "connecting" | "done" | "error">("idle");
  const [msg, setMsg] = useState<string>("");
  // Captured from the popup's postMessage (waba_id + phone_number_id).
  const sessionInfo = useRef<{ waba_id?: string; phone_number_id?: string }>({});

  useEffect(() => {
    api.embeddedSignupConfig().then(setCfg).catch(() => setCfg({ enabled: false, app_id: "", config_id: "" }));
  }, []);

  useEffect(() => {
    if (cfg?.enabled && cfg.app_id) loadFB(cfg.app_id);
  }, [cfg]);

  // Listen for the Embedded Signup session-info messages (waba_id, phone_number_id).
  useEffect(() => {
    const handler = (e: MessageEvent) => {
      if (typeof e.origin === "string" && !e.origin.endsWith("facebook.com")) return;
      try {
        const data = typeof e.data === "string" ? JSON.parse(e.data) : e.data;
        if (data?.type === "WA_EMBEDDED_SIGNUP" && data?.data) {
          if (data.data.waba_id) sessionInfo.current.waba_id = data.data.waba_id;
          if (data.data.phone_number_id) sessionInfo.current.phone_number_id = data.data.phone_number_id;
        }
      } catch {
        /* not our message */
      }
    };
    window.addEventListener("message", handler);
    return () => window.removeEventListener("message", handler);
  }, []);

  if (!cfg) return null;
  if (!cfg.enabled) return null; // hidden until configured; manual connect still available

  // Going live isn't switched on for this account yet: say so up front instead of
  // sending the owner through Meta's whole popup only to be refused at the end.
  if (cfg.entitled === false) {
    return (
      <div className="rounded-xl p-4" style={{ backgroundColor: "var(--bg-card-alt)", border: "1px solid var(--border)" }}>
        <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Connect your WhatsApp number</p>
        <p className="text-xs mt-1" style={{ color: "var(--text-muted)" }}>
          Going live on your own number isn&apos;t active on your account yet. Keep testing in Test chat —
          email{" "}
          <a href={`mailto:${SUPPORT_EMAIL}?subject=Activate%20WhatsApp`} className="underline" style={{ color: "var(--brand)" }}>
            {SUPPORT_EMAIL}
          </a>{" "}
          and we&apos;ll switch it on so you can connect.
        </p>
      </div>
    );
  }

  const launch = () => {
    if (!window.FB) {
      setStatus("error");
      setMsg("WhatsApp connect is still loading — try again in a moment.");
      return;
    }
    setStatus("connecting");
    setMsg("");
    sessionInfo.current = {};

    // The async work that runs once the popup returns a code.
    const finish = async (resp: FBLoginResponse) => {
      const code = resp?.authResponse?.code;
      if (!code) {
        setStatus("error");
        setMsg("Connect was cancelled.");
        return;
      }
      try {
        const out = await api.embeddedSignup({
          code,
          waba_id: sessionInfo.current.waba_id,
          phone_number_id: sessionInfo.current.phone_number_id || "",
          bot_id: botId,
        });
        if (!out.phone_number_id) throw new Error("Could not read the connected number — please try again.");
        setStatus("done");
        setMsg("WhatsApp connected! Your number is now live.");
        invalidateConnectWhatsApp();
        onConnected?.();
      } catch (err) {
        setStatus("error");
        // 409 with no code = a new bot for this mode couldn't take a free id: retryable.
        const e = err as ApiError;
        setMsg(e.status === 409 && !e.code ? BOT_ID_CONFLICT : apiErrorText(e));
      }
    };

    // IMPORTANT: FB.login requires a PLAIN function callback — it rejects async
    // functions ("Expression is of type asyncfunction, not function"). So pass a
    // sync wrapper that fires the async handler.
    try {
      window.FB.login((resp: FBLoginResponse) => { void finish(resp); }, {
        config_id: cfg.config_id,
        response_type: "code",
        override_default_response_type: true,
        extras: { setup: {}, sessionInfoVersion: "3", version: "v4" },
      });
    } catch (err) {
      setStatus("error");
      setMsg((err as Error).message || "Couldn't open the WhatsApp connect popup.");
    }
  };

  return (
    <>
      <div className="rounded-xl p-4" style={{ backgroundColor: "rgba(37,211,102,0.08)", border: "1px solid rgba(37,211,102,0.25)" }}>
        <div className="flex items-start justify-between gap-3 flex-wrap">
          <div className="min-w-0">
            <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Connect in one click</p>
            <p className="text-xs mt-0.5" style={{ color: "var(--text-muted)" }}>
              Let Meta handle the number, OTP and PIN — no IDs or tokens to paste. We store everything securely for you.
            </p>
          </div>
          <button
            onClick={launch}
            disabled={status === "connecting"}
            className="min-h-11 shrink-0 rounded-xl px-4 py-2.5 text-sm font-semibold text-white transition-all hover:opacity-90 disabled:opacity-60"
            style={{ backgroundColor: "#25D366" }}
          >
            {status === "connecting" ? "Connecting…" : "Connect with WhatsApp"}
          </button>
        </div>
        {msg && status !== "connecting" && (
          <p className="mt-3 text-xs font-medium" style={{ color: status === "error" ? "#f87171" : "#10b981" }}>
            {msg}
          </p>
        )}
        <div className="mt-3">
          <MetaBillingNote compact />
        </div>
      </div>

      {/* In-app overlay while Meta's popup is open — keeps the flow contained.
          (Meta forbids embedding their onboarding in an iframe, so the actual steps
          run in Meta's own popup window; this overlay holds our tab's context.) */}
      {status === "connecting" && (
        <div
          className="fixed inset-0 z-[60] flex items-center justify-center p-4"
          style={{ backgroundColor: "rgba(8,14,28,0.72)", backdropFilter: "blur(3px)" }}
        >
          <div className="w-full max-w-sm rounded-2xl p-7 text-center" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
            <div className="mx-auto mb-4 h-10 w-10 animate-spin rounded-full border-2 border-transparent" style={{ borderTopColor: "#25D366", borderRightColor: "#25D366" }} />
            <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Connecting your WhatsApp…</p>
            <p className="mt-2 text-xs leading-relaxed" style={{ color: "var(--text-muted)" }}>
              Finish the steps in the <strong>Meta window</strong>{" "}that just opened — pick your number, verify the OTP and set a PIN. Keep this tab open; we&apos;ll take it from there.
            </p>
            <button
              onClick={() => { setStatus("idle"); setMsg(""); }}
              className="mt-5 text-xs font-semibold"
              style={{ color: "var(--text-muted)" }}
            >
              Cancel
            </button>
          </div>
        </div>
      )}
    </>
  );
}
