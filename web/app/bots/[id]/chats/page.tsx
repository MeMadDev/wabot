"use client";

import { useEffect, useRef, useState } from "react";
import { useParams } from "next/navigation";
import { api, type ConversationSummary, type Product, type StoredMessage } from "@/lib/api";
import WatchHowChip from "@/components/onboarding/WatchHowChip";

function StatusTick({ status, reason }: { status?: string; reason?: string }) {
  switch (status) {
    case "read":
      return <span className="text-sky-400" title="Read">✓✓</span>;
    case "delivered":
      return <span className="text-slate-400" title="Delivered">✓✓</span>;
    case "failed":
      return (
        <span className="cursor-help text-red-400" title={reason ? `Failed: ${reason}` : "Failed"}>⚠</span>
      );
    case "sent":
      return <span className="text-slate-500" title="Sent">✓</span>;
    default:
      return null;
  }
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
  const endRef = useRef<HTMLDivElement>(null);
  const [quickReplies, setQuickReplies] = useState<{ name: string; text: string }[]>([]);
  const [products, setProducts] = useState<Product[]>([]);
  const [picker, setPicker] = useState<null | "replies" | "products">(null);
  const pickerRef = useRef<HTMLDivElement>(null);
  const [query, setQuery] = useState("");
  const [needsOnly, setNeedsOnly] = useState(false);
  const [source, setSource] = useState<"all" | "whatsapp" | "web" | "instagram">("all");

  // Deep-link support: a dashboard action like "1 customer waiting for a reply" lands
  // here with ?needs=1 so the list opens already filtered to who needs a reply; the
  // Instagram pillar links here with ?source=instagram to pre-select that channel. The
  // Daily Brief inbox lane (BRAIN_V2 S3) adds ?reply=<drafted text> → seed the reply box
  // (editable, never auto-sent; shows once a conversation is open).
  useEffect(() => {
    try {
      const params = new URLSearchParams(window.location.search);
      if (params.get("needs") === "1") setNeedsOnly(true);
      const s = params.get("source");
      if (s === "whatsapp" || s === "web" || s === "instagram") setSource(s);
      const rep = params.get("reply");
      if (rep) setReply(rep);
    } catch {}
  }, []);

  useEffect(() => {
    if (!picker) return;
    const onDown = (e: MouseEvent) => {
      if (pickerRef.current && !pickerRef.current.contains(e.target as Node)) setPicker(null);
    };
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && setPicker(null);
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      document.removeEventListener("keydown", onKey);
    };
  }, [picker]);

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
    api.listProducts(id)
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
      .then(setMessages)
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
    if (active) loadMessages(active);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id, active]);

  useEffect(() => {
    endRef.current?.scrollIntoView({ block: "end" });
  }, [messages, active]);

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

  return (
    <div className="space-y-4">
      <WatchHowChip step="inbox" />
      {error && (
        <div className="rounded-xl px-4 py-3 text-sm text-red-300" style={{ backgroundColor: "rgba(248,113,113,0.1)", border: "1px solid rgba(248,113,113,0.2)" }}>
          {error}
        </div>
      )}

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
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-[280px_1fr]">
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
                  ? { backgroundColor: "rgba(245,158,11,0.15)", color: "#f59e0b", border: "1px solid rgba(245,158,11,0.4)" }
                  : { backgroundColor: "transparent", color: "var(--text-muted)", border: "1px solid var(--border)" }}
              >
                <span className="h-1.5 w-1.5 rounded-full" style={{ backgroundColor: needsOnly ? "#f59e0b" : "var(--text-muted)" }} />
                Needs reply
                {needsCount > 0 && <span className="rounded-full px-1.5 py-0.5 text-[9px] font-bold" style={{ backgroundColor: needsOnly ? "#f59e0b" : "var(--border)", color: needsOnly ? "#fff" : "var(--text-muted)" }}>{needsCount}</span>}
              </button>
            </div>

            {/* List — scrolls within the panel; the page never grows with more chats */}
            <div className="min-h-0 flex-1 space-y-1 overflow-y-auto p-2">
            {visibleConvos.length === 0 && (
              <p className="px-2 py-6 text-center text-xs" style={{ color: "var(--text-muted)" }}>
                No chats match “{query}”.
              </p>
            )}
            {visibleConvos.map((c) => (
              <button
                key={c.wa_id}
                onClick={() => setActive(c.wa_id)}
                className="w-full rounded-xl px-3 py-2.5 text-left text-sm transition-all"
                style={{
                  backgroundColor: active === c.wa_id ? "var(--brand-soft)" : "transparent",
                  borderLeft: active === c.wa_id ? "2px solid var(--brand)" : "2px solid transparent",
                }}
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="flex min-w-0 items-center gap-1.5">
                    <span
                      className="shrink-0 rounded px-1 py-0.5 text-[9px] font-bold"
                      style={isInstagram(c.wa_id)
                        ? { backgroundColor: "rgba(236,72,153,0.15)", color: "#ec4899" }
                        : isWeb(c.wa_id)
                        ? { backgroundColor: "rgba(59,130,246,0.15)", color: "#3b82f6" }
                        : { backgroundColor: "rgba(37,211,102,0.15)", color: "#25D366" }}
                    >
                      {isInstagram(c.wa_id) ? "IG" : isWeb(c.wa_id) ? "WEB" : "WA"}
                    </span>
                    <span
                      className="font-medium text-sm truncate"
                      style={{ color: active === c.wa_id ? "var(--brand)" : "var(--text-primary)" }}
                    >
                      {displayName(c.wa_id)}
                    </span>
                  </span>
                  {c.needs_attention && (
                    <span
                      className="shrink-0 rounded-full text-[10px] font-semibold px-1.5 py-0.5"
                      style={{ backgroundColor: "rgba(84, 72, 217,0.15)", color: "#5448d9" }}
                    >
                      needs reply
                    </span>
                  )}
                </div>
                {c.needs_attention && c.note && (
                  <div className="mt-0.5 truncate text-[11px]" style={{ color: "#5448d9" }}>
                    {c.note}
                  </div>
                )}
                <div className="truncate text-xs mt-0.5" style={{ color: "var(--text-muted)" }}>
                  {c.last_message}
                </div>
                <div className="text-[10px] mt-0.5" style={{ color: "var(--text-muted)" }}>
                  {c.count} messages
                </div>
              </button>
            ))}
            </div>
          </div>

          {/* Thread — WhatsApp dark chat style (matching the site phone mockup) */}
          <div
            className={`${active ? "flex" : "hidden lg:flex"} flex-col rounded-2xl overflow-hidden`}
            style={{ height: "70dvh", border: "1px solid var(--border)" }}
          >
            {/* Mobile thread header — back to the contacts list */}
            {active && (
              <div
                className="on-dark flex items-center gap-2 px-3 py-2 lg:hidden"
                style={{ backgroundColor: "#1F2C33", borderBottom: "1px solid #2A2440" }}
              >
                <button
                  onClick={() => setActive(null)}
                  className="grid h-11 w-11 place-items-center rounded-lg text-slate-300 transition-colors hover:bg-white/5"
                  aria-label="Back to chats"
                >
                  <svg className="h-5 w-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                    <path strokeLinecap="round" strokeLinejoin="round" d="M15 19l-7-7 7-7" />
                  </svg>
                </button>
                <span className="truncate text-sm font-medium text-white">{displayName(active)}</span>
              </div>
            )}
            {/* Messages */}
            <div
              className="min-h-0 flex-1 overflow-auto p-4 space-y-2"
              style={{ backgroundColor: "#0B141A" }}
            >
              {messages.map((m, i) => (
                <div
                  key={i}
                  className={`flex ${m.direction === "out" ? "justify-end" : "justify-start"}`}
                >
                  <div
                    className="max-w-[75%] whitespace-pre-wrap rounded-xl px-3 py-2 text-sm"
                    style={{
                      backgroundColor: m.direction === "out" ? "#005C4B" : "#202C33",
                      color: "#ffffff",
                    }}
                  >
                    {m.body}
                    {m.direction === "out" && m.status === "failed" && m.error_reason && (
                      <div className="mt-1 text-[10px] text-red-400">
                        ⚠ Not delivered: {m.error_reason}
                      </div>
                    )}
                    <div className="mt-1 flex items-center justify-end gap-1 text-[10px]" style={{ color: "#8d9fa8" }}>
                      <span>{new Date(m.created_at).toLocaleString()}</span>
                      {m.direction === "out" && (
                        <StatusTick status={m.status} reason={m.error_reason} />
                      )}
                    </div>
                  </div>
                </div>
              ))}
              <div ref={endRef} />
            </div>

            {/* Insert menu */}
            {(quickReplies.length > 0 || products.length > 0) && (
              <div
                ref={pickerRef}
                className="relative px-3 pt-2"
                style={{ backgroundColor: "#0B141A", borderTop: "1px solid #2A2440" }}
              >
                <div className="flex gap-2">
                  {quickReplies.length > 0 && (
                    <button
                      type="button"
                      onClick={() => setPicker((p) => (p === "replies" ? null : "replies"))}
                      className="min-h-11 rounded-lg px-3 py-1 text-xs font-medium transition-all sm:min-h-0"
                      style={{
                        backgroundColor: picker === "replies" ? "var(--brand-soft)" : "rgba(255,255,255,0.05)",
                        color: picker === "replies" ? "var(--brand)" : "#94a3b8",
                        border: `1px solid ${picker === "replies" ? "var(--brand)" : "#2A2440"}`,
                      }}
                    >
                      ⚡ Quick replies ▾
                    </button>
                  )}
                  {products.length > 0 && (
                    <button
                      type="button"
                      onClick={() => setPicker((p) => (p === "products" ? null : "products"))}
                      className="min-h-11 rounded-lg px-3 py-1 text-xs font-medium transition-all sm:min-h-0"
                      style={{
                        backgroundColor: picker === "products" ? "var(--brand-soft)" : "rgba(255,255,255,0.05)",
                        color: picker === "products" ? "var(--brand)" : "#94a3b8",
                        border: `1px solid ${picker === "products" ? "var(--brand)" : "#2A2440"}`,
                      }}
                    >
                      🛍 Products ▾
                    </button>
                  )}
                </div>

                {picker && (
                  <div
                    className="absolute bottom-full left-3 right-3 mb-1 max-h-[40vh] overflow-auto rounded-xl shadow-2xl"
                    style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
                  >
                    {picker === "replies" &&
                      quickReplies.map((q) => (
                        <button
                          key={`t-${q.name}`}
                          type="button"
                          onClick={() => {
                            setReply((r) => (r ? r + " " + q.text : q.text));
                            setPicker(null);
                          }}
                          className="block w-full px-3 py-2.5 text-left text-sm transition-all hover:opacity-80"
                          style={{ borderBottom: "1px solid var(--border-soft)" }}
                        >
                          <div className="font-medium text-white text-xs">⚡ {q.name}</div>
                          <div className="truncate text-xs mt-0.5" style={{ color: "var(--text-muted)" }}>{q.text}</div>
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
                          <span className="truncate text-white text-xs">🛍 {p.name}</span>
                          {p.price && <span className="shrink-0 text-xs text-emerald-400">{p.price}</span>}
                        </button>
                      ))}
                  </div>
                )}
              </div>
            )}

            {/* Reply box */}
            <div
              className="flex items-end gap-2 p-3"
              style={{ backgroundColor: "#0B141A", borderTop: "1px solid #2A2440" }}
            >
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
                placeholder="Reply as the business…"
                className="max-h-32 flex-1 resize-none rounded-xl px-3 py-2 text-sm focus:outline-none"
                style={{
                  backgroundColor: "#2A3942",
                  color: "#ffffff",
                  border: "1px solid #2A2440",
                }}
              />
              <button
                onClick={sendReply}
                disabled={sending || !reply.trim()}
                className="min-h-11 shrink-0 rounded-xl px-4 py-2 text-sm font-semibold text-white transition-all disabled:opacity-40 sm:min-h-0"
                style={{ backgroundColor: "var(--brand)" }}
              >
                {sending ? "Sending…" : "Send"}
              </button>
            </div>
          </div>
        </div>
      )}

      {convos && convos.length > 0 && (
        <p className="text-xs" style={{ color: "var(--text-muted)" }}>
          Replies send via WhatsApp. You can reply within 24h of the customer&apos;s last message (WhatsApp policy).
        </p>
      )}
    </div>
  );
}
