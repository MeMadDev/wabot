"use client";

// The docked install card and push card (MOBILE_APP_UI_SPEC §2, §3.2–§3.3). Phones and
// tablets only, never in the first session, never on a task screen or over another overlay,
// at most one per page view, 3 "Not now"s and it stops asking on its own.

import { useEffect, useRef, useState } from "react";
import { usePathname } from "next/navigation";
import IosStepsSheet from "./IosStepsSheet";
import Spinner from "@/components/Spinner";
import { APP_HOST, SETUP_HREF } from "@/lib/config";
import { PET_BILL } from "@/lib/pets";
import { turnOnWithTest } from "./PhoneRow";
import { useLater } from "./useLater";
import {
  canPromptInstall,
  copyCurrentLink,
  detectPlatform,
  IOS_PUSH_MIN,
  isCrmHost,
  onInstallChange,
  promptAllowed,
  promptInstall,
  pushSupported,
  recordUseDay,
  snoozePrompt,
  storedDevice,
  type Platform,
  type PromptKind,
  type TestResult,
} from "./pushClient";

const DWELL_MS = 20_000;
const NO_EVENT_MS = 5_000;
const RETRY_MS = 5_000;
const SUCCESS_CLOSE_MS = 4_000;
const INSTALLED_SHOWN_MS = 3_000;
const COPIED_MS = 2_000;
/** Screens where the owner is mid-task: no card. */
const TASK_PREFIXES = [PET_BILL, SETUP_HREF, "/billing", "/website"];

type Card = { kind: PromptKind; platform: Platform };

/** Another dialog owns Esc while it is open. */
const modalOpen = () => !!document.querySelector('[aria-modal="true"]');

function overlayOpen(): boolean {
  return !!document.querySelector('[aria-modal="true"], [data-float-hide], [data-bell-panel]');
}

function pickCard(p: Platform, days: number): { kind: PromptKind; wait: number } | null {
  const pushReady = pushSupported() && Notification.permission === "default" && !storedDevice();
  if (p.standalone) return pushReady && promptAllowed("push") ? { kind: "push", wait: 0 } : null;
  if (!p.phoneOrTablet || days < 2) return null;
  if (p.ios) return p.iosVersion && p.iosVersion < IOS_PUSH_MIN ? null : promptAllowed("install") ? { kind: "install", wait: DWELL_MS } : null;
  if (pushReady && !p.inApp && promptAllowed("push")) return { kind: "push", wait: DWELL_MS };
  return promptAllowed("install") ? { kind: "install", wait: DWELL_MS } : null;
}

export default function PhonePrompts() {
  const pathname = usePathname();
  const [card, setCard] = useState<Card | null>(null);
  const shown = useRef(false);

  useEffect(() => {
    shown.current = false;
    setCard(null);
    if (!isCrmHost() || TASK_PREFIXES.some((x) => pathname?.startsWith(x))) return;
    const p = detectPlatform();
    const pick = pickCard(p, recordUseDay());
    if (!pick) return;
    let retry: ReturnType<typeof setTimeout> | undefined;
    const tryShow = () => {
      if (shown.current) return;
      if (overlayOpen()) {
        retry = setTimeout(tryShow, RETRY_MS);
        return;
      }
      shown.current = true;
      setCard({ kind: pick.kind, platform: p });
    };
    const t = setTimeout(tryShow, pick.wait);
    return () => {
      clearTimeout(t);
      clearTimeout(retry);
    };
  }, [pathname]);

  if (!card) return null;
  const dismiss = () => {
    snoozePrompt(card.kind);
    setCard(null);
  };
  return card.kind === "push" ? (
    <PushCard onNotNow={dismiss} onClose={() => setCard(null)} />
  ) : (
    <InstallCard
      platform={card.platform}
      onNotNow={dismiss}
      onFinished={() => {
        // Installed, or the iPhone steps were followed: snooze without counting a "Not now".
        snoozePrompt(card.kind, false);
        setCard(null);
      }}
    />
  );
}

function Frame({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    // data-float-hide: Ask Meera and the Setup guide step aside while the card is up (globals.css).
    <section
      aria-label={label}
      data-float-hide
      className="pet-toast-in fixed bottom-[calc(var(--tabbar-h,0px)+12px+env(safe-area-inset-bottom))] left-[calc(12px+env(safe-area-inset-left))] right-[calc(12px+env(safe-area-inset-right))] z-[35] rounded-2xl p-4 sm:left-auto sm:w-[400px]"
      style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)", boxShadow: "0 8px 24px rgba(0,0,0,.12)" }}
    >
      <div className="flex gap-3">
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img src="/icons/icon-192.png" alt="" className="h-10 w-10 shrink-0 rounded-[10px]" />
        <div className="min-w-0 flex-1 space-y-3">{children}</div>
      </div>
    </section>
  );
}

function Text({ title, body }: { title: string; body: React.ReactNode }) {
  return (
    <div className="space-y-1">
      <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{title}</p>
      <p className="text-[13px]" style={{ color: "var(--text-secondary)" }}>{body}</p>
    </div>
  );
}

function Buttons({ children }: { children: React.ReactNode }) {
  return <div className="flex flex-col-reverse gap-2 min-[390px]:flex-row min-[390px]:justify-end [&>button]:max-[389px]:w-full">{children}</div>;
}

const TONE = { success: "var(--success)", warn: "var(--warn)", danger: "var(--danger)" } as const;

function PushCard({ onNotNow, onClose }: { onNotNow: () => void; onClose: () => void }) {
  const later = useLater();
  const [busy, setBusy] = useState(false);
  const [line, setLine] = useState<TestResult | null>(null);
  const [blocked, setBlocked] = useState(false);
  useEffect(() => {
    const esc = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !modalOpen()) onNotNow();
    };
    document.addEventListener("keydown", esc);
    return () => document.removeEventListener("keydown", esc);
  }, [onNotNow]);
  const turnOn = async () => {
    setBusy(true);
    setLine(null);
    const r = await turnOnWithTest(null, true);
    setBusy(false);
    if (r === "blocked") return setBlocked(true);
    if (r === null) return onNotNow(); // closed the browser prompt without a choice
    setLine(r);
    if (r.tone === "success") later(onClose, SUCCESS_CLOSE_MS);
  };
  if (blocked) {
    return (
      <Frame label="Turn on notifications">
        <Text
          title="Notifications are blocked on this phone"
          body="You can turn them back on any time from Settings → Notifications in SmartSeller."
        />
        <Buttons>
          <button type="button" className="btn btn-primary" onClick={onClose}>Got it</button>
        </Buttons>
      </Frame>
    );
  }
  return (
    <Frame label="Turn on notifications">
      <Text
        title="Get a ping when a customer needs you"
        body="We'll ping this phone when a customer is waiting, sends an order or has a complaint. Your bot keeps replying either way."
      />
      {line ? (
        <p role="status" className="text-[13px]" style={{ color: TONE[line.tone] }}>{line.text}</p>
      ) : null}
      {line?.tone !== "success" && (
        <Buttons>
          <button type="button" className="btn btn-ghost" onClick={onNotNow} disabled={busy}>Not now</button>
          <button type="button" className="btn btn-primary" onClick={turnOn} disabled={busy} aria-busy={busy}>
            {busy && <Spinner />}
            {busy ? "Turning on…" : line ? "Try again" : "Turn on"}
          </button>
        </Buttons>
      )}
    </Frame>
  );
}

function InstallCard({ platform: p, onNotNow, onFinished }: { platform: Platform; onNotNow: () => void; onFinished: () => void }) {
  const later = useLater();
  const [canInstall, setCanInstall] = useState(canPromptInstall());
  const [waited, setWaited] = useState(false);
  const [installedMsg, setInstalledMsg] = useState(false);
  const [iosSheet, setIosSheet] = useState(false);
  const [copied, setCopied] = useState(false);
  useEffect(() => {
    const off = onInstallChange(() => setCanInstall(canPromptInstall()));
    const t = setTimeout(() => setWaited(true), NO_EVENT_MS);
    const esc = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !modalOpen()) onNotNow();
    };
    document.addEventListener("keydown", esc);
    return () => {
      off();
      clearTimeout(t);
      document.removeEventListener("keydown", esc);
    };
  }, [onNotNow]);

  const copy = async () => {
    if (await copyCurrentLink()) {
      setCopied(true);
      later(() => setCopied(false), COPIED_MS);
    }
  };
  const notNow = <button type="button" className="btn btn-ghost" onClick={onNotNow}>Not now</button>;
  const copyBtn = <button type="button" className="btn btn-primary" onClick={copy}>{copied ? "Copied" : "Copy link"}</button>;
  const browser = p.ios ? "Safari" : "Chrome";

  if (installedMsg) {
    return (
      <Frame label="Install SmartSeller">
        <p role="status" className="text-sm" style={{ color: "var(--success)" }}>SmartSeller is on your home screen.</p>
      </Frame>
    );
  }
  if (p.inApp) {
    return (
      <Frame label="Install SmartSeller">
        <Text title="Open in your browser to install" body={`This page is open inside another app. Open it in ${browser} to install SmartSeller.`} />
        <Buttons>{notNow}{copyBtn}</Buttons>
      </Frame>
    );
  }
  if (p.ios) {
    if (p.iosOtherBrowser) {
      return (
        <Frame label="Install SmartSeller">
          <Text title="Add SmartSeller to your Home Screen" body="Open this page in Safari to add it to your Home Screen." />
          <Buttons>{notNow}{copyBtn}</Buttons>
        </Frame>
      );
    }
    return (
      <>
        <Frame label="Install SmartSeller">
          <Text title="Add SmartSeller to your Home Screen" body="That's how your iPhone gets a ping when a customer needs you." />
          <Buttons>
            {notNow}
            <button type="button" className="btn btn-primary" onClick={() => setIosSheet(true)}>Show me how</button>
          </Buttons>
        </Frame>
        {iosSheet && <IosStepsSheet onDone={onFinished} />}
      </>
    );
  }
  if (p.firefoxAndroid) {
    return (
      <Frame label="Install SmartSeller">
        <Text title="Get SmartSeller on your phone" body={`Open ${APP_HOST} in Chrome to install SmartSeller.`} />
        <Buttons>{notNow}{copyBtn}</Buttons>
      </Frame>
    );
  }
  if (canInstall) {
    return (
      <Frame label="Install SmartSeller">
        <Text title="Get SmartSeller on your phone" body="Open your shop in one tap from the home screen. No Play Store needed." />
        <Buttons>
          {notNow}
          <button
            type="button"
            className="btn btn-primary"
            onClick={async () => {
              if (await promptInstall()) {
                setInstalledMsg(true);
                later(onFinished, INSTALLED_SHOWN_MS);
              } else onNotNow();
            }}
          >
            Install app
          </button>
        </Buttons>
      </Frame>
    );
  }
  if (!waited) return null;
  return (
    <Frame label="Install SmartSeller">
      <Text title="Get SmartSeller on your phone" body={'Tap ⋮ at the top right of your browser, then "Add to Home screen" or "Install app".'} />
      <Buttons>
        <button type="button" className="btn btn-primary" onClick={onNotNow}>Got it</button>
      </Buttons>
    </Frame>
  );
}
