"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import Alert from "@/components/Alert";
import BillSheet from "@/components/pets/BillSheet";
import { api, primaryBot, type ApiError } from "@/lib/api";
import {
  getCustomerScheduled,
  getPetCustomer,
  listPetBills,
  type Bill,
  type Pet,
  type PetCustomer,
  type ScheduledMessage,
} from "@/lib/petApi";
import { dayMonth, displayPhone, itemsLabel, localDigits, moneyOrFree, timeIST } from "@/lib/pets/format";
import { CONSENT_COPY, SCHEDULED_KIND, SCHEDULED_STATUS, stoppedByCustomer } from "@/lib/pets/consent";
import { PET_BILL, PET_CUSTOMERS } from "@/lib/pets";
import { IconPlus } from "@/components/nav/NavIcons";
import { IconChat, IconChevronLeft } from "../PetIcons";
import { PetCard, PetToast, ReceiptChip, ToneChip } from "../ui";
import { Avatar } from "./CustomerList";
import { useCustomers } from "./CustomersContext";
import ConsentCard from "./ConsentCard";
import PetsSection from "./PetsSection";

// One pet parent (App. B §5.2): header with Open chat / New bill for them, pets, the
// reminders consent card, their counter bills (GET /bills?customer_id=) and — once
// reminders exist — their scheduled WhatsApp messages. Refreshes on focus so a consent
// tap on WhatsApp shows up when the owner comes back to the tab.

/** The bills section reaches back as far as the API allows (366 days). */
const BILLS_DAYS = 366;
const BILLS_LIMIT = 50;

type Load = { kind: "loading" } | { kind: "missing" } | { kind: "error" } | { kind: "ready"; c: PetCustomer };

export default function CustomerDetail({ id, showBack }: { id: string; showBack: boolean }) {
  const { upsert } = useCustomers();
  const [load, setLoad] = useState<Load>({ kind: "loading" });
  const [botId, setBotId] = useState<string | null>(null);
  const [toast, setToast] = useState<string | null>(null);
  /** Bumped after a pet-status or consent change so the messages list refetches. */
  const [msgVersion, setMsgVersion] = useState(0);
  const clearToast = useCallback(() => setToast(null), []);

  const fetchCustomer = useCallback(
    (quiet: boolean) => {
      if (!quiet) setLoad({ kind: "loading" });
      getPetCustomer(id)
        .then((c) => {
          setLoad({ kind: "ready", c });
          upsert(c);
        })
        .catch((e: ApiError) => {
          if (quiet) return;
          setLoad(e.status === 404 ? { kind: "missing" } : { kind: "error" });
        });
    },
    [id, upsert],
  );

  useEffect(() => {
    fetchCustomer(false);
    const onFocus = () => fetchCustomer(true);
    window.addEventListener("focus", onFocus);
    return () => window.removeEventListener("focus", onFocus);
  }, [fetchCustomer]);

  useEffect(() => {
    api
      .listBots()
      .then((bots) => setBotId(primaryBot(bots)?.id ?? null))
      .catch(() => setBotId(null));
  }, []);

  const update = (c: PetCustomer) => {
    setLoad({ kind: "ready", c });
    upsert(c);
  };

  const back = showBack && (
    <Link href={PET_CUSTOMERS} className="-ml-2 inline-flex min-h-[44px] items-center gap-1 rounded-full px-2 text-sm font-semibold" style={{ color: "var(--text-secondary)" }}>
      <IconChevronLeft className="h-4 w-4" />
      Customers &amp; pets
    </Link>
  );

  if (load.kind === "loading") {
    return (
      <div className="space-y-4" aria-busy="true" aria-label="Loading customer">
        {back}
        <div className="skeleton-line h-[148px] w-full" style={{ borderRadius: "var(--radius-card, 1rem)" }} />
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
          <div className="skeleton-line h-28 w-full" style={{ borderRadius: "var(--radius-card, 1rem)" }} />
          <div className="skeleton-line h-28 w-full" style={{ borderRadius: "var(--radius-card, 1rem)" }} />
        </div>
      </div>
    );
  }
  if (load.kind === "missing") {
    return (
      <div className="space-y-4">
        {back}
        <PetCard className="p-6">
          <p className="text-[15px] font-semibold" style={{ color: "var(--text-primary)" }}>This customer isn&apos;t in your shop.</p>
          <Link href={PET_CUSTOMERS} className="mt-2 inline-flex min-h-[44px] items-center text-sm font-semibold underline underline-offset-2" style={{ color: "var(--brand)" }}>
            Back to Customers &amp; pets
          </Link>
        </PetCard>
      </div>
    );
  }
  if (load.kind === "error") {
    return (
      <div className="space-y-4">
        {back}
        <Alert variant="error" action={{ label: "Try again", onClick: () => fetchCustomer(false) }}>
          Couldn&apos;t load this customer. Check your internet and try again.
        </Alert>
      </div>
    );
  }

  const c = load.c;
  // The change may have cancelled queued messages: show them as the server has them now.
  const refreshAfterChange = () => {
    fetchCustomer(true);
    setMsgVersion((v) => v + 1);
  };
  const setPet = (p: Pet) => {
    const has = c.pets.some((x) => x.id === p.id);
    update({ ...c, pets: has ? c.pets.map((x) => (x.id === p.id ? p : x)) : [...c.pets, p] });
  };

  return (
    <div className="space-y-4 sm:space-y-6">
      {back}
      <Header c={c} botId={botId} level={showBack ? "h1" : "h2"} />
      <PetsSection customerId={c.id} pets={c.pets} onPet={setPet} onStatusChanged={refreshAfterChange} onToast={setToast} />
      <ConsentCard customer={c} onReminders={(r) => update({ ...c, reminders: r })} onChanged={refreshAfterChange} onToast={setToast} />
      <BillsSection customerId={c.id} />
      <MessagesSection customerId={c.id} pets={c.pets} version={msgVersion} />
      {toast && <PetToast text={toast} onDone={clearToast} />}
    </div>
  );
}

/** h1 on its own page (phones/tablets); h2 inside the 1280 master-detail pane. */
function Header({ c, botId, level: H }: { c: PetCustomer; botId: string | null; level: "h1" | "h2" }) {
  const digits = c.phone.replace(/\D/g, "");
  const remindersOff = c.reminders?.status === "revoked";
  return (
    <PetCard className="p-5">
      <div className="flex items-start gap-4">
        <Avatar name={c.name} size={56} />
        <div className="min-w-0 flex-1">
          <H className="pet-display break-words text-2xl font-bold" style={{ color: "var(--text-primary)" }}>{c.name || displayPhone(c.phone)}</H>
          {c.name && <p className="pet-tabular text-[15px]" style={{ color: "var(--text-secondary)" }}>{displayPhone(c.phone)}</p>}
          {(c.whatsapp_opted_out || remindersOff) && (
            <div className="mt-2 flex flex-wrap gap-1.5">
              {c.whatsapp_opted_out && <ToneChip tone="danger">{CONSENT_COPY.badgeWaOut}</ToneChip>}
              {remindersOff && (
                // The customer's own stop reads as a warning; the owner's own switch-off doesn't.
                stoppedByCustomer(c.reminders) ? (
                  <ToneChip tone="warn">{CONSENT_COPY.badgeRemindersOff}</ToneChip>
                ) : (
                  <ToneChip tone="neutral">{CONSENT_COPY.badgeRemindersOffOwner}</ToneChip>
                )
              )}
            </div>
          )}
        </div>
      </div>
      <div className="mt-4 flex flex-wrap gap-2">
        <Link
          href={`${PET_BILL}?phone=${encodeURIComponent(localDigits(c.phone))}`}
          className="pet-btn-primary inline-flex h-11 items-center gap-2 rounded-full px-5 text-sm font-semibold"
        >
          <IconPlus className="h-4 w-4" />
          New bill for them
        </Link>
        {botId && (
          <Link
            href={`/bots/${encodeURIComponent(botId)}/chats?wa=${encodeURIComponent(digits)}`}
            className="pet-btn-secondary inline-flex h-11 items-center gap-2 rounded-full px-5 text-sm font-semibold"
          >
            <IconChat className="h-4 w-4" />
            Open chat
          </Link>
        )}
      </div>
    </PetCard>
  );
}

type ListLoad<T> = { kind: "loading" } | { kind: "error" } | { kind: "ready"; rows: T[] };

function BillsSection({ customerId }: { customerId: string }) {
  const [state, setState] = useState<ListLoad<Bill>>({ kind: "loading" });
  const [open, setOpen] = useState<Bill | null>(null);

  const load = useCallback(() => {
    setState({ kind: "loading" });
    const since = new Date(Date.now() - BILLS_DAYS * 86_400_000).toISOString();
    listPetBills({ customerId, since, limit: BILLS_LIMIT })
      .then((rows) => setState({ kind: "ready", rows }))
      .catch(() => setState({ kind: "error" }));
  }, [customerId]);

  useEffect(() => {
    load();
  }, [load]);

  return (
    <PetCard className="p-5" aria-labelledby="bills-h">
      <div className="flex items-baseline justify-between gap-3">
        <h2 id="bills-h" className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>Bills</h2>
        <span className="pet-mono" style={{ color: "var(--text-muted)" }}>Last 12 months</span>
      </div>
      {state.kind === "loading" ? (
        <div className="mt-3 space-y-2" aria-busy="true">
          {[0, 1, 2].map((i) => (
            <div key={i} className="skeleton-line h-14 w-full" />
          ))}
        </div>
      ) : state.kind === "error" ? (
        <p className="mt-2 text-sm" style={{ color: "var(--text-secondary)" }}>
          Couldn&apos;t load their bills.{" "}
          <button type="button" onClick={load} className="inline-flex min-h-[44px] items-center font-semibold underline underline-offset-2" style={{ color: "var(--brand)" }}>
            Try again
          </button>
        </p>
      ) : state.rows.length === 0 ? (
        <p className="mt-2 text-[15px]" style={{ color: "var(--text-secondary)" }}>No counter bills in the last 12 months.</p>
      ) : (
        <>
          <ul className="mt-2 divide-y divide-(--border-soft)">
            {state.rows.map((b) => {
              const voided = b.status === "cancelled";
              return (
                <li key={b.id}>
                  <button
                    type="button"
                    onClick={() => setOpen(b)}
                    className="-mx-2 flex min-h-16 w-[calc(100%+1rem)] items-center gap-3 rounded-xl px-2 py-2 text-left transition-colors hover:bg-(--bg-hover)"
                  >
                    <span className="min-w-0 flex-1">
                      <span className="block text-[15px] font-semibold" style={{ color: "var(--text-primary)" }}>
                        {dayMonth(b.created_at)} <span className="font-normal" style={{ color: "var(--text-muted)" }}>· {timeIST(b.created_at)}</span>
                      </span>
                      <span className="block truncate text-sm" style={{ color: "var(--text-secondary)" }}>
                        <span className="pet-mono">#{b.number}</span> · {itemsLabel(b.items)}
                      </span>
                      {b.due_paise > 0 && !voided && (
                        <span className="pet-tabular block text-sm font-semibold" style={{ color: "var(--warn)" }}>
                          Due {b.due}
                        </span>
                      )}
                    </span>
                    <span className="flex shrink-0 flex-col items-end gap-1">
                      <span className={`pet-tabular text-[15px] font-semibold ${voided ? "line-through" : ""}`} style={{ color: voided ? "var(--text-muted)" : "var(--text-primary)" }}>
                        {moneyOrFree(b.total_paise, b.total)}
                      </span>
                      <ReceiptChip receipt={b.receipt} billStatus={b.status} />
                    </span>
                  </button>
                </li>
              );
            })}
          </ul>
          {state.rows.length >= BILLS_LIMIT && (
            <p className="mt-2 text-xs" style={{ color: "var(--text-muted)" }}>Showing their latest {BILLS_LIMIT} bills. Older ones are in Orders.</p>
          )}
        </>
      )}
      {open && (
        <BillSheet
          bill={open}
          onClose={() => setOpen(null)}
          onChange={(nb) => {
            setOpen(nb);
            setState((s) => (s.kind === "ready" ? { kind: "ready", rows: s.rows.map((r) => (r.id === nb.id ? nb : r)) } : s));
          }}
        />
      )}
    </PetCard>
  );
}

/** Scheduled WhatsApp messages other than receipts (reminders, from slice 3). Renders
 *  nothing until there is at least one — and nothing on a failed load. */
function MessagesSection({ customerId, pets, version }: { customerId: string; pets: Pet[]; version: number }) {
  const [rows, setRows] = useState<ScheduledMessage[]>([]);

  useEffect(() => {
    let live = true;
    getCustomerScheduled(customerId)
      .then((ms) => live && setRows(ms.filter((m) => m.category !== "receipt")))
      .catch(() => live && setRows([]));
    return () => {
      live = false;
    };
  }, [customerId, version]);

  if (rows.length === 0) return null;
  const petName = (id?: string) => (id ? pets.find((p) => p.id === id)?.name : undefined);

  return (
    <PetCard className="p-5" aria-labelledby="msgs-h">
      <h2 id="msgs-h" className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>WhatsApp messages</h2>
      <ul className="mt-2 divide-y divide-(--border-soft)">
        {rows.map((m) => {
          const st = SCHEDULED_STATUS[m.status] ?? { label: m.status, tone: "neutral" as const };
          const when = m.sent_at ?? m.due_at;
          const about = petName(m.subject_id);
          return (
            <li key={m.id} className="flex min-h-14 items-center gap-3 py-2">
              <span className="min-w-0 flex-1">
                <span className="block truncate text-[15px] font-semibold" style={{ color: "var(--text-primary)" }}>
                  {SCHEDULED_KIND[m.kind] ?? "WhatsApp message"}
                  {about && <span className="font-normal" style={{ color: "var(--text-secondary)" }}> · {about}</span>}
                </span>
                <span className="block text-sm" style={{ color: "var(--text-muted)" }}>
                  {m.sent_at ? "Sent" : "Due"} {dayMonth(when)} · {timeIST(when)}
                </span>
              </span>
              <ToneChip tone={st.tone}>{st.label}</ToneChip>
            </li>
          );
        })}
      </ul>
    </PetCard>
  );
}
