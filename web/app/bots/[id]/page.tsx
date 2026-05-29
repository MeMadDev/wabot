"use client";

import { useEffect, useState } from "react";
import { useParams } from "next/navigation";
import Link from "next/link";
import { api, type BotConfig } from "@/lib/api";
import TemplateEditor from "@/components/TemplateEditor";
import { PromptTips, TemplateTips } from "@/components/Guidance";

const inputCls =
  "w-full rounded-lg border border-neutral-300 px-3 py-2 text-sm focus:border-[#25D366] focus:outline-none";
const labelCls = "block text-sm font-medium text-neutral-700 mb-1";

export default function EditBot() {
  const { id } = useParams<{ id: string }>();

  const [bot, setBot] = useState<BotConfig | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);

  useEffect(() => {
    api.getBot(id).then(setBot).catch((e) => setError(e.message));
  }, [id]);

  const save = async () => {
    if (!bot) return;
    setSaving(true);
    setError(null);
    setSaved(false);
    try {
      await api.updateBot(id, bot);
      setSaved(true);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setSaving(false);
    }
  };

  if (error && !bot)
    return <p className="text-sm text-red-600">{error}</p>;
  if (!bot) return <p className="text-sm text-neutral-500">Loading…</p>;

  const set = (patch: Partial<BotConfig>) => {
    setBot({ ...bot, ...patch });
    setSaved(false);
  };

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between">
        <Link href="/" className="text-sm text-neutral-500 hover:underline">
          ← Back to dashboard
        </Link>
        <div className="flex items-center gap-3">
          <Link
            href={`/bots/${id}/chats`}
            className="text-sm text-neutral-600 hover:text-neutral-900"
          >
            Conversations
          </Link>
          {saved && <span className="text-sm text-[#25D366]">Saved ✓</span>}
          <button
            onClick={save}
            disabled={saving}
            className="rounded-lg bg-[#25D366] px-4 py-2 text-sm font-medium text-white hover:bg-[#1ebe5b] disabled:opacity-50"
          >
            {saving ? "Saving…" : "Save changes"}
          </button>
        </div>
      </div>

      <h1 className="text-2xl font-semibold">{bot.name}</h1>

      {error && (
        <div className="rounded-lg border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700">
          {error}
        </div>
      )}

      <section className="rounded-xl border border-neutral-200 bg-white p-5">
        <div className="grid gap-4 sm:grid-cols-2">
          <div>
            <label className={labelCls}>Bot name</label>
            <input
              className={inputCls}
              value={bot.name}
              onChange={(e) => set({ name: e.target.value })}
            />
          </div>
          <div>
            <label className={labelCls}>WhatsApp phone number ID</label>
            <input
              className={inputCls}
              value={bot.phone_number_id}
              onChange={(e) => set({ phone_number_id: e.target.value })}
            />
            <p className="mt-1 text-xs text-neutral-500">
              Must be unique across bots — the shared webhook routes each
              incoming message to the bot with the matching number ID.
            </p>
          </div>
        </div>

        <label className="mt-4 flex items-center gap-2 text-sm">
          <input
            type="checkbox"
            className="h-4 w-4 accent-[#25D366]"
            checked={!bot.disabled}
            onChange={(e) => set({ disabled: !e.target.checked })}
          />
          <span className={bot.disabled ? "text-neutral-500" : "text-neutral-800"}>
            {bot.disabled
              ? "Disabled — this bot ignores incoming messages"
              : "Active — this bot replies to incoming messages"}
          </span>
        </label>
      </section>

      <section className="space-y-3 rounded-xl border border-neutral-200 bg-white p-5">
        <label className={labelCls}>Behaviour prompt</label>
        <PromptTips />
        <textarea
          className={`${inputCls} font-mono`}
          rows={14}
          value={bot.system_prompt}
          onChange={(e) => set({ system_prompt: e.target.value })}
        />
      </section>

      <section className="space-y-3 rounded-xl border border-neutral-200 bg-white p-5">
        <h2 className="text-lg font-semibold">Templates</h2>
        <TemplateTips />
        <TemplateEditor
          templates={bot.templates ?? []}
          onChange={(templates) => set({ templates })}
        />
      </section>

      <div className="flex justify-end">
        <button
          onClick={save}
          disabled={saving}
          className="rounded-lg bg-[#25D366] px-4 py-2 text-sm font-medium text-white hover:bg-[#1ebe5b] disabled:opacity-50"
        >
          {saving ? "Saving…" : "Save changes"}
        </button>
      </div>
    </div>
  );
}
