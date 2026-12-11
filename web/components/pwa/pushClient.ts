// Browser side of owner push notifications (MOBILE_APP_PLAN §3, MOBILE_APP_UI_SPEC §2–§3):
// service-worker registration, the captured install prompt, platform detection, and
// subscribing / unsubscribing this browser. No React here; the hooks live in usePushState.ts.

import { notifyApi, type ApiError, type NotifySettingsView } from "@/lib/api";
import { isStorefrontHost } from "@/lib/host";
import { ymdIST } from "@/lib/ist";

export const SW_PATH = "/sw.js";
/** The settings card's line when the platform has notifications switched off (503 / enabled:false). */
export const NOT_AVAILABLE_YET = "Notifications are not available yet";

// localStorage keys (per browser).
const DEVICE_KEY = "ss.push.device"; // {id, endpoint} of this browser's device row
const OFF_KEY = "ss.push.off"; // "1" = the owner turned this phone off here
/** Sign-out never waits longer than this for the device API. */
const SIGN_OUT_CAP_MS = 4000;

/* ── Where the PWA runs ─────────────────────────────────────────────────── */

/** The CRM host only: never a <slug>.smartseller.in storefront. */
export function isCrmHost(): boolean {
  return typeof window !== "undefined" && !isStorefrontHost(window.location.host);
}

export function pushSupported(): boolean {
  return (
    typeof window !== "undefined" &&
    "serviceWorker" in navigator &&
    "PushManager" in window &&
    "Notification" in window
  );
}

export type Platform = {
  ios: boolean;
  /** iOS major*100+minor, e.g. 1604; 0 when not iOS or unknown. */
  iosVersion: number;
  android: boolean;
  /** Running as the installed app. */
  standalone: boolean;
  /** WhatsApp / Instagram / Facebook in-app browser or an Android webview. */
  inApp: boolean;
  /** iOS Chrome / Firefox / Edge (cannot install like Safari). */
  iosOtherBrowser: boolean;
  firefoxAndroid: boolean;
  /** Touch device narrower than the desktop shell (lg). */
  phoneOrTablet: boolean;
};

export function detectPlatform(): Platform {
  const ua = navigator.userAgent;
  // iPadOS reports itself as a Mac; touch points give it away.
  const ios = /iPhone|iPad|iPod/.test(ua) || (/Macintosh/.test(ua) && navigator.maxTouchPoints > 1);
  const m = ua.match(/OS (\d+)_(\d+)/) ?? ua.match(/Version\/(\d+)\.(\d+)/);
  const iosVersion = ios && m ? Number(m[1]) * 100 + Number(m[2]) : 0;
  const android = /Android/.test(ua);
  const standalone =
    window.matchMedia("(display-mode: standalone)").matches ||
    (navigator as Navigator & { standalone?: boolean }).standalone === true;
  return {
    ios,
    iosVersion,
    android,
    standalone,
    inApp: /WhatsApp|Instagram|FBAN|FBAV/.test(ua) || (android && /; wv\)/.test(ua)),
    iosOtherBrowser: ios && /CriOS|FxiOS|EdgiOS/.test(ua),
    firefoxAndroid: android && /Firefox/.test(ua),
    phoneOrTablet: window.matchMedia("(pointer: coarse)").matches && window.innerWidth < 1024,
  };
}

/** iPhone web push needs iOS 16.4+. */
export const IOS_PUSH_MIN = 1604;

/* ── Service worker + install prompt ────────────────────────────────────── */

type InstallEvent = Event & { prompt: () => Promise<void>; userChoice: Promise<{ outcome: "accepted" | "dismissed" }> };

let deferredInstall: InstallEvent | null = null;
let installed = false;
const installListeners = new Set<() => void>();
const emitInstall = () => installListeners.forEach((f) => f());

/** Subscribe to install-prompt changes (captured, used, app installed). */
export function onInstallChange(f: () => void): () => void {
  installListeners.add(f);
  return () => {
    installListeners.delete(f);
  };
}
export const canPromptInstall = () => deferredInstall !== null;
export const wasInstalled = () => installed;

/** Shows the browser's install sheet. true = the owner accepted. */
export async function promptInstall(): Promise<boolean> {
  const ev = deferredInstall;
  if (!ev) return false;
  deferredInstall = null;
  emitInstall();
  await ev.prompt();
  const { outcome } = await ev.userChoice;
  return outcome === "accepted";
}

let started = false;
/** Registers /sw.js and captures beforeinstallprompt. CRM host only; idempotent. */
export function startPwa(): void {
  if (started || !isCrmHost()) return;
  started = true;
  window.addEventListener("beforeinstallprompt", (e) => {
    e.preventDefault();
    deferredInstall = e as InstallEvent;
    emitInstall();
  });
  window.addEventListener("appinstalled", () => {
    installed = true;
    deferredInstall = null;
    emitInstall();
  });
  if ("serviceWorker" in navigator) {
    navigator.serviceWorker.register(SW_PATH, { scope: "/" }).catch(() => {});
  }
}

async function swRegistration(): Promise<ServiceWorkerRegistration> {
  const existing = await navigator.serviceWorker.getRegistration("/");
  if (existing) return existing;
  return navigator.serviceWorker.register(SW_PATH, { scope: "/" });
}

/* ── This browser's subscription ────────────────────────────────────────── */

type StoredDevice = { id: string; endpoint: string };

export function storedDevice(): StoredDevice | null {
  try {
    const v = JSON.parse(localStorage.getItem(DEVICE_KEY) ?? "null");
    return v && typeof v.id === "string" && typeof v.endpoint === "string" ? v : null;
  } catch {
    return null;
  }
}

export function turnedOffHere(): boolean {
  try {
    return localStorage.getItem(OFF_KEY) === "1";
  } catch {
    return false;
  }
}

export async function currentSubscription(): Promise<PushSubscription | null> {
  if (!pushSupported()) return null;
  const reg = await navigator.serviceWorker.getRegistration("/");
  return reg ? reg.pushManager.getSubscription() : null;
}

function keyBytes(base64url: string): Uint8Array<ArrayBuffer> {
  const pad = "=".repeat((4 - (base64url.length % 4)) % 4);
  const raw = atob((base64url + pad).replace(/-/g, "+").replace(/_/g, "/"));
  const out = new Uint8Array(new ArrayBuffer(raw.length));
  for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i);
  return out;
}

/** The server's key wins; NEXT_PUBLIC_VAPID_PUBLIC_KEY is the build-time fallback. */
export function vapidKey(view: Pick<NotifySettingsView, "vapid_public_key"> | null): string {
  return view?.vapid_public_key || process.env.NEXT_PUBLIC_VAPID_PUBLIC_KEY || "";
}

export type TurnOnResult =
  | { ok: true; deviceId: string }
  | { ok: false; reason: "denied" | "dismissed" | "unsupported" | "unavailable" | "failed"; message?: string };

/**
 * The "Turn on" flow. Call it straight from the click handler: the permission prompt
 * must be the first await (iOS drops the tap otherwise). Then subscribe, register the
 * device, and remember its id for "This phone" and logout.
 */
export async function turnOnThisDevice(view?: NotifySettingsView | null): Promise<TurnOnResult> {
  if (!pushSupported()) return { ok: false, reason: "unsupported" };
  let perm = Notification.permission;
  if (perm === "default") perm = await Notification.requestPermission();
  if (perm === "denied") return { ok: false, reason: "denied" };
  if (perm !== "granted") return { ok: false, reason: "dismissed" };
  try {
    const v = view ?? (await notifyApi.settings());
    const key = vapidKey(v);
    if (!v.enabled || !key) return { ok: false, reason: "unavailable", message: NOT_AVAILABLE_YET };
    const reg = await swRegistration();
    await navigator.serviceWorker.ready;
    let sub = await reg.pushManager.getSubscription();
    // A subscription made with another key (rotated VAPID) cannot be pushed to: renew it.
    const applicationServerKey = keyBytes(key);
    const current = sub?.options.applicationServerKey;
    if (sub && current && !sameBytes(new Uint8Array(current), applicationServerKey)) {
      await sub.unsubscribe();
      sub = null;
    }
    if (!sub) sub = await withTimeout(reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey }), SUBSCRIBE_TIMEOUT_MS);
    const device = await notifyApi.addDevice(sub.toJSON());
    localStorage.setItem(DEVICE_KEY, JSON.stringify({ id: device.id, endpoint: sub.endpoint }));
    localStorage.removeItem(OFF_KEY);
    return { ok: true, deviceId: device.id };
  } catch (e) {
    const err = e as ApiError;
    if (err.status === 503) return { ok: false, reason: "unavailable", message: NOT_AVAILABLE_YET };
    // 409 (another account's phone) and 400 (unsupported browser) carry an owner-readable line.
    return { ok: false, reason: "failed", message: err.status === 409 || err.status === 400 ? err.message : undefined };
  }
}

/** The browser's push service can stall (no network to it): give up and say so. */
const SUBSCRIBE_TIMEOUT_MS = 30_000;

function withTimeout<T>(p: Promise<T>, ms: number): Promise<T> {
  return Promise.race([p, new Promise<T>((_, reject) => setTimeout(() => reject(new Error("timeout")), ms))]);
}

function sameBytes(a: Uint8Array, b: Uint8Array): boolean {
  return a.length === b.length && a.every((x, i) => x === b[i]);
}

/**
 * "Turn off" and logout: delete this browser's device row (best effort, while the session
 * still exists) and drop the browser subscription. Never throws; bounded so a slow API
 * cannot hold up sign-out.
 */
export async function turnOffThisDevice(markOff = true): Promise<void> {
  if (typeof window === "undefined") return;
  const dev = storedDevice();
  const work = (async () => {
    if (dev) await notifyApi.removeDevice(dev.id).catch(() => {});
    const sub = await currentSubscription().catch(() => null);
    await sub?.unsubscribe().catch(() => false);
  })();
  await Promise.race([work, new Promise((r) => setTimeout(r, SIGN_OUT_CAP_MS))]);
  try {
    localStorage.removeItem(DEVICE_KEY);
    if (markOff) localStorage.setItem(OFF_KEY, "1");
    else localStorage.removeItem(OFF_KEY);
  } catch {}
}

/** Drop this browser's subscription and stored device (no API call: the session may be gone). */
export async function forgetThisBrowser(): Promise<void> {
  if (typeof window === "undefined") return;
  try {
    localStorage.removeItem(DEVICE_KEY);
  } catch {}
  const sub = await currentSubscription().catch(() => null);
  await sub?.unsubscribe().catch(() => false);
}

const NOTHING_TO_REMOVE = [404, 405, 503];

/**
 * Before a sign-out of every session (password reset): delete ALL the owner's devices in
 * one call while the session still exists, then drop this browser's subscription. Never
 * throws; capped so a slow API cannot hold up the reset. false = a network error, another
 * 5xx or the cap, so other phones may still get pings.
 */
export async function removeAllDevices(): Promise<boolean> {
  const work = notifyApi.removeAllDevices().then(
    () => true,
    // 404/405 = a server without this route yet, 503 = notifications unavailable: nothing to remove.
    (e) => NOTHING_TO_REMOVE.includes((e as ApiError).status ?? 0),
  );
  const removed = await Promise.race([work, new Promise<boolean>((r) => setTimeout(() => r(false), SIGN_OUT_CAP_MS))]);
  await forgetThisBrowser();
  return removed;
}

/** Forget this device locally (after the owner removed it from the list). */
export function forgetStoredDevice(id: string): void {
  if (storedDevice()?.id === id) {
    try {
      localStorage.removeItem(DEVICE_KEY);
    } catch {}
  }
}

/* ── Test ping ──────────────────────────────────────────────────────────── */

export type TestResult = { tone: "success" | "warn" | "danger"; text: string };

/** POST /api/notifications/test → the owner-facing line. Success only when sent ≥ 1. */
export async function sendTestPing(): Promise<TestResult> {
  try {
    const { sent } = await notifyApi.sendTest();
    if (sent >= 1) return { tone: "success", text: `Sent to ${sent} ${sent === 1 ? "device" : "devices"}. Check your phone.` };
    return { tone: "warn", text: "No device is set up yet. Turn on notifications on this phone first." };
  } catch (e) {
    const err = e as ApiError;
    if (err.status === 503) return { tone: "warn", text: `${NOT_AVAILABLE_YET}.` };
    if (err.status === 422 || err.status === 429) return { tone: "warn", text: sentence(err.message) };
    return { tone: "danger", text: "Couldn't send the test. Try again." };
  }
}

/** A server error line as a sentence: capital first letter, full stop. */
export function sentence(s: string): string {
  const t = (s || "").trim();
  if (!t) return "Couldn't send the test. Try again.";
  const c = t[0].toUpperCase() + t.slice(1);
  return /[.!?]$/.test(c) ? c : `${c}.`;
}

/* ── Snooze + "second day of use" (MOBILE_APP_UI_SPEC §2.1 rule 5, §2.5) ── */

const DAYS_KEY = "ss.pwa.days";
const SNOOZE_DAYS = 14;
export const MAX_AUTO_SHOWS = 3;

export const PROMPT_KEYS = {
  install: { snooze: "ss.pwa.install.snoozeUntil", count: "ss.pwa.install.dismissals" },
  push: { snooze: "ss.push.ask.snoozeUntil", count: "ss.push.ask.dismissals" },
} as const;
export type PromptKind = keyof typeof PROMPT_KEYS;

/** Records today (IST) and returns how many distinct days this browser has used the CRM. */
export function recordUseDay(): number {
  try {
    const days: string[] = JSON.parse(localStorage.getItem(DAYS_KEY) ?? "[]");
    const today = ymdIST();
    if (!days.includes(today)) days.push(today);
    localStorage.setItem(DAYS_KEY, JSON.stringify(days.slice(-10)));
    return days.length;
  } catch {
    return 0;
  }
}

export function promptAllowed(kind: PromptKind): boolean {
  try {
    const k = PROMPT_KEYS[kind];
    const until = Number(localStorage.getItem(k.snooze) ?? 0);
    const count = Number(localStorage.getItem(k.count) ?? 0);
    return Date.now() > until && count < MAX_AUTO_SHOWS;
  } catch {
    return false;
  }
}

/** Snooze for 14 days; `dismissed` (a "Not now") also counts toward the 3-ask cap. */
export function snoozePrompt(kind: PromptKind, dismissed = true): void {
  try {
    const k = PROMPT_KEYS[kind];
    localStorage.setItem(k.snooze, String(Date.now() + SNOOZE_DAYS * 86_400_000));
    if (dismissed) localStorage.setItem(k.count, String(Number(localStorage.getItem(k.count) ?? 0) + 1));
  } catch {}
}

/** The current URL, for "Copy link". */
export async function copyCurrentLink(): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(window.location.href);
    return true;
  } catch {
    return false;
  }
}
