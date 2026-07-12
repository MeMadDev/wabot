"use client";

import { useEffect, useState } from "react";
import { useParams } from "next/navigation";
import { api, type BotConfig } from "@/lib/api";
import TemplateEditor from "@/components/TemplateEditor";
import { PromptTips, TemplateTips } from "@/components/Guidance";
import EmbeddedSignup from "@/components/EmbeddedSignup";
import WatchHowChip from "@/components/onboarding/WatchHowChip";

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
  const [showToken, setShowToken] = useState(false);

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
          <div className="flex items-center gap-2">
            <h2 className="text-sm font-semibold text-white">Connect WhatsApp</h2>
            <WatchHowChip step="connect" />
          </div>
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

        {/* One-click Embedded Signup (renders only when configured) */}
        <EmbeddedSignup botId={id} onConnected={() => api.getBot(id).then(setBot).catch(() => {})} />

        <p className="text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>
          Or connect manually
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
              name="wa_phone_number_id"
              autoComplete="off"
              autoCorrect="off"
              autoCapitalize="off"
              spellCheck={false}
              inputMode="numeric"
            />
            <p className="mt-1 text-xs" style={{ color: "var(--text-muted)" }}>Unique per bot — the webhook routes each number to its bot.</p>
          </div>
          <div>
            <label className={labelCls} style={{ color: "var(--text-muted)" }}>Access token</label>
            <div className="relative">
              <input
                type={showToken ? "text" : "password"}
                name="wa_access_token"
                autoComplete="new-password"
                autoCorrect="off"
                autoCapitalize="off"
                spellCheck={false}
                className={inputCls}
                style={{ ...inputStyle, paddingRight: "2.5rem" }}
                value={bot.access_token ?? ""}
                onChange={(e) => set({ access_token: e.target.value })}
                placeholder={bot.whatsapp_connected ? "•••••••• (leave blank to keep)" : "Paste the token to connect"}
              />
              <button
                type="button"
                onClick={() => setShowToken((v) => !v)}
                title={showToken ? "Hide token" : "Show token"}
                aria-label={showToken ? "Hide token" : "Show token"}
                className="absolute inset-y-0 right-0 flex items-center px-3"
                style={{ color: "var(--text-muted)" }}
              >
                {showToken ? (
                  <svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                    <path strokeLinecap="round" strokeLinejoin="round" d="M13.875 18.825A10.05 10.05 0 0112 19c-4.478 0-8.268-2.943-9.543-7a9.97 9.97 0 011.563-3.029m5.858.908a3 3 0 114.243 4.243M9.878 9.878l4.242 4.242M9.88 9.88l-3.29-3.29m7.532 7.532l3.29 3.29M3 3l3.59 3.59m0 0A9.953 9.953 0 0112 5c4.478 0 8.268 2.943 9.543 7a10.025 10.025 0 01-4.132 5.411m0 0L21 21" />
                  </svg>
                ) : (
                  <svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                    <path strokeLinecap="round" strokeLinejoin="round" d="M15 12a3 3 0 11-6 0 3 3 0 016 0z" />
                    <path strokeLinecap="round" strokeLinejoin="round" d="M2.458 12C3.732 7.943 7.523 5 12 5c4.478 0 8.268 2.943 9.542 7-1.274 4.057-5.064 7-9.542 7-4.477 0-8.268-2.943-9.542-7z" />
                  </svg>
                )}
              </button>
            </div>
            <p className="mt-1 text-xs" style={{ color: "var(--text-muted)" }}>
              Stored encrypted; never shown again. Leave blank to keep the existing token.
            </p>
          </div>
        </div>
        <div>
          <label className={labelCls} style={{ color: "var(--text-muted)" }}>WhatsApp number (for share links)</label>
          <input
            className={inputCls}
            style={inputStyle}
            value={bot.whatsapp_number ?? ""}
            onChange={(e) => set({ whatsapp_number: e.target.value })}
            placeholder="e.g. 919812345678 (country code first, no + or spaces)"
            inputMode="tel"
            name="wa_share_number"
            autoComplete="off"
          />
          <p className="mt-1 text-xs" style={{ color: "var(--text-muted)" }}>
            Your dialable WhatsApp number. Powers the <strong className="text-white">wa.me</strong> &ldquo;Chat on WhatsApp&rdquo; link below and on your dashboard.
          </p>
        </div>
      </section>

      {/* Share & embed */}
      <ShareEmbed
        id={id}
        enabled={!!bot.public_enabled}
        onToggle={(v) => set({ public_enabled: v })}
        waNumber={(bot.whatsapp_number ?? "").replace(/\D/g, "")}
        businessName={bot.name}
      />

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

function ShareEmbed({
  id,
  enabled,
  onToggle,
  waNumber,
  businessName,
}: {
  id: string;
  enabled: boolean;
  onToggle: (v: boolean) => void;
  waNumber: string;
  businessName: string;
}) {
  const [origin, setOrigin] = useState("");
  const [copied, setCopied] = useState<string | null>(null);
  const [waMessage, setWaMessage] = useState(
    `Hi${businessName ? ` ${businessName}` : ""}! I'd like to know more.`,
  );
  useEffect(() => setOrigin(window.location.origin), []);

  const link = `${origin}/chat/${id}`;
  const snippet = `<iframe src="${link}" style="width:380px;height:560px;border:0;border-radius:12px" title="Chat"></iframe>`;
  const waLink = waNumber
    ? `https://wa.me/${waNumber}${waMessage.trim() ? `?text=${encodeURIComponent(waMessage.trim())}` : ""}`
    : "";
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

      {/* Chat on WhatsApp — wa.me deep link (independent of the public web chat) */}
      <div className="space-y-3 pt-3" style={{ borderTop: "1px solid var(--border-soft)" }}>
        <div className="mb-1.5 flex items-center gap-1.5 text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>
          <svg className="h-4 w-4" fill="currentColor" viewBox="0 0 24 24" style={{ color: "#25D366" }}>
            <path d="M17.472 14.382c-.297-.149-1.758-.867-2.03-.967-.273-.099-.471-.148-.67.15-.197.297-.767.966-.94 1.164-.173.199-.347.223-.644.075-.297-.15-1.255-.463-2.39-1.475-.883-.788-1.48-1.761-1.653-2.059-.173-.297-.018-.458.13-.606.134-.133.298-.347.446-.52.149-.174.198-.298.298-.497.099-.198.05-.371-.025-.52-.075-.149-.669-1.612-.916-2.207-.242-.579-.487-.5-.669-.51-.173-.008-.371-.01-.57-.01-.198 0-.52.074-.792.372-.272.297-1.04 1.016-1.04 2.479 0 1.462 1.065 2.875 1.213 3.074.149.198 2.096 3.2 5.077 4.487.709.306 1.262.489 1.694.625.712.227 1.36.195 1.871.118.571-.085 1.758-.719 2.006-1.413.248-.694.248-1.289.173-1.413-.074-.124-.272-.198-.57-.347m-5.421 7.403h-.004a9.87 9.87 0 01-5.031-1.378l-.361-.214-3.741.982.998-3.648-.235-.374a9.86 9.86 0 01-1.51-5.26c.001-5.45 4.436-9.884 9.888-9.884 2.64 0 5.122 1.03 6.988 2.898a9.825 9.825 0 012.893 6.994c-.003 5.45-4.437 9.884-9.885 9.884" />
          </svg>
          Chat on WhatsApp
        </div>
        {waNumber ? (
          <>
            <p className="text-xs" style={{ color: "var(--text-muted)" }}>
              Tapping this link opens a WhatsApp chat with your number, pre-filled with the message below — perfect for Instagram bios, ads, and posters.
            </p>
            <div>
              <div className="mb-1.5 text-xs font-medium" style={{ color: "var(--text-secondary)" }}>Pre-filled opening message</div>
              <textarea
                rows={2}
                value={waMessage}
                onChange={(e) => setWaMessage(e.target.value)}
                placeholder="Hi! I'd like to know more."
                className={`${inputCls}`}
                style={inputStyle}
              />
            </div>
            <div>
              <div className="mb-1.5 text-xs font-medium" style={{ color: "var(--text-secondary)" }}>Your WhatsApp link</div>
              <div className="flex gap-2">
                <input readOnly value={waLink} className={`${inputCls} font-mono text-xs flex-1`} style={inputStyle} />
                <button
                  type="button"
                  onClick={() => copy(waLink, "wa")}
                  className="shrink-0 rounded-xl px-3 text-sm font-medium transition-all"
                  style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
                >
                  {copied === "wa" ? "Copied ✓" : "Copy"}
                </button>
                <a
                  href={waLink}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="shrink-0 rounded-xl px-3 grid place-items-center text-sm font-medium transition-all"
                  style={{ backgroundColor: "rgba(37,211,102,0.12)", color: "#25D366", border: "1px solid rgba(37,211,102,0.3)" }}
                >
                  Test
                </a>
              </div>
            </div>
          </>
        ) : (
          <p className="text-xs" style={{ color: "var(--text-muted)" }}>
            Add your <strong className="text-white">WhatsApp number</strong> in the Connect WhatsApp section above to generate a &ldquo;Chat on WhatsApp&rdquo; link.
          </p>
        )}
      </div>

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
