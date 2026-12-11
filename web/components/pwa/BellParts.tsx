"use client";

// The bell list's row, empty state and footer (MOBILE_APP_UI_SPEC §4.4–§4.5), plus the
// "this browser gets pings?" check they share.

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { notifyApi, type ApiError, type NotificationRow, type NotifySettingsView } from "@/lib/api";
import { safeAppPath } from "@/lib/appPath";
import Spinner from "@/components/Spinner";
import { IconBell } from "@/components/pets/PetIcons";
import { markOneRead } from "./notificationsStore";
import { usePushState } from "./usePushState";
import { turnOnWithTest } from "./PhoneRow";
import { shortWhen } from "./when";
import type { TestResult } from "./pushClient";

const SETTINGS_HREF = "/settings#notifications";

/** A bell row only ever links inside the CRM (lib/appPath.ts). */
const safeHref = (u: string) => safeAppPath(u) ?? "/";

const NOT_PINGED: Record<string, string> = {
  quiet: "Not pinged: quiet hours",
  disabled: "Not pinged: this ping is off",
  no_device: "Not pinged: no phone set up",
};

type Tone = { bg: string; fg: string; d: string };
const CHAT = "M7.9 20A9 9 0 1 0 4 16.1L2 22Z";
const TONES: Record<string, Tone> = {
  waiting: { bg: "var(--info-soft)", fg: "var(--info)", d: CHAT },
  every_message: { bg: "var(--bg-hover)", fg: "var(--text-muted)", d: CHAT },
  order: { bg: "var(--success-soft)", fg: "var(--success)", d: "M4 2v20l2-1 2 1 2-1 2 1 2-1 2 1 2-1 2 1V2l-2 1-2-1-2 1-2-1-2 1-2-1-2 1ZM16 8H8M16 12H8M13 16H8" },
  hot_lead: { bg: "var(--warn-soft)", fg: "var(--warn)", d: "M8.5 14.5A2.5 2.5 0 0 0 11 12c0-1.38-.5-2-1-3-1.07-2.14-.22-4.05 2-6 .5 2.5 2 4.9 4 6.5 2 1.6 3 3.5 3 5.5a7 7 0 1 1-14 0c0-1.15.43-2.29 1-3a2.5 2.5 0 0 0 2.5 2.5Z" },
  complaint: { bg: "var(--danger-soft)", fg: "var(--danger)", d: "M12 8v4M12 16h.01M22 12a10 10 0 1 1-20 0 10 10 0 0 1 20 0Z" },
  bot_stopped: { bg: "var(--danger-soft)", fg: "var(--danger)", d: "M10 15V9M14 15V9M22 12a10 10 0 1 1-20 0 10 10 0 0 1 20 0Z" },
  summary: { bg: "var(--brand-soft)", fg: "var(--brand-text)", d: "M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z" },
};
const DEFAULT_TONE: Tone = { bg: "var(--bg-hover)", fg: "var(--text-muted)", d: CHAT };

export function Row({ n, onOpen }: { n: NotificationRow; onOpen: () => void }) {
  const t = TONES[n.event] ?? DEFAULT_TONE;
  const unread = !n.read_at;
  const notPinged = !n.pushed_at && n.suppressed_reason ? NOT_PINGED[n.suppressed_reason] : undefined;
  return (
    <li>
      <Link
        href={safeHref(n.url)}
        onClick={() => {
          markOneRead(n.id);
          onOpen();
        }}
        className="flex min-h-16 gap-3 px-4 py-3 outline-none transition-colors hover:bg-(--bg-hover) focus-visible:bg-(--bg-hover) focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-(--brand)"
      >
        <span aria-hidden className="grid h-9 w-9 shrink-0 place-items-center rounded-full" style={{ backgroundColor: t.bg, color: t.fg }}>
          <svg className="h-[18px] w-[18px]" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" strokeLinejoin="round">
            <path d={t.d} />
          </svg>
        </span>
        <span className="min-w-0 flex-1">
          <span className={`block truncate text-sm ${unread ? "font-semibold" : "font-normal"}`} style={{ color: "var(--text-primary)" }}>
            {n.title}
          </span>
          {n.body && (
            <span className="line-clamp-2 block text-[13px]" style={{ color: "var(--text-secondary)" }}>
              {n.body}
            </span>
          )}
          <span className="mt-0.5 block text-xs" style={{ color: "var(--text-muted)" }}>
            {shortWhen(n.created_at)}
            {notPinged ? ` · ${notPinged}` : ""}
          </span>
        </span>
        {unread && (
          <>
            <span className="sr-only">Unread</span>
            <span aria-hidden className="mt-1.5 h-2 w-2 shrink-0 rounded-full" style={{ backgroundColor: "var(--badge-brand)" }} />
          </>
        )}
      </Link>
    </li>
  );
}

/** Whether this browser gets pings, for the empty state and the footer. */
export function usePhone() {
  const [view, setView] = useState<NotifySettingsView | null>(null);
  const [unavailable, setUnavailable] = useState(false);
  const load = useCallback(() => {
    notifyApi
      .settings()
      .then((v) => {
        setView(v);
        setUnavailable(!v.enabled);
      })
      .catch((e: ApiError) => setUnavailable(e.status === 503));
  }, []);
  useEffect(load, [load]);
  const push = usePushState(view, unavailable);
  return { view, push, load };
}

function TurnOn({ view, onDone, primary }: { view: NotifySettingsView | null; onDone: () => void; primary?: boolean }) {
  const [busy, setBusy] = useState(false);
  const [line, setLine] = useState<TestResult | null>(null);
  return (
    <div className="space-y-2">
      <button
        type="button"
        className={`btn ${primary ? "btn-primary" : "btn-secondary"} sm:min-h-11`}
        disabled={busy}
        aria-busy={busy}
        onClick={async () => {
          setBusy(true);
          setLine(null);
          const first = Notification.permission === "default";
          const r = await turnOnWithTest(view, first);
          setBusy(false);
          if (r === "blocked") setLine({ tone: "warn", text: "Notifications are blocked. Open Notification settings to turn them back on." });
          else if (r) setLine(r);
          onDone();
        }}
      >
        {busy && <Spinner />}
        {busy ? "Turning on…" : primary ? "Turn on notifications on this phone" : "Turn on"}
      </button>
      {line && (
        <p role="status" className="text-[13px]" style={{ color: line.tone === "success" ? "var(--success)" : line.tone === "warn" ? "var(--warn)" : "var(--danger)" }}>
          {line.text}
        </p>
      )}
    </div>
  );
}

const OFF_STATES = new Set(["off", "stopped"]);

export type Phone = ReturnType<typeof usePhone>;

export function Empty({ phone }: { phone: Phone }) {
  const { view, push, load } = phone;
  return (
    <div className="flex flex-col items-center gap-2 px-6 py-12 text-center">
      <IconBell className="h-8 w-8 opacity-60" />
      <p className="text-[15px] font-semibold" style={{ color: "var(--text-primary)" }}>You&apos;re all caught up</p>
      <p className="text-[13px]" style={{ color: "var(--text-secondary)" }}>When a customer needs you, it shows here.</p>
      {OFF_STATES.has(push.state) && (
        <div className="pt-2">
          <TurnOn view={view} primary onDone={() => { load(); push.refresh(); }} />
        </div>
      )}
    </div>
  );
}

export function Footer({ phone, onClose }: { phone: Phone; onClose: () => void }) {
  const { view, push, load } = phone;
  return (
    <div className="shrink-0 space-y-2 px-4 py-2" style={{ borderTop: "1px solid var(--border-soft)" }}>
      {OFF_STATES.has(push.state) && (
        <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
          <p className="text-[13px]" style={{ color: "var(--text-muted)" }}>Pings are off on this phone.</p>
          <TurnOn view={view} onDone={() => { load(); push.refresh(); }} />
        </div>
      )}
      <Link
        href={SETTINGS_HREF}
        onClick={onClose}
        className="flex min-h-11 items-center text-sm font-semibold"
        style={{ color: "var(--brand-text)" }}
      >
        Notification settings
      </Link>
    </div>
  );
}
