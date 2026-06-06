"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { api, type BotConfig } from "@/lib/api";

function useCopy() {
  const [copied, setCopied] = useState(false);
  const copy = (text: string) => {
    navigator.clipboard.writeText(text).then(() => {
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    });
  };
  return { copy, copied };
}

export default function Website() {
  const [bot, setBot] = useState<BotConfig | null>(null);
  const { copy, copied } = useCopy();

  useEffect(() => {
    api.listBots().then((bots) => { if (bots.length) setBot(bots[0]); }).catch(() => {});
  }, []);

  const chatLink = bot?.id
    ? `${typeof window !== "undefined" ? window.location.origin : ""}/chat/${bot.id}`
    : "";

  return (
    <div className="p-8 max-w-5xl mx-auto space-y-8 animate-fade-up">
      <div>
        <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>Website</p>
        <h1 className="text-2xl font-bold text-white">Your Online Store</h1>
        <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>
          Your public storefront and shareable chat link — all in one place.
        </p>
      </div>

      {/* Bot chat link as the "store" link for now */}
      <div
        className="rounded-2xl p-6 space-y-4"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      >
        <div className="flex items-center gap-2">
          <svg className="w-4 h-4 text-blue-400" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
            <path strokeLinecap="round" strokeLinejoin="round" d="M13.828 10.172a4 4 0 00-5.656 0l-4 4a4 4 0 105.656 5.656l1.102-1.101m-.758-4.899a4 4 0 005.656 0l4-4a4 4 0 00-5.656-5.656l-1.1 1.1" />
          </svg>
          <h2 className="text-sm font-semibold text-white">Your Store URL</h2>
        </div>
        {bot ? (
          <>
            <div
              className="rounded-xl px-4 py-3 font-mono text-xs break-all"
              style={{ backgroundColor: "var(--bg-app)", color: "var(--text-secondary)", border: "1px solid var(--border-soft)" }}
            >
              {chatLink}
            </div>
            <div className="flex gap-3 flex-wrap">
              <button
                onClick={() => copy(chatLink)}
                className="flex items-center gap-2 px-4 py-2.5 rounded-xl text-sm font-semibold text-white transition-all hover:opacity-90"
                style={{ backgroundColor: copied ? "#10b981" : "var(--brand)" }}
              >
                {copied ? "✓ Copied!" : "Copy Link"}
              </button>
              <Link
                href={chatLink}
                target="_blank"
                className="flex items-center gap-2 px-4 py-2.5 rounded-xl text-sm font-medium transition-all"
                style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
              >
                Preview →
              </Link>
            </div>
          </>
        ) : (
          <p className="text-sm" style={{ color: "var(--text-muted)" }}>
            Set up your WhatsApp AI bot first to get your store link.{" "}
            <Link href="/setup" style={{ color: "var(--brand)" }}>Set up now →</Link>
          </p>
        )}
      </div>

      {/* Feature tiles */}
      <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
        {/* Products — available now */}
        {bot?.id && (
          <Link
            href={`/bots/${bot.id}/products`}
            className="rounded-2xl p-5 space-y-3 transition-all hover:opacity-90"
            style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
          >
            <div className="w-10 h-10 rounded-xl flex items-center justify-center" style={{ backgroundColor: "rgba(249,115,22,0.12)" }}>
              <svg className="w-5 h-5 text-orange-400" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                <path strokeLinecap="round" strokeLinejoin="round" d="M20 7l-8-4-8 4m16 0l-8 4m8-4v10l-8 4m0-10L4 7m8 4v10M4 7v10l8 4" />
              </svg>
            </div>
            <div>
              <p className="text-sm font-semibold text-white">Products &amp; Services</p>
              <p className="text-xs mt-1" style={{ color: "var(--text-muted)" }}>Manage your catalogue — synced with your WhatsApp bot.</p>
            </div>
            <p className="text-xs font-semibold" style={{ color: "var(--brand)" }}>Manage →</p>
          </Link>
        )}

        {/* SEO — coming soon */}
        <div
          className="rounded-2xl p-5 space-y-3"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)", opacity: 0.6 }}
        >
          <div className="w-10 h-10 rounded-xl flex items-center justify-center" style={{ backgroundColor: "rgba(59,130,246,0.12)" }}>
            <svg className="w-5 h-5 text-blue-400" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
              <path strokeLinecap="round" strokeLinejoin="round" d="M21 21l-6-6m2-5a7 7 0 11-14 0 7 7 0 0114 0z" />
            </svg>
          </div>
          <div>
            <p className="text-sm font-semibold text-white">SEO &amp; Analytics</p>
            <p className="text-xs mt-1" style={{ color: "var(--text-muted)" }}>Google visibility, traffic, and conversion data.</p>
          </div>
          <span
            className="inline-block text-xs font-semibold px-2.5 py-0.5 rounded-full"
            style={{ backgroundColor: "rgba(59,130,246,0.12)", color: "#60a5fa" }}
          >
            Coming soon
          </span>
        </div>

        {/* Templates — coming soon */}
        <div
          className="rounded-2xl p-5 space-y-3"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)", opacity: 0.6 }}
        >
          <div className="w-10 h-10 rounded-xl flex items-center justify-center" style={{ backgroundColor: "rgba(139,92,246,0.12)" }}>
            <svg className="w-5 h-5 text-purple-400" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
              <path strokeLinecap="round" strokeLinejoin="round" d="M4 5a1 1 0 011-1h14a1 1 0 011 1v2a1 1 0 01-1 1H5a1 1 0 01-1-1V5zM4 13a1 1 0 011-1h6a1 1 0 011 1v6a1 1 0 01-1 1H5a1 1 0 01-1-1v-6zM16 13a1 1 0 011-1h2a1 1 0 011 1v6a1 1 0 01-1 1h-2a1 1 0 01-1-1v-6z" />
            </svg>
          </div>
          <div>
            <p className="text-sm font-semibold text-white">Site Templates</p>
            <p className="text-xs mt-1" style={{ color: "var(--text-muted)" }}>Pick a pre-built storefront template — live in minutes.</p>
          </div>
          <span
            className="inline-block text-xs font-semibold px-2.5 py-0.5 rounded-full"
            style={{ backgroundColor: "rgba(139,92,246,0.12)", color: "#a78bfa" }}
          >
            Coming Q4 2026
          </span>
        </div>
      </div>
    </div>
  );
}
