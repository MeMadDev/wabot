"use client";

import { useEffect, useState } from "react";
import { useParams } from "next/navigation";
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
      // The response has the token blanked + whatsapp_connected set, so adopting
      // it flips the "connected" badge and clears the entered secret from state.
      const fresh = await api.updateBot(id, bot);
      setBot(fresh);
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
      <div className="flex items-center justify-end gap-3">
        {saved && <span className="text-sm text-[#25D366]">Saved ✓</span>}
        <button
          onClick={save}
          disabled={saving}
          className="rounded-lg bg-[#25D366] px-4 py-2 text-sm font-medium text-white hover:bg-[#1ebe5b] disabled:opacity-50"
        >
          {saving ? "Saving…" : "Save changes"}
        </button>
      </div>

      {error && (
        <div className="rounded-lg border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700">
          {error}
        </div>
      )}

      <section className="rounded-xl border border-neutral-200 bg-white p-5">
        <div>
          <label className={labelCls}>Bot name</label>
          <input
            className={inputCls}
            value={bot.name}
            onChange={(e) => set({ name: e.target.value })}
          />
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

      {/* Connect WhatsApp — per-bot number + token (token is write-only) */}
      <section className="space-y-4 rounded-xl border border-neutral-200 bg-white p-5">
        <div className="flex items-center justify-between">
          <h2 className="text-lg font-semibold">Connect WhatsApp</h2>
          <span
            className={`rounded-full px-2 py-0.5 text-xs ${
              bot.whatsapp_connected
                ? "bg-[#25D366]/15 text-[#1ebe5b]"
                : "bg-neutral-200 text-neutral-600"
            }`}
          >
            {bot.whatsapp_connected ? "Token connected ✓" : "No token"}
          </span>
        </div>
        <p className="text-sm text-neutral-500">
          Connect this bot to a WhatsApp number so it replies on WhatsApp. Try the
          bot in the <b>Test chat</b> first — you don&apos;t need this to test.
        </p>
        <div className="grid gap-4 sm:grid-cols-2">
          <div>
            <label className={labelCls}>WhatsApp phone number ID</label>
            <input
              className={inputCls}
              value={bot.phone_number_id}
              onChange={(e) => set({ phone_number_id: e.target.value })}
              placeholder="From Meta → WhatsApp → API Setup"
            />
            <p className="mt-1 text-xs text-neutral-500">
              Unique per bot — the shared webhook routes each number to its bot.
            </p>
          </div>
          <div>
            <label className={labelCls}>WhatsApp access token</label>
            <input
              type="password"
              autoComplete="off"
              className={inputCls}
              value={bot.access_token ?? ""}
              onChange={(e) => set({ access_token: e.target.value })}
              placeholder={
                bot.whatsapp_connected
                  ? "•••••••• (leave blank to keep current)"
                  : "Paste the token to connect"
              }
            />
            <p className="mt-1 text-xs text-neutral-500">
              Stored encrypted; never shown again. Leave blank to keep the existing
              token. Without one, the bot uses the platform&apos;s default token.
            </p>
          </div>
        </div>
      </section>

      {/* Share & embed — public link + website widget (off by default) */}
      <ShareEmbed
        id={id}
        enabled={!!bot.public_enabled}
        onToggle={(v) => set({ public_enabled: v })}
      />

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

function ShareEmbed({
  id,
  enabled,
  onToggle,
}: {
  id: string;
  enabled: boolean;
  onToggle: (v: boolean) => void;
}) {
  const [origin, setOrigin] = useState("");
  const [copied, setCopied] = useState<string | null>(null);
  useEffect(() => setOrigin(window.location.origin), []);

  const link = `${origin}/chat/${id}`;
  const snippet = `<iframe src="${link}" style="width:380px;height:560px;border:0;border-radius:12px" title="Chat"></iframe>`;
  const copy = (text: string, what: string) => {
    navigator.clipboard?.writeText(text);
    setCopied(what);
    setTimeout(() => setCopied(null), 1500);
  };

  return (
    <section className="space-y-3 rounded-xl border border-neutral-200 bg-white p-5">
      <div className="flex items-center justify-between">
        <h2 className="text-lg font-semibold">Share &amp; embed</h2>
        <span
          className={`rounded-full px-2 py-0.5 text-xs ${
            enabled ? "bg-[#25D366]/15 text-[#1ebe5b]" : "bg-neutral-200 text-neutral-600"
          }`}
        >
          {enabled ? "Public" : "Off"}
        </span>
      </div>
      <label className="flex items-center gap-2 text-sm">
        <input
          type="checkbox"
          className="h-4 w-4 accent-[#25D366]"
          checked={enabled}
          onChange={(e) => onToggle(e.target.checked)}
        />
        <span className={enabled ? "text-neutral-800" : "text-neutral-600"}>
          Allow anyone with the link to chat with this bot (no login)
        </span>
      </label>
      <p className="text-xs text-neutral-500">
        Off by default. When on, the bot answers a public link and an embeddable widget —
        rate-limited with a daily cap. <b>Save changes</b> to apply.
      </p>

      {enabled && (
        <div className="space-y-3 border-t border-neutral-100 pt-3">
          <div>
            <div className="mb-1 text-xs font-medium text-neutral-500">Shareable link</div>
            <div className="flex gap-2">
              <input readOnly value={link} className={`${inputCls} font-mono text-xs`} />
              <button
                type="button"
                onClick={() => copy(link, "link")}
                className="shrink-0 rounded-lg border border-neutral-300 px-3 text-sm hover:bg-neutral-100"
              >
                {copied === "link" ? "Copied ✓" : "Copy"}
              </button>
            </div>
          </div>
          <div>
            <div className="mb-1 text-xs font-medium text-neutral-500">Embed on your website</div>
            <div className="flex gap-2">
              <textarea
                readOnly
                rows={2}
                value={snippet}
                className={`${inputCls} font-mono text-xs`}
              />
              <button
                type="button"
                onClick={() => copy(snippet, "snippet")}
                className="shrink-0 rounded-lg border border-neutral-300 px-3 text-sm hover:bg-neutral-100"
              >
                {copied === "snippet" ? "Copied ✓" : "Copy"}
              </button>
            </div>
          </div>
        </div>
      )}
    </section>
  );
}
