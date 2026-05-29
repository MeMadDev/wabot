"use client";

import { useEffect, useState } from "react";
import { useParams } from "next/navigation";
import Link from "next/link";
import { api, type ConversationSummary, type StoredMessage } from "@/lib/api";

// StatusTick renders WhatsApp-style delivery ticks for outbound messages.
function StatusTick({ status }: { status?: string }) {
  switch (status) {
    case "read":
      return <span className="text-sky-500" title="Read">✓✓</span>;
    case "delivered":
      return <span title="Delivered">✓✓</span>;
    case "failed":
      return <span className="text-red-500" title="Failed">⚠</span>;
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

  useEffect(() => {
    api
      .listConversations(id)
      .then((c) => {
        setConvos(c);
        if (c.length && !active) setActive(c[0].wa_id);
      })
      .catch((e) => setError(e.message));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id]);

  useEffect(() => {
    if (!active) return;
    api
      .conversationMessages(id, active)
      .then(setMessages)
      .catch((e) => setError(e.message));
  }, [id, active]);

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <Link href={`/bots/${id}`} className="text-sm text-neutral-500 hover:underline">
          ← Back to bot
        </Link>
        <h1 className="text-lg font-semibold">Conversations</h1>
      </div>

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
                <div className="font-medium">{c.wa_id}</div>
                <div className="truncate text-xs text-neutral-500">
                  {c.last_message}
                </div>
                <div className="text-[10px] text-neutral-400">{c.count} messages</div>
              </button>
            ))}
          </div>

          {/* thread */}
          <div className="min-h-[60vh] rounded-xl border border-neutral-200 bg-[#efeae2] p-4">
            <div className="space-y-2">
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
                    <div className="mt-1 flex items-center justify-end gap-1 text-[10px] text-neutral-400">
                      <span>{new Date(m.created_at).toLocaleString()}</span>
                      {m.direction === "out" && <StatusTick status={m.status} />}
                    </div>
                  </div>
                </div>
              ))}
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
