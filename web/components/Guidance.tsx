"use client";

// Reusable help panels used in the bot editor and setup wizard.
import { useState } from "react";

// InfoDot: hover shows the native title tooltip (desktop, unchanged); tap/click or
// keyboard focus toggles a small popover so the help is reachable on touch devices.
export function InfoDot({ text }: { text: string }) {
  const [open, setOpen] = useState(false);
  return (
    <span className="relative ml-1 inline-block align-middle">
      <button
        type="button"
        title={text}
        aria-label={text}
        aria-expanded={open}
        onClick={() => setOpen((o) => !o)}
        onBlur={() => setOpen(false)}
        className="-m-3.5 inline-grid h-11 w-11 cursor-help place-items-center rounded-full align-middle"
      >
        <span
          aria-hidden
          className="inline-grid h-4 w-4 place-items-center rounded-full text-[10px] font-bold"
          style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-muted)" }}
        >
          ?
        </span>
      </button>
      {open && (
        <span
          role="tooltip"
          className="absolute left-1/2 top-full z-50 mt-1.5 block w-56 -translate-x-1/2 rounded-lg px-3 py-2 text-left text-xs font-normal normal-case tracking-normal shadow-lg"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)", color: "var(--text-secondary)" }}
        >
          {text}
        </span>
      )}
    </span>
  );
}

export function Callout({
  title,
  tone = "info",
  children,
}: {
  title: string;
  tone?: "info" | "warn";
  children: React.ReactNode;
}) {
  const bg = tone === "warn" ? "color-mix(in srgb, var(--brand) 8%, transparent)" : "rgba(16,185,129,0.08)";
  const border = tone === "warn" ? "color-mix(in srgb, var(--brand) 20%, transparent)" : "rgba(16,185,129,0.2)";
  const titleColor = tone === "warn" ? "var(--brand)" : "#10b981";
  return (
    <div
      className="rounded-2xl p-4 text-sm"
      style={{ backgroundColor: bg, border: `1px solid ${border}` }}
    >
      <p className="mb-1 font-semibold" style={{ color: titleColor }}>{title}</p>
      <div style={{ color: "var(--text-secondary)" }}>{children}</div>
    </div>
  );
}

function Box({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <div
      className="rounded-xl p-4 text-sm"
      style={{ backgroundColor: "color-mix(in srgb, var(--brand) 6%, transparent)", border: "1px solid color-mix(in srgb, var(--brand) 15%, transparent)" }}
    >
      <p className="mb-2 font-semibold" style={{ color: "var(--brand)" }}>{title}</p>
      <div style={{ color: "var(--text-secondary)" }}>{children}</div>
    </div>
  );
}

export function PromptTips() {
  return (
    <Box title="How should your WhatsApp assistant talk to customers?">
      <p className="mb-2">This is where you tell your assistant how to behave in every chat that isn&apos;t already covered by a saved reply. Think of it like training a new staff member — describe <i>how it should talk and act</i>, not how to format messages. For example:</p>
      <ul className="ml-4 list-disc space-y-1">
        <li><b>Tone</b> — friendly and warm? short and professional? casual with emojis?</li>
        <li><b>Language</b> — English, Hindi, Hinglish? Match the customer?</li>
        <li><b>What it should do</b> — greet customers, answer product questions, take orders, ask for address &amp; phone, confirm before placing an order.</li>
        <li><b>What it should <i>not</i> do</b> — never make up prices or products, never promise discounts, don&apos;t give medical/legal advice.</li>
        <li><b>When to hand over</b> — if a customer is angry or asks something it can&apos;t answer, say a team member will reply.</li>
      </ul>
    </Box>
  );
}

export function TemplateTips() {
  return (
    <Box title="How templates work (optional)">
      <p className="mb-2">Templates are <b>instant, fixed replies</b> matched <i>before</i> the AI runs — perfect for greetings, menus, and pricing. They&apos;re free and predictable.</p>
      <ul className="ml-4 list-disc space-y-1">
        <li><b>Trigger</b> — <code>keyword</code>, <code>exact</code>, or <code>regex</code>.</li>
        <li><b>Reply type</b> — <code>text</code>, <code>image</code>, <code>buttons</code> (1–3), or <code>list</code> (up to 10 rows).</li>
        <li><b>Priority</b> — when several templates match, highest priority wins.</li>
      </ul>
    </Box>
  );
}
