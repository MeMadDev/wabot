"use client";

// Find a business from any admin page (ADMIN_UX_AUDIT §3.6). `sidebar`: a field at the top of
// the desktop sidebar with a results dropdown. `topbar`: a search icon in the mobile bar that
// opens a full-screen sheet. ⌘K / Ctrl K / "/" go to whichever of the two is on screen.

import { useCallback, useEffect, useId, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { formatPhone } from "@/lib/customerDisplay";
import { accessInputFor, accessSummary } from "@/lib/adminStatus";
import {
  businessHref,
  businessesSearchHref,
  loadAdminBusinesses,
  searchBusinesses,
  type AdminBusiness,
} from "@/lib/adminSearch";
import Modal from "@/components/Modal";
import StatusBadge from "@/components/StatusBadge";

const MAX_RESULTS = 8;

/** The shared read: cached for the session, read again on open once older than a minute. */
function useBusinesses() {
  const [list, setList] = useState<AdminBusiness[] | null>(null);
  const [error, setError] = useState(false);
  const refresh = useCallback(() => {
    setError(false);
    loadAdminBusinesses()
      .then((d) => setList(d.businesses))
      .catch(() => setError(true));
  }, []);
  return { list, error, refresh };
}

const isTyping = (el: Element | null) =>
  !!el && (el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement || el instanceof HTMLSelectElement || (el as HTMLElement).isContentEditable);

/** ⌘K / Ctrl K anywhere, or "/" outside a text field, calls `go` when `visible()` is true. */
function useHotkey(go: () => void, visible: () => boolean) {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const combo = (e.metaKey || e.ctrlKey) && !e.altKey && e.key.toLowerCase() === "k";
      const slash = e.key === "/" && !e.metaKey && !e.ctrlKey && !e.altKey && !isTyping(document.activeElement);
      if ((combo || slash) && visible()) {
        e.preventDefault();
        go();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [go, visible]);
}

/** Query + highlighted row + keyboard handling, shared by the dropdown and the sheet. */
function useResults(list: AdminBusiness[] | null, onDone: () => void) {
  const router = useRouter();
  const [q, setQ] = useState("");
  const [active, setActive] = useState(0);
  const results = useMemo(() => (list && q.trim() ? searchBusinesses(q, list).slice(0, MAX_RESULTS) : []), [list, q]);
  const open = (href: string) => {
    onDone();
    setQ("");
    router.push(href);
  };
  const onKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === "ArrowDown" && results.length) {
      e.preventDefault();
      setActive((a) => (a + 1) % results.length);
    } else if (e.key === "ArrowUp" && results.length) {
      e.preventDefault();
      setActive((a) => (a - 1 + results.length) % results.length);
    } else if (e.key === "Enter" && q.trim()) {
      e.preventDefault();
      const hit = results[active];
      open(hit ? businessHref(hit.user.id) : businessesSearchHref(q));
    }
  };
  const change = (v: string) => {
    setQ(v);
    setActive(0);
  };
  return { q, change, results, active, setActive, open, onKeyDown };
}

function SearchIcon({ className = "h-4 w-4" }: { className?: string }) {
  return (
    <svg className={className} fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2} aria-hidden>
      <circle cx="11" cy="11" r="7" />
      <path strokeLinecap="round" d="M20 20l-3.5-3.5" />
    </svg>
  );
}

function ResultList({
  listId,
  r,
  list,
  error,
  retry,
  tall,
}: {
  listId: string;
  r: ReturnType<typeof useResults>;
  list: AdminBusiness[] | null;
  error: boolean;
  retry: () => void;
  tall?: boolean;
}) {
  const rowH = tall ? "min-h-14" : "min-h-11";
  if (error) {
    return (
      <div className="px-3 py-3 text-sm" style={{ color: "var(--text-secondary)" }}>
        Couldn&apos;t load businesses.{" "}
        <button type="button" onClick={retry} className="inline-flex min-h-11 items-center font-semibold underline" style={{ color: "var(--brand)" }}>
          Try again
        </button>
      </div>
    );
  }
  if (!list) {
    return (
      <div className="space-y-2 p-2" aria-label="Loading businesses">
        {[0, 1, 2].map((i) => (
          <div key={i} className={`${rowH} animate-pulse rounded-lg`} style={{ backgroundColor: "var(--bg-hover)" }} />
        ))}
      </div>
    );
  }
  return (
    <>
      {r.results.length === 0 ? (
        <p className="px-3 py-4 text-sm" style={{ color: "var(--text-muted)" }}>
          No business matches &ldquo;{r.q.trim()}&rdquo;.
        </p>
      ) : (
        <ul id={listId} role="listbox" aria-label="Businesses" className="p-1">
          {r.results.map((b, i) => {
            const access = accessSummary(accessInputFor(b.user, b.ws));
            const sub = [b.numbers[0] ? formatPhone(b.numbers[0]) : "", b.name ? b.user.email : ""].filter(Boolean).join(" · ");
            return (
              <li key={b.user.id} id={`${listId}-${i}`} role="option" aria-selected={i === r.active}>
                <Link
                  href={businessHref(b.user.id)}
                  tabIndex={-1}
                  onMouseEnter={() => r.setActive(i)}
                  onClick={(e) => {
                    e.preventDefault();
                    r.open(businessHref(b.user.id));
                  }}
                  className={`flex ${rowH} items-center gap-3 rounded-lg px-3 py-2`}
                  style={{
                    backgroundColor: i === r.active ? "var(--bg-hover)" : undefined,
                    boxShadow: i === r.active ? "inset 2px 0 0 var(--brand)" : undefined,
                  }}
                >
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-sm font-semibold" style={{ color: "var(--text-primary)" }}>
                      {b.name || b.user.email}
                    </span>
                    {sub && (
                      <span className="block truncate text-xs" style={{ color: "var(--text-muted)" }}>
                        {sub}
                      </span>
                    )}
                  </span>
                  <StatusBadge tone={access.tone} className="max-w-[45%] truncate">{access.label}</StatusBadge>
                </Link>
              </li>
            );
          })}
        </ul>
      )}
      <Link
        href={businessesSearchHref(r.q)}
        onClick={(e) => {
          e.preventDefault();
          r.open(businessesSearchHref(r.q));
        }}
        className="flex min-h-11 items-center px-3 text-xs font-semibold"
        style={{ color: "var(--brand)", borderTop: "1px solid var(--border-soft)" }}
      >
        See all results in Businesses
      </Link>
    </>
  );
}

export default function AdminSearch({ variant }: { variant: "sidebar" | "topbar" }) {
  return variant === "sidebar" ? <SidebarSearch /> : <TopbarSearch />;
}

function SidebarSearch() {
  const { list, error, refresh } = useBusinesses();
  const [open, setOpen] = useState(false);
  const input = useRef<HTMLInputElement>(null);
  const wrap = useRef<HTMLDivElement>(null);
  const listId = useId();
  const r = useResults(list, () => {
    setOpen(false);
    input.current?.blur();
  });

  const focus = useCallback(() => input.current?.focus(), []);
  const visible = useCallback(() => !!input.current?.offsetParent, []);
  useHotkey(focus, visible);

  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => {
      if (!wrap.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", onDown);
    return () => document.removeEventListener("mousedown", onDown);
  }, [open]);

  const showList = open && !!r.q.trim();
  return (
    <div ref={wrap} className="relative">
      <label className="sr-only" htmlFor={`${listId}-input`}>Find a business</label>
      <div className="relative">
        <span className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2" style={{ color: "var(--text-muted)" }}>
          <SearchIcon />
        </span>
        <input
          ref={input}
          id={`${listId}-input`}
          type="text"
          role="combobox"
          aria-expanded={showList}
          aria-controls={listId}
          aria-activedescendant={showList && r.results.length ? `${listId}-${r.active}` : undefined}
          aria-autocomplete="list"
          autoComplete="off"
          placeholder="Find a business…"
          value={r.q}
          onFocus={() => {
            setOpen(true);
            refresh();
          }}
          onChange={(e) => {
            r.change(e.target.value);
            setOpen(true);
          }}
          onKeyDown={(e) => {
            if (e.key === "Escape") {
              e.preventDefault();
              if (r.q) r.change("");
              else input.current?.blur();
              setOpen(false);
              return;
            }
            r.onKeyDown(e);
          }}
          className="h-10 w-full rounded-xl pl-9 pr-12 text-sm"
          style={{ backgroundColor: "var(--bg-app)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
        />
        <kbd
          className="pointer-events-none absolute right-2 top-1/2 -translate-y-1/2 rounded-md px-1.5 py-0.5 font-sans text-[10px] font-semibold"
          style={{ color: "var(--text-muted)", border: "1px solid var(--border)" }}
          aria-hidden
        >
          ⌘K
        </kbd>
      </div>
      {showList && (
        <div
          className="absolute left-0 top-full z-50 mt-1 w-[26rem] max-w-[calc(100vw-2rem)] overflow-hidden rounded-xl shadow-xl"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
          <ResultList listId={listId} r={r} list={list} error={error} retry={refresh} />
        </div>
      )}
    </div>
  );
}

function TopbarSearch() {
  const { list, error, refresh } = useBusinesses();
  const [open, setOpen] = useState(false);
  const button = useRef<HTMLButtonElement>(null);
  const listId = useId();
  const close = useCallback(() => {
    setOpen(false);
    button.current?.focus();
  }, []);
  const r = useResults(list, () => setOpen(false));

  const show = useCallback(() => {
    setOpen(true);
    refresh();
  }, [refresh]);
  const visible = useCallback(() => !!button.current?.offsetParent && !open, [open]);
  useHotkey(show, visible);

  return (
    <>
      <button
        ref={button}
        type="button"
        onClick={show}
        aria-label="Find a business"
        className="grid h-11 w-11 place-items-center rounded-xl"
        style={{ color: "var(--text-secondary)" }}
      >
        <SearchIcon className="h-5 w-5" />
      </button>
      {open && (
        <Modal
          sheet
          label="Find a business"
          onClose={close}
          className="flex h-[100dvh] max-h-[100dvh] w-full flex-col overflow-hidden sm:h-auto sm:max-h-[80dvh] sm:max-w-lg sm:rounded-2xl"
          style={{ backgroundColor: "var(--bg-card)" }}
        >
          <div className="flex shrink-0 items-center gap-2 p-3" style={{ borderBottom: "1px solid var(--border-soft)" }}>
            <div className="relative min-w-0 flex-1">
              <span className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2" style={{ color: "var(--text-muted)" }}>
                <SearchIcon />
              </span>
              <input
                // The sheet mounts through a portal a render later, so focus on mount, not from an effect.
                autoFocus
                type="text"
                role="combobox"
                aria-label="Find a business"
                aria-expanded={!!r.q.trim()}
                aria-controls={listId}
                aria-activedescendant={r.q.trim() && r.results.length ? `${listId}-${r.active}` : undefined}
                aria-autocomplete="list"
                autoComplete="off"
                enterKeyHint="search"
                placeholder="Business, email or phone"
                value={r.q}
                onChange={(e) => r.change(e.target.value)}
                onKeyDown={r.onKeyDown}
                className="h-11 w-full rounded-xl pl-9 pr-3 text-base"
                style={{ backgroundColor: "var(--bg-app)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
              />
            </div>
            <button
              type="button"
              onClick={close}
              className="min-h-11 shrink-0 rounded-xl px-3 text-sm font-semibold"
              style={{ color: "var(--text-secondary)" }}
            >
              Close
            </button>
          </div>
          <div className="min-h-0 flex-1 overflow-y-auto">
            {r.q.trim() ? (
              <ResultList listId={listId} r={r} list={list} error={error} retry={refresh} tall />
            ) : (
              <p className="px-4 py-6 text-sm" style={{ color: "var(--text-muted)" }}>
                Type a shop name, an email or a WhatsApp number.
              </p>
            )}
          </div>
        </Modal>
      )}
    </>
  );
}
