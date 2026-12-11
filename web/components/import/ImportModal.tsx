"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import Modal from "@/components/Modal";
import Alert from "@/components/Alert";
import ImportPreviewTable from "./ImportPreviewTable";
import { warningLabel } from "./warnings";
import {
  api,
  hasImportWarning,
  type ImportConfirm,
  type ImportJob,
  type ImportPreviewRow,
} from "@/lib/api";

// ImportModal drives the whole "bring your store with you" flow inside one
// dialog: paste a store URL (or upload an export CSV) → poll while it fetches →
// review + confirm the preview table → watch the import run → done summary.
// Reused verbatim from /products and the /website/new wizard (no parallel UI);
// the WhatsApp setup wizard resumes a parked job here via initialJobId.
//
// The job lives server-side; this component only reflects its status. Money is
// integer paise from the API (rendered ₹ by the table). All previewed text is
// rendered with default React interpolation — never raw HTML (import audit).

const CURRENCY = "currency"; // warning code that gates confirm on a decision

export default function ImportModal({
  onClose,
  onImported,
  context = "products",
  initialJobId,
}: {
  onClose: () => void;
  // Called after an import reaches "done" so the launcher can refresh its list.
  onImported?: () => void;
  // Where it was opened from — tunes copy + the done-screen action.
  context?: "products" | "website" | "setup";
  // Resume a job that already exists server-side (the setup wizard's "we found
  // products" handoff parks one at preview_ready). Fetched once on mount; the
  // normal phase machine (preview → confirm → importing → done) takes over.
  initialJobId?: string;
}) {
  const [job, setJob] = useState<ImportJob | null>(null);
  const [starting, setStarting] = useState(false);
  const [resuming, setResuming] = useState(!!initialJobId);
  const [confirming, setConfirming] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // Start-form inputs (kept at this level so a failed start preserves them).
  const [url, setUrl] = useState("");
  const [file, setFile] = useState<File | null>(null);
  const [owns, setOwns] = useState(false);

  // Preview working state (captured once the job reaches preview_ready).
  const [rows, setRows] = useState<ImportPreviewRow[]>([]);
  const [selected, setSelected] = useState<Set<number>>(new Set());
  const [catEdits, setCatEdits] = useState<Record<number, string>>({});
  const [existingCats, setExistingCats] = useState<string[]>([]);
  const [bulkCat, setBulkCat] = useState("");
  const [showCurrency, setShowCurrency] = useState(false);
  const importedFired = useRef(false);

  // Existing workspace categories, so imported items can land in current buckets.
  useEffect(() => {
    api.listCategories().then((cs) => setExistingCats(cs.map((c) => c.name))).catch(() => {});
  }, []);

  // Resume a parked job by id (setup handoff): one fetch, then the phase machine
  // and the poll effect below behave exactly as if this modal had started it.
  useEffect(() => {
    if (!initialJobId) return;
    let cancelled = false;
    api.getImport(initialJobId)
      .then((j) => { if (!cancelled) setJob(j); })
      .catch((e) => { if (!cancelled) setError((e as Error).message); })
      .finally(() => { if (!cancelled) setResuming(false); });
    return () => { cancelled = true; };
  }, [initialJobId]);

  // Capture the preview exactly once, when the job first reports preview_ready.
  useEffect(() => {
    if (job?.status === "preview_ready" && job.preview) {
      setRows(job.preview);
      setSelected(new Set(job.preview.map((_, i) => i))); // default: all selected
      setCatEdits({});
    }
  }, [job?.status]); // eslint-disable-line react-hooks/exhaustive-deps

  // Poll while the job is working (URL fetch or the import phase). Stops the
  // instant status leaves the active set (preview_ready / done / failed).
  useEffect(() => {
    if (!job) return;
    const active = job.status === "pending" || job.status === "fetching" || job.status === "importing";
    if (!active) return;
    let cancelled = false;
    const id = job.id;
    const tick = async () => {
      try {
        const next = await api.getImport(id);
        if (!cancelled) setJob(next);
      } catch { /* transient — the next tick retries */ }
    };
    const iv = setInterval(tick, 1500);
    return () => { cancelled = true; clearInterval(iv); };
  }, [job?.id, job?.status]); // eslint-disable-line react-hooks/exhaustive-deps

  // Fire onImported once, when the import completes.
  useEffect(() => {
    if (job?.status === "done" && !importedFired.current) {
      importedFired.current = true;
      onImported?.();
    }
  }, [job?.status, onImported]);

  const phase: "start" | "starting" | "fetching" | "preview" | "importing" | "done" | "error" =
    starting || resuming ? "starting"
      : !job ? "start"
      : job.status === "failed" ? "error"
      : job.status === "done" ? "done"
      : job.status === "preview_ready" ? "preview"
      : job.status === "importing" ? "importing"
      : "fetching";

  const categoryOf = useCallback(
    (i: number) => catEdits[i] ?? rows[i]?.category ?? "",
    [catEdits, rows],
  );

  // Category options = existing workspace categories ∪ categories seen in the
  // preview (deduped, existing first so the owner's buckets lead).
  const categoryOptions = useMemo(() => {
    const seen = new Set<string>();
    const out: string[] = [];
    const add = (c?: string) => {
      const t = (c ?? "").trim();
      if (t && !seen.has(t.toLowerCase())) { seen.add(t.toLowerCase()); out.push(t); }
    };
    existingCats.forEach(add);
    rows.forEach((r) => add(r.category));
    Object.values(catEdits).forEach(add);
    return out;
  }, [existingCats, rows, catEdits]);

  // Guarded close: a fetched preview / running import cost real work, so confirm
  // before discarding. Start / done / error close freely.
  const guardedClose = () => {
    if (phase === "preview" && !window.confirm("Discard this import? Your selections won't be saved.")) return;
    if (phase === "importing" && !window.confirm("The import keeps running in the background. Close this view?")) return;
    onClose();
  };

  // ── Start ────────────────────────────────────────────────────────────────
  const canStart = owns && (file != null || url.trim().length > 0) && !starting;
  const start = async () => {
    if (!canStart) return;
    setError(null);
    setStarting(true);
    importedFired.current = false;
    try {
      const j = file ? await api.startImportCSV(file) : await api.startImport(url.trim());
      setJob(j);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setStarting(false);
    }
  };

  // ── Confirm ──────────────────────────────────────────────────────────────
  const toggle = (i: number) =>
    setSelected((s) => { const n = new Set(s); if (n.has(i)) n.delete(i); else n.add(i); return n; });
  const toggleAll = (checked: boolean) =>
    setSelected(checked ? new Set(rows.map((_, i) => i)) : new Set());
  const editCategory = (i: number, v: string) => setCatEdits((c) => ({ ...c, [i]: v }));
  const applyBulk = () => {
    if (selected.size === 0) return;
    setCatEdits((c) => { const n = { ...c }; selected.forEach((i) => { n[i] = bulkCat; }); return n; });
  };

  const confirm = async (currencyKeep = false) => {
    if (!job || selected.size === 0) return;
    // Gate on the currency decision when the source isn't INR (research §7).
    if (hasImportWarning(job, CURRENCY) && !currencyKeep) { setShowCurrency(true); return; }
    setConfirming(true);
    setError(null);
    try {
      const body: ImportConfirm = {};
      // Omit selected_ids to import everything (also sidesteps unkeyed-row ids).
      if (selected.size !== rows.length) {
        body.selected_ids = [...selected].map((i) => rows[i].source_id);
      }
      // Per-row category overrides (only where the owner changed the value).
      const overrides: Record<string, string> = {};
      selected.forEach((i) => {
        const edited = catEdits[i];
        if (edited !== undefined && edited !== (rows[i].category ?? "")) {
          overrides[rows[i].source_id] = edited;
        }
      });
      if (Object.keys(overrides).length) body.category_overrides = overrides;
      if (currencyKeep) body.currency_decision = "keep";
      const next = await api.confirmImport(job.id, body);
      setShowCurrency(false);
      setJob(next); // → importing; the poll effect takes over for progress
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setConfirming(false);
    }
  };

  const reset = () => {
    setJob(null); setError(null); setRows([]); setSelected(new Set());
    setCatEdits({}); setBulkCat(""); setUrl(""); setFile(null); setOwns(false);
    importedFired.current = false;
  };

  const currencyCode =
    job?.warnings?.find((w) => w.code === CURRENCY)?.value?.toUpperCase() || "another currency";

  return (
    <Modal
      sheet
      onClose={guardedClose}
      className="relative flex w-full flex-col rounded-t-[24px] sm:max-w-5xl sm:rounded-[24px]"
      style={{ backgroundColor: "var(--bg-card)", maxHeight: "92dvh" }}
    >
      {/* Header */}
      <div className="flex shrink-0 items-center justify-between gap-3 py-3 pl-5 pr-3 sm:pl-6" style={{ borderBottom: "1px solid var(--border-soft)" }}>
        <div className="min-w-0">
          <p className="text-[11px] font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Import</p>
          <h2 className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>
            {context === "setup" ? "Products we found on your site" : "Bring your store with you"}
          </h2>
        </div>
        <button onClick={guardedClose} aria-label="Close" className="grid h-11 w-11 shrink-0 place-items-center rounded-full text-xl leading-none transition-colors hover:bg-(--bg-hover)" style={{ color: "var(--text-secondary)" }}>✕</button>
      </div>

      {phase === "start" && (
        <StartForm
          url={url} setUrl={setUrl} file={file} setFile={setFile}
          owns={owns} setOwns={setOwns} canStart={canStart} onStart={start}
          error={error} context={context}
        />
      )}

      {phase === "starting" && (
        resuming
          ? <Working title="Loading your products…" note="Fetching what we found on your site so you can review it. This only takes a moment." />
          : <Working title="Connecting to your store…" note="Detecting your platform and reading your catalogue. This can take a few seconds." />
      )}

      {phase === "fetching" && (
        <Working
          title="Reading your products…"
          note="We’re fetching your catalogue and preparing a preview. Hang tight — larger stores take a little longer."
        />
      )}

      {phase === "preview" && (
        <PreviewPane
          rows={rows} job={job!} selected={selected} categoryOf={categoryOf}
          categoryOptions={categoryOptions} onToggle={toggle} onToggleAll={toggleAll}
          onCategory={editCategory} bulkCat={bulkCat} setBulkCat={setBulkCat}
          applyBulk={applyBulk} onConfirm={() => confirm(false)} confirming={confirming}
          error={error} onCancel={guardedClose}
        />
      )}

      {phase === "importing" && (
        <ImportingPane imported={job!.imported} failed={job!.failed} skipped={job!.skipped ?? 0} total={job!.total} />
      )}

      {phase === "done" && (
        <DonePane job={job!} context={context} onClose={onClose} onAgain={reset} />
      )}

      {phase === "error" && (
        <div className="px-6 py-10 text-center">
          <div className="mx-auto mb-4 grid h-12 w-12 place-items-center rounded-full text-xl" style={{ backgroundColor: "var(--danger-soft)" }}>⚠️</div>
          <h3 className="text-base font-semibold" style={{ color: "var(--text-primary)" }}>Import couldn’t finish</h3>
          <p className="mx-auto mt-1.5 max-w-md text-sm" style={{ color: "var(--text-secondary)" }}>{job?.error || "Something went wrong."}</p>
          <div className="mt-6 flex justify-center gap-3">
            <button onClick={onClose} className="rounded-xl px-4 py-2 text-sm font-medium" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>Close</button>
            <button onClick={reset} className="rounded-xl px-4 py-2 text-sm font-semibold text-white" style={{ backgroundColor: "var(--brand)" }}>Try again</button>
          </div>
        </div>
      )}

      {/* Currency decision — an inline overlay (no nested Modal) so it can't be
          Esc-dismissed by accident; the owner must choose keep or cancel. */}
      {showCurrency && (
        <div className="absolute inset-0 z-10 grid place-items-center rounded-2xl p-4" style={{ backgroundColor: "rgba(0,0,0,0.6)" }}>
          <div className="w-full max-w-md rounded-2xl p-6" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
            <h3 className="text-base font-semibold" style={{ color: "var(--text-primary)" }}>Check the currency</h3>
            <p className="mt-2 text-sm leading-relaxed" style={{ color: "var(--text-secondary)" }}>
              Prices at your store look like <span className="font-semibold" style={{ color: "var(--text-primary)" }}>{currencyCode}</span>, not ₹.
              We’ll import the numbers exactly as they are — <span className="font-semibold" style={{ color: "var(--text-primary)" }}>we never convert them</span>.
              You can fix any price on the Products page afterwards.
            </p>
            <div className="mt-5 flex justify-end gap-3">
              <button onClick={() => setShowCurrency(false)} className="rounded-xl px-4 py-2 text-sm font-medium" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>Cancel</button>
              <button onClick={() => confirm(true)} disabled={confirming} className="rounded-xl px-4 py-2 text-sm font-semibold text-white disabled:opacity-50" style={{ backgroundColor: "var(--brand)" }}>
                {confirming ? "Importing…" : "Import the numbers as-is"}
              </button>
            </div>
          </div>
        </div>
      )}
    </Modal>
  );
}

// ── Start form ───────────────────────────────────────────────────────────────
function StartForm({
  url, setUrl, file, setFile, owns, setOwns, canStart, onStart, error, context,
}: {
  url: string; setUrl: (v: string) => void;
  file: File | null; setFile: (f: File | null) => void;
  owns: boolean; setOwns: (v: boolean) => void;
  canStart: boolean; onStart: () => void; error: string | null;
  context: "products" | "website" | "setup";
}) {
  const fieldStyle = { backgroundColor: "var(--input-bg)", color: "var(--text-primary)", border: "1px solid var(--input-border)" };
  return (
    <div className="min-h-0 flex-1 space-y-5 overflow-y-auto px-5 py-5 sm:px-6">
      <p className="text-sm leading-relaxed" style={{ color: "var(--text-secondary)" }}>
        Already selling online? Bring every product across in one step — names, prices, photos and variants.
        {context === "website" ? " They’ll fill your new website automatically." : " They power your WhatsApp AI, website and Instagram."}
      </p>

      {error && <Alert variant="error" size="sm">{error}</Alert>}

      {/* Store URL */}
      <div>
        <label className="text-[11px] font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Your store link</label>
        <input
          value={url}
          onChange={(e) => { setUrl(e.target.value); if (file) setFile(null); }}
          placeholder="https://yourstore.myshopify.com"
          className="mt-1.5 w-full rounded-xl px-4 py-3 text-sm focus:outline-none"
          style={fieldStyle}
        />
        <p className="mt-1.5 text-xs" style={{ color: "var(--text-muted)" }}>Paste your Shopify store address — we’ll read your public catalogue.</p>
      </div>

      {/* Divider */}
      <div className="flex items-center gap-3">
        <div className="h-px flex-1" style={{ backgroundColor: "var(--border)" }} />
        <span className="text-[11px] font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>or</span>
        <div className="h-px flex-1" style={{ backgroundColor: "var(--border)" }} />
      </div>

      {/* CSV upload */}
      <div>
        <label className="text-[11px] font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Upload a product export (CSV)</label>
        <div className="mt-1.5 flex items-center gap-3">
          <label
            className="cursor-pointer rounded-xl px-4 py-2.5 text-sm font-semibold transition-all"
            style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
          >
            Choose file
            <input
              type="file"
              accept=".csv,text/csv"
              className="hidden"
              onChange={(e) => { const f = e.target.files?.[0] ?? null; setFile(f); if (f) setUrl(""); }}
            />
          </label>
          <span className="truncate text-sm" style={{ color: file ? "var(--text-primary)" : "var(--text-muted)" }}>
            {file ? file.name : "No file chosen"}
          </span>
          {file && (
            <button onClick={() => setFile(null)} className="shrink-0 text-sm text-red-400" aria-label="Remove file">✕</button>
          )}
        </div>
        <p className="mt-1.5 text-xs" style={{ color: "var(--text-muted)" }}>
          A Shopify products export works out of the box (max 5MB).{" "}
          <a href="/samples/products-sample.csv" download className="font-semibold hover:underline" style={{ color: "var(--brand)" }}>Download sample CSV</a>
        </p>
      </div>

      {/* Ownership attestation */}
      <label className="flex cursor-pointer items-start gap-2.5 rounded-xl px-4 py-3" style={{ backgroundColor: "var(--brand-soft)", border: "1px solid var(--border)" }}>
        <input type="checkbox" checked={owns} onChange={(e) => setOwns(e.target.checked)} className="mt-0.5 h-4 w-4 cursor-pointer accent-[var(--brand)]" />
        <span className="text-sm" style={{ color: "var(--text-secondary)" }}>
          This is my store and I have the right to import these products.
        </span>
      </label>

      <div className="flex items-center justify-between gap-3 pt-1">
        <p className="text-xs" style={{ color: "var(--text-muted)" }}>
          Re-importing later updates existing items and adds new ones — it never deletes anything.
        </p>
        <button
          onClick={onStart}
          disabled={!canStart}
          className="shrink-0 rounded-xl px-5 py-2.5 text-sm font-semibold text-white transition-all disabled:opacity-40"
          style={{ backgroundColor: "var(--brand)" }}
        >
          Preview import
        </button>
      </div>
    </div>
  );
}

// ── Working (pending / fetching / starting) ─────────────────────────────────
function Working({ title, note }: { title: string; note: string }) {
  return (
    <div className="grid place-items-center px-6 py-16 text-center">
      <div className="mb-5 h-10 w-10 animate-spin rounded-full" style={{ border: "3px solid var(--border)", borderTopColor: "var(--brand)" }} />
      <h3 className="text-base font-semibold" style={{ color: "var(--text-primary)" }}>{title}</h3>
      <p className="mx-auto mt-1.5 max-w-sm text-sm" style={{ color: "var(--text-muted)" }}>{note}</p>
    </div>
  );
}

// ── Preview pane (table + toolbar + footer + job banner) ─────────────────────
function PreviewPane({
  rows, job, selected, categoryOf, categoryOptions, onToggle, onToggleAll, onCategory,
  bulkCat, setBulkCat, applyBulk, onConfirm, confirming, error, onCancel,
}: {
  rows: ImportPreviewRow[]; job: ImportJob; selected: Set<number>;
  categoryOf: (i: number) => string; categoryOptions: string[];
  onToggle: (i: number) => void; onToggleAll: (c: boolean) => void; onCategory: (i: number, v: string) => void;
  bulkCat: string; setBulkCat: (v: string) => void; applyBulk: () => void;
  onConfirm: () => void; confirming: boolean; error: string | null; onCancel: () => void;
}) {
  // Job-level warnings (currency, product cap, …) shown once above the table.
  const banner = (job.warnings ?? []).filter((w) => w.message);
  const inputStyle = { backgroundColor: "var(--input-bg)", color: "var(--text-primary)", border: "1px solid var(--input-border)" };
  return (
    <>
      {/* Toolbar (fixed above the scroll area) */}
      <div className="flex shrink-0 flex-wrap items-center gap-3 px-5 py-3 sm:px-6" style={{ borderBottom: "1px solid var(--border)" }}>
        <span className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>
          {selected.size} <span style={{ color: "var(--text-muted)" }}>of {rows.length} selected</span>
        </span>
        <div className="ml-auto flex items-center gap-2">
          <span className="hidden text-xs sm:inline" style={{ color: "var(--text-muted)" }}>Set category for selected:</span>
          <input
            value={bulkCat}
            onChange={(e) => setBulkCat(e.target.value)}
            list="import-cat-options"
            placeholder="Category"
            className="w-36 rounded-lg px-2.5 py-1.5 text-xs focus:outline-none"
            style={inputStyle}
          />
          <datalist id="import-cat-options">
            {categoryOptions.map((c) => <option key={c} value={c} />)}
          </datalist>
          <button
            onClick={applyBulk}
            disabled={selected.size === 0}
            className="rounded-lg px-3 py-1.5 text-xs font-semibold transition-all disabled:opacity-40"
            style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
          >
            Apply
          </button>
        </div>
      </div>

      {/* Job-level warning banner */}
      {banner.length > 0 && (
        <div className="mx-5 mt-3 shrink-0 rounded-xl border border-amber-400/25 bg-amber-400/10 px-4 py-3 sm:mx-6">
          <p className="text-xs font-semibold text-amber-300">Heads up</p>
          <ul className="mt-1 space-y-0.5">
            {banner.map((w, i) => (
              <li key={i} className="text-xs" style={{ color: "var(--text-secondary)" }}>
                <span className="font-medium text-amber-300">{warningLabel(w.code)}:</span> {w.message}
              </li>
            ))}
          </ul>
        </div>
      )}

      {/* Scrollable table area */}
      <div className="min-h-0 flex-1 overflow-y-auto px-5 py-3 sm:px-6">
        <ImportPreviewTable
          rows={rows} selected={selected} categoryOf={categoryOf} categoryOptions={categoryOptions}
          onToggle={onToggle} onToggleAll={onToggleAll} onCategory={onCategory}
        />
      </div>

      {/* Footer */}
      <div className="flex shrink-0 flex-wrap items-center justify-between gap-3 px-5 pt-4 sm:px-6" style={{ borderTop: "1px solid var(--border-soft)", paddingBottom: "max(1rem, env(safe-area-inset-bottom))" }}>
        {error ? (
          <span className="text-sm" style={{ color: "var(--danger)" }}>{error}</span>
        ) : (
          <span className="text-xs" style={{ color: "var(--text-muted)" }}>Deselect anything you don’t want. Nothing is imported until you confirm.</span>
        )}
        <div className="flex items-center gap-3">
          <button onClick={onCancel} className="rounded-xl px-4 py-2.5 text-sm font-medium" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>Cancel</button>
          <button
            onClick={onConfirm}
            disabled={confirming || selected.size === 0}
            className="rounded-xl px-5 py-2.5 text-sm font-semibold text-white transition-all disabled:opacity-40"
            style={{ backgroundColor: "var(--brand)" }}
          >
            {confirming ? "Starting…" : `Import ${selected.size} product${selected.size === 1 ? "" : "s"}`}
          </button>
        </div>
      </div>
    </>
  );
}

// ── Importing pane (progress) ────────────────────────────────────────────────
function ImportingPane({ imported, failed, skipped, total }: { imported: number; failed: number; skipped: number; total: number }) {
  const done = imported + failed + skipped;
  const pct = total > 0 ? Math.round((done / total) * 100) : 0;
  return (
    <div className="px-6 py-14">
      <div className="mx-auto max-w-sm text-center">
        <h3 className="text-base font-semibold" style={{ color: "var(--text-primary)" }}>Importing your products…</h3>
        <p className="mt-1.5 text-sm" style={{ color: "var(--text-muted)" }}>
          {done} of {total} done{skipped > 0 ? ` · ${skipped} skipped` : ""}{failed > 0 ? ` · ${failed} failed` : ""}
        </p>
        <div className="mt-5 h-2.5 w-full overflow-hidden rounded-full" style={{ backgroundColor: "var(--bg-hover)" }}>
          <div className="h-full rounded-full transition-all" style={{ width: `${pct}%`, background: "var(--brand-gradient)" }} />
        </div>
        <p className="mt-3 text-xs" style={{ color: "var(--text-muted)" }}>Re-hosting photos and saving items — you can keep working; we’ll finish in the background.</p>
      </div>
    </div>
  );
}

// ── Done summary ─────────────────────────────────────────────────────────────
function DonePane({ job, context, onClose, onAgain }: { job: ImportJob; context: "products" | "website" | "setup"; onClose: () => void; onAgain: () => void }) {
  return (
    <div className="px-6 py-12 text-center">
      <div className="mx-auto mb-4 grid h-12 w-12 place-items-center rounded-full text-xl" style={{ backgroundColor: "rgba(35,180,134,0.15)" }}>✓</div>
      <h3 className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>
        Imported {job.imported} product{job.imported === 1 ? "" : "s"}
      </h3>
      {job.failed > 0 && (
        <p className="mt-1 text-sm" style={{ color: "var(--text-secondary)" }}>{job.failed} couldn’t be saved and were skipped.</p>
      )}
      {(job.skipped ?? 0) > 0 && (
        <p className="mt-1 text-sm" style={{ color: "var(--text-secondary)" }}>
          {job.skipped === 1 ? "1 was already in your other mode and was skipped." : `${job.skipped} were already in your other mode and were skipped.`}
        </p>
      )}
      <p className="mx-auto mt-2 max-w-md text-sm leading-relaxed" style={{ color: "var(--text-muted)" }}>
        {context === "setup"
          ? "They’re in your catalogue now — your bot and website will use these automatically. Manage them any time on the Products page."
          : "They’re in your catalogue now — powering WhatsApp, your website and Instagram. Re-importing later updates existing items and adds new ones; it never deletes anything."}
      </p>
      <div className="mt-6 flex justify-center gap-3">
        <button onClick={onAgain} className="rounded-xl px-4 py-2.5 text-sm font-medium" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>
          Import another
        </button>
        {context === "website" ? (
          <button onClick={onClose} className="rounded-xl px-5 py-2.5 text-sm font-semibold text-white" style={{ backgroundColor: "var(--brand)" }}>
            Continue building
          </button>
        ) : (
          <Link href="/products" onClick={onClose} className="rounded-xl px-5 py-2.5 text-sm font-semibold text-white" style={{ backgroundColor: "var(--brand)" }}>
            View products
          </Link>
        )}
      </div>
    </div>
  );
}
