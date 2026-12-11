"use client";

// The bell and its list (MOBILE_APP_UI_SPEC §4). Phone top bar below lg, sidebar header
// from lg. Under 768 px the list is a full-screen sheet; above it a popover.

import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { usePathname, useRouter } from "next/navigation";
import type { NotificationRow } from "@/lib/api";
import { IconBell } from "@/components/pets/PetIcons";
import { markAllRead, refreshNotifications, showOlder, useNotifications } from "./notificationsStore";
import { Empty, Footer, Row, usePhone } from "./BellParts";
import { dayBucket } from "./when";

const OPEN_PARAM = "notifications";
const FOCUSABLE = 'a[href], button:not([disabled]), [tabindex]:not([tabindex="-1"])';

/** A bell row only ever links inside the CRM. */
export default function NotificationBell({ placement }: { placement: "bar" | "sidebar" }) {
  const { unread } = useNotifications();
  const [open, setOpen] = useState(false);
  const btn = useRef<HTMLButtonElement>(null);
  const pathname = usePathname();
  const router = useRouter();

  // ?notifications=open (the quiet-hours summary push) opens the visible bell once.
  useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    if (params.get(OPEN_PARAM) !== "open") return;
    const desktop = window.matchMedia("(min-width: 1024px)").matches;
    if (desktop !== (placement === "sidebar")) return;
    setOpen(true);
    params.delete(OPEN_PARAM);
    const q = params.toString();
    router.replace(q ? `${pathname}?${q}` : pathname, { scroll: false });
  }, [placement, pathname, router]);

  const close = useCallback(() => {
    setOpen(false);
    btn.current?.focus();
  }, []);

  const label = unread > 0 ? `Notifications, ${unread} unread` : "Notifications";
  const onInk =
    placement === "bar"
      ? "-my-1 grid h-11 w-11 shrink-0 place-items-center rounded-full text-slate-300 transition-colors hover:bg-white/10"
      : "hit-44 grid h-9 w-9 shrink-0 place-items-center rounded-lg text-slate-400 transition-colors hover:bg-white/5 hover:text-slate-200";

  return (
    <>
      <button
        ref={btn}
        type="button"
        aria-label={label}
        aria-haspopup="dialog"
        aria-expanded={open}
        title="Notifications"
        onClick={() => {
          if (open) return close();
          setOpen(true);
          void refreshNotifications();
        }}
        className={`relative ${onInk}`}
      >
        <IconBell className="h-5 w-5" />
        {unread > 0 && (
          <span
            aria-hidden
            className={`absolute ${placement === "bar" ? "right-1.5 top-1.5" : "-right-0.5 -top-0.5"} grid h-[18px] min-w-[18px] place-items-center rounded-full px-1 text-[10px] font-bold leading-none text-white tabular-nums`}
            style={{ backgroundColor: "var(--badge-danger)", boxShadow: "0 0 0 2px var(--bg-sidebar)" }}
          >
            {unread > 9 ? "9+" : unread}
          </span>
        )}
      </button>
      {open && <Panel anchor={btn} placement={placement} onClose={close} />}
    </>
  );
}

function Panel({
  anchor,
  placement,
  onClose,
}: {
  anchor: React.RefObject<HTMLButtonElement | null>;
  placement: "bar" | "sidebar";
  onClose: () => void;
}) {
  const { rows, unread, status, more } = useNotifications();
  const panel = useRef<HTMLDivElement>(null);
  const title = useRef<HTMLHeadingElement>(null);
  const [sheet, setSheet] = useState(true);
  const [pos, setPos] = useState<React.CSSProperties>({});
  const [olderBusy, setOlderBusy] = useState(false);
  const [markError, setMarkError] = useState(false);
  const phone = usePhone();

  useLayoutEffect(() => {
    const place = () => {
      const phone = window.innerWidth < 768;
      setSheet(phone);
      const r = anchor.current?.getBoundingClientRect();
      if (phone || !r) return setPos({});
      if (placement === "sidebar") {
        const aside = anchor.current?.closest("aside")?.getBoundingClientRect();
        setPos({ left: (aside?.right ?? r.right) + 8, top: 16 });
      } else {
        setPos({ right: Math.max(8, window.innerWidth - r.right), top: r.bottom + 8 });
      }
    };
    place();
    window.addEventListener("resize", place);
    return () => window.removeEventListener("resize", place);
  }, [anchor, placement]);

  // Focus in, Tab stays inside, Esc closes; the sheet locks the page scroll.
  useEffect(() => {
    title.current?.focus();
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") return onClose();
      if (e.key !== "Tab" || !panel.current) return;
      const items = Array.from(panel.current.querySelectorAll<HTMLElement>(FOCUSABLE));
      if (items.length === 0) return;
      const first = items[0];
      const last = items[items.length - 1];
      const a = document.activeElement;
      if (!panel.current.contains(a) || (e.shiftKey ? a === first || a === title.current : a === last)) {
        e.preventDefault();
        (e.shiftKey ? last : first).focus();
      }
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [onClose]);
  useEffect(() => {
    if (!sheet) return;
    const prev = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => {
      document.body.style.overflow = prev;
    };
  }, [sheet]);

  const groups: { key: string; label: string; items: NotificationRow[] }[] = [
    { key: "today", label: "Today", items: [] },
    { key: "yesterday", label: "Yesterday", items: [] },
    { key: "earlier", label: "Earlier", items: [] },
  ];
  for (const r of rows) groups.find((g) => g.key === dayBucket(r.created_at))!.items.push(r);

  const frame: React.CSSProperties = { backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" };

  const body = (
    <div
      ref={panel}
      role="dialog"
      aria-modal="true"
      aria-labelledby="bell-title"
      data-bell-panel
      className={
        sheet
          ? "fixed inset-0 z-[100] flex flex-col pt-[env(safe-area-inset-top)] pb-[env(safe-area-inset-bottom)] animate-fade-up"
          : "fixed z-[100] flex w-[380px] max-h-[min(560px,80dvh)] flex-col overflow-hidden rounded-2xl shadow-2xl"
      }
      style={{ ...frame, ...(sheet ? { height: "100dvh", border: "none" } : pos) }}
    >
      <div className="flex h-14 shrink-0 items-center gap-2 pl-4 pr-2" style={{ borderBottom: "1px solid var(--border-soft)" }}>
        <h2 id="bell-title" ref={title} tabIndex={-1} className="mr-auto text-[17px] font-semibold outline-none" style={{ color: "var(--text-primary)" }}>
          Notifications
        </h2>
        {unread > 0 && (
          <button
            type="button"
            className="min-h-11 rounded-lg px-2 text-sm font-semibold hover:bg-(--bg-hover)"
            style={{ color: "var(--brand-text)" }}
            onClick={async () => setMarkError(!(await markAllRead()))}
          >
            Mark all read
          </button>
        )}
        {sheet && (
          <button
            type="button"
            aria-label="Close"
            onClick={onClose}
            className="grid h-11 w-11 place-items-center rounded-full hover:bg-(--bg-hover)"
            style={{ color: "var(--text-secondary)" }}
          >
            <svg className="h-5 w-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2} aria-hidden>
              <path strokeLinecap="round" strokeLinejoin="round" d="M6 6l12 12M18 6L6 18" />
            </svg>
          </button>
        )}
      </div>
      {markError && (
        <p role="status" className="px-4 pt-2 text-[13px]" style={{ color: "var(--danger)" }}>
          Couldn&apos;t mark them read. Try again.
        </p>
      )}

      <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain">
        {status === "loading" || status === "idle" ? (
          <ul aria-label="Loading">
            {[0, 1, 2, 3].map((i) => (
              <li key={i} className="flex gap-3 px-4 py-3">
                <span className="skeleton-line h-9 w-9 shrink-0 rounded-full" />
                <span className="flex-1 space-y-2 pt-1">
                  <span className="skeleton-line block h-3.5 w-3/5" />
                  <span className="skeleton-line block h-3 w-4/5" />
                </span>
              </li>
            ))}
          </ul>
        ) : status === "error" ? (
          <div className="flex flex-col items-center gap-3 px-6 py-12 text-center">
            <p className="text-sm" style={{ color: "var(--text-secondary)" }}>Couldn&apos;t load notifications.</p>
            <button type="button" className="btn btn-secondary sm:min-h-11" onClick={() => void refreshNotifications()}>
              Try again
            </button>
          </div>
        ) : rows.length === 0 ? (
          <Empty phone={phone} />
        ) : (
          <>
            {groups
              .filter((g) => g.items.length > 0)
              .map((g) => (
                <section key={g.key} aria-label={g.label}>
                  <h3
                    className="sticky top-0 z-10 px-4 py-1.5 text-[11px] font-semibold uppercase tracking-wider"
                    style={{ backgroundColor: "var(--bg-card)", color: "var(--text-muted)" }}
                  >
                    {g.label}
                  </h3>
                  <ul>
                    {g.items.map((n) => (
                      <Row key={n.id} n={n} onOpen={onClose} />
                    ))}
                  </ul>
                </section>
              ))}
            {more && (
              <div className="flex justify-center px-4 py-3">
                <button
                  type="button"
                  className="btn btn-ghost btn-sm min-h-11"
                  disabled={olderBusy}
                  aria-busy={olderBusy}
                  onClick={async () => {
                    setOlderBusy(true);
                    await showOlder();
                    setOlderBusy(false);
                  }}
                >
                  {olderBusy ? "Loading…" : "Show older"}
                </button>
              </div>
            )}
          </>
        )}
      </div>

      <Footer phone={phone} onClose={onClose} />
    </div>
  );

  return createPortal(
    <>
      {!sheet && <div className="fixed inset-0 z-[99]" aria-hidden onClick={onClose} />}
      {body}
    </>,
    document.body,
  );
}

