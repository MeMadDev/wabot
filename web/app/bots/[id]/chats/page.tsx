"use client";

import { useEffect, useRef, useState } from "react";
import { useParams } from "next/navigation";
import { api, type ConversationSummary, type Product, type StoredMessage } from "@/lib/api";

// StatusTick renders WhatsApp-style delivery ticks for outbound messages. On a
// failed message it shows the reason on hover (and a short inline note).
function StatusTick({ status, reason }: { status?: string; reason?: string }) {
  switch (status) {
    case "read":
      return <span className="text-sky-500" title="Read">✓✓</span>;
    case "delivered":
      return <span title="Delivered">✓✓</span>;
    case "failed":
      return (
        <span
          className="cursor-help text-red-500"
          title={reason ? `Failed: ${reason}` : "Failed"}
        >
          ⚠
        </span>
      );
    case "sent":
      return <span title="Sent">✓</span>;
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
  const endRef = useRef<HTMLDivElement>(null);
  // Quick replies: the bot's text templates, insertable into the reply box.
  const [quickReplies, setQuickReplies] = useState<{ name: string; text: string }[]>([]);
  // Products: shown for reference during a chat; tapping inserts name + price.
  const [products, setProducts] = useState<Product[]>([]);
  // Which insert menu is open (null = closed) so the composer stays uncluttered.
  const [picker, setPicker] = useState<null | "replies" | "products">(null);
  const pickerRef = useRef<HTMLDivElement>(null);

  // Dismiss the insert menu on click-outside or Escape.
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
    api
      .getBot(id)
      .then((b) =>
        setQuickReplies(
          (b.templates ?? [])
            .filter((t) => (t.type ?? "text") === "text" && (t.response ?? "").trim())
            .map((t) => ({ name: t.name, text: t.response as string })),
        ),
      )
      .catch(() => {});
    api
      .listProducts(id)
      .then((ps) => setProducts(ps.filter((p) => p.active !== false)))
      .catch(() => {});
  }, [id]);

  const productText = (p: Product) => {
    let s = p.name;
    if (p.price) s += ` — ${p.price}`;
    if (p.buy_url) s += `\n${p.buy_url}`;
    return s;
  };

  const loadConvos = () =>
    api
      .listConversations(id)
      .then((c) => {
        setConvos(c);
        setActive((cur) => cur ?? (c.length ? c[0].wa_id : null));
      })
      .catch((e) => setError(e.message));

  const loadMessages = (waId: string) =>
    api
      .conversationMessages(id, waId)
      .then(setMessages)
      .catch((e) => setError(e.message));

  useEffect(() => {
    loadConvos();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id]);

  useEffect(() => {
    if (active) loadMessages(active);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id, active]);

  // Always show the latest messages: jump to the bottom when the thread loads or
  // a new message arrives.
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
      await loadConvos(); // clears the "needs reply" flag
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setSending(false);
    }
  };

  return (
    <div className="space-y-4">
      {error && (
        <div className="rounded-lg border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700">
          {error}
        </div>
      )}

      {convos && convos.length === 0 && (
        <p className="text-sm text-neutral-500">No conversations yet.</p>
      )}

      {convos && convos.length > 0 && (
        <div className="grid grid-cols-[260px_1fr] gap-4">
          {/* contacts list */}
          <div className="space-y-1 rounded-xl border border-neutral-200 bg-white p-2">
            {convos.map((c) => (
              <button
                key={c.wa_id}
                onClick={() => setActive(c.wa_id)}
                className={`w-full rounded-lg px-3 py-2 text-left text-sm ${
                  active === c.wa_id ? "bg-[#25D366]/10" : "hover:bg-neutral-100"
                }`}
              >
                <div className="flex items-center justify-between">
                  <span className="font-medium">{c.wa_id}</span>
                  {c.needs_attention && (
                    <span className="rounded-full bg-amber-100 px-2 py-0.5 text-[10px] font-medium text-amber-700">
                      ● needs reply
                    </span>
                  )}
                </div>
                {c.needs_attention && c.note && (
                  <div className="mt-0.5 truncate text-[11px] text-amber-700">
                    {c.note}
                  </div>
                )}
                <div className="truncate text-xs text-neutral-500">
                  {c.last_message}
                </div>
                <div className="text-[10px] text-neutral-400">{c.count} messages</div>
              </button>
            ))}
          </div>

          {/* thread */}
          <div className="flex h-[70vh] flex-col rounded-xl border border-neutral-200 bg-[#efeae2]">
            <div className="flex-1 space-y-2 overflow-auto p-4">
              {messages.map((m, i) => (
                <div
                  key={i}
                  className={`flex ${m.direction === "out" ? "justify-end" : "justify-start"}`}
                >
                  <div
                    className={`max-w-[75%] whitespace-pre-wrap rounded-lg px-3 py-2 text-sm shadow-sm ${
                      m.direction === "out"
                        ? "bg-[#d9fdd3]"
                        : "bg-white"
                    }`}
                  >
                    {m.body}
                    {m.direction === "out" && m.status === "failed" && m.error_reason && (
                      <div className="mt-1 text-[10px] text-red-500">
                        ⚠ Not delivered: {m.error_reason}
                      </div>
                    )}
                    <div className="mt-1 flex items-center justify-end gap-1 text-[10px] text-neutral-400">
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

            {/* insert menu: a button opens a list of canned replies / products */}
            {(quickReplies.length > 0 || products.length > 0) && (
              <div ref={pickerRef} className="relative border-t border-neutral-200 bg-white px-3 pt-2">
                <div className="flex gap-2">
                  {quickReplies.length > 0 && (
                    <button
                      type="button"
                      onClick={() => setPicker((p) => (p === "replies" ? null : "replies"))}
                      className={`rounded-lg border px-3 py-1 text-xs font-medium ${
                        picker === "replies"
                          ? "border-[#25D366] text-[#1ebe5b]"
                          : "border-neutral-300 text-neutral-600 hover:border-[#25D366]"
                      }`}
                    >
                      ⚡ Quick replies <span className="text-neutral-400">▾</span>
                    </button>
                  )}
                  {products.length > 0 && (
                    <button
                      type="button"
                      onClick={() => setPicker((p) => (p === "products" ? null : "products"))}
                      className={`rounded-lg border px-3 py-1 text-xs font-medium ${
                        picker === "products"
                          ? "border-[#25D366] text-[#1ebe5b]"
                          : "border-neutral-300 text-neutral-600 hover:border-[#25D366]"
                      }`}
                    >
                      🛍 Products <span className="text-neutral-400">▾</span>
                    </button>
                  )}
                </div>

                {picker && (
                  <div className="absolute bottom-full left-3 right-3 mb-1 max-h-[40vh] overflow-auto rounded-lg border border-neutral-200 bg-white shadow-lg">
                    {picker === "replies" &&
                      quickReplies.map((q) => (
                        <button
                          key={`t-${q.name}`}
                          type="button"
                          onClick={() => {
                            setReply((r) => (r ? r + " " + q.text : q.text));
                            setPicker(null);
                          }}
                          className="block w-full border-b border-neutral-100 px-3 py-2 text-left text-sm last:border-0 hover:bg-neutral-50"
                        >
                          <div className="font-medium text-neutral-700">⚡ {q.name}</div>
                          <div className="truncate text-xs text-neutral-400">{q.text}</div>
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
                          className="flex w-full items-center justify-between gap-2 border-b border-neutral-100 px-3 py-2 text-left text-sm last:border-0 hover:bg-neutral-50"
                        >
                          <span className="truncate text-neutral-700">🛍 {p.name}</span>
                          {p.price && <span className="shrink-0 text-xs text-[#1ebe5b]">{p.price}</span>}
                        </button>
                      ))}
                  </div>
                )}
              </div>
            )}

            {/* staff reply box */}
            <div className="flex items-end gap-2 border-t border-neutral-200 bg-white p-3">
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
                className="max-h-32 flex-1 resize-none rounded-lg border border-neutral-300 px-3 py-2 text-sm focus:border-[#25D366] focus:outline-none"
              />
              <button
                onClick={sendReply}
                disabled={sending || !reply.trim()}
                className="shrink-0 rounded-lg bg-[#25D366] px-4 py-2 text-sm font-medium text-white hover:bg-[#1ebe5b] disabled:opacity-50"
              >
                {sending ? "Sending…" : "Send"}
              </button>
            </div>
          </div>
        </div>
      )}

      {convos && convos.length > 0 && (
        <p className="text-xs text-neutral-400">
          Replies send via WhatsApp and are allowed within 24h of the customer&apos;s last
          message (WhatsApp policy).
        </p>
      )}
    </div>
  );
}
