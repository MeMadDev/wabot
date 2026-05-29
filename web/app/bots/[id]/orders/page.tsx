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
      <div className="flex items-center justify-between">
        <Link href="/" className="text-sm text-neutral-500 hover:underline">
          ← Back to dashboard
        </Link>
        <h1 className="text-lg font-semibold">Orders &amp; Enquiries</h1>
      </div>

      {error && (
        <div className="rounded-lg border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700">
          {error}
        </div>
      )}

      {events && events.length === 0 && (
        <p className="text-sm text-neutral-500">
          No orders or enquiries yet. When the bot completes an order or flags an
          enquiry, it shows up here.
        </p>
      )}

      <div className="space-y-2">
        {events?.map((e) => (
          <div
            key={e.id}
            className={`rounded-xl border bg-white p-4 ${
              e.status === "new" ? "border-amber-300" : "border-neutral-200"
            }`}
          >
            <div className="flex items-start justify-between gap-3">
              <div className="min-w-0">
                <div className="mb-1 flex items-center gap-2">
                  <span
                    className={`rounded-full px-2 py-0.5 text-[11px] font-medium ${
                      e.kind === "order"
                        ? "bg-[#25D366]/15 text-[#1ebe5b]"
                        : "bg-sky-100 text-sky-700"
                    }`}
                  >
                    {e.kind}
                  </span>
                  {e.status === "new" && (
                    <span className="rounded-full bg-amber-100 px-2 py-0.5 text-[11px] font-medium text-amber-700">
                      new
                    </span>
                  )}
                  <span className="text-xs text-neutral-400">
                    {new Date(e.created_at).toLocaleString()}
                  </span>
                </div>
                <p className="text-sm text-neutral-800">{e.summary}</p>
                <p className="mt-1 font-mono text-xs text-neutral-500">{e.wa_id}</p>
              </div>
              <div className="flex shrink-0 flex-col items-end gap-2 text-sm">
                <Link
                  href={`/bots/${id}/chats`}
                  className="text-[#25D366] hover:underline"
                >
                  Open chat
                </Link>
                {e.status === "new" && (
                  <button
                    onClick={() => markHandled(e.id)}
                    className="text-neutral-600 hover:underline"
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
