import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Help — wabot console",
  description: "Step-by-step guide to running your WhatsApp bot.",
};

// Mirrors GUIDE.md in the repo. Keep the two in sync when steps change.
const STEPS: { title: string; body: React.ReactNode }[] = [
  {
    title: "1. Sign in",
    body: (
      <p>
        Sign in with your email. You only ever see and edit your own bots — every
        request to the backend carries your session token.
      </p>
    ),
  },
  {
    title: "2. Create a bot",
    body: (
      <>
        <p>
          Click <b>+ New bot</b> (top-right). Two ways to build one:
        </p>
        <ul className="ml-5 list-disc space-y-1">
          <li>
            <b>Generate with AI from a link (recommended).</b> Paste your website/shop
            URL. The bot scrapes a few pages and drafts a name, behaviour prompt, reply
            templates, and a product/service catalogue with real prices and photos.
            Review and tweak before saving. Works for shops and service businesses.
          </li>
          <li>
            <b>Manual.</b> Write the name, behaviour prompt, and templates yourself.
          </li>
        </ul>
        <p>
          You don&apos;t need a WhatsApp number to create a bot — leave it blank. Saving
          drops you straight into the <b>Test chat</b>.
        </p>
      </>
    ),
  },
  {
    title: "3. Try it, then connect WhatsApp",
    body: (
      <>
        <p>
          Open the <b>Test chat</b> tab and message your bot like a customer — it runs the
          real engine (templates, AI, product recommendations). Nothing is sent to WhatsApp
          and nothing is saved. Refine the prompt/products until you&apos;re happy.
        </p>
        <p>
          When ready, on <b>Settings → Connect WhatsApp</b> paste your <b>Phone number ID</b>{" "}
          and <b>access token</b> (stored encrypted). Once, in Meta:
        </p>
        <ol className="ml-5 list-decimal space-y-1">
          <li>
            In the Meta for Developers console, open your app&apos;s WhatsApp product; copy the{" "}
            <b>Phone number ID</b> and a (long-lived) <b>access token</b>.
          </li>
          <li>
            Set the webhook callback URL to{" "}
            <code className="rounded bg-neutral-100 px-1">
              https://wabot-2v0w.onrender.com/webhook
            </code>{" "}
            and <b>subscribe to messages</b>.
          </li>
          <li>
            Put the Meta app in <b>Live</b> mode — in test mode only a few whitelisted
            numbers work and real inbound messages aren&apos;t delivered.
          </li>
        </ol>
        <p className="text-neutral-500">
          One number = one bot. Until connected, the bot shows a{" "}
          <b>WhatsApp not connected</b> badge — that&apos;s fine, use the Test chat.
        </p>
      </>
    ),
  },
  {
    title: "4. Manage products & services",
    body: (
      <p>
        On the <b>Products</b> tab, add the items the bot quotes — name, price, category,
        image, link, description. This catalogue is the source of truth: the AI shows these
        exact items as a tappable list or cards and <b>never invents prices</b>. Generating
        from a link auto-fills it.
      </p>
    ),
  },
  {
    title: "5. Edit the prompt & templates",
    body: (
      <>
        <p>On the <b>Settings</b> tab:</p>
        <ul className="ml-5 list-disc space-y-1">
          <li>
            <b>Behaviour prompt</b> — how the bot talks and what it should/shouldn&apos;t
            do. Be specific (tone, hours, booking rules).
          </li>
          <li>
            <b>Templates</b> — canned replies with a short description. The AI picks the
            best match by description and the server sends the exact content, so wording
            and prices stay correct. Templates can be text, an image, buttons, or a list.
          </li>
        </ul>
        <p>Click <b>Save changes</b> — edits go live immediately.</p>
      </>
    ),
  },
  {
    title: "6. Conversations & replying",
    body: (
      <p>
        The <b>Conversations</b> tab shows every chat. Outbound messages show ticks (✓
        sent, ✓✓ delivered, blue ✓✓ read, ⚠ failed). A chat the bot flagged for a human
        shows a <b>● needs reply</b> badge and sorts to the top. Reply from the box to send
        a real WhatsApp message (allowed within <b>24h</b> of the customer&apos;s last
        message) — this also clears the flag.
      </p>
    ),
  },
  {
    title: "7. Orders & enquiries inbox",
    body: (
      <p>
        The <b>Orders</b> tab collects events the bot files when it completes an order or
        detects an enquiry, newest first. <b>Open chat</b> jumps to the conversation;{" "}
        <b>Mark handled</b> clears the <i>new</i> flag.
      </p>
    ),
  },
  {
    title: "8. Overview & stats",
    body: (
      <p>
        The <b>Overview</b> tab is the bot&apos;s home: live counters for Chats, Orders,
        Enquiries, Needs reply, and Tokens, plus the number ID, templates, and prompt. From
        here you can <b>Enable/Disable</b> (a disabled bot ignores all messages) or{" "}
        <b>Delete</b> the bot.
      </p>
    ),
  },
];

export default function HelpPage() {
  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-semibold">Help &amp; getting started</h1>
        <p className="text-sm text-neutral-500">
          A quick walkthrough of the console, from sign-in to going live.
        </p>
      </div>

      <div className="space-y-4">
        {STEPS.map((s) => (
          <section
            key={s.title}
            className="rounded-xl border border-neutral-200 bg-white p-5"
          >
            <h2 className="mb-2 text-lg font-semibold">{s.title}</h2>
            <div className="space-y-2 text-sm text-neutral-700">{s.body}</div>
          </section>
        ))}
      </div>

      <section className="rounded-xl border border-neutral-200 bg-neutral-50 p-5">
        <h2 className="mb-2 text-lg font-semibold">Quick troubleshooting</h2>
        <ul className="ml-5 list-disc space-y-1 text-sm text-neutral-700">
          <li>
            <b>No replies?</b> Check the bot is Active (Overview), the phone number ID
            matches Meta, the Meta app is in Live mode, and the webhook is subscribed to
            messages.
          </li>
          <li>
            <b>First message after idle is slow.</b> The backend cold-starts in ~30–60s;
            Meta retries, so the reply still arrives (no duplicates).
          </li>
          <li>
            <b>Wrong/old answers.</b> Refine the prompt and templates on Settings, then
            Save.
          </li>
        </ul>
      </section>
    </div>
  );
}
