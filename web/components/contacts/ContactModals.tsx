"use client";

import { useEffect, useState } from "react";
import ModalSheet from "@/components/ModalSheet";
import { api, type ContactImportResult, type MarketingContact } from "@/lib/api";

// Shared "Add contact" + "Import CSV" dialogs, used by BOTH the Customers panel
// and Marketing → Contacts. There is ONE contact store: every add/import goes
// through /api/marketing/contacts, which upserts the audience row AND resolves
// the unified customer spine (customer_profiles) in the same write — so a
// contact added on either page shows up on both.

/* ── Add contact ──────────────────────────────────────────────────────────── */
export function AddContactModal({ onClose, onSaved }: { onClose: () => void; onSaved: () => void }) {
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
    <ModalSheet
      title="Add contact"
      onClose={onClose}
      bodyClassName="space-y-4 px-5 py-4"
      footer={
        <>
          <button onClick={onClose} className="btn btn-secondary">Cancel</button>
          <button onClick={save} disabled={busy || !phone.trim()} className="btn btn-primary">{busy ? "Saving…" : "Add"}</button>
        </>
      }
    >
        {err && <ErrorLine>{err}</ErrorLine>}
        <Field label="WhatsApp number">
          <input autoFocus value={phone} onChange={(e) => setPhone(e.target.value)} placeholder="98765 43210" className="modal-input" style={inputStyle} />
        </Field>
        <Field label="Name (optional)">
          <input value={name} onChange={(e) => setName(e.target.value)} placeholder="Priya" style={inputStyle} />
        </Field>
        <ConsentCheck checked={consent} onChange={setConsent}>
          This contact agreed to receive WhatsApp messages from me (required before any campaign can reach them).
        </ConsentCheck>
    </ModalSheet>
  );
}

/* ── Edit contact ─────────────────────────────────────────────────────────── */
type ContactSaveBody = Parameters<typeof api.saveContact>[0];

// The save body for an edit: only what changed. A cleared name is sent as null (only when
// the contact had one); each removed detail as null. Tags and consent are never sent, so a
// save keeps them, including a STOP.
function contactEditBody(c: MarketingContact, name: string, removed: ReadonlySet<string>): ContactSaveBody {
  const body: ContactSaveBody = { phone: c.phone };
  const next = name.trim();
  if (next !== c.name.trim()) {
    if (next) body.name = next;
    else if (c.name.trim()) body.name = null;
  }
  if (removed.size) body.attributes = Object.fromEntries([...removed].map((k) => [k, null]));
  return body;
}

// Edits the saved contact for `phone` in the active mode: its name and its details (each
// with a remove control). A phone with no saved contact shows that and saves nothing.
export function EditContactModal({ phone, onClose, onSaved }: { phone: string; onClose: () => void; onSaved: () => void }) {
  const [contact, setContact] = useState<MarketingContact | null | undefined>(undefined);
  const [loadErr, setLoadErr] = useState<string | null>(null);
  const [attempt, setAttempt] = useState(0);
  const [name, setName] = useState("");
  const [removed, setRemoved] = useState<Set<string>>(new Set());
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  useEffect(() => {
    let live = true;
    setLoadErr(null);
    setContact(undefined);
    api.getMarketingContact(phone)
      .then((c) => {
        if (!live) return;
        setContact(c);
        setName(c?.name ?? "");
        setRemoved(new Set());
      })
      .catch((e) => { if (live) setLoadErr((e as Error).message); });
    return () => { live = false; };
  }, [phone, attempt]);

  const details = contact ? Object.entries(contact.attributes ?? {}).sort(([a], [b]) => a.localeCompare(b)) : [];
  const body = contact ? contactEditBody(contact, name, removed) : null;
  const changed = !!body && (body.name !== undefined || body.attributes !== undefined);
  const clearingName = !!contact && body?.name === null;

  const toggle = (key: string) => setRemoved((prev) => {
    const next = new Set(prev);
    if (next.has(key)) next.delete(key); else next.add(key);
    return next;
  });

  const save = async () => {
    if (!body || !changed) return;
    setBusy(true); setErr(null);
    try {
      await api.saveContact(body);
      onSaved();
    } catch (e) { setErr((e as Error).message); } finally { setBusy(false); }
  };

  return (
    <ModalSheet
      title="Edit contact"
      onClose={onClose}
      bodyClassName="space-y-4 px-5 py-4"
      footer={
        contact ? (
          <>
            <button onClick={onClose} className="btn btn-secondary">Cancel</button>
            <button onClick={save} disabled={busy || !changed} className="btn btn-primary">{busy ? "Saving…" : "Save"}</button>
          </>
        ) : (
          <button onClick={onClose} className="btn btn-secondary">Close</button>
        )
      }
    >
      {loadErr ? (
        <div className="space-y-3">
          <ErrorLine>Couldn&apos;t load this contact: {loadErr}</ErrorLine>
          <button onClick={() => setAttempt((n) => n + 1)} className="btn btn-secondary">Try again</button>
        </div>
      ) : contact === undefined ? (
        <div className="space-y-3" aria-busy="true">
          <div className="h-10 animate-pulse rounded-lg" style={{ backgroundColor: "var(--bg-hover)" }} />
          <div className="h-24 animate-pulse rounded-lg" style={{ backgroundColor: "var(--bg-hover)" }} />
        </div>
      ) : contact === null ? (
        <p className="text-sm" style={{ color: "var(--text-secondary)" }}>
          There is no saved contact for this number yet, so there is nothing to edit here. Add it from <span className="font-semibold">Customers → Add contact</span> or a CSV import.
        </p>
      ) : (
        <>
          {err && <ErrorLine>{err}</ErrorLine>}
          {contact.opt_in_status === "opted_out" && (
            <p className="text-sm" style={{ color: "var(--text-muted)" }}>
              This contact stopped WhatsApp messages. Editing their name or details does not change that.
            </p>
          )}
          <Field label="Name (used in WhatsApp messages)">
            <input autoFocus maxLength={120} aria-label="Name" value={name} onChange={(e) => setName(e.target.value)} placeholder="No name" className="min-h-11" style={inputStyle} />
          </Field>
          {clearingName && (
            <p className="-mt-2 text-xs" style={{ color: "var(--text-muted)" }}>The name will be removed when you save.</p>
          )}
          <div>
            <p className="mb-1 text-xs font-medium" style={{ color: "var(--text-muted)" }}>Details</p>
            {details.length === 0 ? (
              <p className="text-sm" style={{ color: "var(--text-muted)" }}>No details saved for this contact.</p>
            ) : (
              <ul className="overflow-hidden rounded-xl" style={{ border: "1px solid var(--border)" }}>
                {details.map(([key, value], i) => {
                  const gone = removed.has(key);
                  return (
                    <li key={key} className="flex items-center gap-2 py-1 pl-3 pr-1" style={{ borderTop: i ? "1px solid var(--border)" : undefined }}>
                      <div className="min-w-0 flex-1" style={{ opacity: gone ? 0.55 : 1 }}>
                        <p className="break-words text-xs" style={{ color: "var(--text-muted)" }}>{key}</p>
                        <p className={`break-words text-sm ${gone ? "line-through" : ""}`} style={{ color: "var(--text-primary)" }}>{value}</p>
                      </div>
                      {gone ? (
                        <button type="button" onClick={() => toggle(key)} aria-label={`Undo removing ${key}`} className="min-h-11 shrink-0 rounded-lg px-3 text-xs font-semibold" style={{ color: "var(--brand)" }}>
                          Undo
                        </button>
                      ) : (
                        <button type="button" onClick={() => toggle(key)} aria-label={`Remove ${key}`} title="Remove" className="grid h-11 w-11 shrink-0 place-items-center rounded-lg text-lg leading-none hover:bg-[var(--bg-hover)]" style={{ color: "var(--text-muted)" }}>
                          ×
                        </button>
                      )}
                    </li>
                  );
                })}
              </ul>
            )}
            {removed.size > 0 && (
              <p className="mt-1.5 text-xs" style={{ color: "var(--text-muted)" }}>
                {removed.size === 1 ? "1 detail" : `${removed.size} details`} will be removed when you save.
              </p>
            )}
          </div>
        </>
      )}
    </ModalSheet>
  );
}

/* ── CSV import ───────────────────────────────────────────────────────────── */
export function ImportContactsModal({ onClose, onDone }: { onClose: () => void; onDone: () => void }) {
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
    <ModalSheet
      title="Import contacts from CSV"
      onClose={onClose}
      bodyClassName="space-y-4 px-5 py-4"
      footer={
        !result ? (
          <>
            <button onClick={onClose} className="btn btn-secondary">Cancel</button>
            <button onClick={run} disabled={busy || !file} className="btn btn-primary">{busy ? "Importing…" : "Import"}</button>
          </>
        ) : (
          <button onClick={onClose} className="btn btn-primary">Done</button>
        )
      }
    >
        {!result ? (
          <>
            <p className="text-sm" style={{ color: "var(--text-muted)" }}>
              Your file needs a <span className="font-semibold">phone</span> column. A <span className="font-semibold">name</span> column is optional. A <span className="font-semibold">tags</span> (or <span className="font-semibold">tag</span>) column becomes tags: separate several with commas or semicolons. Any other columns are saved as details you can use in templates later.{" "}
              <a href="/samples/contacts-sample.csv" download className="font-semibold hover:underline" style={{ color: "var(--brand)" }}>Download sample CSV</a>
            </p>
            {err && <ErrorLine>{err}</ErrorLine>}
            <input type="file" accept=".csv,text/csv" aria-label="CSV file" onChange={(e) => setFile(e.target.files?.[0] ?? null)} className="block min-h-11 w-full text-sm" style={{ color: "var(--text-secondary)" }} />
            <ConsentCheck checked={consent} onChange={setConsent}>
              These contacts agreed to receive WhatsApp messages from me. (Without this they import as “No consent” and can’t be messaged.)
            </ConsentCheck>
          </>
        ) : (
          <>
            <div className="rounded-xl p-4 text-sm" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)", color: "var(--text-secondary)" }}>
              <p><span className="font-bold" style={{ color: "var(--emerald)" }}>{result.added}</span> added · <span className="font-bold" style={{ color: "var(--text-primary)" }}>{result.updated}</span> updated · <span className="font-bold" style={{ color: "#f59e0b" }}>{result.skipped}</span> skipped</p>
            </div>
            {!!result.warnings?.length && (
              <div className="max-h-40 overflow-y-auto rounded-xl p-3 text-xs space-y-1" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)", color: "var(--text-muted)" }}>
                {skipReasonsFirst(result.warnings, result.skipped).map((wn, i) => <div key={i}>• {wn}</div>)}
              </div>
            )}
          </>
        )}
    </ModalSheet>
  );
}

// The import API lists file notices first and the skipped-row reasons last
// (one per skipped count); show the reasons first so a small phone sees why
// rows were skipped without scrolling the box.
function skipReasonsFirst(warnings: string[], skipped: number): string[] {
  const split = warnings.length - Math.min(Math.max(skipped, 0), warnings.length);
  return [...warnings.slice(split), ...warnings.slice(0, split)];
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

function ErrorLine({ children }: { children: React.ReactNode }) {
  return (
    <div role="alert" className="rounded-lg px-3 py-2 text-sm" style={{ backgroundColor: "var(--danger-soft)", color: "var(--danger)" }}>
      {children}
    </div>
  );
}

// The consent checkbox and its sentence as one label, at least 44px tall.
function ConsentCheck({ checked, onChange, children }: { checked: boolean; onChange: (v: boolean) => void; children: React.ReactNode }) {
  return (
    <label className="flex min-h-11 cursor-pointer items-start gap-2.5 py-1 text-sm" style={{ color: "var(--text-secondary)" }}>
      <input type="checkbox" checked={checked} onChange={(e) => onChange(e.target.checked)} className="mt-0.5 h-4 w-4 shrink-0" style={{ accentColor: "var(--brand)" }} />
      <span>{children}</span>
    </label>
  );
}
