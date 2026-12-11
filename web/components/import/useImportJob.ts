"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { api, hasImportWarning, type ImportJob } from "@/lib/api";

// useImportJob drives the "bring your store across" job in the client-orchestrated
// onboarding concurrency model (WEBSITE_V4 S7 §1.2). It is the SAME job the
// ImportModal polls — this hook just adds the onboarding-specific policy so the
// wizard's Lane B and the editor's reveal pill share ONE implementation:
//
//   • poll getImport every 1.5s while the job is working,
//   • auto-confirm the happy path (the owner already attested ownership on the
//     wizard's primary card, and re-import is non-destructive),
//   • the ONLY interrupt is a currency mismatch → the caller shows a keep/skip card.
//
// Passing jobId=null makes the hook inert (the "start from scratch" lane).

const CURRENCY = "currency";

export interface ImportLane {
  job: ImportJob | null;
  loading: boolean; // a jobId is set but the first status hasn't arrived yet
  active: boolean; // pending | fetching | importing
  done: boolean;
  failed: boolean;
  needsCurrency: boolean; // preview_ready + a currency warning, awaiting a decision
  skipped: boolean; // the owner chose to skip products at the currency gate
  imported: number;
  failedCount: number;
  skippedCount: number; // rows left alone because they belong to the other mode
  total: number;
  confirmKeep: () => void; // currency gate: import the numbers as-is (₹)
  skipProducts: () => void; // currency gate: skip products, keep the draft (add them later on the Products page)
}

export function useImportJob(jobId: string | null): ImportLane {
  const [job, setJob] = useState<ImportJob | null>(null);
  const [skipped, setSkipped] = useState(false);
  const confirmFired = useRef(false);
  const seenId = useRef<string | null>(null);

  // A new job id (e.g. a CSV retry after a failed URL import) resets everything.
  useEffect(() => {
    if (jobId !== seenId.current) {
      seenId.current = jobId;
      confirmFired.current = false;
      setSkipped(false);
      setJob(null);
    }
  }, [jobId]);

  // First status read (the editor arrives with only an id in the query string).
  useEffect(() => {
    if (!jobId) return;
    let cancelled = false;
    api.getImport(jobId).then((j) => { if (!cancelled) setJob(j); }).catch(() => {});
    return () => { cancelled = true; };
  }, [jobId]);

  // Poll while the job is working; stop the instant it settles.
  useEffect(() => {
    if (!jobId || !job) return;
    const active = job.status === "pending" || job.status === "fetching" || job.status === "importing";
    if (!active) return;
    let cancelled = false;
    const iv = setInterval(async () => {
      try {
        const next = await api.getImport(jobId);
        if (!cancelled) setJob(next);
      } catch {
        /* transient — the next tick retries */
      }
    }, 1500);
    return () => { cancelled = true; clearInterval(iv); };
  }, [jobId, job?.id, job?.status]); // eslint-disable-line react-hooks/exhaustive-deps

  // Auto-confirm the happy path. Currency mismatches wait for confirmKeep/skip.
  useEffect(() => {
    if (skipped || confirmFired.current) return;
    if (!job || job.status !== "preview_ready") return;
    if (hasImportWarning(job, CURRENCY)) return; // → the decision card
    confirmFired.current = true;
    api.confirmImport(job.id, {}).then(setJob).catch(() => { confirmFired.current = false; });
  }, [job, skipped]);

  const confirmKeep = useCallback(() => {
    if (!job || confirmFired.current) return;
    confirmFired.current = true;
    api.confirmImport(job.id, { currency_decision: "keep" }).then(setJob).catch(() => { confirmFired.current = false; });
  }, [job]);

  const skipProducts = useCallback(() => setSkipped(true), []);

  const status = job?.status;
  const needsCurrency = !skipped && status === "preview_ready" && hasImportWarning(job, CURRENCY);
  const active = status === "pending" || status === "fetching" || status === "importing" ||
    (status === "preview_ready" && !needsCurrency && !skipped); // auto-confirm is in flight

  return {
    job,
    loading: !!jobId && !job,
    active: !!active,
    done: status === "done",
    failed: status === "failed",
    needsCurrency: !!needsCurrency,
    skipped,
    imported: job?.imported ?? 0,
    failedCount: job?.failed ?? 0,
    skippedCount: job?.skipped ?? 0,
    total: job?.total ?? 0,
    confirmKeep,
    skipProducts,
  };
}
