"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { api, type MarketingContact } from "@/lib/api";

// Marketing Overview — the contact-audience snapshot + what the pillar does.
// M0 ships contacts + opt-in; templates and campaigns land in M1/M2.
export default function MarketingOverview() {
  const [contacts, setContacts] = useState<MarketingContact[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api.listContacts().then(setContacts).catch((e) => setError(e.message));
  }, []);

  const total = contacts?.length ?? 0;
  const optedIn = contacts?.filter((c) => c.opt_in_status === "opted_in").length ?? 0;
  const needOptIn = total - optedIn;

  const stats = [
    { label: "Contacts", value: total, hint: "in your audience" },
    { label: "Opted in", value: optedIn, hint: "can receive campaigns", accent: "var(--emerald)" },
    { label: "Need opt-in", value: needOptIn, hint: "not yet reachable", accent: "#f59e0b" },
  ];

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-5xl mx-auto animate-fade-up space-y-6">
      <div>
        <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>Marketing</p>
        <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>WhatsApp Marketing</h1>
        <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>
          Reach customers on WhatsApp with approved template messages — offers, new arrivals, and order nudges.
        </p>
      </div>

      {error && (
        <div className="rounded-xl px-4 py-3 text-sm text-red-300" style={{ backgroundColor: "rgba(248,113,113,0.1)", border: "1px solid rgba(248,113,113,0.2)" }}>{error}</div>
      )}

      {/* Audience stats */}
      <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
        {stats.map((s) => (
          <div key={s.label} className="rounded-2xl p-5" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
            <div className="text-xs font-semibold uppercase tracking-wider mb-2" style={{ color: "var(--text-muted)" }}>{s.label}</div>
            <div className="text-3xl font-bold tabular-nums" style={{ color: s.accent ?? "var(--text-primary)" }}>{s.value}</div>
            <div className="text-xs mt-1" style={{ color: "var(--text-muted)" }}>{s.hint}</div>
          </div>
        ))}
      </div>

      {/* Primary action */}
      <div className="rounded-2xl p-6 flex flex-col sm:flex-row sm:items-center gap-4 justify-between" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
        <div>
          <h2 className="text-base font-bold" style={{ color: "var(--text-primary)" }}>Build your audience</h2>
          <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>
            Import contacts from a CSV or add them by hand. Only opted-in contacts receive marketing — that keeps your WhatsApp number healthy.
          </p>
        </div>
        <Link href="/marketing/contacts" className="shrink-0 inline-flex items-center justify-center rounded-xl px-5 py-2.5 text-sm font-semibold text-white transition-all hover:opacity-90" style={{ backgroundColor: "var(--brand)" }}>
          Manage contacts →
        </Link>
      </div>

      {/* What's next */}
      <div className="rounded-2xl p-6" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
        <h2 className="text-base font-bold mb-4" style={{ color: "var(--text-primary)" }}>How WhatsApp marketing works</h2>
        <ol className="space-y-3">
          {[
            { n: 1, done: true, t: "Build your contact list", d: "Import a CSV (numbers + details) or add contacts. Capture opt-in consent." },
            { n: 2, done: false, t: "Create a message template", d: "Design a template and submit it to WhatsApp for approval (or paste an approved one)." },
            { n: 3, done: false, t: "Send a campaign", d: "Pick a template, choose your audience, and send — with delivery tracking." },
          ].map((step) => (
            <li key={step.n} className="flex items-start gap-3">
              <span className="mt-0.5 grid h-6 w-6 shrink-0 place-items-center rounded-full text-xs font-bold" style={{ backgroundColor: step.done ? "rgba(16,185,129,0.15)" : "var(--bg-hover)", color: step.done ? "var(--emerald)" : "var(--text-muted)" }}>
                {step.done ? "✓" : step.n}
              </span>
              <div>
                <div className="text-sm font-semibold flex items-center gap-2" style={{ color: "var(--text-primary)" }}>
                  {step.t}
                  {!step.done && <span className="text-[10px] font-semibold px-1.5 py-0.5 rounded-full" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-muted)" }}>Coming soon</span>}
                </div>
                <div className="text-xs mt-0.5" style={{ color: "var(--text-muted)" }}>{step.d}</div>
              </div>
            </li>
          ))}
        </ol>
      </div>
    </div>
  );
}
