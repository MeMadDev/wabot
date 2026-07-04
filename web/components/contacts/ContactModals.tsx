"use client";

import { useState } from "react";
import Modal from "@/components/Modal";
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
    <Modal onClose={onClose} className="w-full max-w-md rounded-2xl" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      <div className="p-6 space-y-4">
        <h2 className="text-base font-bold" style={{ color: "var(--text-primary)" }}>Import contacts from CSV</h2>
        {!result ? (
          <>
            <p className="text-sm" style={{ color: "var(--text-muted)" }}>
              Your file needs a <span className="font-semibold">phone</span> column. A <span className="font-semibold">name</span> column is optional; any other columns are saved as details you can use in templates later.{" "}
              <a href="/samples/contacts-sample.csv" download className="font-semibold hover:underline" style={{ color: "var(--brand)" }}>Download sample CSV</a>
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
