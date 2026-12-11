"use client";

import { useEffect, useRef, useState } from "react";
import Modal from "@/components/Modal";
import ScanReviewPane, { type ScanFilePreview } from "./ScanReviewPane";
import { api, type ImportJob, type Product } from "@/lib/api";

// ScanModal drives the "scan a price list" flow in one dialog: drop a photo/PDF →
// the backend OCRs it (0 owner edits until preview) → review + fix the extracted
// rows → bulk-add to the catalogue. It is intentionally SEPARATE from ImportModal
// (the store/CSV importer) so this photo path can't regress the working import.
//
// The job lives server-side; this component reflects its status while polling.
// The owner's ORIGINAL files stay client-side (never re-fetched) to power the
// side-by-side panel. All extracted text is untrusted OCR output — rendered with
// default React interpolation only, never raw HTML.

// Upload caps — mirror the backend so the owner gets an instant, local error
// instead of a round-trip rejection. Kept in lockstep with /api/import/scan.
const MAX_FILES = 5;
const MAX_IMAGE_BYTES = 5 * 1024 * 1024;
const MAX_PDF_BYTES = 10 * 1024 * 1024;
const MAX_TOTAL_BYTES = 15 * 1024 * 1024;
const IMAGE_TYPES = ["image/jpeg", "image/png", "image/webp"];
const ACCEPT = "image/jpeg,image/png,image/webp,application/pdf";

const REASSURANCE = [
  "Reading each line and its price…",
  "Grouping items under their headings…",
  "We never guess a price — you'll confirm every one.",
  "Almost there — preparing your review…",
];

function isPdf(f: File): boolean {
  return f.type === "application/pdf" || /\.pdf$/i.test(f.name);
}
function isImage(f: File): boolean {
  return IMAGE_TYPES.includes(f.type) || /\.(jpe?g|png|webp)$/i.test(f.name);
}
function humanMB(bytes: number): string {
  return `${(bytes / (1024 * 1024)).toFixed(0)}MB`;
}

export default function ScanModal({ onClose, onAdded }: { onClose: () => void; onAdded: () => void }) {
  const [files, setFiles] = useState<File[]>([]);
  const [job, setJob] = useState<ImportJob | null>(null);
  const [starting, setStarting] = useState(false); // uploading + extracting
  const [adding, setAdding] = useState(false);
  const [addedCount, setAddedCount] = useState<number | null>(null);
  const [error, setError] = useState<string | null>(null); // inline (upload banner / review footer)
  const [uploadFailed, setUploadFailed] = useState(false); // route to the error pane
  const [categories, setCategories] = useState<string[]>([]);
  const [dragOver, setDragOver] = useState(false);
  const [reassure, setReassure] = useState(0);
  const fileInput = useRef<HTMLInputElement>(null);

  // Existing categories so scanned items can land in the owner's buckets.
  useEffect(() => {
    api.listCategories().then((cs) => setCategories(cs.map((c) => c.name))).catch(() => {});
  }, []);

  // Object-URL previews for the chosen files (upload chips + side-by-side). Built
  // in an effect (not a memo) and revoked in its cleanup so React StrictMode's dev
  // double-render can't leak a URL set that never gets revoked.
  const [previews, setPreviews] = useState<ScanFilePreview[]>([]);
  useEffect(() => {
    const next: ScanFilePreview[] = files.map((f, i) => ({ id: `${f.name}-${f.size}-${i}`, url: URL.createObjectURL(f), name: f.name, isPdf: isPdf(f) }));
    setPreviews(next);
    return () => next.forEach((p) => URL.revokeObjectURL(p.url));
  }, [files]);

  // Poll while the scan job is being read (OCR). Stops the instant it leaves the
  // active set (preview_ready / failed).
  useEffect(() => {
    if (!job) return;
    const active = job.status === "pending" || job.status === "fetching";
    if (!active) return;
    let cancelled = false;
    const id = job.id;
    const tick = async () => {
      try { const next = await api.getImport(id); if (!cancelled) setJob(next); }
      catch { /* transient — the next tick retries */ }
    };
    const iv = setInterval(tick, 1500);
    return () => { cancelled = true; clearInterval(iv); };
  }, [job?.id, job?.status]); // eslint-disable-line react-hooks/exhaustive-deps

  const candidates = job?.status === "preview_ready" ? (job.candidates ?? []) : [];

  const phase: "upload" | "extracting" | "review" | "zero" | "done" | "error" =
    addedCount != null ? "done"
      : uploadFailed ? "error"
      : job?.status === "failed" ? "error"
      : starting ? "extracting"
      : !job ? "upload"
      : job.status === "preview_ready" ? (candidates.length === 0 ? "zero" : "review")
      : "extracting";

  // Rotate the reassurance line while extracting.
  useEffect(() => {
    if (phase !== "extracting") { setReassure(0); return; }
    const iv = setInterval(() => setReassure((n) => (n + 1) % REASSURANCE.length), 3000);
    return () => clearInterval(iv);
  }, [phase]);

  // ── File selection + client-side validation ────────────────────────────────
  const addFiles = (incoming: FileList | File[]) => {
    setError(null);
    let next = [...files];
    let total = next.reduce((s, f) => s + f.size, 0);
    let rejected: string | null = null;
    for (const f of Array.from(incoming)) {
      if (next.length >= MAX_FILES) { rejected = `You can scan up to ${MAX_FILES} files at once.`; break; }
      const dup = next.some((e) => e.name === f.name && e.size === f.size);
      if (dup) continue;
      if (!isImage(f) && !isPdf(f)) { rejected = `“${f.name}” isn’t a photo or PDF.`; continue; }
      const cap = isPdf(f) ? MAX_PDF_BYTES : MAX_IMAGE_BYTES;
      if (f.size > cap) { rejected = `“${f.name}” is larger than ${humanMB(cap)}.`; continue; }
      if (total + f.size > MAX_TOTAL_BYTES) { rejected = `That’s over the ${humanMB(MAX_TOTAL_BYTES)} total limit.`; continue; }
      next.push(f);
      total += f.size;
    }
    setFiles(next);
    if (rejected) setError(rejected);
  };
  const removeFile = (i: number) => { setError(null); setFiles((fs) => fs.filter((_, idx) => idx !== i)); };

  // ── Extract ────────────────────────────────────────────────────────────────
  const extract = async () => {
    if (files.length === 0 || starting) return;
    setError(null); setUploadFailed(false); setAddedCount(null);
    setStarting(true);
    try {
      const j = await api.startImportScan(files);
      setJob(j);
    } catch (e) {
      setError((e as Error).message);
      setUploadFailed(true);
    } finally {
      setStarting(false);
    }
  };

  const cancelExtract = () => { setJob(null); setStarting(false); }; // keep files; stop watching

  // ── Add (commit reviewed rows) ─────────────────────────────────────────────
  const addProducts = async (products: Product[]) => {
    if (adding) return;
    setAdding(true); setError(null);
    try {
      const res = await api.addScannedProducts(products);
      onAdded(); // refresh the underlying catalogue while the done pane shows
      setAddedCount(res.count ?? products.length);
    } catch (e) {
      setError((e as Error).message); // shown in the review footer; edits preserved
    } finally {
      setAdding(false);
    }
  };

  const reset = () => {
    setFiles([]); setJob(null); setStarting(false); setAdding(false);
    setAddedCount(null); setError(null); setUploadFailed(false);
  };
  const backToUpload = () => {
    const msg = uploadFailed ? error : job?.error ?? null;
    setUploadFailed(false); setJob(null); setStarting(false);
    setError(msg); // keep the reason visible above the file chips
  };

  const guardedClose = () => {
    if (adding) { if (!window.confirm("We’re still adding your products. Close anyway?")) return; }
    else if (phase === "review") { if (!window.confirm("Discard these scanned items? Your edits won’t be saved.")) return; }
    else if (phase === "extracting") { if (!window.confirm("Stop reading your price list?")) return; }
    onClose();
  };

  const fatalMsg = uploadFailed ? (error ?? "We couldn’t read that file.") : (job?.error ?? "Something went wrong.");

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
          <p className="text-[11px] font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Scan a price list</p>
          <h2 className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>Turn a photo into products</h2>
        </div>
        <button onClick={guardedClose} aria-label="Close" className="grid h-11 w-11 shrink-0 place-items-center rounded-full text-xl leading-none transition-colors hover:bg-(--bg-hover)" style={{ color: "var(--text-secondary)" }}>✕</button>
      </div>

      {phase === "upload" && (
        <UploadPane
          previews={previews}
          error={error}
          dragOver={dragOver}
          setDragOver={setDragOver}
          onPick={() => fileInput.current?.click()}
          onFiles={addFiles}
          onRemove={removeFile}
          onExtract={extract}
          canExtract={files.length > 0}
          fileInput={fileInput}
        />
      )}

      {phase === "extracting" && (
        <div className="grid place-items-center px-6 py-16 text-center">
          <div className="mb-5 h-10 w-10 animate-spin rounded-full" style={{ border: "3px solid var(--border)", borderTopColor: "var(--brand)" }} />
          <h3 className="text-base font-semibold" style={{ color: "var(--text-primary)" }}>Reading your price list…</h3>
          <p className="mt-1 text-sm" style={{ color: "var(--text-muted)" }}>This usually takes 10–30 seconds.</p>
          <p className="mx-auto mt-3 min-h-[1.25rem] max-w-sm text-sm" style={{ color: "var(--text-secondary)" }} aria-live="polite">
            {REASSURANCE[reassure]}
          </p>
          <button onClick={cancelExtract} className="mt-6 rounded-xl px-4 py-2 text-sm font-medium" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>
            Cancel
          </button>
        </div>
      )}

      {phase === "review" && (
        <ScanReviewPane
          key={job!.id}
          candidates={candidates}
          previews={previews}
          categories={categories}
          warnings={job!.warnings ?? []}
          adding={adding}
          error={error}
          onClearError={() => setError(null)}
          onCancel={guardedClose}
          onAdd={addProducts}
        />
      )}

      {phase === "zero" && (
        <div className="px-6 py-14 text-center">
          <div className="mx-auto mb-4 grid h-12 w-12 place-items-center rounded-full text-xl" style={{ backgroundColor: "var(--warn-soft)" }}>🔍</div>
          <h3 className="text-base font-semibold" style={{ color: "var(--text-primary)" }} role="status" aria-live="polite">We couldn’t find any products</h3>
          <p className="mx-auto mt-1.5 max-w-md text-sm" style={{ color: "var(--text-secondary)" }}>
            Try a clearer, well-lit photo where the item names and prices are easy to read.
          </p>
          <div className="mt-6 flex justify-center gap-3">
            <button onClick={reset} className="rounded-xl px-4 py-2.5 text-sm font-semibold text-white" style={{ backgroundColor: "var(--brand)" }}>Try another photo</button>
            <button onClick={onClose} className="rounded-xl px-4 py-2.5 text-sm font-medium" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>Add manually</button>
          </div>
        </div>
      )}

      {phase === "done" && (
        <div className="px-6 py-12 text-center">
          <div className="mx-auto mb-4 grid h-12 w-12 place-items-center rounded-full text-xl" style={{ backgroundColor: "var(--success-soft)", color: "var(--success)" }}>✓</div>
          <h3 className="text-lg font-bold" style={{ color: "var(--text-primary)" }} role="status" aria-live="polite">
            Added {addedCount} product{addedCount === 1 ? "" : "s"}
          </h3>
          <p className="mx-auto mt-2 max-w-md text-sm leading-relaxed" style={{ color: "var(--text-muted)" }}>
            They’re in your catalogue now — powering WhatsApp, your website and Instagram. You can fine-tune any of them on the Products page.
          </p>
          <div className="mt-6 flex justify-center gap-3">
            <button onClick={reset} className="rounded-xl px-4 py-2.5 text-sm font-medium" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>
              Scan another
            </button>
            <button onClick={onClose} className="rounded-xl px-5 py-2.5 text-sm font-semibold text-white" style={{ backgroundColor: "var(--brand)" }}>
              Done
            </button>
          </div>
        </div>
      )}

      {phase === "error" && (
        <div className="px-6 py-12 text-center">
          <div className="mx-auto mb-4 grid h-12 w-12 place-items-center rounded-full text-xl" style={{ backgroundColor: "var(--danger-soft)", color: "var(--danger)" }}>⚠️</div>
          <h3 className="text-base font-semibold" style={{ color: "var(--text-primary)" }} role="status" aria-live="polite">We couldn’t read that</h3>
          <p className="mx-auto mt-1.5 max-w-md text-sm" style={{ color: "var(--text-secondary)" }}>{fatalMsg}</p>
          <div className="mt-6 flex justify-center gap-3">
            <button onClick={onClose} className="rounded-xl px-4 py-2 text-sm font-medium" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>Close</button>
            <button onClick={backToUpload} className="rounded-xl px-4 py-2 text-sm font-semibold text-white" style={{ backgroundColor: "var(--brand)" }}>Try again</button>
          </div>
        </div>
      )}
    </Modal>
  );
}

// ── Upload pane (dropzone + chosen-file chips) ───────────────────────────────
function UploadPane({
  previews, error, dragOver, setDragOver, onPick, onFiles, onRemove, onExtract, canExtract, fileInput,
}: {
  previews: ScanFilePreview[];
  error: string | null;
  dragOver: boolean;
  setDragOver: (v: boolean) => void;
  onPick: () => void;
  onFiles: (f: FileList | File[]) => void;
  onRemove: (i: number) => void;
  onExtract: () => void;
  canExtract: boolean;
  fileInput: React.RefObject<HTMLInputElement | null>;
}) {
  return (
    <div className="min-h-0 flex-1 space-y-4 overflow-y-auto px-5 py-5 sm:px-6">
      <p className="text-sm leading-relaxed" style={{ color: "var(--text-secondary)" }}>
        Have a printed menu, price list or catalogue? Snap a photo (or upload a PDF) and we’ll pull out the items and prices.
        You review and confirm every one before anything is saved.
      </p>

      {error && (
        <div className="rounded-xl px-4 py-3 text-sm" style={{ backgroundColor: "var(--danger-soft)", border: "1px solid var(--danger-border)", color: "var(--danger)" }}>
          {error}
        </div>
      )}

      {/* Dropzone */}
      <div
        onDragOver={(e) => { e.preventDefault(); setDragOver(true); }}
        onDragLeave={() => setDragOver(false)}
        onDrop={(e) => { e.preventDefault(); setDragOver(false); if (e.dataTransfer.files.length) onFiles(e.dataTransfer.files); }}
        onClick={onPick}
        role="button"
        tabIndex={0}
        onKeyDown={(e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); onPick(); } }}
        className="cursor-pointer rounded-2xl px-6 py-10 text-center transition-colors"
        style={{
          backgroundColor: dragOver ? "var(--brand-soft)" : "var(--bg-app)",
          border: `2px dashed ${dragOver ? "var(--brand)" : "var(--border)"}`,
        }}
      >
        <div className="mx-auto mb-3 grid h-12 w-12 place-items-center rounded-full text-xl" style={{ backgroundColor: "var(--bg-hover)" }}>📷</div>
        <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Drop a photo or PDF here, or browse</p>
        <p className="mt-1 text-xs" style={{ color: "var(--text-muted)" }}>Up to {MAX_FILES} files · JPG, PNG or WEBP up to 5MB · PDF up to 10MB</p>
        <input
          ref={fileInput}
          type="file"
          accept={ACCEPT}
          multiple
          className="hidden"
          onChange={(e) => { if (e.target.files?.length) onFiles(e.target.files); e.target.value = ""; }}
        />
      </div>

      {/* Chosen-file chips */}
      {previews.length > 0 && (
        <div className="space-y-2">
          {previews.map((p, i) => (
            <div key={p.id} className="flex items-center gap-3 rounded-xl px-3 py-2" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
              {p.isPdf ? (
                <div className="grid h-11 w-11 shrink-0 place-items-center rounded-lg text-lg" style={{ backgroundColor: "var(--bg-hover)" }} aria-hidden>📄</div>
              ) : (
                // eslint-disable-next-line @next/next/no-img-element
                <img src={p.url} alt="" className="h-11 w-11 shrink-0 rounded-lg object-cover" style={{ backgroundColor: "var(--bg-hover)" }} />
              )}
              <span className="min-w-0 flex-1 truncate text-sm" style={{ color: "var(--text-primary)" }}>{p.name}</span>
              <button type="button" onClick={() => onRemove(i)} aria-label={`Remove ${p.name}`} className="grid h-9 w-9 shrink-0 place-items-center text-sm" style={{ color: "var(--danger)" }}>✕</button>
            </div>
          ))}
        </div>
      )}

      <div className="flex items-center justify-between gap-3 pt-1">
        <p className="text-xs" style={{ color: "var(--text-muted)" }}>We never guess a price — you confirm every one.</p>
        <button
          onClick={onExtract}
          disabled={!canExtract}
          className="shrink-0 rounded-xl px-5 py-2.5 text-sm font-semibold text-white transition-all disabled:opacity-40"
          style={{ backgroundColor: "var(--brand)" }}
        >
          Extract products
        </button>
      </div>
    </div>
  );
}
