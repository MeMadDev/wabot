"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import Alert from "@/components/Alert";
import PetToolPage from "@/components/pets/PetToolPage";
import { PetCard, ToneChip } from "@/components/pets/ui";
import { CustomersProvider, useCustomers } from "@/components/pets/customers/CustomersContext";
import { Avatar } from "@/components/pets/customers/CustomerList";
import { IconBell } from "@/components/pets/PetIcons";
import { activityLabel, displayPhone } from "@/lib/pets/format";
import { activePets, BUCKET_COPY, CONSENT_COPY, consentBucket, type ConsentBucket } from "@/lib/pets/consent";
import { PET_BILL, PET_CUSTOMERS } from "@/lib/pets";
import { PET_CUSTOMERS_MAX } from "@/lib/petApi";

// Reminders (PET_MODE_PLAN App. B §6): who said yes, counted from GET /customers (one
// bucket each, so the tiles add up), the "Not asked yet" list to work through, and the
// reminder types that are coming. No dates, no invented numbers.

const TILES: ConsentBucket[] = ["on", "not_asked", "stopped", "wa_out"];
const NOT_ASKED_SHOWN = 20;

const COMING: { title: string; body: string }[] = [
  { title: "Refill reminders", body: "A nudge when food or litter is likely running low." },
  { title: "Grooming", body: "Confirm bookings and remind the day before." },
  { title: "Vaccination & care", body: "A heads-up on dates you note. No medical advice." },
];

export default function PetReminders() {
  return (
    <PetToolPage eyebrow="Counter" title="Reminders" sub={CONSENT_COPY.help}>
      <CustomersProvider>
        <Overview />
      </CustomersProvider>
      <section aria-labelledby="coming-h" className="space-y-3">
        <h2 id="coming-h" className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>What reminders will do</h2>
        <ul className="grid grid-cols-1 gap-3 md:grid-cols-3">
          {COMING.map((c) => (
            <li key={c.title}>
              <PetCard className="h-full p-5">
                <ToneChip tone="neutral">Coming soon</ToneChip>
                <h3 className="mt-3 text-base font-bold" style={{ color: "var(--text-primary)" }}>{c.title}</h3>
                <p className="mt-2 text-sm" style={{ color: "var(--text-secondary)" }}>{c.body}</p>
              </PetCard>
            </li>
          ))}
        </ul>
      </section>
    </PetToolPage>
  );
}

function Overview() {
  const { state, reload } = useCustomers();
  const [allNotAsked, setAllNotAsked] = useState(false);
  const customers = useMemo(() => (state.kind === "ready" ? state.customers : []), [state]);
  const counts = useMemo(() => {
    const m: Record<ConsentBucket, number> = { on: 0, not_asked: 0, stopped: 0, wa_out: 0 };
    for (const c of customers) m[consentBucket(c)]++;
    return m;
  }, [customers]);
  const notAsked = useMemo(() => customers.filter((c) => consentBucket(c) === "not_asked"), [customers]);

  if (state.kind === "error") {
    return (
      <Alert variant="error" action={{ label: "Try again", onClick: reload }}>
        Couldn&apos;t load customers. Try again.
      </Alert>
    );
  }

  const loading = state.kind === "loading";
  const shown = allNotAsked ? notAsked : notAsked.slice(0, NOT_ASKED_SHOWN);

  return (
    <>
      <section aria-labelledby="consent-h" className="space-y-3">
        <h2 id="consent-h" className="sr-only">Who said yes</h2>
        <ul className="grid grid-cols-2 gap-3 sm:gap-4 md:grid-cols-4" aria-busy={loading}>
          {TILES.map((b) => (
            <li key={b}>
              {loading ? (
                <div className="skeleton-line h-[104px]" style={{ borderRadius: "var(--radius-card, 1rem)" }} />
              ) : (
                <PetCard className="h-full p-4 sm:p-5">
                  <p className="pet-mono" style={{ color: "var(--text-muted)" }}>{BUCKET_COPY[b].tile}</p>
                  <p className="pet-display pet-tabular mt-2 text-[28px] font-bold leading-none sm:text-[32px]" style={{ color: "var(--text-primary)" }}>
                    {counts[b].toLocaleString("en-IN")}
                  </p>
                </PetCard>
              )}
            </li>
          ))}
        </ul>
        {customers.length >= PET_CUSTOMERS_MAX && (
          <p className="text-xs" style={{ color: "var(--text-muted)" }}>Counts cover your {PET_CUSTOMERS_MAX} most recent customers.</p>
        )}
      </section>

      {!loading && customers.length === 0 ? (
        <PetCard className="p-6">
          <p className="text-[15px]" style={{ color: "var(--text-primary)" }}>
            No customers yet. Your first bill adds them, and you can ask them about reminders at the counter.
          </p>
          <Link href={PET_BILL} className="pet-btn-primary mt-4 inline-flex h-11 items-center rounded-full px-5 text-sm font-semibold">
            New bill
          </Link>
        </PetCard>
      ) : (
        !loading && (
          <PetCard className="p-5" aria-labelledby="not-asked-h">
            <div className="flex items-center gap-2">
              <IconBell className="h-4 w-4" />
              <h2 id="not-asked-h" className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>Not asked yet</h2>
            </div>
            {notAsked.length === 0 ? (
              <p className="mt-2 text-[15px]" style={{ color: "var(--text-secondary)" }}>You&apos;ve asked everyone. New customers show up here.</p>
            ) : (
              <>
                <p className="mt-1 text-sm" style={{ color: "var(--text-secondary)" }}>
                  Open a customer to ask on WhatsApp, or note a yes they gave you at the counter.
                </p>
                <ul className="mt-2 divide-y divide-(--border-soft)">
                  {shown.map((c) => (
                    <li key={c.id}>
                      <Link
                        href={`${PET_CUSTOMERS}/${encodeURIComponent(c.id)}`}
                        className="-mx-2 flex min-h-16 items-center gap-3 rounded-xl px-2 py-2 transition-colors hover:bg-(--bg-hover)"
                      >
                        <Avatar name={c.name} />
                        <span className="min-w-0 flex-1">
                          <span className="block truncate text-[15px] font-semibold" style={{ color: "var(--text-primary)" }}>{c.name || displayPhone(c.phone)}</span>
                          <span className="block truncate text-sm" style={{ color: "var(--text-secondary)" }}>
                            {[c.name ? displayPhone(c.phone) : "", activePets(c.pets).map((p) => p.name).join(", ")].filter(Boolean).join(" · ")}
                          </span>
                        </span>
                        {activityLabel(c.last_activity_at) && (
                          <span className="pet-mono shrink-0" style={{ color: "var(--text-muted)" }}>{activityLabel(c.last_activity_at)}</span>
                        )}
                      </Link>
                    </li>
                  ))}
                </ul>
                {notAsked.length > NOT_ASKED_SHOWN && (
                  <button
                    type="button"
                    onClick={() => setAllNotAsked((v) => !v)}
                    className="mt-2 inline-flex min-h-[44px] items-center text-sm font-semibold underline underline-offset-2"
                    style={{ color: "var(--brand)" }}
                  >
                    {allNotAsked ? "Show fewer" : `Show all ${notAsked.length}`}
                  </button>
                )}
              </>
            )}
          </PetCard>
        )
      )}
    </>
  );
}
