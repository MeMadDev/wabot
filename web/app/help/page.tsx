"use client";

import { useState } from "react";
import Link from "next/link";

const FEATURES = [
  { icon: "✨", title: "AI from your website", desc: "Paste a URL — we draft the prompt, replies, and product catalogue for you." },
  { icon: "💬", title: "Try before you connect", desc: "Chat with your bot instantly in the Test chat. No WhatsApp needed." },
  { icon: "🟢", title: "Connect WhatsApp", desc: "Go live on your own number with an encrypted, per-bot token." },
  { icon: "🛍", title: "Products & exact prices", desc: "The bot quotes real items and never invents prices or photos." },
  { icon: "📥", title: "Smart inbox", desc: "Read chats, see why a message failed, reply with one-tap quick replies." },
  { icon: "🔗", title: "Share link & widget", desc: "Publish a public chat link or embed it on your site (optional)." },
];

const STEPS: { icon: string; title: string; body: React.ReactNode }[] = [
  {
    icon: "1",
    title: "Sign in",
    body: <p>Sign in with your email. You only ever see and manage your own bots.</p>,
  },
  {
    icon: "2",
    title: "Create a bot",
    body: (
      <>
        <p className="mb-2">Click <strong>+ New bot</strong>. Two ways:</p>
        <ul className="ml-4 list-disc space-y-1">
          <li><strong>Generate from a link</strong> — paste your website/shop URL; we draft name, prompt, templates, and products.</li>
          <li><strong>Manual</strong> — write the name, prompt, and templates yourself.</li>
        </ul>
        <p className="mt-2" style={{ color: "var(--text-muted)" }}>You don&apos;t need a WhatsApp number yet — leave it blank.</p>
      </>
    ),
  },
  {
    icon: "3",
    title: "Try it in the Test chat",
    body: (
      <p>
        Open the <strong>Test chat</strong> tab and message your bot like a customer — it runs the real
        engine (templates, AI, product recommendations). Nothing is sent to WhatsApp.
        Refine until you&apos;re happy.
      </p>
    ),
  },
  {
    icon: "4",
    title: "Connect WhatsApp (when ready)",
    body: (
      <>
        <p className="mb-2">
          On <strong>Settings → Connect WhatsApp</strong>, paste your <strong>Phone number ID</strong> and{" "}
          <strong>access token</strong> (stored encrypted). In Meta, once:
        </p>
        <ul className="ml-4 list-disc space-y-1">
          <li>Copy the Phone number ID + a long-lived access token from your app&apos;s WhatsApp product.</li>
          <li>Set the webhook to <code className="rounded px-1 text-xs" style={{ backgroundColor: "var(--bg-hover)", color: "var(--brand)" }}>…/webhook</code> and subscribe to <strong>messages</strong>.</li>
          <li>Put the app in <strong>Live</strong> mode.</li>
        </ul>
      </>
    ),
  },
  {
    icon: "5",
    title: "Manage products & prompt",
    body: (
      <p>
        Add catalogue items on <strong>Products</strong> (name, price, image, description) — the bot shows
        these exact items and never invents prices. Tune the <strong>behaviour prompt</strong> and{" "}
        <strong>templates</strong> on <strong>Settings</strong> (each template has a description the AI uses to pick it).
      </p>
    ),
  },
  {
    icon: "6",
    title: "Handle conversations & orders",
    body: (
      <>
        <p className="mb-2">
          The <strong>Conversations</strong> tab shows every chat. Ticks show delivery (✓ ✓✓ read);{" "}
          <strong>hover ⚠</strong> to see why a message failed. Use <strong>⚡ Quick replies</strong> and{" "}
          <strong>🛍 Products</strong> to insert text in one tap.
        </p>
        <p>The <strong>Orders</strong> tab collects orders/enquiries the bot captured — open the chat or mark handled.</p>
      </>
    ),
  },
  {
    icon: "7",
    title: "Share & embed (optional)",
    body: (
      <p>
        On <strong>Settings → Share &amp; embed</strong>, turn on public chat to get a shareable link and an
        embeddable website widget — rate-limited with a daily cap. Off by default.
      </p>
    ),
  },
];

const FAQ: { q: string; a: React.ReactNode }[] = [
  { q: "No replies coming through?", a: <p>Check the bot is <strong>Active</strong>, the phone number ID + access token are connected, the Meta app is in <strong>Live</strong> mode, and the webhook is subscribed to messages.</p> },
  { q: "An image didn't deliver?", a: <p>Hover the ⚠ for the reason. The bot only sends real catalogue images (it won&apos;t invent URLs); if a shop image can&apos;t be fetched it sends a text card instead.</p> },
  { q: "First message is slow?", a: <p>The server sleeps when idle and cold-starts in ~30–60s; WhatsApp retries, so the reply still arrives.</p> },
  { q: "Wrong or old answers?", a: <p>Refine the <strong>prompt</strong> and <strong>templates</strong> on Settings, then try them in the <strong>Test chat</strong> first.</p> },
];

export default function HelpPage() {
  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-4xl mx-auto space-y-10 animate-fade-up">
      {/* Hero */}
      <section
        className="rounded-2xl px-6 py-10"
        style={{ background: "linear-gradient(135deg, rgba(249,115,22,0.12) 0%, rgba(37,211,102,0.08) 100%)", border: "1px solid rgba(249,115,22,0.2)" }}
      >
        <div className="flex items-center gap-3 mb-3">
          <div className="w-10 h-10 rounded-xl flex items-center justify-center" style={{ backgroundColor: "var(--brand)" }}>
            <svg className="w-5 h-5 text-white" fill="currentColor" viewBox="0 0 24 24">
              <path d="M17.472 14.382c-.297-.149-1.758-.867-2.03-.967-.273-.099-.471-.148-.67.15-.197.297-.767.966-.94 1.164-.173.199-.347.223-.644.075-.297-.15-1.255-.463-2.39-1.475-.883-.788-1.48-1.761-1.653-2.059-.173-.297-.018-.458.13-.606.134-.133.298-.347.446-.52.149-.174.198-.298.298-.497.099-.198.05-.371-.025-.52-.075-.149-.669-1.612-.916-2.207-.242-.579-.487-.5-.669-.51-.173-.008-.371-.01-.57-.01-.198 0-.52.074-.792.372-.272.297-1.04 1.016-1.04 2.479 0 1.462 1.065 2.875 1.213 3.074.149.198 2.096 3.2 5.077 4.487.709.306 1.262.489 1.694.625.712.227 1.36.195 1.871.118.571-.085 1.758-.719 2.006-1.413.248-.694.248-1.289.173-1.413-.074-.124-.272-.198-.57-.347m-5.421 7.403h-.004a9.87 9.87 0 01-5.031-1.378l-.361-.214-3.741.982.998-3.648-.235-.374a9.86 9.86 0 01-1.51-5.26c.001-5.45 4.436-9.884 9.888-9.884 2.64 0 5.122 1.03 6.988 2.898a9.825 9.825 0 012.893 6.994c-.003 5.45-4.437 9.884-9.885 9.884m8.413-18.297A11.815 11.815 0 0012.05 0C5.495 0 .16 5.335.157 11.892c0 2.096.547 4.142 1.588 5.945L.057 24l6.305-1.654a11.882 11.882 0 005.683 1.448h.005c6.554 0 11.89-5.335 11.893-11.893a11.821 11.821 0 00-3.48-8.413z" />
            </svg>
          </div>
          <div>
            <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Build a WhatsApp AI bot in minutes</h1>
          </div>
        </div>
        <p className="max-w-xl mb-5" style={{ color: "var(--text-secondary)" }}>
          Generate a bot from your website, try it instantly, then connect WhatsApp when you&apos;re
          ready. Here&apos;s everything you can do.
        </p>
        <div className="flex gap-3 flex-wrap">
          <Link
            href="/setup"
            className="rounded-xl px-4 py-2 text-sm font-semibold text-white transition-all hover:opacity-90"
            style={{ backgroundColor: "var(--brand)" }}
          >
            + Create a bot
          </Link>
          <Link
            href="/"
            className="rounded-xl border px-4 py-2 text-sm font-medium transition-all hover:opacity-80"
            style={{ borderColor: "var(--border)", color: "var(--text-secondary)" }}
          >
            Go to dashboard
          </Link>
        </div>
      </section>

      {/* Feature grid */}
      <section>
        <h2 className="mb-4 text-lg font-semibold" style={{ color: "var(--text-primary)" }}>What you can do</h2>
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {FEATURES.map((f) => (
            <div
              key={f.title}
              className="rounded-xl p-4 transition-all"
              style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
            >
              <div className="mb-2 text-2xl">{f.icon}</div>
              <div className="font-semibold text-sm mb-1" style={{ color: "var(--text-primary)" }}>{f.title}</div>
              <p className="text-sm" style={{ color: "var(--text-muted)" }}>{f.desc}</p>
            </div>
          ))}
        </div>
      </section>

      {/* Steps accordion */}
      <section>
        <h2 className="mb-4 text-lg font-semibold" style={{ color: "var(--text-primary)" }}>Step by step</h2>
        <div className="space-y-2">
          {STEPS.map((s, i) => (
            <Accordion
              key={s.title}
              defaultOpen={i === 0}
              left={
                <span
                  className="grid h-7 w-7 shrink-0 place-items-center rounded-full text-sm font-bold"
                  style={{ backgroundColor: "rgba(249,115,22,0.12)", color: "var(--brand)" }}
                >
                  {s.icon}
                </span>
              }
              title={s.title}
            >
              {s.body}
            </Accordion>
          ))}
        </div>
      </section>

      {/* FAQ */}
      <section>
        <h2 className="mb-4 text-lg font-semibold" style={{ color: "var(--text-primary)" }}>Troubleshooting</h2>
        <div className="space-y-2">
          {FAQ.map((f) => (
            <Accordion key={f.q} title={f.q}>
              {f.a}
            </Accordion>
          ))}
        </div>
      </section>
    </div>
  );
}

function Accordion({
  title,
  left,
  children,
  defaultOpen,
}: {
  title: string;
  left?: React.ReactNode;
  children: React.ReactNode;
  defaultOpen?: boolean;
}) {
  const [open, setOpen] = useState(!!defaultOpen);
  return (
    <div
      className="overflow-hidden rounded-xl transition-all"
      style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
    >
      <button
        type="button"
        onClick={() => setOpen((o) => !o)}
        className="flex w-full items-center gap-3 px-4 py-3 text-left transition-colors"
        style={{ backgroundColor: open ? "var(--bg-card-alt)" : "transparent" }}
      >
        {left}
        <span className="flex-1 font-medium text-sm" style={{ color: "var(--text-primary)" }}>{title}</span>
        <span className={`transition-transform ${open ? "rotate-180" : ""}`} style={{ color: "var(--text-muted)" }}>▾</span>
      </button>
      {open && (
        <div
          className="px-4 py-3 text-sm"
          style={{ borderTop: "1px solid var(--border-soft)", color: "var(--text-secondary)" }}
        >
          {left ? <div className="sm:pl-10">{children}</div> : children}
        </div>
      )}
    </div>
  );
}
