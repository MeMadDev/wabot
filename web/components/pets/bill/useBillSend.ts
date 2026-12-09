"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import type { ApiError } from "@/lib/api";
import { createBill, getBill, undoBill, type Bill } from "@/lib/petApi";
import {
  BILL_LIMITS,
  loadPending,
  loadSessionBills,
  newKey,
  savePending,
  saveSessionBills,
  type DraftSnapshot,
  type PendingBill,
} from "@/lib/pets/bill";
import { billSettled, TOAST_COPY } from "@/lib/pets/receipt";
import { msToUndoUntil, undoWindowMs, type UndoResult } from "./BillToast";

// Sending a counter bill (App. B §4.7), kept apart from the screen:
// - one idempotency key per bill, reused on every retry of that bill;
// - a synchronous ref guard (double-taps, Ctrl+Enter) — React state alone races;
// - an unknown outcome (network, timeout, 5xx) keeps the form locked with the same key,
//   and survives a reload (sessionStorage) until "Try again" or an explicit "Edit anyway";
// - a definite 4xx wrote nothing, so the form unlocks and the next try gets a new key;
// - the toast (Undo, then receipt state) and the session's "Just now" bills;
// - receipt polling for every unsettled session bill — here, not in the toast, so the
//   strip keeps updating after the toast steps aside. GET /bills/{id} from undo_until
//   + 2 s (the receipt is due then), then every 5 s, for up to 60 s.

const SEND_TIMEOUT_MS = 30_000;
const POLL_AFTER_UNDO_MS = 2_000;
const POLL_MS = 5_000;
const POLL_FOR_MS = 60_000;

type PollPlan = { next: number; until: number };

export type SendPhase = "edit" | "sending" | "unknown";

export type BillToastState = {
  bill: Bill;
  replayed: boolean;
  snapshot: DraftSnapshot;
  consentNote: string | null;
  /** When the visible Undo ends (device clock). After it, the next bill clears the toast. */
  undoEndsAt: number;
};

export type BillSendHooks = {
  /** The bill to send now, built with this key (null = not ready). */
  prepare: (key: string) => PendingBill | null;
  /** Put a draft back into the form (pending restore, Undo). */
  applySnapshot: (s: DraftSnapshot) => void;
  /** Saved: clear the form for the next customer. */
  onSaved: (bill: Bill, snapshot: DraftSnapshot) => void;
  /** 400 pet_not_found: pets need picking again. */
  onPetNotFound: () => void;
  /** 404: the pet tools aren't granted any more. */
  onNotGranted: () => void;
  /** Nothing typed yet for the next bill (Undo may refill the form). */
  isFormEmpty: () => boolean;
};

const PET_NOT_FOUND = "That pet isn't active for this customer any more. Pick again.";
const NOT_GRANTED = "Your pet tools aren't switched on right now. Nothing was saved.";
const REJECTED = "Something in this bill isn't right. Check it and try again.";

export function useBillSend(hooks: BillSendHooks) {
  const hooksRef = useRef(hooks);
  useEffect(() => {
    hooksRef.current = hooks;
  });

  const [phase, setPhase] = useState<SendPhase>("edit");
  const [sendErr, setSendErr] = useState<string | null>(null);
  const [toast, setToast] = useState<BillToastState | null>(null);
  const [sessionBills, setSessionBills] = useState<Bill[]>([]);
  const keyRef = useRef("");
  const sendingRef = useRef(false);
  const pendingRef = useRef<PendingBill | null>(null);
  /** null until mounted; then whether an unsent bill (with its own draft) came back. */
  const [restored, setRestored] = useState<boolean | null>(null);
  const pollRef = useRef(new Map<string, PollPlan>());

  // An unsent bill from before a reload comes back locked, with its key.
  useEffect(() => {
    const kept = loadSessionBills();
    const now = Date.now();
    kept.forEach((b) => !billSettled(b) && pollRef.current.set(b.id, { next: now, until: now + POLL_FOR_MS }));
    setSessionBills(kept);
    const pending = loadPending();
    if (pending) {
      hooksRef.current.applySnapshot(pending.snapshot);
      keyRef.current = pending.body.idempotency_key;
      pendingRef.current = pending;
      setPhase("unknown");
    } else {
      keyRef.current = newKey();
    }
    setRestored(!!pending);
  }, []);

  const saved = (bill: Bill, snapshot: DraftSnapshot) => {
    pendingRef.current = null;
    savePending(null);
    keyRef.current = newKey();
    setPhase("edit");
    setSendErr(null);
    hooksRef.current.onSaved(bill, snapshot);
    const consentNote =
      bill.reminders_consent === "locked_by_customer"
        ? TOAST_COPY.consentLocked
        : bill.reminders_consent === "granted" && snapshot.consent
          ? TOAST_COPY.consentOn
          : null;
    const replayed = !!bill.replayed;
    const first = Date.now() + Math.max(0, msToUndoUntil(bill, replayed)) + POLL_AFTER_UNDO_MS;
    if (!billSettled(bill)) pollRef.current.set(bill.id, { next: first, until: first + POLL_FOR_MS });
    setToast({ bill, replayed, snapshot, consentNote, undoEndsAt: Date.now() + undoWindowMs(bill, replayed) });
    setSessionBills((cur) => {
      const next = [bill, ...cur.filter((b) => b.id !== bill.id)].slice(0, BILL_LIMITS.session);
      saveSessionBills(next);
      return next;
    });
  };

  /** Send the form (retry=false) or re-send the pending bill with its key (retry=true). */
  const send = async (retry: boolean) => {
    if (sendingRef.current) return;
    let pending = pendingRef.current;
    if (!retry) {
      if (phase !== "edit") return;
      if (!keyRef.current) keyRef.current = newKey();
      const p = hooksRef.current.prepare(keyRef.current);
      if (!p) return;
      pending = p;
    }
    if (!pending) return;
    sendingRef.current = true;
    pendingRef.current = pending;
    savePending(pending);
    setPhase("sending");
    setSendErr(null);
    const ctrl = new AbortController();
    const timer = window.setTimeout(() => ctrl.abort(), SEND_TIMEOUT_MS);
    try {
      const bill = await createBill(pending.body, ctrl.signal);
      saved(bill, pending.snapshot);
    } catch (e) {
      const x = e as ApiError;
      const definite = !!x.status && x.status >= 400 && x.status < 500 && x.status !== 408 && x.status !== 429;
      if (!definite) {
        setPhase("unknown"); // the bill may exist: same form, same key
      } else {
        pendingRef.current = null;
        savePending(null);
        keyRef.current = newKey();
        setPhase("edit");
        if (x.code === "pet_not_found") {
          hooksRef.current.onPetNotFound();
          setSendErr(PET_NOT_FOUND);
        } else if (x.status === 404) {
          hooksRef.current.onNotGranted();
          setSendErr(NOT_GRANTED);
        } else {
          setSendErr(x.message || REJECTED);
        }
      }
    } finally {
      window.clearTimeout(timer);
      sendingRef.current = false;
    }
  };

  /** Unknown outcome → edit anyway: a NEW bill (the owner accepted the risk). */
  const editAnyway = () => {
    pendingRef.current = null;
    savePending(null);
    keyRef.current = newKey();
    setPhase("edit");
  };

  const updateBill = useCallback((b: Bill) => {
    setToast((t) => (t && t.bill.id === b.id ? { ...t, bill: b } : t));
    setSessionBills((cur) => {
      if (!cur.some((x) => x.id === b.id)) return cur;
      const next = cur.map((x) => (x.id === b.id ? b : x));
      saveSessionBills(next);
      return next;
    });
  }, []);

  // One timer per unsettled session bill. A plan's `next` is advanced before each request,
  // so re-running this effect (a bill added or settled) never polls a bill early. A bill
  // with no plan (its 60 s ran out) is skipped.
  const unsettled = sessionBills.filter((b) => !billSettled(b)).map((b) => b.id).join(",");
  useEffect(() => {
    if (!unsettled) return;
    let stop = false;
    const timers = new Map<string, number>();
    const schedule = (id: string) => {
      const plan = pollRef.current.get(id);
      if (!plan || stop) return;
      if (plan.next > plan.until) {
        pollRef.current.delete(id);
        return;
      }
      timers.set(id, window.setTimeout(() => {
        plan.next = Date.now() + POLL_MS;
        getBill(id)
          .then(updateBill) // kept even if the effect re-ran meanwhile
          .catch(() => {})
          .finally(() => schedule(id));
      }, Math.max(0, plan.next - Date.now())));
    };
    unsettled.split(",").forEach(schedule);
    return () => {
      stop = true;
      timers.forEach((t) => window.clearTimeout(t));
    };
  }, [unsettled, updateBill]);

  const undo = async (): Promise<UndoResult> => {
    const t = toast;
    if (!t) return "error";
    try {
      const b = await undoBill(t.bill.id);
      updateBill(b);
      // Back into the form to fix and resend (new key) — unless the next bill is under way.
      if (hooksRef.current.isFormEmpty() && phase === "edit") {
        hooksRef.current.applySnapshot(t.snapshot);
        keyRef.current = newKey();
        return "undone_restored";
      }
      return "undone";
    } catch (e) {
      return (e as ApiError).status === 409 ? "too_late" : "error";
    }
  };

  /** The next bill has started: a toast that is past its Undo window AND settled (receipt
   *  final, or the bill undone) steps aside; the record stays in the "Just now" strip. */
  const clearSettledToast = useCallback(() => {
    setToast((t) => (t && Date.now() >= t.undoEndsAt && billSettled(t.bill) ? null : t));
  }, []);

  return {
    phase,
    locked: phase !== "edit",
    sendErr,
    clearErr: () => setSendErr(null),
    send,
    editAnyway,
    toast,
    dismissToast: () => setToast(null),
    clearSettledToast,
    undo,
    updateBill,
    sessionBills,
    restored,
  };
}
