"use client";

import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useParams } from "next/navigation";
import { api, type ConversationSummary, type Product, type StoredMessage } from "@/lib/api";
import Alert from "@/components/Alert";
import WatchHowChip from "@/components/onboarding/WatchHowChip";

function StatusTick({ status, reason }: { status?: string; reason?: string }) {
  switch (status) {
    case "read":
      return <span className="text-sky-400" title="Read">✓✓</span>;
    case "delivered":
      return <span style={{ color: "var(--wa-chat-time)" }} title="Delivered">✓✓</span>;
    case "failed":
      return (
        <span className="cursor-help text-red-400" title={reason ? `Failed: ${reason}` : "Failed"}>⚠</span>
      );
    case "sent":
      return <span style={{ color: "var(--wa-chat-time)" }} title="Sent">✓</span>;
    default:
      return null;
  }
}

// WhatsApp's default avatar for an unsaved contact: a person silhouette on a
// neutral circle (theme-aware via --wa-chat-avatar).
function Avatar({ size = 40 }: { size?: number }) {
  return (
    <span
      className="grid shrink-0 place-items-center overflow-hidden rounded-full"
      style={{ width: size, height: size, backgroundColor: "var(--wa-chat-avatar)" }}
      aria-hidden
    >
      <svg width={size * 0.6} height={size * 0.6} viewBox="0 0 24 24" fill="#ffffff">
        <path d="M12 12a5 5 0 100-10 5 5 0 000 10zm0 2.5c-5.2 0-9.5 2.7-9.5 6V23h19v-2.5c0-3.3-4.3-6-9.5-6z" />
      </svg>
    </span>
  );
}

/* ── WhatsApp-style time formatting ──────────────────────────────────────── */

const sameDay = (a: Date, b: Date) => a.toDateString() === b.toDateString();

function bubbleTime(iso: string): string {
  return new Date(iso).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
}

// Conversation-list timestamp: time today, "Yesterday", else a short date.
function listTime(iso: string): string {
  const d = new Date(iso);
  const now = new Date();
  if (sameDay(d, now)) return bubbleTime(iso);
  const yest = new Date(now);
  yest.setDate(now.getDate() - 1);
  if (sameDay(d, yest)) return "Yesterday";
  return d.toLocaleDateString([], { day: "2-digit", month: "2-digit", year: "2-digit" });
}

// Date-separator chip label between day groups in the thread.
function dayLabel(iso: string): string {
  const d = new Date(iso);
  const now = new Date();
  if (sameDay(d, now)) return "Today";
  const yest = new Date(now);
  yest.setDate(now.getDate() - 1);
  if (sameDay(d, yest)) return "Yesterday";
  return d.toLocaleDateString([], { day: "numeric", month: "long", year: "numeric" });
}

/* ── Per-conversation AI pause (wa-golive item 2) ─────────────────────────── */

// Auto-resume is a fixed 12h server-side (resume_minutes isn't wired yet), so the
// countdown = paused_at + 12h − now.
const PAUSE_MS = 12 * 60 * 60 * 1000;

// Human countdown: ">60m" → "1h 58m" (drops " 0m" on the hour), "≤60m" → "42m",
// "≤1m" → "<1m".
function formatRemaining(ms: number): string {
  if (ms <= 60_000) return "<1m";
  const totalMin = Math.round(ms / 60_000);
  if (totalMin <= 60) return `${totalMin}m`;
  const h = Math.floor(totalMin / 60);
  const m = totalMin % 60;
  return m === 0 ? `${h}h` : `${h}h ${m}m`;
}

// The auto-reply pill. Its own solid chip bg so it reads on both wallpapers. Full
// pill (label + countdown) ≥768px and always in full-screen; a 44px icon-only touch
// target on a phone in the in-page panel. Tap toggles immediately — no confirm.
function PausePill({
  paused,
  pausedAt,
  busy,
  fullScreen,
  nowTick,
  onToggle,
}: {
  paused: boolean;
  pausedAt?: string;
  busy: boolean;
  fullScreen: boolean;
  nowTick: number;
  onToggle: () => void;
}) {
  const countdown =
    paused && pausedAt
      ? formatRemaining(new Date(pausedAt).getTime() + PAUSE_MS - nowTick)
      : "";
  const tint = paused
    ? { backgroundColor: "var(--warn-soft)", color: "var(--warn)" }
    : { backgroundColor: "rgba(35,180,134,0.14)", color: "var(--live-green)" };
  const label = paused
    ? countdown
      ? `You're replying · ${countdown}`
      : "You're replying"
    : "Auto-reply on";
  const aria = paused
    ? `You're handling this chat. Auto-reply resumes in ${countdown || "a while"}. Tap to resume the assistant now.`
    : "Assistant is auto-replying. Tap to pause.";

  const glyph = busy ? (
    <svg className="h-3.5 w-3.5 shrink-0 animate-spin" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
      <path strokeLinecap="round" d="M12 3a9 9 0 109 9" />
    </svg>
  ) : paused ? (
    <svg className="h-3.5 w-3.5 shrink-0" viewBox="0 0 24 24" fill="currentColor" aria-hidden>
      <rect x="6" y="5" width="4" height="14" rx="1" />
      <rect x="14" y="5" width="4" height="14" rx="1" />
    </svg>
  ) : (
    <span
      className="h-2 w-2 shrink-0 rounded-full animate-pulse-dot"
      style={{ backgroundColor: "var(--live-green)" }}
      aria-hidden
    />
  );

  return (
    <>
      {/* Full pill — tablet/laptop, and always in the full-screen portal */}
      <button
        type="button"
        onClick={onToggle}
        disabled={busy}
        aria-label={aria}
        title={aria}
        className={`h-8 min-w-0 shrink items-center gap-1.5 rounded-full px-2.5 text-xs font-semibold transition-opacity ${
          fullScreen ? "inline-flex" : "hidden md:inline-flex"
        } ${busy ? "opacity-60" : ""}`}
        style={tint}
      >
        {glyph}
        <span className="truncate">{label}</span>
      </button>
      {/* Icon-only — phone, in-page panel (44px touch target) */}
      <button
        type="button"
        onClick={onToggle}
        disabled={busy}
        aria-label={aria}
        title={aria}
        className={`min-h-11 min-w-11 shrink place-items-center rounded-full transition-opacity ${
          fullScreen ? "hidden" : "grid md:hidden"
        } ${busy ? "opacity-60" : ""}`}
        style={tint}
      >
        {glyph}
      </button>
    </>
  );
}

export default function Conversations() {
  const { id } = useParams<{ id: string }>();
  const [convos, setConvos] = useState<ConversationSummary[] | null>(null);
  const [active, setActive] = useState<string | null>(null);
  const [messages, setMessages] = useState<StoredMessage[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [reply, setReply] = useState("");
  const [sending, setSending] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [fullScreen, setFullScreen] = useState(false);
  const endRef = useRef<HTMLDivElement>(null);
  const [quickReplies, setQuickReplies] = useState<{ name: string; text: string }[]>([]);
  const [products, setProducts] = useState<Product[]>([]);
  const [picker, setPicker] = useState<null | "replies" | "products">(null);
  const pickerRef = useRef<HTMLDivElement>(null);
  const [query, setQuery] = useState("");
  const [needsOnly, setNeedsOnly] = useState(false);
  const [source, setSource] = useState<"all" | "whatsapp" | "web" | "instagram">("all");
  // Per-conversation AI pause (wa-golive item 2). Reflected from the messages fetch on
  // load; the pill toggles it. paused_at anchors a fixed-12h auto-resume; nowTick drives
  // the once-a-minute countdown recompute; systemChip is the ephemeral in-thread feedback.
  const [botPaused, setBotPaused] = useState(false);
  const [pausedAt, setPausedAt] = useState<string | undefined>(undefined);
  const [toggling, setToggling] = useState(false);
  const [systemChip, setSystemChip] = useState<string | null>(null);
  const [nowTick, setNowTick] = useState(() => Date.now());

  // Deep-link support: a dashboard action like "1 customer waiting for a reply" lands
  // here with ?needs=1 so the list opens already filtered to who needs a reply; the
  // Instagram pillar links here with ?source=instagram to pre-select that channel. The
  // Daily Brief inbox lane (BRAIN_V2 S3) adds ?reply=<drafted text> → seed the reply box
  // (editable, never auto-sent; shows once a conversation is open). The Leads inbox
  // links with ?wa=<contact> to open that customer's thread directly.
  useEffect(() => {
    try {
      const params = new URLSearchParams(window.location.search);
      if (params.get("needs") === "1") setNeedsOnly(true);
      const s = params.get("source");
      if (s === "whatsapp" || s === "web" || s === "instagram") setSource(s);
      const rep = params.get("reply");
      if (rep) setReply(rep);
      const wa = params.get("wa");
      if (wa) setActive(wa);
    } catch {}
  }, []);

  // Close the insert picker on outside click.
  useEffect(() => {
    if (!picker) return;
    const onDown = (e: MouseEvent) => {
      if (pickerRef.current && !pickerRef.current.contains(e.target as Node)) setPicker(null);
    };
    document.addEventListener("mousedown", onDown);
    return () => document.removeEventListener("mousedown", onDown);
  }, [picker]);

  // Escape: close the picker first, then exit full-screen.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      if (picker) setPicker(null);
      else if (fullScreen) setFullScreen(false);
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [picker, fullScreen]);

  // Full-screen chat: lock the page behind the overlay.
  useEffect(() => {
    if (!fullScreen) return;
    const prev = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => {
      document.body.style.overflow = prev;
    };
  }, [fullScreen]);

  useEffect(() => {
    api.getBot(id)
      .then((b) =>
        setQuickReplies(
          (b.templates ?? [])
            .filter((t) => (t.type ?? "text") === "text" && (t.response ?? "").trim())
            .map((t) => ({ name: t.name, text: t.response as string })),
        ),
      )
      .catch(() => {});
    api.listCatalogue()
      .then((ps) => setProducts(ps.filter((p) => p.active !== false)))
      .catch(() => {});
  }, [id]);

  const productText = (p: Product) => {
    let s = p.name;
    if (p.price) s += ` — ${p.price}`;
    if (p.buy_url) s += `\n${p.buy_url}`;
    return s;
  };

  // Desktop (lg+) shows list + thread side by side, so auto-opening the first
  // conversation is helpful there. On mobile the list is hidden once a chat is
  // active, so auto-selecting would land owners inside a thread instead of on
  // their inbox — never auto-select below lg. Window-guarded for SSR safety;
  // re-checked on every load so refreshes never re-select on mobile either.
  const isDesktop = () =>
    typeof window !== "undefined" && window.matchMedia("(min-width: 1024px)").matches;

  const loadConvos = () =>
    api.listConversations(id)
      .then((c) => {
        setConvos(c);
        setActive((cur) => cur ?? (c.length > 0 && isDesktop() ? c[0].wa_id : null));
      })
      .catch((e) => setError(e.message));

  const loadMessages = (waId: string) =>
    api.conversationMessages(id, waId)
      .then((r) => {
        setMessages(r.messages);
        setBotPaused(r.bot_paused);
        setPausedAt(r.paused_at);
        setNowTick(Date.now()); // fresh "now" so an idle-then-opened thread's countdown isn't stale
      })
      .catch((e) => setError(e.message));

  // Manual refresh — reloads the conversation list and the open thread.
  const refresh = async () => {
    setRefreshing(true);
    setError(null);
    try {
      await loadConvos();
      if (active) await loadMessages(active);
    } finally {
      setRefreshing(false);
    }
  };

  useEffect(() => {
    loadConvos();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id]);

  useEffect(() => {
    // Reset per-thread pause + feedback so state never bleeds across conversations;
    // loadMessages then sets the real values from the server.
    setSystemChip(null);
    setBotPaused(false);
    setPausedAt(undefined);
    if (active) loadMessages(active);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id, active]);

  useEffect(() => {
    endRef.current?.scrollIntoView({ block: "end" });
  }, [messages, active, fullScreen, systemChip]);

  // Countdown: recompute the remaining pause once a minute; optimistically flip the pill
  // back to Active at expiry (the next load confirms). Cleared on unmount / thread switch
  // (pausedAt resets when the thread changes, which re-runs this effect).
  useEffect(() => {
    if (!botPaused || !pausedAt) return;
    const iv = setInterval(() => {
      const rem = new Date(pausedAt).getTime() + PAUSE_MS - Date.now();
      if (rem <= 0) {
        setBotPaused(false);
        setPausedAt(undefined);
      } else {
        setNowTick(Date.now());
      }
    }, 60_000);
    return () => clearInterval(iv);
  }, [botPaused, pausedAt]);

  const sendReply = async () => {
    if (!active || !reply.trim()) return;
    setSending(true);
    setError(null);
    try {
      await api.replyConversation(id, active, reply.trim());
      setReply("");
      await loadMessages(active);
      await loadConvos();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setSending(false);
    }
  };

  // Toggle the AI for THIS conversation. No confirm; the 200 response is the source of
  // truth for local state; feedback is an ephemeral system chip in the thread.
  const togglePause = async () => {
    if (!active || toggling) return;
    setToggling(true);
    setError(null);
    try {
      const r = await api.setConversationPause(id, active, !botPaused);
      setBotPaused(r.bot_paused);
      setPausedAt(r.paused_at);
      setNowTick(Date.now());
      if (r.bot_paused) {
        const rem = r.paused_at
          ? new Date(r.paused_at).getTime() + PAUSE_MS - Date.now()
          : PAUSE_MS;
        setSystemChip(
          `You took over — the assistant won't auto-reply here. Resumes in ${formatRemaining(rem)}.`,
        );
      } else {
        setSystemChip("Assistant is auto-replying again.");
      }
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setToggling(false);
    }
  };

  // Three kinds of contact, distinguished by the wa_id prefix: WhatsApp users (the
  // bare number), web-widget visitors ("web:<uuid>") and Instagram DMs ("ig:<id>").
  // Show each with a friendly label + source so the owner can tell them apart and filter.
  const isWeb = (waId: string) => waId.startsWith("web:");
  const isInstagram = (waId: string) => waId.startsWith("ig:");
  const displayName = (waId: string) =>
    isWeb(waId) ? `Web visitor · ${waId.slice(4, 10)}`
    : isInstagram(waId) ? `Instagram · ${waId.slice(3)}`
    : waId;
  // A "WhatsApp" contact is anything that isn't a tagged web/IG conversation.
  const channelOf = (waId: string) => (isWeb(waId) ? "web" : isInstagram(waId) ? "instagram" : "whatsapp");

  // Honest per-channel status: only WhatsApp is genuinely two-way. Web visitors are
  // anonymous + only reachable during their visit; Instagram manual-send isn't wired
  // yet, so both get a read-only composer rather than a dead reply box.
  const canReply = (waId: string) => !isWeb(waId) && !isInstagram(waId);
  const subline = (waId: string) =>
    isWeb(waId) ? "Web chat · one-way (can't message back)"
    : isInstagram(waId) ? "Instagram · read-only here"
    : "WhatsApp · 24-hour reply window";

  const ChannelChip = ({ waId }: { waId: string }) => (
    <span
      className="shrink-0 rounded px-1 py-0.5 text-[9px] font-bold"
      style={isInstagram(waId)
        ? { backgroundColor: "rgba(236,72,153,0.15)", color: "#ec4899" }
        : isWeb(waId)
        ? { backgroundColor: "rgba(59,130,246,0.15)", color: "#3b82f6" }
        : { backgroundColor: "rgba(37,211,102,0.15)", color: "#25D366" }}
    >
      {isInstagram(waId) ? "IG" : isWeb(waId) ? "WEB" : "WA"}
    </span>
  );

  const q = query.trim().toLowerCase();
  const visibleConvos = (convos ?? [])
    .filter((c) => (source === "all" ? true : channelOf(c.wa_id) === source))
    .filter((c) => !needsOnly || c.needs_attention) // "Needs reply" actually filters now
    .filter(
      (c) =>
        !q ||
        c.wa_id.toLowerCase().includes(q) ||
        (c.last_message ?? "").toLowerCase().includes(q),
    )
    .sort((a, b) => new Date(b.last_at).getTime() - new Date(a.last_at).getTime());

  // Counts for the filter chips.
  const waCount = (convos ?? []).filter((c) => channelOf(c.wa_id) === "whatsapp").length;
  const webCount = (convos ?? []).filter((c) => isWeb(c.wa_id)).length;
  const igCount = (convos ?? []).filter((c) => isInstagram(c.wa_id)).length;
  const needsCount = (convos ?? []).filter((c) => c.needs_attention).length;

  const hasInserts = quickReplies.length > 0 || products.length > 0;

  return (
    <div className="space-y-4">
      <WatchHowChip step="inbox" />
      {error && <Alert variant="error" dismissible onDismiss={() => setError(null)}>{error}</Alert>}

      {convos && convos.length === 0 && (
        <div
          className="rounded-2xl p-10 text-center"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
          <p className="text-sm" style={{ color: "var(--text-muted)" }}>
            No conversations yet. Share your bot link with customers to start chatting.
          </p>
        </div>
      )}

      {convos && convos.length > 0 && (
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-[300px_1fr]">
          {/* Contacts list — full width on mobile; hidden once a chat is open */}
          <div
            className={`${active ? "hidden lg:flex" : "flex"} flex-col rounded-2xl overflow-hidden`}
            style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)", maxHeight: "70dvh" }}
          >
            {/* Search + refresh + filters */}
            <div className="space-y-2 p-2" style={{ borderBottom: "1px solid var(--border-soft)" }}>
              <div className="flex gap-2">
                <div className="relative flex-1">
                  <svg
                    className="pointer-events-none absolute left-2.5 top-1/2 h-4 w-4 -translate-y-1/2"
                    style={{ color: "var(--text-muted)" }}
                    fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}
                  >
                    <path strokeLinecap="round" strokeLinejoin="round" d="M21 21l-4.35-4.35M11 18a7 7 0 100-14 7 7 0 000 14z" />
                  </svg>
                  <input
                    value={query}
                    onChange={(e) => setQuery(e.target.value)}
                    placeholder="Search by number…"
                    className="w-full rounded-xl py-2 pl-8 pr-3 text-sm focus:outline-none"
                    style={{ backgroundColor: "var(--bg-app)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
                  />
                </div>
                <button
                  type="button"
                  onClick={refresh}
                  disabled={refreshing}
                  title="Refresh conversations"
                  aria-label="Refresh conversations"
                  className="shrink-0 grid min-h-11 min-w-11 place-items-center rounded-xl px-2.5 transition-all hover:opacity-90 disabled:opacity-60 sm:min-h-0 sm:min-w-0"
                  style={{ backgroundColor: "var(--bg-app)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
                >
                  <svg
                    className={`h-4 w-4 ${refreshing ? "animate-spin" : ""}`}
                    fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}
                  >
                    <path strokeLinecap="round" strokeLinejoin="round" d="M4 4v5h.582m15.356 2A8.001 8.001 0 004.582 9m0 0H9m11 11v-5h-.581m0 0a8.003 8.003 0 01-15.357-2m15.357 2H15" />
                  </svg>
                </button>
              </div>
              {/* Channel — segmented control (the two kinds of customer) */}
              <div className="flex gap-0.5 rounded-xl p-0.5" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
                {([
                  ["all", "All", convos?.length ?? 0],
                  ["whatsapp", "WhatsApp", waCount],
                  ["web", "Web", webCount],
                  // Instagram only appears once there are IG conversations — keeps the
                  // control identical for WhatsApp-only workspaces (and the Meta reviewer).
                  ...(igCount > 0 ? [["instagram", "Instagram", igCount] as const] : []),
                ] as const).map(([key, label, count]) => {
                  const on = source === key;
                  return (
                    <button
                      key={key}
                      type="button"
                      onClick={() => setSource(key)}
                      className="min-h-11 flex-1 rounded-lg px-2 py-1.5 text-[11px] font-semibold transition-all duration-150 sm:min-h-0"
                      style={on
                        ? { backgroundColor: "var(--brand)", color: "#fff", boxShadow: "0 1px 2px rgba(0,0,0,0.15)" }
                        : { backgroundColor: "transparent", color: "var(--text-muted)" }}
                    >
                      {label}
                      <span className="ml-1 opacity-70">{count}</span>
                    </button>
                  );
                })}
              </div>
              {/* Needs reply — a real filter toggle (not a sort) */}
              <button
                type="button"
                onClick={() => setNeedsOnly((v) => !v)}
                className="flex min-h-11 w-full items-center justify-center gap-1.5 rounded-xl px-2 py-1.5 text-[11px] font-semibold transition-all duration-150 sm:min-h-0"
                style={needsOnly
                  ? { backgroundColor: "var(--warn-soft)", color: "var(--warn)", border: "1px solid var(--warn-border)" }
                  : { backgroundColor: "transparent", color: "var(--text-muted)", border: "1px solid var(--border)" }}
              >
                <span className="h-1.5 w-1.5 rounded-full" style={{ backgroundColor: needsOnly ? "var(--warn)" : "var(--text-muted)" }} />
                Needs reply
                {needsCount > 0 && <span className="rounded-full px-1.5 py-0.5 text-[9px] font-bold" style={{ backgroundColor: needsOnly ? "var(--warn)" : "var(--border)", color: needsOnly ? "#fff" : "var(--text-muted)" }}>{needsCount}</span>}
              </button>
            </div>

            {/* List — WhatsApp-style rows (avatar · name + time · preview); scrolls
                within the panel so the page never grows with more chats */}
            <div className="min-h-0 flex-1 space-y-0.5 overflow-y-auto p-1.5">
            {visibleConvos.length === 0 && (
              <p className="px-2 py-6 text-center text-xs" style={{ color: "var(--text-muted)" }}>
                No chats match “{query}”.
              </p>
            )}
            {visibleConvos.map((c) => (
              <button
                key={c.wa_id}
                onClick={() => setActive(c.wa_id)}
                className="flex w-full items-center gap-3 rounded-xl px-2.5 py-2 text-left transition-all"
                style={{
                  backgroundColor: active === c.wa_id ? "var(--brand-soft)" : "transparent",
                }}
              >
                <Avatar size={42} />
                <span className="min-w-0 flex-1">
                  <span className="flex items-baseline justify-between gap-2">
                    <span
                      className="truncate text-sm font-medium"
                      style={{ color: active === c.wa_id ? "var(--brand)" : "var(--text-primary)" }}
                    >
                      {displayName(c.wa_id)}
                    </span>
                    <span className="shrink-0 text-[11px] tabular-nums" style={{ color: c.needs_attention ? "var(--wa-green)" : "var(--text-muted)" }}>
                      {listTime(c.last_at)}
                    </span>
                  </span>
                  <span className="mt-0.5 flex items-center justify-between gap-2">
                    <span
                      className="truncate text-xs"
                      style={{ color: c.needs_attention && c.note ? "#5448d9" : "var(--text-muted)" }}
                    >
                      {c.needs_attention && c.note ? c.note : c.last_message}
                    </span>
                    <span className="flex shrink-0 items-center gap-1.5">
                      <ChannelChip waId={c.wa_id} />
                      {c.needs_attention && (
                        <span
                          className="h-2.5 w-2.5 rounded-full"
                          style={{ backgroundColor: "var(--wa-green)" }}
                          title="Needs reply"
                        />
                      )}
                    </span>
                  </span>
                </span>
              </button>
            ))}
            </div>
          </div>

          {/* Thread — styled as WhatsApp itself (wallpaper, tails, date chips);
              theme-aware via the --wa-chat-* vars. Full-screen mode covers the
              whole viewport for a WhatsApp-Web-like reading/reply surface. It
              renders through a PORTAL to <body>: the bot layout's fade-up
              animation leaves a transform on an ancestor, which would otherwise
              become the containing block for this fixed overlay (trapping it
              under the sidebar and clipping it to the content column). */}
          {(() => {
          const threadPanel = (
          <div
            className={`${active ? "flex" : "hidden lg:flex"} flex-col overflow-hidden ${
              fullScreen && active ? "fixed inset-0 z-[100]" : "rounded-2xl"
            }`}
            style={
              fullScreen && active
                ? { height: "100dvh", backgroundColor: "var(--wa-chat-wall)" }
                : { height: "70dvh", border: "1px solid var(--border)" }
            }
          >
            {/* Empty state (desktop, no chat selected) */}
            {!active && (
              <div className="wa-wall grid flex-1 place-items-center p-8">
                <div className="text-center">
                  <p className="text-sm font-medium" style={{ color: "var(--wa-chat-text-2)" }}>
                    Select a conversation
                  </p>
                  <p className="mt-1 text-xs" style={{ color: "var(--wa-chat-text-2)", opacity: 0.7 }}>
                    Customer chats open here, just like WhatsApp.
                  </p>
                </div>
              </div>
            )}

            {active && (
              <>
                {/* Chat header — contact identity + actions */}
                <div
                  className="flex items-center gap-3 px-3 py-2"
                  style={{ backgroundColor: "var(--wa-chat-panel)" }}
                >
                  <button
                    onClick={() => { setActive(null); setFullScreen(false); }}
                    className="grid h-10 w-10 shrink-0 place-items-center rounded-lg transition-colors hover:bg-black/10 lg:hidden"
                    style={{ color: "var(--wa-chat-text-2)" }}
                    aria-label="Back to chats"
                  >
                    <svg className="h-5 w-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                      <path strokeLinecap="round" strokeLinejoin="round" d="M15 19l-7-7 7-7" />
                    </svg>
                  </button>
                  <Avatar size={36} />
                  <div className="min-w-0 flex-1">
                    <div className="truncate text-sm font-semibold" style={{ color: "var(--wa-chat-text)" }}>
                      {displayName(active)}
                    </div>
                    <div className="truncate text-[11px]" style={{ color: "var(--wa-chat-text-2)" }}>
                      {subline(active)}
                    </div>
                  </div>
                  {/* Auto-reply pill — only for two-way WhatsApp threads (the AI answers
                      + staff can take over there). Sits left of Refresh; shrinks first. */}
                  {canReply(active) && (
                    <PausePill
                      paused={botPaused}
                      pausedAt={pausedAt}
                      busy={toggling}
                      fullScreen={fullScreen}
                      nowTick={nowTick}
                      onToggle={togglePause}
                    />
                  )}
                  <button
                    type="button"
                    onClick={refresh}
                    disabled={refreshing}
                    title="Refresh this chat"
                    aria-label="Refresh this chat"
                    className="grid h-10 w-10 shrink-0 place-items-center rounded-lg transition-colors hover:bg-black/10 disabled:opacity-50"
                    style={{ color: "var(--wa-chat-text-2)" }}
                  >
                    <svg className={`h-[18px] w-[18px] ${refreshing ? "animate-spin" : ""}`} fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                      <path strokeLinecap="round" strokeLinejoin="round" d="M4 4v5h.582m15.356 2A8.001 8.001 0 004.582 9m0 0H9m11 11v-5h-.581m0 0a8.003 8.003 0 01-15.357-2m15.357 2H15" />
                    </svg>
                  </button>
                  <button
                    type="button"
                    onClick={() => setFullScreen((v) => !v)}
                    title={fullScreen ? "Exit full screen" : "Full screen"}
                    aria-label={fullScreen ? "Exit full screen" : "Full screen"}
                    className="grid h-10 w-10 shrink-0 place-items-center rounded-lg transition-colors hover:bg-black/10"
                    style={{ color: "var(--wa-chat-text-2)" }}
                  >
                    {fullScreen ? (
                      <svg className="h-[18px] w-[18px]" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                        <path strokeLinecap="round" strokeLinejoin="round" d="M9 9L4 4m5 5V5m0 4H5m10 0l5-5m-5 5V5m0 4h4M9 15l-5 5m5-5v4m0-4H5m10 0l5 5m-5-5v4m0-4h4" />
                      </svg>
                    ) : (
                      <svg className="h-[18px] w-[18px]" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                        <path strokeLinecap="round" strokeLinejoin="round" d="M4 8V4m0 0h4M4 4l5 5m11-1V4m0 0h-4m4 0l-5 5M4 16v4m0 0h4m-4 0l5-5m11 5l-5-5m5 5v-4m0 4h-4" />
                      </svg>
                    )}
                  </button>
                </div>

                {/* Messages — wallpaper, day separators, grouped bubbles with tails */}
                <div className="wa-wall min-h-0 flex-1 overflow-auto px-4 py-3 lg:px-8">
                  {messages.map((m, i) => {
                    const out = m.direction === "out";
                    const newDay =
                      i === 0 ||
                      !sameDay(new Date(m.created_at), new Date(messages[i - 1].created_at));
                    // The tail marks the first bubble of a sender group (like WhatsApp).
                    const firstOfGroup =
                      newDay || i === 0 || messages[i - 1].direction !== m.direction;
                    return (
                      <div key={i}>
                        {newDay && (
                          <div className="my-3 flex justify-center">
                            <span className="wa-date-chip rounded-lg px-3 py-1 text-[11px] font-medium uppercase">
                              {dayLabel(m.created_at)}
                            </span>
                          </div>
                        )}
                        <div className={`flex ${out ? "justify-end" : "justify-start"} ${firstOfGroup && !newDay ? "mt-3" : "mt-[3px]"}`}>
                          <div
                            className={`wa-bubble max-w-[80%] whitespace-pre-wrap px-2.5 py-1.5 text-sm lg:max-w-[65%] ${
                              out ? "wa-out" : "wa-in"
                            } ${
                              firstOfGroup
                                ? out
                                  ? "wa-tail-out rounded-lg rounded-tr-none"
                                  : "wa-tail-in rounded-lg rounded-tl-none"
                                : "rounded-lg"
                            }`}
                          >
                            {m.body}
                            {out && m.status === "failed" && m.error_reason && (
                              <div className="mt-1 text-[10px] text-red-400">
                                ⚠ Not delivered: {m.error_reason}
                              </div>
                            )}
                            <div className="mt-0.5 flex items-center justify-end gap-1 text-[10px]" style={{ color: "var(--wa-chat-time)" }}>
                              <span>{bubbleTime(m.created_at)}</span>
                              {out && <StatusTick status={m.status} reason={m.error_reason} />}
                            </div>
                          </div>
                        </div>
                      </div>
                    );
                  })}
                  {systemChip && (
                    <div className="my-3 flex justify-center">
                      <span className="wa-date-chip max-w-[85%] rounded-lg px-3 py-1.5 text-center text-[11px] font-medium">
                        {systemChip}
                      </span>
                    </div>
                  )}
                  <div ref={endRef} />
                </div>

                {/* Composer — WhatsApp bar (+ quick replies / products, pill input,
                    round send button) for two-way WhatsApp threads; a calm read-only
                    info bar for web/Instagram, which we can't message back from here. */}
                {canReply(active) ? (
                <div ref={pickerRef} className="relative">
                  {picker && (
                    <div
                      className="absolute bottom-full left-2 right-2 z-10 mb-1 overflow-hidden rounded-xl shadow-2xl sm:left-3 sm:right-auto sm:w-96"
                      style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
                    >
                      {quickReplies.length > 0 && products.length > 0 && (
                        <div className="flex" style={{ borderBottom: "1px solid var(--border-soft)" }}>
                          {([["replies", "⚡ Quick replies"], ["products", "🛍 Products"]] as const).map(([key, label]) => (
                            <button
                              key={key}
                              type="button"
                              onClick={() => setPicker(key)}
                              className="flex-1 px-3 py-2.5 text-xs font-semibold transition-all"
                              style={{
                                color: picker === key ? "var(--brand)" : "var(--text-muted)",
                                boxShadow: picker === key ? "inset 0 -2px 0 var(--brand)" : "none",
                              }}
                            >
                              {label}
                            </button>
                          ))}
                        </div>
                      )}
                      <div className="max-h-[40vh] overflow-auto">
                        {picker === "replies" &&
                          quickReplies.map((qr) => (
                            <button
                              key={`t-${qr.name}`}
                              type="button"
                              onClick={() => {
                                setReply((r) => (r ? r + " " + qr.text : qr.text));
                                setPicker(null);
                              }}
                              className="block w-full px-3 py-2.5 text-left text-sm transition-all hover:opacity-80"
                              style={{ borderBottom: "1px solid var(--border-soft)" }}
                            >
                              <div className="text-xs font-medium" style={{ color: "var(--text-primary)" }}>⚡ {qr.name}</div>
                              <div className="mt-0.5 truncate text-xs" style={{ color: "var(--text-muted)" }}>{qr.text}</div>
                            </button>
                          ))}
                        {picker === "products" &&
                          products.map((p) => (
                            <button
                              key={`p-${p.id}`}
                              type="button"
                              onClick={() => {
                                setReply((r) => (r ? r + "\n" + productText(p) : productText(p)));
                                setPicker(null);
                              }}
                              className="flex w-full items-center justify-between gap-2 px-3 py-2.5 text-left text-sm transition-all hover:opacity-80"
                              style={{ borderBottom: "1px solid var(--border-soft)" }}
                            >
                              <span className="truncate text-xs" style={{ color: "var(--text-primary)" }}>🛍 {p.name}</span>
                              {p.price && <span className="shrink-0 text-xs text-emerald-500">{p.price}</span>}
                            </button>
                          ))}
                      </div>
                    </div>
                  )}

                  <div
                    className="flex items-end gap-2 px-3 py-2"
                    style={{ backgroundColor: "var(--wa-chat-panel)" }}
                  >
                    {hasInserts && (
                      <button
                        type="button"
                        onClick={() =>
                          setPicker((p) => (p ? null : quickReplies.length > 0 ? "replies" : "products"))
                        }
                        title="Insert a quick reply or product"
                        aria-label="Insert a quick reply or product"
                        className={`grid h-11 w-11 shrink-0 place-items-center rounded-full transition-transform hover:bg-black/10 ${picker ? "rotate-45" : ""}`}
                        style={{ color: "var(--wa-chat-text-2)" }}
                      >
                        <svg className="h-6 w-6" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={1.8}>
                          <path strokeLinecap="round" d="M12 5v14M5 12h14" />
                        </svg>
                      </button>
                    )}
                    <textarea
                      rows={1}
                      value={reply}
                      onChange={(e) => setReply(e.target.value)}
                      onKeyDown={(e) => {
                        if (e.key === "Enter" && !e.shiftKey) {
                          e.preventDefault();
                          sendReply();
                        }
                      }}
                      placeholder="Type a message"
                      className="max-h-32 min-h-11 flex-1 resize-none rounded-lg px-3.5 py-2.5 text-sm focus:outline-none"
                      style={{ backgroundColor: "var(--wa-chat-input)", color: "var(--wa-chat-text)" }}
                    />
                    <button
                      onClick={sendReply}
                      disabled={sending || !reply.trim()}
                      title="Send"
                      aria-label="Send"
                      className="grid h-11 w-11 shrink-0 place-items-center rounded-full text-white transition-all hover:opacity-90 disabled:opacity-40"
                      style={{ backgroundColor: "var(--wa-chat-send)" }}
                    >
                      {sending ? (
                        <svg className="h-5 w-5 animate-spin" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                          <path strokeLinecap="round" d="M12 3a9 9 0 109 9" />
                        </svg>
                      ) : (
                        <svg className="h-5 w-5 translate-x-[1px]" viewBox="0 0 24 24" fill="currentColor">
                          <path d="M3.4 20.4l17.45-7.48a1 1 0 000-1.84L3.4 3.6a.993.993 0 00-1.39.91L2 9.12c0 .5.37.93.87.99L17 12 2.87 13.88c-.5.07-.87.5-.87 1l.01 4.61c0 .71.73 1.2 1.39.91z" />
                        </svg>
                      )}
                    </button>
                  </div>
                </div>
                ) : (
                  <div
                    className="flex min-h-[56px] items-center gap-2 px-3 py-3"
                    style={{ backgroundColor: "var(--wa-chat-panel)" }}
                  >
                    <svg
                      width={18}
                      height={18}
                      viewBox="0 0 24 24"
                      fill="none"
                      stroke="currentColor"
                      strokeWidth={2}
                      strokeLinecap="round"
                      strokeLinejoin="round"
                      className="shrink-0"
                      style={{ color: "var(--wa-chat-text-2)" }}
                      aria-hidden
                    >
                      <rect width="18" height="11" x="3" y="11" rx="2" ry="2" />
                      <path d="M7 11V7a5 5 0 0 1 10 0v4" />
                    </svg>
                    <p className="text-[13px]" style={{ color: "var(--wa-chat-text-2)" }}>
                      {isWeb(active)
                        ? "You can't reply to web-chat visitors — they're anonymous and only online during their visit."
                        : "Replying to Instagram DMs from here is coming soon."}
                    </p>
                  </div>
                )}
              </>
            )}
          </div>
          );
          return fullScreen && active && typeof document !== "undefined"
            ? createPortal(threadPanel, document.body)
            : threadPanel;
          })()}
        </div>
      )}

      {convos && convos.length > 0 && (
        <p className="text-xs" style={{ color: "var(--text-muted)" }}>
          {active && isWeb(active)
            ? "Web-chat visitors are anonymous and only reachable while they're on your site — you can't message them back here. Add a WhatsApp link to your site to keep the conversation going."
            : active && isInstagram(active)
            ? "Instagram DMs are read-only here for now — reply from the Instagram app."
            : "Replies send via WhatsApp. You can reply within 24h of the customer's last message (WhatsApp policy)."}
        </p>
      )}
    </div>
  );
}
