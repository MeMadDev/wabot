"use client";

import { useEffect, useState } from "react";
import { useParams, useRouter } from "next/navigation";
import Link from "next/link";
import { api, type BotConfig, type BotStats, type Product } from "@/lib/api";
import { InfoDot, Callout } from "@/components/Guidance";

export default function Overview() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter();
  const [bot, setBot] = useState<BotConfig | null>(null);
  const [stats, setStats] = useState<BotStats | null>(null);
  const [products, setProducts] = useState<Product[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = () =>
    api.getBot(id).then(setBot).catch((e) => setError(e.message));

  useEffect(() => {
    load();
    api.botStats(id).then(setStats).catch(() => {});
    api.listProducts(id).then(setProducts).catch(() => {});
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id]);

  const onToggle = async () => {
    if (!bot) return;
    try {
      await api.updateBot(id, { ...bot, disabled: !bot.disabled });
      load();
    } catch (e) {
      alert((e as Error).message);
    }
  };

  const onDelete = async () => {
    if (!bot || !confirm(`Delete bot "${bot.name}"? This cannot be undone.`)) return;
    try {
      await api.deleteBot(id);
      router.push("/");
    } catch (e) {
      alert((e as Error).message);
    }
  };

  if (error && !bot) return <p className="text-sm text-red-600">{error}</p>;
  if (!bot) return <p className="text-sm text-neutral-500">Loading…</p>;

  const notConnected =
    !bot.phone_number_id || bot.phone_number_id.startsWith("REPLACE_");
  const productCount = products?.length ?? 0;

  return (
    <div className="space-y-6">
      {/* status + actions */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2">
          <span
            className={`rounded-full px-2 py-0.5 text-xs ${
              bot.disabled
                ? "bg-neutral-200 text-neutral-600"
                : "bg-[#25D366]/15 text-[#1ebe5b]"
            }`}
          >
            {bot.disabled ? "Disabled" : "Active"}
          </span>
          {notConnected && (
            <span className="rounded-full bg-neutral-100 px-2 py-0.5 text-xs text-neutral-600">
              WhatsApp not connected
            </span>
          )}
        </div>
        <div className="flex items-center gap-2 text-sm">
          <button
            onClick={onToggle}
            className="rounded-lg border border-neutral-300 px-3 py-1.5 hover:bg-neutral-100"
          >
            {bot.disabled ? "Enable" : "Disable"}
          </button>
          <Link
            href={`/bots/${id}/settings`}
            className="rounded-lg bg-[#25D366] px-3 py-1.5 font-medium text-white hover:bg-[#1ebe5b]"
          >
            Edit settings
          </Link>
          <button
            onClick={onDelete}
            className="rounded-lg border border-red-200 px-3 py-1.5 text-red-600 hover:bg-red-50"
          >
            Delete
          </button>
        </div>
      </div>

      {/* guidance: adapt to the bot's state so the user always knows the next step */}
      {notConnected ? (
        <Callout title="Try your bot, then connect WhatsApp">
          <p className="mb-2">
            Your bot is ready to talk. <b>Try it in the Test chat</b> first — then,
            when you&apos;re happy, connect a WhatsApp number from Settings to go live.
          </p>
          <div className="flex gap-3">
            <Link href={`/bots/${id}/test`} className="font-medium text-[#1ebe5b] underline">
              Open Test chat →
            </Link>
            <Link href={`/bots/${id}/settings`} className="font-medium text-[#1ebe5b] underline">
              Connect WhatsApp →
            </Link>
          </div>
        </Callout>
      ) : bot.disabled ? (
        <Callout title="This bot is disabled" tone="warn">
          <p>
            It ignores all incoming messages while disabled. Click <b>Enable</b> above when
            you&apos;re ready for it to reply.
          </p>
        </Callout>
      ) : productCount === 0 ? (
        <Callout title="Add your products & services">
          <p className="mb-2">
            Your bot is live 🎉 Add the items it should quote so it shows real prices and
            photos (and never makes them up).
          </p>
          <Link href={`/bots/${id}/products`} className="font-medium text-[#1ebe5b] underline">
            Add products →
          </Link>
        </Callout>
      ) : (
        <Callout title="Your bot is live and ready 🎉">
          <p>
            It&apos;s answering messages on WhatsApp. Use the tabs above (or the cards
            below) to read chats, handle orders, and fine-tune its replies.
          </p>
        </Callout>
      )}

      {/* stat cards */}
      <div>
        <div className="mb-2 flex items-center text-sm font-medium text-neutral-600">
          At a glance
          <InfoDot text="Live activity for this bot. Click a card to jump to that section." />
        </div>
        <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 lg:grid-cols-6">
          <Stat label="Chats" value={stats?.conversations} href={`/bots/${id}/chats`} hint="People who have messaged this bot." />
          <Stat label="Orders" value={stats?.orders} href={`/bots/${id}/orders`} hint="Orders the bot captured." />
          <Stat label="Enquiries" value={stats?.enquiries} href={`/bots/${id}/orders`} hint="Questions the bot flagged for you." />
          <Stat
            label="Needs reply"
            value={stats?.needs_reply}
            accent={!!stats?.needs_reply}
            href={`/bots/${id}/chats`}
            hint="Chats waiting for a human reply."
          />
          <Stat
            label="Tokens"
            value={stats ? formatTokens(stats.tokens) : undefined}
            hint={stats ? `${stats.tokens.toLocaleString()} AI tokens across ${stats.calls.toLocaleString()} calls.` : "AI tokens used."}
          />
          <Stat
            label="Cost (est.)"
            value={stats ? formatCost(stats.cost) : undefined}
            hint="Estimated LLM spend so far in ₹ (total tokens × a blended rate). An estimate, not a bill."
          />
        </div>
      </div>

      {/* quick-action launcher cards — the friendly way to "manage things here" */}
      <div>
        <div className="mb-2 text-sm font-medium text-neutral-600">Manage</div>
        <div className="grid gap-3 sm:grid-cols-2">
          <ActionCard
            href={`/bots/${id}/chats`}
            title="Conversations"
            desc="Read chats and reply to customers as the business."
            badge={stats?.needs_reply ? `${stats.needs_reply} need reply` : undefined}
          />
          <ActionCard
            href={`/bots/${id}/orders`}
            title="Orders & enquiries"
            desc="Everything the bot captured — mark items handled."
            badge={stats?.orders || stats?.enquiries ? `${(stats?.orders ?? 0) + (stats?.enquiries ?? 0)} total` : undefined}
          />
          <ActionCard
            href={`/bots/${id}/products`}
            title="Products & services"
            desc="The catalogue the bot quotes — exact prices & photos."
            badge={productCount ? `${productCount} items` : "add some"}
          />
          <ActionCard
            href={`/bots/${id}/settings`}
            title="Settings"
            desc="Bot name, WhatsApp number, behaviour prompt & templates."
          />
        </div>
      </div>

      {/* summary */}
      <section className="rounded-xl border border-neutral-200 bg-white p-5 text-sm">
        <Detail
          label="WhatsApp number ID"
          value={bot.phone_number_id}
          mono
          hint="The Meta phone number ID this bot answers. One number = one bot."
        />
        {bot.model ? <Detail label="Model" value={bot.model} /> : null}
        <div className="mt-4">
          <div className="mb-1 flex items-center text-xs font-medium text-neutral-500">
            Templates ({bot.templates?.length ?? 0})
            <InfoDot text="Canned replies the bot can send verbatim. Edit them on the Settings tab." />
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
            <p className="text-neutral-400">
              No templates — the AI handles every message.{" "}
              <Link href={`/bots/${id}/settings`} className="text-[#25D366] underline">
                Add some
              </Link>
              .
            </p>
          )}
        </div>
        <div className="mt-4">
          <div className="mb-1 flex items-center text-xs font-medium text-neutral-500">
            Behaviour prompt
            <InfoDot text="The AI's standing instructions for any message no template handles. Edit on Settings." />
          </div>
          <pre className="max-h-72 overflow-auto whitespace-pre-wrap rounded-lg bg-neutral-50 p-3 text-xs text-neutral-700">
            {bot.system_prompt || "—"}
          </pre>
        </div>
      </section>
    </div>
  );
}

// formatTokens shortens large token counts (1234 -> "1.2k").
function formatTokens(n: number): string {
  if (n >= 1000) return `${(n / 1000).toFixed(n >= 10000 ? 0 : 1)}k`;
  return String(n);
}

// formatCost renders an estimated spend in rupees, with sane low-value handling.
function formatCost(c: number): string {
  if (c <= 0) return "₹0";
  if (c < 0.01) return "<₹0.01";
  return `₹${c.toFixed(2)}`;
}

function Stat({
  label,
  value,
  accent,
  href,
  hint,
}: {
  label: string;
  value?: number | string;
  accent?: boolean;
  href?: string;
  hint?: string;
}) {
  const card = (
    <div
      title={hint}
      className={`rounded-lg border p-3 text-center transition ${
        accent ? "border-amber-300 bg-amber-50" : "border-neutral-200 bg-neutral-50"
      } ${href ? "hover:border-[#25D366]" : ""}`}
    >
      <div className={`text-xl font-semibold ${accent ? "text-amber-700" : "text-neutral-800"}`}>
        {value ?? "—"}
      </div>
      <div className="text-[11px] text-neutral-500">{label}</div>
    </div>
  );
  return href ? <Link href={href}>{card}</Link> : card;
}

function ActionCard({
  href,
  title,
  desc,
  badge,
}: {
  href: string;
  title: string;
  desc: string;
  badge?: string;
}) {
  return (
    <Link
      href={href}
      className="group flex items-start justify-between gap-3 rounded-xl border border-neutral-200 bg-white p-4 transition hover:border-[#25D366] hover:shadow-sm"
    >
      <div>
        <div className="font-medium text-neutral-900">{title}</div>
        <p className="mt-0.5 text-sm text-neutral-500">{desc}</p>
      </div>
      <div className="flex shrink-0 items-center gap-2">
        {badge && (
          <span className="rounded-full bg-neutral-100 px-2 py-0.5 text-[11px] text-neutral-600">
            {badge}
          </span>
        )}
        <span className="text-neutral-300 transition group-hover:text-[#25D366]">→</span>
      </div>
    </Link>
  );
}

function Detail({
  label,
  value,
  mono,
  hint,
}: {
  label: string;
  value: string;
  mono?: boolean;
  hint?: string;
}) {
  return (
    <div className="mt-2 first:mt-0">
      <div className="mb-1 flex items-center text-xs font-medium text-neutral-500">
        {label}
        {hint && <InfoDot text={hint} />}
      </div>
      <div className={mono ? "font-mono text-neutral-800" : "text-neutral-800"}>{value}</div>
    </div>
  );
}
