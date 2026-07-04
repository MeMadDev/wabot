"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import Modal from "@/components/Modal";
import { api, type MarketingContact, type OptInStatus, type ContactImportResult } from "@/lib/api";

type Filter = "all" | "opted_in" | "need";

const STATUS_META: Record<OptInStatus, { label: string; color: string; bg: string }> = {
  opted_in: { label: "Opted in", color: "var(--emerald)", bg: "rgba(16,185,129,0.12)" },
  opted_out: { label: "Opted out", color: "#ef4444", bg: "rgba(239,68,68,0.12)" },
  unknown: { label: "No consent", color: "#f59e0b", bg: "rgba(245,158,11,0.12)" },
};

function StatusBadge({ s }: { s: OptInStatus }) {
  const m = STATUS_META[s] ?? STATUS_META.unknown;
  return (
    <span className="inline-flex items-center rounded-full px-2 py-0.5 text-[11px] font-semibold" style={{ backgroundColor: m.bg, color: m.color }}>
      {m.label}
    </span>
  );
}

export default function MarketingContacts() {
  const [contacts, setContacts] = useState<MarketingContact[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState<Filter>("all");
  const [menuFor, setMenuFor] = useState<string | null>(null);
  const [showAdd, setShowAdd] = useState(false);
  const [showImport, setShowImport] = useState(false);

  const load = () => api.listContacts().then(setContacts).catch((e) => setError(e.message));
  useEffect(() => { load(); }, []);

  const all = contacts ?? [];
  const counts = {
    all: all.length,
    opted_in: all.filter((c) => c.opt_in_status === "opted_in").length,
    need: all.filter((c) => c.opt_in_status !== "opted_in").length,
  };

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return all.filter((c) => {
      if (filter === "opted_in" && c.opt_in_status !== "opted_in") return false;
      if (filter === "need" && c.opt_in_status === "opted_in") return false;
      if (q) {
        const hay = `${c.name} ${c.phone} ${c.tags.join(" ")}`.toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  }, [all, query, filter]);

  const setStatus = async (c: MarketingContact, status: OptInStatus) => {
    setMenuFor(null);
    try {
      await api.saveContact({ phone: c.phone, name: c.name, opt_in_status: status, tags: c.tags, attributes: c.attributes });
      load();
    } catch (e) { alert((e as Error).message); }
  };
  const remove = async (c: MarketingContact) => {
    setMenuFor(null);
    if (!confirm(`Remove ${c.name || c.phone} from your contacts?`)) return;
    try { await api.deleteContact(c.id); load(); } catch (e) { alert((e as Error).message); }
  };

  const FILTERS: { value: Filter; label: string; count: number }[] = [
    { value: "all", label: "All", count: counts.all },
    { value: "opted_in", label: "Opted in", count: counts.opted_in },
    { value: "need", label: "Need opt-in", count: counts.need },
  ];

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-5xl mx-auto animate-fade-up space-y-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>
            <Link href="/marketing" className="hover:underline">Marketing</Link> · Contacts
          </p>
          <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Contacts</h1>
          <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>Your marketing audience. Only opted-in contacts receive campaigns.</p>
        </div>
        <div className="flex gap-2">
          <button onClick={() => setShowImport(true)} className="rounded-xl px-4 py-2 text-sm font-semibold transition-all" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>Import CSV</button>
          <button onClick={() => setShowAdd(true)} className="rounded-xl px-4 py-2 text-sm font-semibold text-white transition-all hover:opacity-90" style={{ backgroundColor: "var(--brand)" }}>Add contact</button>
        </div>
      </div>

      {error && <div className="rounded-xl px-4 py-3 text-sm text-red-300" style={{ backgroundColor: "rgba(248,113,113,0.1)", border: "1px solid rgba(248,113,113,0.2)" }}>{error}</div>}

      {contacts && all.length === 0 && (
        <div className="rounded-2xl p-10 text-center" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
          <p className="text-sm font-medium mb-1" style={{ color: "var(--text-primary)" }}>No contacts yet</p>
          <p className="text-sm mb-4" style={{ color: "var(--text-muted)" }}>Import a CSV of phone numbers, or add your first contact by hand.</p>
          <div className="flex justify-center gap-2">
            <button onClick={() => setShowImport(true)} className="rounded-xl px-4 py-2 text-sm font-semibold" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>Import CSV</button>
            <button onClick={() => setShowAdd(true)} className="rounded-xl px-4 py-2 text-sm font-semibold text-white" style={{ backgroundColor: "var(--brand)" }}>Add contact</button>
          </div>
        </div>
      )}

      {all.length > 0 && (
        <>
          {/* Toolbar */}
          <div className="flex flex-wrap items-center gap-2.5">
            <div className="inline-flex rounded-xl p-0.5" style={{ backgroundColor: "var(--bg-hover)", border: "1px solid var(--border)" }}>
              {FILTERS.map((f) => (
                <button key={f.value} onClick={() => setFilter(f.value)} className="rounded-lg px-3 py-1.5 text-sm font-medium transition-all"
                  style={{ backgroundColor: filter === f.value ? "var(--brand-soft)" : "transparent", color: filter === f.value ? "var(--brand)" : "var(--text-muted)" }}>
                  {f.label} <span className="tabular-nums opacity-70">{f.count}</span>
                </button>
              ))}
            </div>
            <div className="relative flex-1 min-w-[180px]">
              <input value={query} onChange={(e) => setQuery(e.target.value)} placeholder="Search name, phone, tag…"
                className="h-9 w-full rounded-xl px-3 text-sm outline-none" style={{ backgroundColor: "var(--bg-hover)", border: "1px solid var(--border)", color: "var(--text-primary)" }} />
            </div>
            <span className="ml-auto text-xs tabular-nums" style={{ color: "var(--text-muted)" }}>{filtered.length} of {all.length}</span>
          </div>

          {/* List */}
          <div className="space-y-2">
            {filtered.map((c) => (
              <div key={c.id} className="flex items-center gap-3 rounded-2xl p-4" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-2">
                    <span className="truncate text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{c.name || "—"}</span>
                    {c.tags.slice(0, 3).map((t) => (
                      <span key={t} className="rounded-full px-1.5 py-0.5 text-[10px] font-medium" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-muted)" }}>{t}</span>
                    ))}
                  </div>
                  <div className="mt-0.5 font-mono text-xs" style={{ color: "var(--text-muted)" }}>+{c.phone}</div>
                </div>
                <StatusBadge s={c.opt_in_status} />
                <div className="relative">
                  <button onClick={() => setMenuFor(menuFor === c.id ? null : c.id)} className="grid h-11 w-11 place-items-center rounded-lg transition-all sm:h-8 sm:w-8" style={{ color: "var(--text-muted)" }} aria-label="Actions">⋯</button>
                  {menuFor === c.id && (
                    <RowMenu onClose={() => setMenuFor(null)}>
                      {c.opt_in_status !== "opted_in" && <MenuItem onClick={() => setStatus(c, "opted_in")}>Mark opted in</MenuItem>}
                      {c.opt_in_status !== "opted_out" && <MenuItem onClick={() => setStatus(c, "opted_out")}>Mark opted out</MenuItem>}
                      <MenuItem danger onClick={() => remove(c)}>Delete</MenuItem>
                    </RowMenu>
                  )}
                </div>
              </div>
            ))}
            {filtered.length === 0 && (
              <div className="rounded-2xl p-8 text-center text-sm" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)", color: "var(--text-muted)" }}>No contacts match.</div>
            )}
          </div>
        </>
      )}

      {showAdd && <AddContactModal onClose={() => setShowAdd(false)} onSaved={() => { setShowAdd(false); load(); }} />}
      {showImport && <ImportModal onClose={() => setShowImport(false)} onDone={() => load()} />}
    </div>
  );
}

/* ── Row action menu ──────────────────────────────────────────────────────── */
function RowMenu({ children, onClose }: { children: React.ReactNode; onClose: () => void }) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const h = (e: MouseEvent) => { if (ref.current && !ref.current.contains(e.target as Node)) onClose(); };
    document.addEventListener("mousedown", h);
    return () => document.removeEventListener("mousedown", h);
  }, [onClose]);
  return (
    <div ref={ref} className="absolute right-0 top-full mt-1 z-50 min-w-[160px] rounded-xl overflow-hidden py-1" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)", boxShadow: "0 8px 24px rgba(0,0,0,0.4)" }}>
      {children}
    </div>
  );
}
function MenuItem({ children, onClick, danger }: { children: React.ReactNode; onClick: () => void; danger?: boolean }) {
  return (
    <button onClick={onClick} className="w-full px-4 py-2 text-left text-sm transition-all hover:opacity-80" style={{ color: danger ? "#f87171" : "var(--text-secondary)" }}>{children}</button>
  );
}

/* ── Add contact ──────────────────────────────────────────────────────────── */
function AddContactModal({ onClose, onSaved }: { onClose: () => void; onSaved: () => void }) {
  const [phone, setPhone] = useState("");
  const [name, setName] = useState("");
  const [consent, setConsent] = useState(false);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  const save = async () => {
    setBusy(true); setErr(null);
    try {
      await api.saveContact({ phone, name, opt_in_status: consent ? "opted_in" : "unknown" });
      onSaved();
    } catch (e) { setErr((e as Error).message); } finally { setBusy(false); }
  };

  return (
    <Modal onClose={onClose} className="w-full max-w-md rounded-2xl" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      <div className="p-6 space-y-4">
        <h2 className="text-base font-bold" style={{ color: "var(--text-primary)" }}>Add contact</h2>
        {err && <div className="rounded-lg px-3 py-2 text-sm text-red-300" style={{ backgroundColor: "rgba(248,113,113,0.1)" }}>{err}</div>}
        <Field label="WhatsApp number">
          <input autoFocus value={phone} onChange={(e) => setPhone(e.target.value)} placeholder="98765 43210" className="modal-input" style={inputStyle} />
        </Field>
        <Field label="Name (optional)">
          <input value={name} onChange={(e) => setName(e.target.value)} placeholder="Priya" style={inputStyle} />
        </Field>
        <label className="flex items-start gap-2 text-sm cursor-pointer" style={{ color: "var(--text-secondary)" }}>
          <input type="checkbox" checked={consent} onChange={(e) => setConsent(e.target.checked)} className="mt-0.5" />
          <span>This contact agreed to receive WhatsApp messages from me (required before any campaign can reach them).</span>
        </label>
        <div className="flex justify-end gap-2 pt-1">
          <button onClick={onClose} className="rounded-lg px-4 py-2 text-sm font-medium" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>Cancel</button>
          <button onClick={save} disabled={busy || !phone.trim()} className="rounded-lg px-4 py-2 text-sm font-semibold text-white disabled:opacity-50" style={{ backgroundColor: "var(--brand)" }}>{busy ? "Saving…" : "Add"}</button>
        </div>
      </div>
    </Modal>
  );
}

/* ── CSV import ───────────────────────────────────────────────────────────── */
function ImportModal({ onClose, onDone }: { onClose: () => void; onDone: () => void }) {
  const [file, setFile] = useState<File | null>(null);
  const [consent, setConsent] = useState(false);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const [result, setResult] = useState<ContactImportResult | null>(null);

  const run = async () => {
    if (!file) return;
    setBusy(true); setErr(null);
    try {
      const res = await api.importContacts(file, consent);
      setResult(res);
      onDone();
    } catch (e) { setErr((e as Error).message); } finally { setBusy(false); }
  };

  return (
    <Modal onClose={onClose} className="w-full max-w-md rounded-2xl" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      <div className="p-6 space-y-4">
        <h2 className="text-base font-bold" style={{ color: "var(--text-primary)" }}>Import contacts from CSV</h2>
        {!result ? (
          <>
            <p className="text-sm" style={{ color: "var(--text-muted)" }}>
              Your file needs a <span className="font-semibold">phone</span> column. A <span className="font-semibold">name</span> column is optional; any other columns are saved as details you can use in templates later.
            </p>
            {err && <div className="rounded-lg px-3 py-2 text-sm text-red-300" style={{ backgroundColor: "rgba(248,113,113,0.1)" }}>{err}</div>}
            <input type="file" accept=".csv,text/csv" onChange={(e) => setFile(e.target.files?.[0] ?? null)} className="block w-full text-sm" style={{ color: "var(--text-secondary)" }} />
            <label className="flex items-start gap-2 text-sm cursor-pointer" style={{ color: "var(--text-secondary)" }}>
              <input type="checkbox" checked={consent} onChange={(e) => setConsent(e.target.checked)} className="mt-0.5" />
              <span>These contacts agreed to receive WhatsApp messages from me. (Without this they import as “No consent” and can’t be messaged.)</span>
            </label>
            <div className="flex justify-end gap-2 pt-1">
              <button onClick={onClose} className="rounded-lg px-4 py-2 text-sm font-medium" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>Cancel</button>
              <button onClick={run} disabled={busy || !file} className="rounded-lg px-4 py-2 text-sm font-semibold text-white disabled:opacity-50" style={{ backgroundColor: "var(--brand)" }}>{busy ? "Importing…" : "Import"}</button>
            </div>
          </>
        ) : (
          <>
            <div className="rounded-xl p-4 text-sm" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)", color: "var(--text-secondary)" }}>
              <p><span className="font-bold" style={{ color: "var(--emerald)" }}>{result.added}</span> added · <span className="font-bold" style={{ color: "var(--text-primary)" }}>{result.updated}</span> updated · <span className="font-bold" style={{ color: "#f59e0b" }}>{result.skipped}</span> skipped</p>
            </div>
            {!!result.warnings?.length && (
              <div className="max-h-40 overflow-y-auto rounded-xl p-3 text-xs space-y-1" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)", color: "var(--text-muted)" }}>
                {result.warnings.map((wn, i) => <div key={i}>• {wn}</div>)}
              </div>
            )}
            <div className="flex justify-end pt-1">
              <button onClick={onClose} className="rounded-lg px-4 py-2 text-sm font-semibold text-white" style={{ backgroundColor: "var(--brand)" }}>Done</button>
            </div>
          </>
        )}
      </div>
    </Modal>
  );
}

const inputStyle: React.CSSProperties = {
  width: "100%", backgroundColor: "var(--bg-hover)", border: "1px solid var(--border)",
  borderRadius: 10, padding: "8px 12px", fontSize: 14, color: "var(--text-primary)", outline: "none",
};
function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div>
      <label className="text-xs font-medium mb-1 block" style={{ color: "var(--text-muted)" }}>{label}</label>
      {children}
    </div>
  );
}
