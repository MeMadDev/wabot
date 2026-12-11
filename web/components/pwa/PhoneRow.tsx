"use client";

// "This phone" row of the Settings → Notifications card (MOBILE_APP_UI_SPEC §3.4–§3.5)
// plus the "Get the app on this phone" row. Every state has a working action or none.

import { useEffect, useState } from "react";
import type { NotifySettingsView } from "@/lib/api";
import StatusBadge, { type StatusTone } from "@/components/StatusBadge";
import Spinner from "@/components/Spinner";
import { APP_HOST } from "@/lib/config";
import { useLater } from "./useLater";
import IosStepsSheet from "./IosStepsSheet";
import type { PushInfo, PushState } from "./usePushState";
import {
  canPromptInstall,
  copyCurrentLink,
  detectPlatform,
  isCrmHost,
  NOT_AVAILABLE_YET,
  onInstallChange,
  promptInstall,
  sendTestPing,
  sentence,
  turnOffThisDevice,
  turnOnThisDevice,
  wasInstalled,
  type TestResult,
} from "./pushClient";

const PILL: Record<Exclude<PushState, "loading">, { label: string; tone: StatusTone }> = {
  on: { label: "On", tone: "success" },
  registered: { label: "Set up", tone: "info" },
  off: { label: "Off", tone: "muted" },
  stopped: { label: "Stopped", tone: "warn" },
  blocked: { label: "Blocked", tone: "danger" },
  ios_install: { label: "Needs Home Screen", tone: "info" },
  ios_old: { label: "Not available", tone: "muted" },
  unsupported: { label: "Not available", tone: "muted" },
  unavailable: { label: "Not available yet", tone: "muted" },
};

const TONE_COLOR: Record<TestResult["tone"], string> = {
  success: "var(--success)",
  warn: "var(--warn)",
  danger: "var(--danger)",
};

const COPIED_MS = 2000;

export const TURN_ON_FAILED = "Couldn't turn on notifications. Check your internet and try again.";

/** Turn on + first-time test ping, as one owner action. Returns the line to show. */
export async function turnOnWithTest(view: NotifySettingsView | null, sendTest: boolean): Promise<TestResult | "blocked" | null> {
  const r = await turnOnThisDevice(view);
  if (!r.ok) {
    if (r.reason === "denied") return "blocked";
    if (r.reason === "dismissed") return null;
    return { tone: r.reason === "unavailable" ? "warn" : "danger", text: r.message ? sentence(r.message) : TURN_ON_FAILED };
  }
  if (!sendTest) return { tone: "success", text: "This phone is set up. Send a test to check it gets pings." };
  const t = await sendTestPing();
  return t.tone === "success" ? { tone: "success", text: "You're set. We sent a test ping to this phone." } : t;
}

function blockedSteps(): string {
  const p = detectPlatform();
  if (p.ios) return "Open Settings → Notifications → SmartSeller → turn on Allow Notifications.";
  if (p.android && p.standalone) return "Press and hold the SmartSeller icon → App info → Notifications → turn on.";
  if (p.android) return "Tap the icon left of the web address → Permissions → Notifications → Allow.";
  return "Click the icon left of the web address → Notifications → Allow.";
}

export default function PhoneRow({
  view,
  push,
  onChanged,
}: {
  view: NotifySettingsView | null;
  push: PushInfo;
  onChanged: () => void;
}) {
  const { state, device } = push;
  const [busy, setBusy] = useState(false);
  const [line, setLine] = useState<TestResult | null>(null);
  const [stillBlocked, setStillBlocked] = useState(false);
  const [iosSheet, setIosSheet] = useState(false);
  const [copied, setCopied] = useState(false);
  const later = useLater();

  const turnOn = async () => {
    setBusy(true);
    setLine(null);
    setStillBlocked(false);
    const first = state === "off" && Notification.permission === "default";
    const r = await turnOnWithTest(view, first);
    setBusy(false);
    if (r && r !== "blocked") setLine(r);
    onChanged();
    push.refresh();
  };

  const turnOff = async () => {
    setBusy(true);
    setLine(null);
    await turnOffThisDevice(true);
    setBusy(false);
    onChanged();
    push.refresh();
  };

  const recheck = async () => {
    if (Notification.permission === "granted") return turnOn();
    setStillBlocked(true);
  };

  const copy = async () => {
    if (await copyCurrentLink()) {
      setCopied(true);
      later(() => setCopied(false), COPIED_MS);
    }
  };

  let text: React.ReactNode = null;
  let action: React.ReactNode = null;
  const primary = (label: string, busyLabel: string, onClick: () => void) => (
    <button type="button" className="btn btn-primary sm:min-h-11" onClick={onClick} disabled={busy} aria-busy={busy}>
      {busy && <Spinner />}
      {busy ? busyLabel : label}
    </button>
  );
  const secondary = (label: string, onClick: () => void) => (
    <button type="button" className="btn btn-secondary sm:min-h-11" onClick={onClick} disabled={busy} aria-busy={busy}>
      {label}
    </button>
  );

  switch (state) {
    case "on":
      text = <>This phone gets pings.{device?.device_label ? <Meta>{device.device_label}</Meta> : null}</>;
      action = secondary(busy ? "Turning off…" : "Turn off", turnOff);
      break;
    case "registered":
      text = (
        <>
          This phone is set up. Send a test notification to check it gets pings.
          {device?.device_label ? <Meta>{device.device_label}</Meta> : null}
        </>
      );
      action = secondary(busy ? "Turning off…" : "Turn off", turnOff);
      break;
    case "off":
      text = "Turn on to get a ping when a customer needs you.";
      action = primary("Turn on", "Turning on…", turnOn);
      break;
    case "stopped":
      text = "This phone stopped getting pings.";
      action = primary("Turn on again", "Turning on…", turnOn);
      break;
    case "blocked":
      text = (
        <>
          <span className="font-semibold" style={{ color: "var(--text-primary)" }}>Notifications are blocked on this phone</span>
          <Meta>{blockedSteps()}</Meta>
          {stillBlocked && <Meta>Still blocked. Check the steps above, then try again.</Meta>}
        </>
      );
      action = secondary(busy ? "Turning on…" : "I've turned it on", recheck);
      break;
    case "ios_install":
      text = "On iPhone, add SmartSeller to your Home Screen first.";
      action = secondary("Show me how", () => setIosSheet(true));
      break;
    case "ios_old":
      text = "Update your iPhone to iOS 16.4 or later to get notifications.";
      break;
    case "unsupported":
      text = `This browser can't get notifications. Open ${APP_HOST} in Chrome or Safari.`;
      action = secondary(copied ? "Copied" : "Copy link", copy);
      break;
    case "unavailable":
      text = `${NOT_AVAILABLE_YET}. Your settings below are saved for when they are.`;
      break;
  }

  return (
    <div className="space-y-3">
      <p className="text-xs font-semibold" style={{ color: "var(--text-muted)" }}>This phone</p>
      {state === "loading" ? (
        <div className="skeleton-line h-4 w-3/5" />
      ) : (
        <div className="flex flex-col gap-3 sm:flex-row sm:items-center">
          <div className="flex min-w-0 flex-1 items-start gap-3">
            <PhoneGlyph />
            <p className="min-w-0 flex-1 text-sm" style={{ color: "var(--text-secondary)" }}>{text}</p>
            <StatusBadge tone={PILL[state].tone} className="sm:hidden">{PILL[state].label}</StatusBadge>
          </div>
          <div className="flex shrink-0 items-center gap-3">
            <StatusBadge tone={PILL[state].tone} className="max-sm:hidden">{PILL[state].label}</StatusBadge>
            {action && <div className="w-full sm:w-auto [&>button]:w-full">{action}</div>}
          </div>
        </div>
      )}
      {line && (
        <p role="status" className="text-[13px]" style={{ color: TONE_COLOR[line.tone] }}>
          {line.text}
        </p>
      )}
      {state !== "ios_install" && state !== "ios_old" && <GetAppRow onIos={() => setIosSheet(true)} />}
      {iosSheet && <IosStepsSheet onDone={() => setIosSheet(false)} />}
    </div>
  );
}

/** "Get the app on this phone" (§3.6): only on a phone or tablet, not already the app. */
function GetAppRow({ onIos }: { onIos: () => void }) {
  const [show, setShow] = useState(false);
  const [canInstall, setCanInstall] = useState(false);
  const [ios, setIos] = useState(false);
  const [menuHelp, setMenuHelp] = useState(false);
  useEffect(() => {
    const update = () => {
      const p = detectPlatform();
      setIos(p.ios);
      setCanInstall(canPromptInstall());
      setShow(isCrmHost() && !p.standalone && p.phoneOrTablet && !wasInstalled() && !p.inApp);
    };
    update();
    return onInstallChange(update);
  }, []);
  if (!show) return null;
  const onClick = async () => {
    if (canInstall) await promptInstall();
    else if (ios) onIos();
    else setMenuHelp(true);
  };
  return (
    <div className="flex flex-col gap-3 pt-3 min-[390px]:flex-row min-[390px]:items-center" style={{ borderTop: "1px solid var(--border-soft)" }}>
      <div className="min-w-0 flex-1">
        <p className="text-sm font-medium" style={{ color: "var(--text-primary)" }}>Get the app on this phone</p>
        <p className="text-[13px]" style={{ color: "var(--text-secondary)" }}>
          {menuHelp
            ? "Tap ⋮ at the top right of your browser, then \"Add to Home screen\" or \"Install app\"."
            : "Open your shop from the home screen."}
        </p>
      </div>
      <button type="button" className="btn btn-secondary sm:min-h-11 max-[389px]:w-full" onClick={onClick}>
        {canInstall ? "Install" : "Show me how"}
      </button>
    </div>
  );
}

function Meta({ children }: { children: React.ReactNode }) {
  return (
    <span className="mt-0.5 block text-xs" style={{ color: "var(--text-muted)" }}>
      {children}
    </span>
  );
}

function PhoneGlyph() {
  return (
    <svg className="h-5 w-5 shrink-0" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" style={{ color: "var(--text-muted)" }} aria-hidden>
      <rect x="6" y="2" width="12" height="20" rx="2.5" />
      <path d="M11 18h2" />
    </svg>
  );
}
