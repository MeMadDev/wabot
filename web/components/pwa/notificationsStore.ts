"use client";

// One shared bell list for every mounted bell (phone top bar + desktop sidebar): fetched on
// mount, when the tab becomes visible, every 60 s while visible, and when the service
// worker reports a push (MOBILE_APP_UI_SPEC §4.6). Test pings never show in the bell.

import { useEffect, useSyncExternalStore } from "react";
import { notifyApi, type NotificationRow } from "@/lib/api";

const POLL_MS = 60_000;
export const PAGE_SIZE = 30;
const HIDDEN_EVENTS = new Set(["test"]);

type Snapshot = {
  rows: NotificationRow[];
  /** Unread (the server excludes test rows). */
  unread: number;
  status: "idle" | "loading" | "ready" | "error";
  /** The server has more rows than were asked for. */
  more: boolean;
};

let snap: Snapshot = { rows: [], unread: 0, status: "idle", more: false };
let limit = PAGE_SIZE;
let users = 0;
let timer: ReturnType<typeof setInterval> | undefined;
let inflight = 0;
const listeners = new Set<() => void>();

function set(next: Partial<Snapshot>) {
  snap = { ...snap, ...next };
  listeners.forEach((f) => f());
  setAppBadge(snap.unread);
}

function setAppBadge(n: number) {
  const nav = navigator as Navigator & { setAppBadge?: (n?: number) => Promise<void>; clearAppBadge?: () => Promise<void> };
  try {
    if (n > 0) nav.setAppBadge?.(n)?.catch(() => {});
    else nav.clearAppBadge?.()?.catch(() => {});
  } catch {}
}

export async function refreshNotifications(): Promise<void> {
  const call = ++inflight;
  if (snap.status === "idle" || snap.status === "error") set({ status: "loading" });
  try {
    const r = await notifyApi.list(limit);
    if (call !== inflight) return;
    const all = r.notifications ?? [];
    set({
      rows: all.filter((n) => !HIDDEN_EVENTS.has(n.event)),
      unread: Math.max(0, r.unread ?? 0), // the server leaves test rows out of this count
      status: "ready",
      more: all.length >= limit,
    });
  } catch {
    if (call === inflight) set({ status: snap.status === "ready" ? "ready" : "error" });
  }
}

export function showOlder(): Promise<void> {
  limit += PAGE_SIZE;
  return refreshNotifications();
}

export async function markAllRead(): Promise<boolean> {
  inflight++; // a list already on the way must not paint the old unread state back
  const before = snap;
  const now = new Date().toISOString();
  set({ unread: 0, rows: snap.rows.map((r) => (r.read_at ? r : { ...r, read_at: now })) });
  try {
    await notifyApi.markRead();
    return true;
  } catch {
    set({ unread: before.unread, rows: before.rows });
    return false;
  }
}

/** A tapped row: read at once here; the server call fails soft (an older server answers 400). */
export function markOneRead(id: string): void {
  const row = snap.rows.find((r) => r.id === id);
  if (!row || row.read_at) return;
  inflight++;
  const now = new Date().toISOString();
  set({ unread: Math.max(0, snap.unread - 1), rows: snap.rows.map((r) => (r.id === id ? { ...r, read_at: now } : r)) });
  notifyApi.markRead([id]).catch(() => {});
}

const onVisible = () => {
  if (document.visibilityState === "visible") void refreshNotifications();
};
const onSwMessage = (e: MessageEvent) => {
  if (e.data?.type === "push") void refreshNotifications();
};

function start() {
  void refreshNotifications();
  timer = setInterval(() => {
    if (document.visibilityState === "visible") void refreshNotifications();
  }, POLL_MS);
  document.addEventListener("visibilitychange", onVisible);
  navigator.serviceWorker?.addEventListener("message", onSwMessage);
}

function stop() {
  inflight++; // drop any answer still on the way
  clearInterval(timer);
  document.removeEventListener("visibilitychange", onVisible);
  navigator.serviceWorker?.removeEventListener("message", onSwMessage);
  snap = { rows: [], unread: 0, status: "idle", more: false };
  limit = PAGE_SIZE;
}

const subscribe = (f: () => void) => {
  listeners.add(f);
  return () => {
    listeners.delete(f);
  };
};
const SERVER_SNAP: Snapshot = { rows: [], unread: 0, status: "idle", more: false };

/** The bell list; polling runs while at least one bell is mounted. */
export function useNotifications(): Snapshot {
  useEffect(() => {
    if (users++ === 0) start();
    return () => {
      if (--users === 0) stop();
    };
  }, []);
  return useSyncExternalStore(subscribe, () => snap, () => SERVER_SNAP);
}
