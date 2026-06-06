"use client";

import { useEffect, useState } from "react";
import { useParams } from "next/navigation";
import { api, type BotConfig } from "@/lib/api";
import TemplateEditor from "@/components/TemplateEditor";
import { PromptTips, TemplateTips } from "@/components/Guidance";

const inputCls = "w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none transition-all";
const inputStyle = {
  backgroundColor: "var(--bg-app)",
  color: "var(--text-primary)",
  border: "1px solid var(--border)",
};
const labelCls = "block text-xs font-semibold uppercase tracking-wider mb-1.5";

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
    return <p className="text-sm" style={{ color: "#f87171" }}>{error}</p>;
  if (!bot)
    return <p className="text-sm" style={{ color: "var(--text-muted)" }}>Loading…</p>;

  const set = (patch: Partial<BotConfig>) => {
    setBot({ ...bot, ...patch });
    setSaved(false);
  };

  return (
    <div className="space-y-6">
      {/* Save bar */}
      <div className="flex items-center justify-end gap-3">
        {saved && <span className="text-sm text-emerald-400">Saved ✓</span>}
        {error && <span className="text-sm text-red-400">{error}</span>}
        <button
          onClick={save}
          disabled={saving}
          className="rounded-xl px-5 py-2.5 text-sm font-semibold text-white transition-all disabled:opacity-50 hover:opacity-90"
          style={{ backgroundColor: "var(--brand)" }}
        >
          {saving ? "Saving…" : "Save changes"}
        </button>
      </div>

      {/* Bot name + enable */}
      <section
        className="rounded-2xl p-5 space-y-4"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      >
        <h2 className="text-sm font-semibold text-white">Bot details</h2>
        <div>
          <label className={labelCls} style={{ color: "var(--text-muted)" }}>Bot name</label>
          <input
            className={inputCls}
            style={inputStyle}
            value={bot.name}
            onChange={(e) => set({ name: e.target.value })}
          />
        </div>
        <label className="flex items-center gap-2.5 text-sm cursor-pointer">
          <input
            type="checkbox"
            className="h-4 w-4 rounded"
            style={{ accentColor: "var(--brand)" }}
            checked={!bot.disabled}
            onChange={(e) => set({ disabled: !e.target.checked })}
          />
          <span style={{ color: bot.disabled ? "var(--text-muted)" : "var(--text-primary)" }}>
            {bot.disabled
              ? "Disabled — this bot ignores incoming messages"
              : "Active — this bot replies to incoming messages"}
          </span>
        </label>
      </section>

      {/* Connect WhatsApp */}
      <section
        className="rounded-2xl p-5 space-y-4"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      >
        <div className="flex items-center justify-between">
          <h2 className="text-sm font-semibold text-white">Connect WhatsApp</h2>
          <span
            className="rounded-full text-xs font-semibold px-2.5 py-0.5"
            style={{
              backgroundColor: bot.whatsapp_connected ? "rgba(16,185,129,0.12)" : "rgba(100,116,139,0.12)",
              color: bot.whatsapp_connected ? "#10b981" : "#94a3b8",
            }}
          >
            {bot.whatsapp_connected ? "Token connected ✓" : "No token"}
          </span>
        </div>
        <p className="text-sm" style={{ color: "var(--text-muted)" }}>
          Connect this bot to a WhatsApp number. Try the bot in <strong className="text-white">Test Chat</strong> first — you don&apos;t need this to test.
        </p>
        <div className="grid gap-4 sm:grid-cols-2">
          <div>
            <label className={labelCls} style={{ color: "var(--text-muted)" }}>Phone number ID</label>
            <input
              className={inputCls}
              style={inputStyle}
              value={bot.phone_number_id}
              onChange={(e) => set({ phone_number_id: e.target.value })}
              placeholder="From Meta → WhatsApp → API Setup"
            />
            <p className="mt-1 text-xs" style={{ color: "var(--text-muted)" }}>Unique per bot — the webhook routes each number to its bot.</p>
          </div>
          <div>
            <label className={labelCls} style={{ color: "var(--text-muted)" }}>Access token</label>
            <input
              type="password"
              autoComplete="off"
              className={inputCls}
              style={inputStyle}
              value={bot.access_token ?? ""}
              onChange={(e) => set({ access_token: e.target.value })}
              placeholder={bot.whatsapp_connected ? "•••••••• (leave blank to keep)" : "Paste the token to connect"}
            />
            <p className="mt-1 text-xs" style={{ color: "var(--text-muted)" }}>
              Stored encrypted; never shown again. Leave blank to keep the existing token.
            </p>
          </div>
        </div>
      </section>

      {/* Share & embed */}
      <ShareEmbed id={id} enabled={!!bot.public_enabled} onToggle={(v) => set({ public_enabled: v })} />

      {/* Behaviour prompt */}
      <section
        className="rounded-2xl p-5 space-y-4"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      >
        <h2 className="text-sm font-semibold text-white">Behaviour prompt</h2>
        <PromptTips />
        <textarea
          className={`${inputCls} font-mono`}
          style={inputStyle}
          rows={14}
          value={bot.system_prompt}
          onChange={(e) => set({ system_prompt: e.target.value })}
        />
      </section>

      {/* Templates */}
      <section
        className="rounded-2xl p-5 space-y-4"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      >
        <h2 className="text-sm font-semibold text-white">Templates</h2>
        <TemplateTips />
        <TemplateEditor templates={bot.templates ?? []} onChange={(templates) => set({ templates })} />
      </section>

      <div className="flex justify-end">
        <button
          onClick={save}
          disabled={saving}
          className="rounded-xl px-5 py-2.5 text-sm font-semibold text-white transition-all disabled:opacity-50 hover:opacity-90"
          style={{ backgroundColor: "var(--brand)" }}
        >
          {saving ? "Saving…" : "Save changes"}
        </button>
      </div>
    </div>
  );
}

function ShareEmbed({ id, enabled, onToggle }: { id: string; enabled: boolean; onToggle: (v: boolean) => void }) {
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
    <section
      className="rounded-2xl p-5 space-y-4"
      style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
    >
      <div className="flex items-center justify-between">
        <h2 className="text-sm font-semibold text-white">Share &amp; embed</h2>
        <span
          className="rounded-full text-xs font-semibold px-2.5 py-0.5"
          style={{
            backgroundColor: enabled ? "rgba(16,185,129,0.12)" : "rgba(100,116,139,0.12)",
            color: enabled ? "#10b981" : "#94a3b8",
          }}
        >
          {enabled ? "Public" : "Off"}
        </span>
      </div>
      <label className="flex items-center gap-2.5 text-sm cursor-pointer">
        <input
          type="checkbox"
          className="h-4 w-4"
          style={{ accentColor: "var(--brand)" }}
          checked={enabled}
          onChange={(e) => onToggle(e.target.checked)}
        />
        <span style={{ color: enabled ? "var(--text-primary)" : "var(--text-muted)" }}>
          Allow anyone with the link to chat with this bot (no login required)
        </span>
      </label>
      <p className="text-xs" style={{ color: "var(--text-muted)" }}>
        Off by default. When on, the bot answers a public link and an embeddable widget — rate-limited with a daily cap.{" "}
        <strong className="text-white">Save changes</strong> to apply.
      </p>
      {enabled && (
        <div className="space-y-3 pt-3" style={{ borderTop: "1px solid var(--border-soft)" }}>
          <div>
            <div className="mb-1.5 text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Shareable link</div>
            <div className="flex gap-2">
              <input readOnly value={link} className={`${inputCls} font-mono text-xs flex-1`} style={inputStyle} />
              <button
                type="button"
                onClick={() => copy(link, "link")}
                className="shrink-0 rounded-xl px-3 text-sm font-medium transition-all"
                style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
              >
                {copied === "link" ? "Copied ✓" : "Copy"}
              </button>
            </div>
          </div>
          <div>
            <div className="mb-1.5 text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Embed on your website</div>
            <div className="flex gap-2">
              <textarea readOnly rows={2} value={snippet} className={`${inputCls} font-mono text-xs flex-1`} style={inputStyle} />
              <button
                type="button"
                onClick={() => copy(snippet, "snippet")}
                className="shrink-0 rounded-xl px-3 text-sm font-medium transition-all"
                style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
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
