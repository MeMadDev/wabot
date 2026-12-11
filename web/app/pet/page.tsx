"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import Link from "next/link";
import { useVertical } from "@/components/VerticalProvider";
import EarlyAccess from "@/components/pets/EarlyAccess";
import WhatsAppCard from "@/components/pets/WhatsAppCard";
import { PetPageSkeleton } from "@/components/pets/PetToolPage";
import PetSetupBanners, { usePetTrialLine } from "@/components/pets/PetSetupBanners";
import BillSheet from "@/components/pets/BillSheet";
import { PetCard, ReasonAction, ReceiptChip, ToneChip } from "@/components/pets/ui";
import { IconBell } from "@/components/pets/PetIcons";
import { IconPlus } from "@/components/nav/NavIcons";
import Alert from "@/components/Alert";
import { api } from "@/lib/api";
import { getPetToday, type Bill, type PetToday as TodayData } from "@/lib/petApi";
import { billReceiptMissed, billsCount, freeBillsLine, reasonCopyShort } from "@/lib/pets/receipt";
import { billHeaderPayment } from "@/lib/pets/payment";
import { dayIST, displayPhone, itemsLabel, moneyOrFree, NO_AMOUNT, timeIST } from "@/lib/pets/format";
import { PET_BILL, PET_PAGE_WIDTH, PET_REMINDERS, PILOT_MAILTO } from "@/lib/pets";
import { TRIAL_COPY } from "@/lib/pets/trial";
import PageHeader from "@/components/PageHeader";

// Today — pet mode's home (PET_MODE_PLAN App. B §3). GET /api/pet/today, refreshed on
// focus and every 60 s while the tab is visible. Money is the server's rupee strings.

const REFRESH_MS = 60_000;

/** Counts in Indian grouping (1,234). */
const n = (x: number) => x.toLocaleString("en-IN");

type Load = { kind: "loading" } | { kind: "error" } | { kind: "ready"; data: TodayData };

export default function PetTodayPage() {
  const { loading, granted } = useVertical();

  return (
    <div className={`mx-auto ${PET_PAGE_WIDTH} space-y-6 p-4 pb-24 animate-fade-up sm:p-6 sm:pb-24 lg:p-8 lg:pb-8`}>
      {loading && !granted ? (
        <PetPageSkeleton />
      ) : !granted ? (
        <div className="grid grid-cols-1 gap-6 lg:grid-cols-12">
          <div className="lg:col-span-8">
            <EarlyAccess />
          </div>
          <div className="lg:col-span-4">
            <WhatsAppCard />
          </div>
        </div>
      ) : (
        <GrantedToday />
      )}
    </div>
  );
}

function GrantedToday() {
  const [state, setState] = useState<Load>({ kind: "loading" });
  const [shopName, setShopName] = useState<string | null>(null);
  const [open, setOpen] = useState<Bill | null>(null);
  const inFlight = useRef(false);
  const trial = usePetTrialLine();
  // Whether a setup banner holds Today's one banner slot (then a trial warning moves up here).
  const [setupBanner, setSetupBanner] = useState(false);

  const load = useCallback((quiet: boolean) => {
    if (inFlight.current) return;
    inFlight.current = true;
    if (!quiet) setState({ kind: "loading" });
    getPetToday()
      .then((data) => setState({ kind: "ready", data }))
      // A background refresh that fails keeps the numbers already on screen.
      .catch(() => setState((s) => (quiet && s.kind === "ready" ? s : { kind: "error" })))
      .finally(() => {
        inFlight.current = false;
      });
  }, []);

  useEffect(() => {
    load(false);
    api.getWorkspace().then((w) => setShopName(w.name?.trim() ?? "")).catch(() => setShopName(null));
    const onFocus = () => load(true);
    const tick = window.setInterval(() => {
      if (document.visibilityState === "visible") load(true);
    }, REFRESH_MS);
    const onVis = () => {
      if (document.visibilityState === "visible") load(true);
    };
    window.addEventListener("focus", onFocus);
    document.addEventListener("visibilitychange", onVis);
    return () => {
      window.clearInterval(tick);
      window.removeEventListener("focus", onFocus);
      document.removeEventListener("visibilitychange", onVis);
    };
  }, [load]);

  const data = state.kind === "ready" ? state.data : null;
  // Same rule as everywhere on the client: the workspace name is blank.
  const shopNameMissing = shopName === "";
  // The trial line joins the header sub line, except a warning with the banner slot free.
  const trialLine = !trial ? null : !trial.warn ? (
    <span className="block">{trial.text}</span>
  ) : setupBanner ? (
    <span className="block" style={{ color: "var(--warn)" }}>
      {trial.short}{" "}
      <a href={PILOT_MAILTO} className="font-semibold underline underline-offset-2" style={{ color: "var(--link)" }}>
        {TRIAL_COPY.talk}
      </a>
    </span>
  ) : null;
  const sub = shopName || trialLine ? (
    <>
      {shopName && <span className="block">{shopName}</span>}
      {trialLine}
    </>
  ) : undefined;

  return (
    <>
      <PageHeader
        eyebrow={`Today · ${dayIST()}`}
        title="Today"
        sub={sub}
        actions={
          <Link href={PET_BILL} className="pet-btn-primary hidden h-11 shrink-0 items-center gap-2 rounded-full px-5 text-sm font-semibold lg:inline-flex">
            <IconPlus className="w-4 h-4" />
            New bill
          </Link>
        }
      />

      <PetSetupBanners shopNameMissing={shopNameMissing} today={{ trial, onSetupBanner: setSetupBanner }} />

      {state.kind === "error" ? (
        <Alert variant="error" action={{ label: "Try again", onClick: () => load(false) }}>
          Couldn&apos;t load today&apos;s bills. Check your internet and try again.
        </Alert>
      ) : (
        <StatTiles data={data} />
      )}

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-12">
        <div className="space-y-6 lg:col-span-8">
          {data && data.receipts_failed > 0 && <NotOutCard data={data} onOpen={setOpen} />}
          {state.kind !== "error" && <RecentBills data={data} onOpen={setOpen} />}
        </div>
        <div className="space-y-6 lg:col-span-4">
          <WhatsAppCard />
          <RemindersCard />
        </div>
      </div>

      {open && <BillSheet bill={open} onClose={() => setOpen(null)} />}
    </>
  );
}

function Tile({ label, value, foot }: { label: string; value: string; foot?: React.ReactNode }) {
  // Long values (₹1,23,45,678) step down a size so they never overflow the tile.
  const long = value.length > 9;
  return (
    <PetCard className="min-w-0 p-5">
      <p className="pet-mono truncate" style={{ color: "var(--text-muted)" }}>{label}</p>
      <p
        className={`pet-display pet-tabular mt-2 truncate font-bold leading-none ${long ? "text-xl sm:text-2xl" : "text-[28px] sm:text-[32px]"}`}
        style={{ color: "var(--text-primary)" }}
        title={value}
      >
        {value}
      </p>
      {foot && <div className="mt-2 truncate text-sm" style={{ color: "var(--text-muted)" }}>{foot}</div>}
    </PetCard>
  );
}

function StatTiles({ data }: { data: TodayData | null }) {
  if (!data) {
    return (
      <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 sm:gap-4" aria-busy="true" aria-label="Loading today">
        {[0, 1, 2].map((i) => (
          <div key={i} className={`skeleton-line h-[118px] ${i === 2 ? "col-span-2 sm:col-span-1" : ""}`} style={{ borderRadius: "var(--radius-card, 1rem)" }} />
        ))}
      </div>
    );
  }
  const failed = data.receipts_failed;
  const free = data.receipts_not_needed ?? 0;
  const receiptsFoot =
    failed > 0 ? (
      <ToneChip tone="warn">{n(failed)} didn&apos;t go out</ToneChip>
    ) : data.receipts_on_the_way > 0 ? (
      `${n(data.receipts_on_the_way)} on the way`
    ) : data.bills_count === 0 ? (
      "None yet today"
    ) : data.receipts_sent + data.receipts_on_the_way === 0 && free > 0 ? (
      freeBillsLine(free)
    ) : (
      "All on their way"
    );
  return (
    <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 sm:gap-4">
      <Tile label="Bills" value={n(data.bills_count)} />
      <Tile
        label="Sales"
        value={data.total_paise === 0 ? NO_AMOUNT : data.total}
        foot={data.total_paise !== 0 ? undefined : data.bills_count > 0 ? "Free bills only" : "No sales yet"}
      />
      <div className="col-span-2 min-w-0 sm:col-span-1">
        <Tile label="Receipts sent" value={n(data.receipts_sent)} foot={receiptsFoot} />
      </div>
    </div>
  );
}

/** "Receipts that didn't go out": one group per reason (the whole day, from
 *  receipts_not_out), with the matching bills from the latest 20 underneath. */
function NotOutCard({ data, onOpen }: { data: TodayData; onOpen: (b: Bill) => void }) {
  const missed = data.recent_bills.filter(billReceiptMissed);
  const keyOf = (b: Bill) => b.receipt?.reason || b.receipt?.status || "";
  const groups = Object.entries(data.receipts_not_out).sort((a, b) => b[1] - a[1]);
  return (
    <PetCard className="p-5" aria-labelledby="not-out-h">
      <h2 id="not-out-h" className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>
        {`${n(data.receipts_failed)} ${data.receipts_failed === 1 ? "receipt" : "receipts"} didn't go out`}
      </h2>
      <p className="mt-0.5 text-sm" style={{ color: "var(--text-secondary)" }}>The bills are saved. Here&apos;s why, and what to do.</p>
      <ul className="mt-4 space-y-3 sm:space-y-4">
        {groups.map(([key, count]) => {
          const copy = reasonCopyShort(key);
          const bills = missed.filter((b) => keyOf(b) === key);
          return (
            <li key={key} className="rounded-2xl p-3 sm:p-4" style={{ backgroundColor: "var(--warn-soft)", border: "1px solid var(--warn-border)" }}>
              <p className="text-sm" style={{ color: "var(--text-primary)" }}>
                <span className="pet-tabular font-semibold">{billsCount(count)} ·</span> {copy.copy}
              </p>
              {/* "Connect WhatsApp" lives once, in the setup banner above this card. */}
              <ReasonAction reason={copy.action && "connectWhatsApp" in copy.action ? { copy: copy.copy } : copy} />
              {bills.length > 0 && (
                <div className="mt-2 flex flex-wrap gap-2">
                  {bills.map((b) => (
                    <button
                      key={b.id}
                      type="button"
                      onClick={() => onOpen(b)}
                      className="pet-btn-secondary inline-flex min-h-[44px] max-w-full items-center gap-2 rounded-full px-3 text-sm"
                    >
                      <span className="truncate font-medium">{b.customer_name || displayPhone(b.customer_phone)}</span>
                      <span className="pet-tabular" style={{ color: "var(--text-secondary)" }}>{moneyOrFree(b.total_paise, b.total)}</span>
                    </button>
                  ))}
                </div>
              )}
            </li>
          );
        })}
      </ul>
      {data.bills_count > data.recent_bills.length && (
        <p className="mt-3 text-xs" style={{ color: "var(--text-muted)" }}>Only your latest {data.recent_bills.length} bills are listed here.</p>
      )}
    </PetCard>
  );
}

function RecentBills({ data, onOpen }: { data: TodayData | null; onOpen: (b: Bill) => void }) {
  return (
    <PetCard className="p-5" aria-labelledby="recent-h">
      <h2 id="recent-h" className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>Recent bills</h2>
      {!data ? (
        <div className="mt-4 space-y-3" aria-busy="true">
          {[0, 1, 2, 3].map((i) => (
            <div key={i} className="skeleton-line h-14 w-full" />
          ))}
        </div>
      ) : data.recent_bills.length === 0 ? (
        <div className="mt-3">
          <p className="text-[15px]" style={{ color: "var(--text-secondary)" }}>No bills yet today. Your first bill shows up here.</p>
          <Link href={PET_BILL} className="pet-btn-secondary mt-4 inline-flex h-11 items-center gap-2 rounded-full px-5 text-sm font-semibold">
            <IconPlus className="w-4 h-4" />
            New bill
          </Link>
        </div>
      ) : (
        <ul className="mt-2 divide-y divide-(--border-soft)">
          {data.recent_bills.map((b) => {
            const voided = b.status === "cancelled";
            return (
              <li key={b.id}>
                <button
                  type="button"
                  onClick={() => onOpen(b)}
                  className="-mx-2 flex min-h-16 w-[calc(100%+1rem)] items-center gap-3 rounded-xl px-2 py-2 text-left transition-colors hover:bg-(--bg-hover)"
                >
                  <span className="pet-mono w-16 shrink-0" style={{ color: "var(--text-muted)" }}>{timeIST(b.created_at)}</span>
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-[15px] font-semibold" style={{ color: "var(--text-primary)" }}>
                      {b.customer_name || displayPhone(b.customer_phone)}
                    </span>
                    <span className="block text-sm" style={{ color: "var(--text-secondary)" }}>
                      {itemsLabel(b.items)} · {billHeaderPayment(b)}
                    </span>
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
      )}
    </PetCard>
  );
}

function RemindersCard() {
  return (
    <PetCard className="p-5">
      <div className="flex items-center justify-between gap-2">
        <p className="inline-flex items-center gap-2 pet-mono" style={{ color: "var(--text-muted)" }}>
          <IconBell className="h-4 w-4" />
          Reminders
        </p>
        <ToneChip tone="neutral">Coming soon</ToneChip>
      </div>
      <p className="mt-3 text-[15px]" style={{ color: "var(--text-primary)" }}>
        Refill, grooming and vaccination reminders will show here. They go only to customers who said yes.
      </p>
      <Link href={PET_REMINDERS} className="mt-2 inline-flex min-h-[44px] items-center text-sm font-semibold underline underline-offset-2" style={{ color: "var(--link)" }}>
        See who said yes
      </Link>
    </PetCard>
  );
}
