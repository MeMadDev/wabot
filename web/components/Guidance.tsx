// Reusable help panels shown in the setup wizard and bot editor, so users know
// how to write a good system prompt and how templates work.

// InfoDot is a small "?" marker that reveals a hint on hover/focus — drop it
// next to any label the user might not understand.
export function InfoDot({ text }: { text: string }) {
  return (
    <span
      title={text}
      aria-label={text}
      tabIndex={0}
      className="ml-1 inline-grid h-4 w-4 cursor-help place-items-center rounded-full bg-neutral-200 align-middle text-[10px] font-bold text-neutral-600 hover:bg-neutral-300"
    >
      ?
    </span>
  );
}

// Callout is a coloured guidance banner. `tone` picks the accent: "info"
// (green, default), "warn" (amber, needs action).
export function Callout({
  title,
  tone = "info",
  children,
}: {
  title: string;
  tone?: "info" | "warn";
  children: React.ReactNode;
}) {
  const styles =
    tone === "warn"
      ? "border-amber-300 bg-amber-50 text-amber-900"
      : "border-[#25D366]/30 bg-[#25D366]/5 text-neutral-700";
  const titleColor = tone === "warn" ? "text-amber-800" : "text-[#1ebe5b]";
  return (
    <div className={`rounded-lg border p-4 text-sm ${styles}`}>
      <p className={`mb-1 font-semibold ${titleColor}`}>{title}</p>
      {children}
    </div>
  );
}

function Box({
  title,
  children,
}: {
  title: string;
  children: React.ReactNode;
}) {
  return (
    <div className="rounded-lg border border-[#25D366]/30 bg-[#25D366]/5 p-4 text-sm text-neutral-700">
      <p className="mb-2 font-semibold text-[#1ebe5b]">{title}</p>
      {children}
    </div>
  );
}

export function PromptTips() {
  return (
    <Box title="How to write a good behaviour prompt">
      <p className="mb-2 text-neutral-600">
        The prompt is the AI&apos;s instructions for every message no template
        handles. Describe <i>behaviour</i>, not formatting. Cover:
      </p>
      <ul className="ml-4 list-disc space-y-1 text-neutral-600">
        <li>
          <b>Who it is</b> — the business and the assistant&apos;s persona
          (e.g. &ldquo;You are X, the assistant for Y&rdquo;).
        </li>
        <li>
          <b>What it helps with</b> — bookings, pricing, orders, FAQs…
        </li>
        <li>
          <b>Tone</b> — friendly/professional, concise, emoji use.
        </li>
        <li>
          <b>Facts it may share</b> — real prices, hours, policies (so it
          doesn&apos;t make them up).
        </li>
        <li>
          <b>Rules &amp; limits</b> — stay on-topic, don&apos;t invent prices,
          offer a human when unsure, ask one thing at a time.
        </li>
      </ul>
      <p className="mt-2 text-neutral-500">
        You don&apos;t need to specify message formatting — the bot
        automatically replies with tappable <b>buttons</b>/<b>lists</b> when it
        offers options, and sends images when you share an image link.
      </p>
    </Box>
  );
}

export function TemplateTips() {
  return (
    <Box title="How templates work (optional)">
      <p className="mb-2 text-neutral-600">
        Templates are <b>instant, fixed replies</b> matched <i>before</i> the AI
        runs — perfect for greetings, menus, and pricing. They&apos;re free and
        predictable. Leave this empty to let the AI handle everything.
      </p>
      <ul className="ml-4 list-disc space-y-1 text-neutral-600">
        <li>
          <b>Trigger</b> — <code>keyword</code> (message contains the word),{" "}
          <code>exact</code> (message equals it), or <code>regex</code>{" "}
          (advanced pattern).
        </li>
        <li>
          <b>Reply type</b> — <code>text</code>, <code>image</code>,{" "}
          <code>buttons</code> (1–3 tappable choices), or <code>list</code>{" "}
          (up to 10 rows). Use buttons/list for choices.
        </li>
        <li>
          <b>Priority</b> — when several templates match, the highest priority
          wins.
        </li>
      </ul>
      <p className="mt-2 text-neutral-500">
        Each button/row needs a short <b>id</b> (e.g. <code>svc_haircut</code>)
        and a title. WhatsApp limits: button title ≤ 20 chars, list row title ≤
        24 — the editor enforces these on save.
      </p>
    </Box>
  );
}
