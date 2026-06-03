"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { api, type BotConfig } from "@/lib/api";

export default function Dashboard() {
  const [bots, setBots] = useState<BotConfig[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api.listBots().then(setBots).catch((e) => setError(e.message));
  }, []);

  const notConnected = (b: BotConfig) =>
    !b.phone_number_id || b.phone_number_id.startsWith("REPLACE_");

  return (
    <div>
      <div className="mb-6">
        <h1 className="text-2xl font-semibold">Your bots</h1>
        <p className="text-sm text-neutral-500">
          Each bot answers one WhatsApp number using its prompt and templates.
          Click a bot to open its workspace.
        </p>
      </div>

      {error && (
        <div className="mb-4 rounded-lg border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700">
          Couldn’t reach the API. Is the backend running / are you signed in?
          <br />
          <span className="text-red-500">{error}</span>
        </div>
      )}

      {bots === null && !error && (
        <p className="text-sm text-neutral-500">Loading…</p>
      )}

      {bots && bots.length === 0 && (
        <div className="rounded-xl border border-dashed border-neutral-300 bg-white p-10 text-center">
          <p className="mb-3 text-neutral-600">No bots yet.</p>
          <Link
            href="/setup"
            className="rounded-lg bg-[#25D366] px-4 py-2 text-sm font-medium text-white hover:bg-[#1ebe5b]"
          >
            Set up your first bot
          </Link>
        </div>
      )}

      <div className="grid gap-3 sm:grid-cols-2">
        {bots?.map((b) => (
          <Link
            key={b.id}
            href={`/bots/${b.id}`}
            className="block rounded-xl border border-neutral-200 bg-white p-5 text-left shadow-sm transition hover:border-[#25D366] hover:shadow-md"
          >
            <div className="flex items-start justify-between">
              <div>
                <h2 className="font-semibold">{b.name}</h2>
                <p className="font-mono text-xs text-neutral-500">
                  {b.phone_number_id}
                </p>
              </div>
              <div className="flex flex-col items-end gap-1">
                <span
                  className={`rounded-full px-2 py-0.5 text-xs ${
                    b.disabled
                      ? "bg-neutral-200 text-neutral-600"
                      : "bg-[#25D366]/15 text-[#1ebe5b]"
                  }`}
                >
                  {b.disabled ? "Disabled" : "Active"}
                </span>
                {notConnected(b) && (
                  <span className="rounded-full bg-neutral-100 px-2 py-0.5 text-xs text-neutral-600">
                    not connected
                  </span>
                )}
              </div>
            </div>
            <p className="mt-3 line-clamp-2 text-sm text-neutral-600">
              {b.system_prompt.slice(0, 140) || "No prompt set."}
            </p>
            <div className="mt-4 text-sm text-neutral-400">
              {b.templates?.length ?? 0} templates
            </div>
          </Link>
        ))}
      </div>
    </div>
  );
}
