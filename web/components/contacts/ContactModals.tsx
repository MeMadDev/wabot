"use client";

import { useState } from "react";
import ModalSheet from "@/components/ModalSheet";
import { api, type ContactImportResult } from "@/lib/api";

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
                {result.warnings.map((wn, i) => <div key={i}>• {wn}</div>)}
              </div>
            )}
          </>
        )}
    </ModalSheet>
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
