"use client";

import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import Link from "next/link";
import { useParams } from "next/navigation";
import { api, isWhatsAppConnected, type ApiError, type ConversationSummary, type Product } from "@/lib/api";
import { connectHref } from "@/lib/connectWhatsApp";
import { fireInboxUpdated } from "@/lib/inboxEvents";
import { formatPrice } from "@/lib/money";
import { contactPrimaryLabel, identifierLabel, isInstagramId, isWebId } from "@/lib/customerDisplay";
import Alert from "@/components/Alert";
import { ClosedWindowComposer } from "@/components/chats/TemplateSendSheet";
import MarkHandledButton from "@/components/chats/MarkHandledButton";
import { useReplyWindow } from "@/components/chats/useReplyWindow";
import { isDesktopWidth, useThreadUrl } from "@/components/chats/useThreadUrl";
import { useVertical } from "@/components/VerticalProvider";
import WatchHowChip from "@/components/onboarding/WatchHowChip";
import OverflowMenu from "@/components/OverflowMenu";
import PhoneOverlay, { useAutoGrow, useBelowLg } from "../PhoneOverlay";
import {
  bubbleTime,
  DOC_MAX,
  DocGlyph,
  ERR_TOO_LARGE,
  ERR_UNSUPPORTED_TYPE,
  formatBytes,
  friendlyMediaError,
  IMAGE_MAX,
  IMAGE_TYPES,
  MediaBubble,
  mediaPlaceholder,
  StatusTick,
  type ThreadMessage,
  WINDOW_MS,
} from "./media";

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

/* ── WhatsApp-style time formatting (bubbleTime lives in ./media) ─────────── */

const sameDay = (a: Date, b: Date) => a.toDateString() === b.toDateString();

// Conversation-list timestamp: time today, "Yesterday", else a short date.
function listTime(iso: string): string {
  const d = new Date(iso);
  const now = new Date();
  if (sameDay(d, now)) return bubbleTime(iso);
  const yest = new Date(now);
  yest.setDate(now.getDate() - 1);
  if (sameDay(d, yest)) return "Yesterday";
  return d.toLocaleDateString("en-IN", { day: "numeric", month: "short" });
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

// Shared two-bar pause glyph, used by PausePill (thread header) and the list row's
// PausedChip so both indicators stay visually identical.
function PauseIcon({ className }: { className?: string }) {
  return (
    <svg className={className} viewBox="0 0 24 24" fill="currentColor" aria-hidden>
      <rect x="6" y="5" width="4" height="14" rx="1" />
      <rect x="14" y="5" width="4" height="14" rx="1" />
    </svg>
  );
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
    : { backgroundColor: "var(--live-soft)", color: "var(--live-green)" };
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
    <PauseIcon className="h-3.5 w-3.5 shrink-0" />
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
  const { isPet } = useVertical();
  const [convos, setConvos] = useState<ConversationSummary[] | null>(null);
  const [active, setActive] = useState<string | null>(null);
  const [messages, setMessages] = useState<ThreadMessage[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [listFailed, setListFailed] = useState(false);
  // Set when a send was refused because this bot has no WhatsApp number yet — the
  // error banner then carries a "Connect WhatsApp" link to Configuration.
  const [needsConnect, setNeedsConnect] = useState(false);
  const [reply, setReply] = useState("");
  const [sending, setSending] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [fullScreen, setFullScreen] = useState(false);
  const endRef = useRef<HTMLDivElement>(null);
  const [quickReplies, setQuickReplies] = useState<{ name: string; text: string }[]>([]);
  /** How customers can reach this bot (the empty inbox says the next step). */
  const [botReach, setBotReach] = useState<{ connected: boolean; publicLink: boolean } | null>(null);
  const [products, setProducts] = useState<Product[]>([]);
  const [picker, setPicker] = useState<null | "replies" | "products" | "media">(null);
  const pickerRef = useRef<HTMLDivElement>(null);
  // Media compose (E6): one pending attachment at a time; the pre-send guard error; the
  // lightbox target; the in-flight/failed uploads keyed by localId (kept for retry) plus
  // a set of live object URLs to revoke.
  const [attach, setAttach] = useState<null | { file: File; kind: "image" | "document"; url?: string }>(null);
  const [attachError, setAttachError] = useState<string | null>(null);
  const [lightbox, setLightbox] = useState<string | null>(null);
  const pendingMediaRef = useRef<Map<string, { file: File; kind: "image" | "document"; caption: string; url?: string }>>(new Map());
  const objectUrlsRef = useRef<Set<string>>(new Set());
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
  // Past WhatsApp's 24-hour window the composer becomes "Send a template".
  const replyWindow = useReplyWindow(id, active);
  // Below lg an open thread is a full-screen view (its own back, keyboard-safe composer).
  const belowLg = useBelowLg();
  const phoneThread = belowLg && !!active && !fullScreen;
  const replyRef = useRef<HTMLTextAreaElement>(null);
  useAutoGrow(replyRef, reply);

  // Deep links (?needs=1, ?source=, ?reply=, ?wa=): see useThreadUrl.
  const { openThread, closeThread } = useThreadUrl({
    active,
    setActive,
    onNeeds: () => setNeedsOnly(true),
    onSource: setSource,
    onReply: setReply,
    onOpenedElsewhere: (waId, alreadyOpen) => {
      if (alreadyOpen) void loadMessages(waId).then(replyWindow.refresh);
      else setActive(waId);
      loadConvos();
    },
  });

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
      if (lightbox) setLightbox(null);
      else if (picker) setPicker(null);
      else if (fullScreen) setFullScreen(false);
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [picker, fullScreen, lightbox]);

  useEffect(() => {
    api.getBot(id)
      .then((b) => {
        setBotReach({ connected: isWhatsAppConnected(b), publicLink: !!b.public_enabled });
        setQuickReplies(
          (b.templates ?? [])
            .filter((t) => (t.type ?? "text") === "text" && (t.response ?? "").trim())
            .map((t) => ({ name: t.name, text: t.response as string })),
        );
      })
      .catch(() => {});
    api.listCatalogue()
      .then((ps) => setProducts(ps.filter((p) => p.active !== false)))
      .catch(() => {});
  }, [id]);

  const productText = (p: Product) => {
    let s = p.name;
    if (p.price) s += ` — ${formatPrice(p.price)}`;
    if (p.buy_url) s += `\n${p.buy_url}`;
    return s;
  };

  // Desktop (lg+) shows list + thread side by side, so auto-opening the first
  // conversation is helpful there; below lg it would land owners inside a thread.
  const loadConvos = () =>
    api.listConversations(id)
      .then((c) => {
        setConvos(c);
        setListFailed(false);
        setActive((cur) => cur ?? (c.length > 0 && isDesktopWidth() ? c[0].wa_id : null));
      })
      .catch(() => setListFailed(true));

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
      if (active) {
        replyWindow.refresh();
        await loadMessages(active);
      }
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
    // loadMessages then sets the real values from the server. A half-composed attachment
    // belongs to the previous chat — drop it so a photo never lands on the wrong customer.
    setSystemChip(null);
    setBotPaused(false);
    setPausedAt(undefined);
    setAttach((prev) => { revokeUrl(prev?.url); return null; });
    setAttachError(null);
    setPicker(null);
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

  // Object-URL lifecycle: every local preview URL is tracked so it's revoked on send
  // success, on replace/remove, and on unmount (no leaks).
  const makeObjectUrl = (f: File) => {
    const u = URL.createObjectURL(f);
    objectUrlsRef.current.add(u);
    return u;
  };
  const revokeUrl = (u?: string) => {
    if (!u) return;
    URL.revokeObjectURL(u);
    objectUrlsRef.current.delete(u);
  };
  useEffect(() => {
    const urls = objectUrlsRef.current;
    return () => urls.forEach((u) => URL.revokeObjectURL(u));
  }, []);

  // Pick a file: client-side type/size guard with the friendly hints BEFORE upload (the
  // server re-enforces). Choosing another replaces the current one.
  const onPick = (kind: "image" | "document", file: File) => {
    setPicker(null);
    setAttachError(null);
    if (kind === "image") {
      if (!IMAGE_TYPES.includes(file.type)) return setAttachError(ERR_UNSUPPORTED_TYPE);
      if (file.size > IMAGE_MAX) return setAttachError(ERR_TOO_LARGE);
    } else {
      if (file.type !== "application/pdf") return setAttachError(ERR_UNSUPPORTED_TYPE);
      if (file.size > DOC_MAX) return setAttachError(ERR_TOO_LARGE);
    }
    setAttach((prev) => {
      revokeUrl(prev?.url);
      return { file, kind, url: kind === "image" ? makeObjectUrl(file) : undefined };
    });
  };

  const removeAttach = () => {
    setAttach((prev) => { revokeUrl(prev?.url); return null; });
    setAttachError(null);
  };

  // Upload + send one attachment (also the retry path). Renders an optimistic outbound
  // bubble, then swaps in the real StoredMessage on 200 or marks it failed (tap-to-retry).
  const runMediaSend = async (localId: string) => {
    if (!active) return;
    const pend = pendingMediaRef.current.get(localId);
    if (!pend) return;
    setSending(true);
    setMessages((ms) => {
      if (ms.some((m) => m.localId === localId)) {
        return ms.map((m) =>
          m.localId === localId ? { ...m, pending: true, status: "sent", error_reason: undefined } : m,
        );
      }
      const optimistic: ThreadMessage = {
        direction: "out",
        body: pend.caption,
        status: "sent",
        created_at: new Date().toISOString(),
        media_type: pend.kind,
        media_url: pend.url,
        media_name: pend.file.name,
        media_size: pend.file.size,
        media_mime: pend.file.type,
        localId,
        pending: true,
      };
      return [...ms, optimistic];
    });
    try {
      const real = await api.replyConversationMedia(id, active, pend.file, pend.kind, pend.caption || undefined);
      setMessages((ms) => ms.map((m) => (m.localId === localId ? { ...real, localId } : m)));
      revokeUrl(pend.url);
      pendingMediaRef.current.delete(localId);
      fireInboxUpdated();
      loadConvos();
    } catch (e) {
      const msg = friendlyMediaError(e);
      if ((e as ApiError).code === "window_closed") replyWindow.markClosed();
      setMessages((ms) =>
        ms.map((m) => (m.localId === localId ? { ...m, pending: false, status: "failed", error_reason: msg } : m)),
      );
    } finally {
      setSending(false);
    }
  };

  // Send the docked attachment. Images carry the textarea as their caption; documents
  // never do. Object-URL ownership moves into the pending map (revoked on success).
  const sendMedia = () => {
    if (!active || !attach || sending) return;
    const { file, kind, url } = attach;
    const caption = kind === "image" ? reply.trim() : "";
    const localId = `m-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
    pendingMediaRef.current.set(localId, { file, kind, caption, url });
    setAttach(null);
    if (kind === "image") setReply("");
    setAttachError(null);
    runMediaSend(localId);
  };

  // The composer's primary action: send the attachment if one is docked, else the text.
  const onSend = () => {
    if (attach) sendMedia();
    else sendReply();
  };

  const sendReply = async () => {
    if (!active || !reply.trim()) return;
    setSending(true);
    setError(null);
    try {
      await api.replyConversation(id, active, reply.trim());
      setReply("");
      setNeedsConnect(false);
      fireInboxUpdated();
      await loadMessages(active);
      await loadConvos();
    } catch (e) {
      if ((e as ApiError).code === "window_closed") {
        replyWindow.markClosed();
        return;
      }
      setNeedsConnect((e as ApiError).code === "whatsapp_not_connected");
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
  // isWeb/isInstagram + the id→label mapping live in lib/customerDisplay (shared
  // with the Leads page + the thread header) so every screen agrees on how a
  // web/ig id is shown — never run through formatPhone, which would fabricate
  // something that looks like a real dialable number.
  const isWeb = isWebId;
  const isInstagram = isInstagramId;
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

  // Icon-only pause indicator for the list row (E3): pause state was previously
  // visible only after opening a thread; surfacing it in the list lets an owner
  // scanning the sidebar tell which chats they're personally handling. A static
  // span (not a button — it sits inside the row's own <button>), reusing
  // PausePill's paused tint + glyph so the two stay visually consistent.
  const PausedChip = () => (
    <span
      className="grid h-4 w-4 shrink-0 place-items-center rounded-full"
      style={{ backgroundColor: "var(--warn-soft)", color: "var(--warn)" }}
      title="You're handling this chat — AI replies are paused"
      aria-label="You're handling this chat — AI replies are paused"
    >
      <PauseIcon className="h-2.5 w-2.5" />
    </span>
  );

  // Pet mode: a WhatsApp-only shop needs no channel chip; otherwise it is neutral (calm palette).
  const waOnly = !!convos && convos.every((c) => channelOf(c.wa_id) === "whatsapp");
  const ChannelChip = ({ waId }: { waId: string }) => isPet && waOnly ? null : (
    <span
      className="shrink-0 rounded px-1 py-0.5 text-[9px] font-bold"
      style={isPet
        ? { backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)" }
        : isInstagram(waId)
        ? { backgroundColor: "rgba(236,72,153,0.15)", color: "#ec4899" }
        : isWeb(waId)
        ? { backgroundColor: "rgba(59,130,246,0.15)", color: "#3b82f6" }
        : { backgroundColor: "rgba(37,211,102,0.15)", color: "#25D366" }}
    >
      {isInstagram(waId) ? "IG" : isWeb(waId) ? "WEB" : "WA"}
    </span>
  );

  // Counts for the filter chips.
  const waCount = (convos ?? []).filter((c) => channelOf(c.wa_id) === "whatsapp").length;
  const webCount = (convos ?? []).filter((c) => isWeb(c.wa_id)).length;
  const igCount = (convos ?? []).filter((c) => isInstagram(c.wa_id)).length;
  // The channel segment only appears once there is more than WhatsApp to tell apart
  // (pet shops never see it); a ?source= the hidden segment can't show falls back to All.
  const showChannels = webCount > 0 || igCount > 0;
  const shownSource = showChannels ? source : "all";

  const q = query.trim().toLowerCase();
  // Match the identifier normalized on both sides (strip spaces/"+") so typing
  // what's actually on screen — a formatted "+91 98765 43210" — matches the raw
  // digit id it's rendered from, in addition to matching against the name.
  const qDigits = q.replace(/[\s+]/g, "");
  const visibleConvos = (convos ?? [])
    .filter((c) => (shownSource === "all" ? true : channelOf(c.wa_id) === shownSource))
    .filter((c) => !needsOnly || c.needs_attention) // "Needs reply" actually filters now
    .filter((c) => {
      if (!q) return true;
      const waNorm = c.wa_id.toLowerCase().replace(/[\s+]/g, "");
      return (
        (c.name ?? "").toLowerCase().includes(q) ||
        waNorm.includes(qDigits) ||
        (c.last_message ?? "").toLowerCase().includes(q)
      );
    })
    .sort((a, b) => new Date(b.last_at).getTime() - new Date(a.last_at).getTime());

  const needsCount = (convos ?? []).filter((c) => c.needs_attention).length;
  // The open thread's own summary row, so the header can show the saved name
  // (the messages/pause fetch doesn't carry it).
  const activeConvo = active ? (convos ?? []).find((c) => c.wa_id === active) : undefined;
  const activeName = activeConvo?.name;

  const hasInserts = quickReplies.length > 0 || products.length > 0;

  // The 24-hour attach affordance is offered only while the window is open — i.e. the
  // customer's last inbound message was within 24h (the server still re-enforces on send).
  let inWindow = false;
  for (let i = messages.length - 1; i >= 0; i--) {
    if (messages[i].direction === "in") {
      inWindow = Date.now() - new Date(messages[i].created_at).getTime() < WINDOW_MS;
      break;
    }
  }

  return (
    <div className="space-y-4">
      <WatchHowChip step="inbox" />
      {listFailed && (
        <Alert variant="error" title="Couldn't load your chats." action={{ label: "Try again", onClick: () => void loadConvos() }}>
          Check your internet and try again.
        </Alert>
      )}
      {error && (
        <Alert
          variant="error"
          dismissible
          onDismiss={() => { setError(null); setNeedsConnect(false); }}
          action={needsConnect ? { label: "Connect WhatsApp →", href: `/bots/${id}/settings#connect` } : undefined}
        >
          {error}
        </Alert>
      )}

      {convos && convos.length === 0 && (
        <div
          className="rounded-2xl p-10 text-center"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
          {botReach && !botReach.connected ? (
            <>
              <p className="text-sm" style={{ color: "var(--text-muted)" }}>
                No conversations yet. Connect your WhatsApp number to start receiving chats.
              </p>
              <Link
                href={connectHref(id)}
                className="mt-4 inline-flex min-h-11 items-center rounded-xl px-4 text-sm font-semibold text-white"
                style={{ backgroundColor: "var(--brand)" }}
              >
                Connect WhatsApp
              </Link>
            </>
          ) : (
            <p className="text-sm" style={{ color: "var(--text-muted)" }}>
              {botReach?.publicLink
                ? "No conversations yet. Share your bot link with customers to start chatting."
                : "No conversations yet. When a customer messages your WhatsApp number, the chat shows up here."}
            </p>
          )}
        </div>
      )}

      {convos && convos.length > 0 && (() => {
          /* Contacts list — full width on mobile; hidden once a chat is open. In
             full-screen it becomes the WhatsApp-Web left column: a clamped-width
             pane with its own scroll and its own exit-full-screen header. */
          const listPanel = (
          <div
            className={
              fullScreen
                ? `${active ? "hidden md:flex" : "flex"} w-full flex-col overflow-hidden md:w-[clamp(320px,32%,440px)]`
                : `${active ? "hidden lg:flex" : "flex"} flex-col rounded-2xl overflow-hidden`
            }
            style={
              fullScreen
                ? { height: "100%", backgroundColor: "var(--bg-card)", borderRight: "1px solid var(--border)" }
                : { backgroundColor: "var(--bg-card)", border: "1px solid var(--border)", maxHeight: "70dvh" }
            }
          >
            {fullScreen && (
              <div
                className="flex items-center justify-between px-3 py-1.5"
                style={{ borderBottom: "1px solid var(--border-soft)" }}
              >
                <span className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>
                  Chats
                </span>
                <button
                  type="button"
                  onClick={() => setFullScreen(false)}
                  title="Exit full screen"
                  aria-label="Exit full screen"
                  className="grid h-11 w-11 shrink-0 place-items-center rounded-lg transition-colors hover:bg-black/10"
                  style={{ color: "var(--text-secondary)" }}
                >
                  <svg className="h-[18px] w-[18px]" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                    <path strokeLinecap="round" strokeLinejoin="round" d="M9 9L4 4m5 5V5m0 4H5m10 0l5-5m-5 5V5m0 4h4M9 15l-5 5m5-5v4m0-4H5m10 0l5 5m-5-5v4m0-4h4" />
                  </svg>
                </button>
              </div>
            )}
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
                    placeholder="Search by name or number…"
                    aria-label="Search chats"
                    className="h-11 w-full rounded-xl py-2 pl-8 pr-3 text-sm focus:outline-none sm:h-auto"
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
              {showChannels && <div className="flex gap-0.5 rounded-xl p-0.5" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
                {([
                  ["all", "All", convos?.length ?? 0],
                  ["whatsapp", "WhatsApp", waCount],
                  ["web", "Web", webCount],
                  // Instagram only appears once there are IG conversations — keeps the
                  // control identical for WhatsApp-only workspaces (and the Meta reviewer).
                  ...(igCount > 0 ? [["instagram", "Instagram", igCount] as const] : []),
                ] as const).map(([key, label, count]) => {
                  const on = shownSource === key;
                  return (
                    <button
                      key={key}
                      type="button"
                      onClick={() => setSource(key)}
                      className="min-h-11 flex-1 rounded-lg px-2 py-1.5 text-[11px] font-semibold transition-all duration-150 sm:min-h-0"
                      style={on
                        ? { backgroundColor: "var(--seg-on-bg)", color: "var(--seg-on-fg)", boxShadow: "var(--seg-on-shadow)" }
                        : { backgroundColor: "transparent", color: "var(--text-muted)" }}
                    >
                      {label}
                      <span className="ml-1 opacity-70">{count}</span>
                    </button>
                  );
                })}
              </div>}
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
                onClick={() => openThread(c.wa_id)}
                className="flex w-full items-center gap-3 rounded-xl px-2.5 py-2 text-left transition-all"
                style={{
                  backgroundColor: active === c.wa_id ? "var(--brand-soft)" : "transparent",
                  boxShadow: active === c.wa_id ? "var(--row-selected-bar)" : "none",
                }}
              >
                <Avatar size={42} />
                <span className="min-w-0 flex-1">
                  <span className="flex items-baseline justify-between gap-2">
                    <span
                      className="truncate text-sm font-medium"
                      style={{ color: active === c.wa_id ? "var(--row-selected-fg)" : "var(--text-primary)" }}
                    >
                      {contactPrimaryLabel(c.wa_id, c.name)}
                    </span>
                    <span className="shrink-0 text-[11px] tabular-nums" style={{ color: c.needs_attention ? "var(--needs-reply)" : "var(--text-muted)" }}>
                      {listTime(c.last_at)}
                    </span>
                  </span>
                  <span className="mt-0.5 flex items-center justify-between gap-2">
                    <span
                      className="truncate text-xs"
                      style={{ color: c.needs_attention && c.note ? "var(--brand)" : "var(--text-muted)" }}
                    >
                      {c.needs_attention && c.note
                        ? c.note
                        : c.last_message || mediaPlaceholder(c.media_type, c.media_name)}
                    </span>
                    <span className="flex shrink-0 items-center gap-1.5">
                      {c.bot_paused && canReply(c.wa_id) && <PausedChip />}
                      <ChannelChip waId={c.wa_id} />
                      {c.needs_attention && (
                        <span
                          className="h-2.5 w-2.5 rounded-full"
                          style={{ backgroundColor: "var(--needs-reply)" }}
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
          );

          /* Thread — styled as WhatsApp itself (wallpaper, tails, date chips);
             theme-aware via the --wa-chat-* vars. In full-screen it is the right
             pane of the two-pane WhatsApp-Web overlay (flex-1, min 360px); in-page
             it is the grid's right cell. The overlay renders through a PORTAL to
             <body> in full-screen: the bot layout's fade-up animation leaves a
             transform on an ancestor that would otherwise become the containing
             block for the fixed overlay (trapping it under the sidebar / clipping
             it to the content column). */
          const threadPanel = (
          <div
            className={
              fullScreen
                ? `${active ? "flex" : "hidden md:flex"} min-w-0 flex-1 flex-col overflow-hidden md:min-w-[360px]`
                : phoneThread
                ? "flex h-full min-w-0 flex-1 flex-col overflow-hidden"
                : `${active ? "flex" : "hidden lg:flex"} flex-col overflow-hidden rounded-2xl`
            }
            style={
              fullScreen
                ? { height: "100%", backgroundColor: "var(--wa-chat-wall)" }
                : phoneThread
                ? { backgroundColor: "var(--wa-chat-wall)" }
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
                  className={`flex items-center px-3 py-2 ${phoneThread ? "gap-1.5 pl-1 pr-1" : "gap-3"}`}
                  style={{
                    backgroundColor: "var(--wa-chat-panel)",
                    paddingTop: phoneThread || fullScreen ? "max(0.5rem, env(safe-area-inset-top))" : undefined,
                  }}
                >
                  <button
                    onClick={closeThread}
                    className={`grid h-11 w-11 shrink-0 place-items-center rounded-lg transition-colors hover:bg-black/10 ${fullScreen ? "md:hidden" : "lg:hidden"}`}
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
                      {contactPrimaryLabel(active, activeName)}
                    </div>
                    {/* Once we know a name, the identifier (phone/channel label)
                        moves down here as secondary detail instead of the generic
                        channel description. */}
                    <div className="truncate text-[11px]" style={{ color: "var(--wa-chat-text-2)" }}>
                      {activeName ? identifierLabel(active) : subline(active)}
                    </div>
                  </div>
                  {activeConvo?.needs_attention && (
                    <MarkHandledButton
                      key={active}
                      botId={id}
                      waId={active}
                      iconOnly={phoneThread}
                      onDone={() => {
                        setConvos((cs) => cs && cs.map((c) => (c.wa_id === active ? { ...c, needs_attention: false } : c)));
                        setSystemChip("Marked as handled.");
                        fireInboxUpdated();
                      }}
                      onError={setSystemChip}
                    />
                  )}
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
                  {phoneThread && (
                    <OverflowMenu
                      label="More options"
                      triggerStyle={{ color: "var(--wa-chat-text-2)" }}
                      triggerClassName="grid h-11 w-11 place-items-center rounded-lg transition-colors hover:bg-black/10"
                      items={[
                        { label: refreshing ? "Refreshing…" : "Refresh chat", onClick: refresh, disabled: refreshing },
                        ...(canReply(active) ? [{ label: "Customer profile", href: `/customers/${encodeURIComponent(active)}` }] : []),
                      ]}
                    />
                  )}
                  {!phoneThread && (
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
                  )}
                  {!phoneThread && (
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
                  )}
                </div>

                {/* Phone: the page's 24h note is behind the overlay, so a closed reply
                    window is said here, once, under the header. */}
                {phoneThread && canReply(active) && !inWindow && !replyWindow.closed && messages.length > 0 && (
                  <p
                    className="px-4 py-1.5 text-[11px]"
                    style={{ backgroundColor: "var(--wa-chat-panel)", color: "var(--wa-chat-text-2)", borderTop: "1px solid var(--border-soft)" }}
                  >
                    Reply window closed: WhatsApp allows replies within 24h of the customer&apos;s last message.
                  </p>
                )}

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
                          {(() => {
                            const media = !!m.media_type;
                            const isImage = m.media_type === "image";
                            const failed = out && m.status === "failed";
                            const retry = failed && media && m.localId && !replyWindow.closed ? () => runMediaSend(m.localId!) : undefined;
                            const openImg =
                              isImage && m.media_url && !m.pending && !failed ? () => setLightbox(m.media_url!) : undefined;
                            const clickable = retry ?? openImg;
                            return (
                              <div
                                onClick={clickable}
                                title={retry ? "Tap to retry" : undefined}
                                className={`wa-bubble whitespace-pre-wrap text-sm ${
                                  isImage ? "max-w-[78%] p-1" : "max-w-[80%] px-2.5 py-1.5 lg:max-w-[65%]"
                                } ${out ? "wa-out" : "wa-in"} ${
                                  firstOfGroup
                                    ? out
                                      ? "wa-tail-out rounded-lg rounded-tr-none"
                                      : "wa-tail-in rounded-lg rounded-tl-none"
                                    : "rounded-lg"
                                } ${m.pending ? "opacity-70" : ""} ${clickable ? "cursor-pointer" : ""}`}
                              >
                                {media ? (
                                  <MediaBubble m={m} />
                                ) : (
                                  <>
                                    {m.body}
                                    {failed && m.error_reason && (
                                      <div className="mt-1 text-[10px]" style={{ color: "var(--chat-failed-fg)" }}>⚠ Not delivered: {m.error_reason}</div>
                                    )}
                                    <div className="mt-0.5 flex items-center justify-end gap-1 text-[10px]" style={{ color: "var(--wa-chat-time)" }}>
                                      <span>{bubbleTime(m.created_at)}</span>
                                      {out && <StatusTick status={m.status} reason={m.error_reason} />}
                                    </div>
                                  </>
                                )}
                              </div>
                            );
                          })()}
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
                {replyWindow.closed ? (
                  <ClosedWindowComposer
                    key={active}
                    botId={id}
                    waId={active}
                    replyWindow={replyWindow}
                    onSent={(m) => { setMessages((ms) => [...ms, m]); loadConvos(); }}
                    safeBottom={phoneThread || fullScreen}
                  />
                ) : canReply(active) ? (
                <div ref={pickerRef} className="relative">
                  {picker && (
                    <div
                      className="absolute bottom-full left-2 right-2 z-10 mb-1 overflow-hidden rounded-xl shadow-2xl sm:left-3 sm:right-auto sm:w-96"
                      style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
                    >
                      {picker === "media" ? (
                        <div>
                          <label
                            className="flex w-full cursor-pointer items-center gap-3 px-3 py-3 text-left transition-all hover:opacity-80"
                            style={{ borderBottom: "1px solid var(--border-soft)" }}
                          >
                            <span
                              className="grid h-10 w-10 shrink-0 place-items-center rounded-lg"
                              style={{ backgroundColor: "var(--wa-green-bg)", color: "var(--wa-green)" }}
                            >
                              <svg className="h-5 w-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2} aria-hidden>
                                <rect x="3" y="5" width="18" height="14" rx="2" />
                                <circle cx="9" cy="10" r="1.6" />
                                <path strokeLinecap="round" strokeLinejoin="round" d="M5 19l5-5 3 3 3-4 3 4" />
                              </svg>
                            </span>
                            <span className="min-w-0">
                              <span className="block text-sm font-medium" style={{ color: "var(--text-primary)" }}>Photo</span>
                              <span className="block text-xs" style={{ color: "var(--text-muted)" }}>JPG or PNG · up to 5 MB</span>
                            </span>
                            <input
                              type="file"
                              accept="image/jpeg,image/png"
                              className="hidden"
                              onChange={(e) => {
                                const f = e.target.files?.[0];
                                if (f) onPick("image", f);
                                e.target.value = "";
                              }}
                            />
                          </label>
                          <label className="flex w-full cursor-pointer items-center gap-3 px-3 py-3 text-left transition-all hover:opacity-80">
                            <DocGlyph size={40} />
                            <span className="min-w-0">
                              <span className="block text-sm font-medium" style={{ color: "var(--text-primary)" }}>Document</span>
                              <span className="block text-xs" style={{ color: "var(--text-muted)" }}>PDF · up to 16 MB</span>
                            </span>
                            <input
                              type="file"
                              accept="application/pdf"
                              className="hidden"
                              onChange={(e) => {
                                const f = e.target.files?.[0];
                                if (f) onPick("document", f);
                                e.target.value = "";
                              }}
                            />
                          </label>
                        </div>
                      ) : (
                        <>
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
                              {p.price && <span className="shrink-0 text-xs" style={{ color: "var(--chat-price-fg)" }}>{formatPrice(p.price)}</span>}
                            </button>
                          ))}
                      </div>
                        </>
                      )}
                    </div>
                  )}

                  {/* Pre-send guard error — friendly hint before any upload. */}
                  {attachError && (
                    <div
                      className="px-3 py-2 text-xs"
                      style={{ backgroundColor: "var(--wa-chat-panel)", borderBottom: "1px solid var(--border-soft)", color: "var(--danger)" }}
                    >
                      {attachError}
                    </div>
                  )}

                  {/* Pre-send preview chip — one attachment at a time, docked above the input. */}
                  {attach && (
                    <div
                      className="flex items-center gap-3 px-3 py-2"
                      style={{ backgroundColor: "var(--wa-chat-panel)", borderBottom: "1px solid var(--border-soft)" }}
                    >
                      {attach.kind === "image" ? (
                        // eslint-disable-next-line @next/next/no-img-element
                        <img src={attach.url} alt="Attachment preview" className="h-16 w-16 shrink-0 rounded-lg object-cover" />
                      ) : (
                        <span className="flex min-w-0 items-center gap-2.5">
                          <DocGlyph size={40} />
                          <span className="min-w-0">
                            <span className="block truncate text-sm" style={{ color: "var(--wa-chat-text)" }}>{attach.file.name}</span>
                            <span className="block text-xs" style={{ color: "var(--wa-chat-text-2)" }}>PDF · {formatBytes(attach.file.size)}</span>
                          </span>
                        </span>
                      )}
                      <span className="min-w-0 flex-1 truncate text-xs" style={{ color: "var(--wa-chat-text-2)" }}>
                        {attach.kind === "image" ? "Add a caption below, then send." : "Ready to send."}
                      </span>
                      <button
                        type="button"
                        onClick={removeAttach}
                        aria-label="Remove attachment"
                        title="Remove attachment"
                        className="grid h-11 w-11 shrink-0 place-items-center rounded-full transition-colors hover:bg-black/10"
                        style={{ color: "var(--wa-chat-text-2)" }}
                      >
                        <svg className="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                          <path strokeLinecap="round" strokeLinejoin="round" d="M6 6l12 12M18 6L6 18" />
                        </svg>
                      </button>
                    </div>
                  )}

                  <div
                    className={`flex items-end px-3 py-2 ${phoneThread ? "gap-1 px-1.5" : "gap-2"}`}
                    style={{
                      backgroundColor: "var(--wa-chat-panel)",
                      paddingBottom: phoneThread || fullScreen ? "max(0.5rem, env(safe-area-inset-bottom))" : undefined,
                    }}
                  >
                    {hasInserts && (
                      <button
                        type="button"
                        onClick={() =>
                          setPicker((p) => (p === "replies" || p === "products" ? null : quickReplies.length > 0 ? "replies" : "products"))
                        }
                        title="Insert a quick reply or product"
                        aria-label="Insert a quick reply or product"
                        className={`grid h-11 w-11 shrink-0 place-items-center rounded-full transition-transform hover:bg-black/10 ${picker === "replies" || picker === "products" ? "rotate-45" : ""}`}
                        style={{ color: "var(--wa-chat-text-2)" }}
                      >
                        <svg className="h-6 w-6" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={1.8}>
                          <path strokeLinecap="round" d="M12 5v14M5 12h14" />
                        </svg>
                      </button>
                    )}
                    {/* Attach — WhatsApp threads only, and only while the 24h window is
                        open (server re-enforces both). */}
                    {canReply(active) && inWindow && (
                      <button
                        type="button"
                        onClick={() => setPicker((p) => (p === "media" ? null : "media"))}
                        title="Attach a photo or document"
                        aria-label="Attach a photo or document"
                        className="grid h-11 w-11 shrink-0 place-items-center rounded-full transition-colors hover:bg-black/10"
                        style={{ color: picker === "media" ? "var(--wa-chat-send)" : "var(--wa-chat-text-2)" }}
                      >
                        <svg className="h-6 w-6" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={1.8}>
                          <path strokeLinecap="round" strokeLinejoin="round" d="M21.44 11.05l-9.19 9.19a5 5 0 01-7.07-7.07l9.19-9.19a3 3 0 014.24 4.24l-9.2 9.19a1 1 0 01-1.41-1.41l8.49-8.49" />
                        </svg>
                      </button>
                    )}
                    <textarea
                      ref={replyRef}
                      rows={1}
                      value={reply}
                      onChange={(e) => setReply(e.target.value)}
                      onKeyDown={(e) => {
                        if (e.key === "Enter" && !e.shiftKey) {
                          e.preventDefault();
                          onSend();
                        }
                      }}
                      placeholder={attach?.kind === "image" ? "Add a caption…" : phoneThread ? "Message" : "Type a message"}
                      aria-label="Message"
                      className="max-h-32 min-h-11 flex-1 resize-none rounded-lg px-3.5 py-2.5 text-sm focus:outline-none"
                      style={{ backgroundColor: "var(--wa-chat-input)", color: "var(--wa-chat-text)" }}
                    />
                    <button
                      onClick={onSend}
                      disabled={sending || (!attach && !reply.trim())}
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
                    style={{
                      backgroundColor: "var(--wa-chat-panel)",
                      paddingBottom: phoneThread || fullScreen ? "max(0.75rem, env(safe-area-inset-bottom))" : undefined,
                    }}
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

          // Full-screen: a single WhatsApp-Web overlay — list column + thread pane,
          // portalled to <body> to escape the layout's transformed ancestor.
          if (fullScreen) {
            return (
              <PhoneOverlay className="flex" style={{ backgroundColor: "var(--wa-chat-wall)" }} label="Chats">
                {listPanel}
                {threadPanel}
              </PhoneOverlay>
            );
          }
          if (phoneThread) {
            return (
              <>
                <div className="grid grid-cols-1">{listPanel}</div>
                <PhoneOverlay style={{ backgroundColor: "var(--wa-chat-wall)" }} label={`Chat with ${contactPrimaryLabel(active, activeName)}`}>
                  {threadPanel}
                </PhoneOverlay>
              </>
            );
          }
          return (
            <div className="grid grid-cols-1 gap-4 lg:grid-cols-[300px_1fr]">
              {listPanel}
              {threadPanel}
            </div>
          );
      })()}

      {convos && convos.length > 0 && (
        <p className="text-xs" style={{ color: "var(--text-muted)" }}>
          {active && isWeb(active)
            ? "Web-chat visitors are anonymous and only reachable while they're on your site — you can't message them back here. Add a WhatsApp link to your site to keep the conversation going."
            : active && isInstagram(active)
            ? "Instagram DMs are read-only here for now — reply from the Instagram app."
            : "Replies send via WhatsApp. You can reply within 24h of the customer's last message (WhatsApp policy)."}
        </p>
      )}

      {/* Image lightbox — portalled to <body> (escapes the layout's transformed
          ancestor); × / Esc / backdrop-click close, the image itself does not. */}
      {lightbox && typeof document !== "undefined" &&
        createPortal(
          <div
            className="fixed inset-0 z-[110] flex items-center justify-center bg-black/85 p-4"
            onClick={() => setLightbox(null)}
          >
            <button
              type="button"
              onClick={() => setLightbox(null)}
              aria-label="Close"
              className="absolute right-4 top-4 grid h-11 w-11 place-items-center rounded-full text-white transition-colors hover:bg-white/10"
            >
              <svg className="h-6 w-6" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                <path strokeLinecap="round" strokeLinejoin="round" d="M6 6l12 12M18 6L6 18" />
              </svg>
            </button>
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img
              src={lightbox}
              alt="Photo"
              className="max-h-[92vh] max-w-[94vw] rounded-lg object-contain"
              onClick={(e) => e.stopPropagation()}
            />
          </div>,
          document.body,
        )}
    </div>
  );
}
