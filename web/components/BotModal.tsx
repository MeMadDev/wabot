"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { api, type BotConfig, type BotStats } from "@/lib/api";

// BotModal shows a bot's full details with Disable/Edit/Delete actions at the top.
export default function BotModal({
  bot,
  onClose,
  onToggle,
  onDelete,
}: {
  bot: BotConfig;
  onClose: () => void;
  onToggle: () => void;
  onDelete: () => void;
}) {
  const [stats, setStats] = useState<BotStats | null>(null);

  // Close on Escape.
  useEffect(() => {
    const h = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", h);
    return () => window.removeEventListener("keydown", h);
  }, [onClose]);

  // Load overview stats.
  useEffect(() => {
    if (bot.id) api.botStats(bot.id).then(setStats).catch(() => {});
  }, [bot.id]);

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4"
      onClick={onClose}
    >
      <div
        className="max-h-[85vh] w-full max-w-2xl overflow-auto rounded-2xl bg-white shadow-xl"
        onClick={(e) => e.stopPropagation()}
      >
        {/* header: title + actions */}
        <div className="sticky top-0 z-10 flex flex-wrap items-center justify-between gap-3 border-b border-neutral-200 bg-white px-6 py-4">
          <div className="flex items-center gap-2">
            <h2 className="text-lg font-semibold">{bot.name}</h2>
            <span
              className={`rounded-full px-2 py-0.5 text-xs ${
                bot.disabled
                  ? "bg-neutral-200 text-neutral-600"
                  : "bg-[#25D366]/15 text-[#1ebe5b]"
              }`}
            >
              {bot.disabled ? "Disabled" : "Active"}
            </span>
          </div>
          <div className="flex items-center gap-2 text-sm">
            <button
              onClick={onToggle}
              className="rounded-lg border border-neutral-300 px-3 py-1.5 hover:bg-neutral-100"
            >
              {bot.disabled ? "Enable" : "Disable"}
            </button>
            <Link
              href={`/bots/${bot.id}`}
              className="rounded-lg bg-[#25D366] px-3 py-1.5 font-medium text-white hover:bg-[#1ebe5b]"
            >
              Edit
            </Link>
            <button
              onClick={onDelete}
              className="rounded-lg border border-red-200 px-3 py-1.5 text-red-600 hover:bg-red-50"
            >
              Delete
            </button>
            <button
              onClick={onClose}
              aria-label="Close"
              className="ml-1 px-2 text-neutral-400 hover:text-neutral-700"
            >
              ✕
            </button>
          </div>
        </div>

        {/* body: details */}
        <div className="space-y-5 px-6 py-5 text-sm">
          {/* overview stats */}
          <div className="grid grid-cols-2 gap-2 sm:grid-cols-5">
            <Stat label="Chats" value={stats?.conversations} />
            <Stat label="Orders" value={stats?.orders} />
            <Stat label="Enquiries" value={stats?.enquiries} />
            <Stat label="Needs reply" value={stats?.needs_reply} accent={!!stats?.needs_reply} />
            <Stat label="Tokens" value={stats?.tokens} />
          </div>

          <div className="flex gap-4 text-sm">
            <Link href={`/bots/${bot.id}/orders`} className="font-medium text-[#25D366] hover:underline">
              Orders &amp; enquiries →
            </Link>
            <Link href={`/bots/${bot.id}/products`} className="font-medium text-[#25D366] hover:underline">
              Products →
            </Link>
            <Link href={`/bots/${bot.id}/chats`} className="font-medium text-[#25D366] hover:underline">
              Conversations →
            </Link>
          </div>

          <Detail label="WhatsApp number ID" value={bot.phone_number_id} mono />
          {bot.model ? <Detail label="Model" value={bot.model} /> : null}

          <div>
            <div className="mb-1 text-xs font-medium text-neutral-500">
              Templates ({bot.templates?.length ?? 0})
            </div>
            {bot.templates && bot.templates.length > 0 ? (
              <div className="flex flex-wrap gap-2">
                {bot.templates.map((t) => (
                  <span
                    key={t.name}
                    className="rounded-full bg-neutral-100 px-2 py-0.5 text-xs text-neutral-600"
                  >
                    {t.name} · {t.type || "text"}
                  </span>
                ))}
              </div>
            ) : (
              <p className="text-neutral-400">No templates.</p>
            )}
          </div>

          <div>
            <div className="mb-1 text-xs font-medium text-neutral-500">
              Behaviour prompt
            </div>
            <pre className="max-h-72 overflow-auto whitespace-pre-wrap rounded-lg bg-neutral-50 p-3 text-xs text-neutral-700">
              {bot.system_prompt || "—"}
            </pre>
          </div>

          <Link
            href={`/bots/${bot.id}/chats`}
            className="inline-block font-medium text-[#25D366] hover:underline"
          >
            View conversations →
          </Link>
        </div>
      </div>
    </div>
  );
}

function Stat({
  label,
  value,
  accent,
}: {
  label: string;
  value?: number;
  accent?: boolean;
}) {
  return (
    <div
      className={`rounded-lg border p-3 text-center ${
        accent ? "border-amber-300 bg-amber-50" : "border-neutral-200 bg-neutral-50"
      }`}
    >
      <div className={`text-xl font-semibold ${accent ? "text-amber-700" : "text-neutral-800"}`}>
        {value ?? "—"}
      </div>
      <div className="text-[11px] text-neutral-500">{label}</div>
    </div>
  );
}

function Detail({
  label,
  value,
  mono,
}: {
  label: string;
  value: string;
  mono?: boolean;
}) {
  return (
    <div>
      <div className="mb-1 text-xs font-medium text-neutral-500">{label}</div>
      <div className={mono ? "font-mono text-neutral-800" : "text-neutral-800"}>
        {value}
      </div>
    </div>
  );
}
