"use client";

import { useState } from "react";
import Link from "next/link";

// Feature highlights — what the platform does, at a glance.
const FEATURES = [
  { icon: "✨", title: "AI from your website", desc: "Paste a URL — we draft the prompt, replies, and product catalogue for you." },
  { icon: "💬", title: "Try before you connect", desc: "Chat with your bot instantly in the Test chat. No WhatsApp needed." },
  { icon: "🟢", title: "Connect WhatsApp", desc: "Go live on your own number with an encrypted, per-bot token." },
  { icon: "🛍", title: "Products & exact prices", desc: "The bot quotes real items and never invents prices or photos." },
  { icon: "📥", title: "Smart inbox", desc: "Read chats, see why a message failed, reply with one-tap quick replies." },
  { icon: "🔗", title: "Share link & widget", desc: "Publish a public chat link or embed it on your site (optional)." },
];

// Step-by-step, as an expandable accordion (no wall of text).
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
        <p className="mb-2">Click <b>+ New bot</b>. Two ways:</p>
        <ul className="ml-4 list-disc space-y-1">
          <li><b>Generate from a link</b> — paste your website/shop URL; we draft name, prompt, templates, and products.</li>
          <li><b>Manual</b> — write the name, prompt, and templates yourself.</li>
        </ul>
        <p className="mt-2 text-neutral-500">You don&apos;t need a WhatsApp number yet — leave it blank.</p>
      </>
    ),
  },
  {
    icon: "3",
    title: "Try it in the Test chat",
    body: (
      <p>
        Open the <b>Test chat</b> tab and message your bot like a customer — it runs the real
        engine (templates, AI, product recommendations). Nothing is sent to WhatsApp and nothing
        is saved. Refine until you&apos;re happy.
      </p>
    ),
  },
  {
    icon: "4",
    title: "Connect WhatsApp (when ready)",
    body: (
      <>
        <p className="mb-2">
          On <b>Settings → Connect WhatsApp</b>, paste your <b>Phone number ID</b> and
          <b> access token</b> (stored encrypted). In Meta, once:
        </p>
        <ul className="ml-4 list-disc space-y-1">
          <li>Copy the Phone number ID + a long-lived access token from your app&apos;s WhatsApp product.</li>
          <li>Set the webhook to <code className="rounded bg-neutral-100 px-1 text-xs">…/webhook</code> and subscribe to <b>messages</b>.</li>
          <li>Put the app in <b>Live</b> mode.</li>
        </ul>
      </>
    ),
  },
  {
    icon: "5",
    title: "Manage products & prompt",
    body: (
      <p>
        Add catalogue items on <b>Products</b> (name, price, image, description) — the bot shows
        these exact items and never invents prices. Tune the <b>behaviour prompt</b> and
        <b> templates</b> on <b>Settings</b> (each template has a description the AI uses to pick it).
      </p>
    ),
  },
  {
    icon: "6",
    title: "Handle conversations & orders",
    body: (
      <>
        <p className="mb-2">
          The <b>Conversations</b> tab shows every chat. Ticks show delivery (✓ ✓✓ read);
          <b> hover ⚠</b> to see why a message failed. Use <b>⚡ Quick replies</b> and
          <b> 🛍 Products</b> to insert text in one tap.
        </p>
        <p>The <b>Orders</b> tab collects orders/enquiries the bot captured — open the chat or mark handled.</p>
      </>
    ),
  },
  {
    icon: "7",
    title: "Share & embed (optional)",
    body: (
      <p>
        On <b>Settings → Share &amp; embed</b>, turn on public chat to get a shareable link and an
        embeddable website widget — rate-limited with a daily cap. Off by default.
      </p>
    ),
  },
];

const FAQ: { q: string; a: React.ReactNode }[] = [
  { q: "No replies coming through?", a: <p>Check the bot is <b>Active</b>, the phone number ID + access token are connected, the Meta app is in <b>Live</b> mode, and the webhook is subscribed to messages.</p> },
  { q: "An image didn't deliver?", a: <p>Hover the ⚠ for the reason. The bot only sends real catalogue images (it won&apos;t invent URLs); if a shop image can&apos;t be fetched it sends a text card instead.</p> },
  { q: "First message is slow?", a: <p>The server sleeps when idle and cold-starts in ~30–60s; WhatsApp retries, so the reply still arrives.</p> },
  { q: "Wrong or old answers?", a: <p>Refine the <b>prompt</b> and <b>templates</b> on Settings, then try them in the <b>Test chat</b> first.</p> },
];

export default function HelpPage() {
  return (
    <div className="space-y-10">
      {/* hero */}
      <section className="rounded-2xl bg-gradient-to-br from-[#25D366] to-[#0f9d58] px-6 py-10 text-white">
        <h1 className="text-3xl font-bold">Build a WhatsApp AI bot in minutes</h1>
        <p className="mt-2 max-w-xl text-white/90">
          Generate a bot from your website, try it instantly, then connect WhatsApp when you&apos;re
          ready. Here&apos;s everything you can do.
        </p>
        <div className="mt-5 flex gap-3">
          <Link href="/setup" className="rounded-lg bg-white px-4 py-2 text-sm font-semibold text-[#1ebe5b] hover:bg-white/90">
            + Create a bot
          </Link>
          <Link href="/" className="rounded-lg border border-white/40 px-4 py-2 text-sm font-medium text-white hover:bg-white/10">
            Go to dashboard
          </Link>
        </div>
      </section>

      {/* feature grid */}
      <section>
        <h2 className="mb-3 text-lg font-semibold">What you can do</h2>
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {FEATURES.map((f) => (
            <div key={f.title} className="rounded-xl border border-neutral-200 bg-white p-4 transition hover:border-[#25D366] hover:shadow-sm">
              <div className="mb-1 text-2xl">{f.icon}</div>
              <div className="font-semibold text-neutral-900">{f.title}</div>
              <p className="mt-0.5 text-sm text-neutral-500">{f.desc}</p>
            </div>
          ))}
        </div>
      </section>

      {/* steps accordion */}
      <section>
        <h2 className="mb-3 text-lg font-semibold">Step by step</h2>
        <div className="space-y-2">
          {STEPS.map((s, i) => (
            <Accordion
              key={s.title}
              defaultOpen={i === 0}
              left={
                <span className="grid h-7 w-7 shrink-0 place-items-center rounded-full bg-[#25D366]/15 text-sm font-bold text-[#1ebe5b]">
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

      {/* FAQ accordion */}
      <section>
        <h2 className="mb-3 text-lg font-semibold">Troubleshooting</h2>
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
    <div className="overflow-hidden rounded-xl border border-neutral-200 bg-white">
      <button
        type="button"
        onClick={() => setOpen((o) => !o)}
        className="flex w-full items-center gap-3 px-4 py-3 text-left hover:bg-neutral-50"
      >
        {left}
        <span className="flex-1 font-medium text-neutral-800">{title}</span>
        <span className={`text-neutral-400 transition-transform ${open ? "rotate-180" : ""}`}>▾</span>
      </button>
      {open && (
        <div className="border-t border-neutral-100 px-4 py-3 text-sm text-neutral-700 [&_code]:text-xs">
          {left ? <div className="sm:pl-10">{children}</div> : children}
        </div>
      )}
    </div>
  );
}
