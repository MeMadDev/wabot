"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { api, type BotConfig } from "@/lib/api";

export default function Dashboard() {
  const [bots, setBots] = useState<BotConfig[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = () => {
    api
      .listBots()
      .then(setBots)
      .catch((e) => setError(e.message));
  };

  useEffect(load, []);

  const onDelete = async (id: string) => {
    if (!confirm(`Delete bot "${id}"? This cannot be undone.`)) return;
    try {
      await api.deleteBot(id);
      load();
    } catch (e) {
      alert((e as Error).message);
    }
  };

  const onToggle = async (b: BotConfig) => {
    try {
      await api.updateBot(b.id!, { ...b, disabled: !b.disabled });
      load();
    } catch (e) {
      alert((e as Error).message);
    }
  };

  const needsSetup = (b: BotConfig) =>
    b.phone_number_id.startsWith("REPLACE_");

  return (
    <div>
      <div className="mb-6 flex items-end justify-between">
        <div>
          <h1 className="text-2xl font-semibold">Your bots</h1>
          <p className="text-sm text-neutral-500">
            Each bot answers one WhatsApp number using its prompt and templates.
          </p>
        </div>
      </div>

      {error && (
        <div className="mb-4 rounded-lg border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700">
          Couldn’t reach the API at the configured base URL. Is the Go server
          running on :8080? <br />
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
          <div
            key={b.id}
            className="rounded-xl border border-neutral-200 bg-white p-5 shadow-sm"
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
                {needsSetup(b) && (
                  <span className="rounded-full bg-amber-100 px-2 py-0.5 text-xs text-amber-700">
                    needs number
                  </span>
                )}
              </div>
            </div>
            <p className="mt-3 line-clamp-2 text-sm text-neutral-600">
              {b.system_prompt.slice(0, 140) || "No prompt set."}
            </p>
            <div className="mt-4 flex items-center gap-4 text-sm">
              <span className="text-neutral-400">
                {b.templates?.length ?? 0} templates
              </span>
              <button
                onClick={() => onToggle(b)}
                className="ml-auto text-neutral-600 hover:underline"
              >
                {b.disabled ? "Enable" : "Disable"}
              </button>
              <Link
                href={`/bots/${b.id}`}
                className="font-medium text-[#25D366] hover:underline"
              >
                Edit
              </Link>
              <button
                onClick={() => onDelete(b.id!)}
                className="text-red-500 hover:underline"
              >
                Delete
              </button>
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}
