"use client";

import { useEffect, useState } from "react";
import { useParams } from "next/navigation";
import Link from "next/link";
import { api, type BotEvent } from "@/lib/api";

export default function Orders() {
  const { id } = useParams<{ id: string }>();
  const [events, setEvents] = useState<BotEvent[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = () =>
    api.listEvents(id).then(setEvents).catch((e) => setError(e.message));

  useEffect(() => {
    load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id]);

  const markHandled = async (eventId: number) => {
    try {
      await api.handleEvent(id, eventId);
      load();
    } catch (e) {
      alert((e as Error).message);
    }
  };

  return (
    <div className="space-y-4">
      {error && (
        <div
          className="rounded-xl px-4 py-3 text-sm text-red-300"
          style={{ backgroundColor: "rgba(248,113,113,0.1)", border: "1px solid rgba(248,113,113,0.2)" }}
        >
          {error}
        </div>
      )}

      {events && events.length === 0 && (
        <div
          className="rounded-2xl p-10 text-center"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
          <p className="text-sm" style={{ color: "var(--text-muted)" }}>
            No orders or enquiries yet. When the bot completes an order or flags an enquiry, it shows up here.
          </p>
        </div>
      )}

      <div className="space-y-3">
        {events?.map((e) => (
          <div
            key={e.id}
            className="rounded-2xl p-4 transition-all"
            style={{
              backgroundColor: "var(--bg-card)",
              border: `1px solid ${e.status === "new" ? "rgba(249,115,22,0.3)" : "var(--border)"}`,
            }}
          >
            <div className="flex items-start justify-between gap-3">
              <div className="min-w-0">
                <div className="mb-2 flex items-center gap-2 flex-wrap">
                  <span
                    className="rounded-full text-[11px] font-semibold px-2.5 py-0.5"
                    style={{
                      backgroundColor: e.kind === "order" ? "rgba(16,185,129,0.12)" : "rgba(59,130,246,0.12)",
                      color: e.kind === "order" ? "#10b981" : "#60a5fa",
                    }}
                  >
                    {e.kind}
                  </span>
                  {e.status === "new" && (
                    <span
                      className="rounded-full text-[11px] font-semibold px-2.5 py-0.5"
                      style={{ backgroundColor: "rgba(249,115,22,0.12)", color: "var(--brand)" }}
                    >
                      new
                    </span>
                  )}
                  <span className="text-xs" style={{ color: "var(--text-muted)" }}>
                    {new Date(e.created_at).toLocaleString()}
                  </span>
                </div>
                <p className="text-sm text-white">{e.summary}</p>
                <p className="mt-1 font-mono text-xs" style={{ color: "var(--text-muted)" }}>{e.wa_id}</p>
              </div>
              <div className="flex shrink-0 flex-col items-end gap-2 text-sm">
                <Link
                  href={`/bots/${id}/chats`}
                  className="font-medium transition-colors hover:underline"
                  style={{ color: "var(--brand)" }}
                >
                  Open chat
                </Link>
                {e.status === "new" && (
                  <button
                    onClick={() => markHandled(e.id)}
                    className="font-medium transition-colors hover:underline"
                    style={{ color: "var(--text-secondary)" }}
                  >
                    Mark handled
                  </button>
                )}
              </div>
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}
