"use client";

import { useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { AddContactModal, ImportContactsModal } from "@/components/contacts/ContactModals";
import { api, type CustomerSummary } from "@/lib/api";
import Alert from "@/components/Alert";
import { identifierLabel } from "@/lib/customerDisplay";

const CHANNEL_LABEL: Record<string, string> = { whatsapp: "WhatsApp", website: "Website", web: "Website", instagram: "Instagram", marketing: "Marketing" };
// Chip ink + wash per channel: theme tokens that pass AA on the card in both themes.
const CHANNEL_TONE: Record<string, { fg: string; bg: string }> = {
  whatsapp: { fg: "var(--success)", bg: "var(--success-soft)" },
  website: { fg: "var(--info)", bg: "var(--info-soft)" },
  web: { fg: "var(--info)", bg: "var(--info-soft)" },
  marketing: { fg: "var(--brand-text)", bg: "var(--brand-soft)" },
};
const NEUTRAL_TONE = { fg: "var(--text-secondary)", bg: "var(--bg-hover)" };
// Phones show this many channel chips, then "+N".
const PHONE_CHANNEL_CHIPS = 2;

function rupees(paise: number) {
  return `₹${Math.round((paise || 0) / 100).toLocaleString("en-IN")}`;
}
function timeAgo(iso: string) {
  if (!iso) return "—";
  const d = new Date(iso).getTime();
  if (!d) return "—";
  const s = Math.floor((Date.now() - d) / 1000);
  if (s < 60) return "just now";
  if (s < 3600) return `${Math.floor(s / 60)}m ago`;
  if (s < 86400) return `${Math.floor(s / 3600)}h ago`;
  return `${Math.floor(s / 86400)}d ago`;
}

// Segments that a dashboard action / brief can deep-link to, so "View" lands on the
// exact people the action is about — not the whole list.
const SEGMENTS: Record<string, { label: string; match: (c: CustomerSummary) => boolean }> = {
  winback: {
    label: "haven't bought in 30 days",
    match: (c) => c.orders > 0 && !!c.last_activity && Date.now() - new Date(c.last_activity).getTime() > 30 * 86400000,
  },
  needs: {
    label: "are waiting for a reply",
    match: (c) => !!c.needs_attention,
  },
  vip: {
    label: "are your top spenders",
    match: (c) => c.total_spent > 0,
  },
};

export default function Customers() {
  const [rows, setRows] = useState<CustomerSummary[] | null>(null);
  const [err, setErr] = useState<string | null>(null);
  const [q, setQ] = useState("");
  const [segment, setSegment] = useState("");
  const [showAdd, setShowAdd] = useState(false);
  const [showImport, setShowImport] = useState(false);

  const load = () =>
    api.listCustomers()
      .then((cs) => { setRows(cs); setErr(null); })
      .catch(() => setErr("Couldn't load your customers."));
  useEffect(() => {
    load();
    // Read the segment from the URL (client-side, no Suspense needed).
    try { setSegment(new URLSearchParams(window.location.search).get("segment") || ""); } catch {}
  }, []);

  const seg = SEGMENTS[segment];
  const filtered = useMemo(() => {
    if (!rows) return [];
    let r = seg ? rows.filter(seg.match) : rows;
    if (segment === "vip") r = [...r].sort((a, b) => b.total_spent - a.total_spent);
    const t = q.trim().toLowerCase();
    if (t) r = r.filter((c) => (c.name || "").toLowerCase().includes(t) || c.phone.includes(t));
    return r;
  }, [rows, q, seg, segment]);

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-5xl mx-auto space-y-6 animate-fade-up">
      <div className="flex items-start justify-between gap-4 flex-wrap">
        <div>
          <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Customers</h1>
          <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>
            Everyone who&apos;s contacted or bought from you — one profile per person, across every channel.
          </p>
        </div>
        <div className="flex w-full sm:w-auto flex-wrap items-center gap-2">
          <input
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder="Search name or phone…"
            className="w-full sm:w-64 h-11 sm:h-9 rounded-xl px-3 text-sm focus:outline-none"
            style={{ backgroundColor: "var(--bg-card)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
          />
          <button onClick={() => setShowImport(true)} className="h-11 flex-1 rounded-xl px-4 text-sm font-semibold transition-all sm:h-9 sm:flex-none" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>Import CSV</button>
          <button onClick={() => setShowAdd(true)} className="h-11 flex-1 rounded-xl px-4 text-sm font-semibold text-white transition-all hover:opacity-90 sm:h-9 sm:flex-none" style={{ backgroundColor: "var(--brand)" }}>Add contact</button>
        </div>
      </div>

      {/* Pre-applied segment from a dashboard action / brief — shows only the people
          that action is about, with a clear way back to everyone. */}
      {seg && (
        <div className="flex items-center justify-between gap-3 rounded-xl px-4 py-2.5" style={{ backgroundColor: "var(--brand-soft)", border: "1px solid var(--brand)" }}>
          <span className="text-sm font-medium" style={{ color: "var(--brand)" }}>
            Showing {filtered.length} {filtered.length === 1 ? "customer who" : "customers who"} {seg.label}
          </span>
          <a href="/customers" className="shrink-0 text-xs font-semibold" style={{ color: "var(--brand)" }}>Show all →</a>
        </div>
      )}

      {err && <Alert variant="error" title={err} action={{ label: "Try again", onClick: () => { setErr(null); load(); } }}>Check your internet and try again.</Alert>}

      {rows === null ? (
        err ? null : (
          <div className="space-y-2">
            {[0, 1, 2, 3].map((i) => (
              <div key={i} className="rounded-2xl h-16 animate-pulse" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }} />
            ))}
          </div>
        )
      ) : filtered.length === 0 ? (
        <div className="rounded-2xl p-10 text-center" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
          <p className="text-sm" style={{ color: "var(--text-muted)" }}>
            {q ? "No customers match that search." : seg ? "Nobody is in this group right now — that's good news!" : "No customers yet. As people message your bot or place orders, they'll appear here — automatically. You can also add a contact by hand or import a CSV."}
          </p>
        </div>
      ) : (
        <div className="space-y-2">
          {filtered.map((c) => (
            <Link
              key={c.phone}
              href={`/customers/${encodeURIComponent(c.phone)}`}
              className="flex items-center gap-4 rounded-2xl px-4 py-3 transition-all hover:opacity-90"
              style={{ backgroundColor: "var(--bg-card)", border: `1px solid ${c.needs_attention ? "rgba(245,158,11,0.4)" : "var(--border)"}` }}
            >
              {/* avatar */}
              <div className="grid h-10 w-10 shrink-0 place-items-center rounded-full text-sm font-bold text-white" style={{ backgroundColor: "var(--brand)" }} aria-hidden>
                {c.name ? c.name.charAt(0).toUpperCase() : (
                  <svg className="h-5 w-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                    <path strokeLinecap="round" strokeLinejoin="round" d="M16 7a4 4 0 11-8 0 4 4 0 018 0zM12 14a7 7 0 00-7 7h14a7 7 0 00-7-7z" />
                  </svg>
                )}
              </div>
              {/* identity */}
              <div className="min-w-0 flex-1">
                <div className="flex items-center gap-2">
                  <p className="truncate text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{c.name || identifierLabel(c.phone)}</p>
                  {c.needs_attention && <span className="h-2 w-2 shrink-0 rounded-full bg-amber-400" title="Needs reply" />}
                </div>
                <div className="mt-0.5 flex flex-wrap items-center gap-1.5">
                  {c.name && <span className="text-xs" style={{ color: "var(--text-muted)" }}>{identifierLabel(c.phone)}</span>}
                  {c.opt_in_status === "opted_out" && (
                    <span className="rounded-full px-1.5 py-px text-[10px] font-semibold" style={{ border: "1px solid var(--danger-border)", color: "var(--danger)" }}>
                      Stopped messages
                    </span>
                  )}
                  {c.channels.map((ch, i) => {
                    const tone = CHANNEL_TONE[ch] ?? NEUTRAL_TONE;
                    return (
                      <span
                        key={ch}
                        className={`rounded-full px-1.5 py-0.5 text-[10px] font-semibold ${i >= PHONE_CHANNEL_CHIPS ? "hidden sm:inline" : ""}`}
                        style={{ backgroundColor: tone.bg, color: tone.fg }}
                      >
                        {CHANNEL_LABEL[ch] ?? ch}
                      </span>
                    );
                  })}
                  {c.channels.length > PHONE_CHANNEL_CHIPS && (
                    <span className="rounded-full px-1.5 py-0.5 text-[10px] font-semibold sm:hidden" style={{ backgroundColor: NEUTRAL_TONE.bg, color: NEUTRAL_TONE.fg }}>
                      +{c.channels.length - PHONE_CHANNEL_CHIPS}
                    </span>
                  )}
                </div>
              </div>
              {/* stats */}
              <div className="hidden sm:block text-right shrink-0">
                <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>
                  {rupees(c.total_spent)}
                  {(c.total_due ?? 0) > 0 && (
                    <span className="font-medium" style={{ color: "var(--warn)" }}> · {rupees(c.total_due ?? 0)} due</span>
                  )}
                </p>
                <p className="text-xs" style={{ color: "var(--text-muted)" }}>{c.orders} {c.orders === 1 ? "order" : "orders"}</p>
              </div>
              <div className="text-right shrink-0 min-w-16">
                <p className="text-xs" style={{ color: "var(--text-muted)" }}>{timeAgo(c.last_activity)}</p>
                {(c.total_due ?? 0) > 0 && (
                  <p className="sm:hidden mt-0.5 whitespace-nowrap text-xs font-medium" style={{ color: "var(--warn)" }}>{rupees(c.total_due ?? 0)} due</p>
                )}
              </div>
            </Link>
          ))}
        </div>
      )}

      {/* One contact store: these write through /api/marketing/contacts, which
          also resolves the unified customer spine — so the person appears here
          AND in Marketing → Contacts. */}
      {showAdd && <AddContactModal onClose={() => setShowAdd(false)} onSaved={() => { setShowAdd(false); load(); }} />}
      {showImport && <ImportContactsModal onClose={() => setShowImport(false)} onDone={() => load()} />}
    </div>
  );
}
