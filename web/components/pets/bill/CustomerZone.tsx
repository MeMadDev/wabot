"use client";

import { forwardRef } from "react";
import type { Pet, PetCustomer } from "@/lib/petApi";
import { dayMonth, groupPhone, isIndianMobile } from "@/lib/pets/format";
import { BILL_LIMITS } from "@/lib/pets/bill";
import { IconLockSmall } from "../PetIcons";
import { SpeciesIcon } from "../ui";

// Customer zone of the counter bill (App. B §4.4 + §4.8): phone with lookup, name for a
// new customer, the "For:" pet chips with "+ Pet", the opt-out warning, the reminders
// line, and the reminders consent row (never pre-ticked; locked when they stopped it).

export type Lookup =
  | { kind: "idle" }
  | { kind: "loading" }
  /** `fresh` = created a moment ago at this counter (by "+ Pet"): still reads "New customer". */
  | { kind: "found"; customer: PetCustomer; fresh?: boolean }
  | { kind: "new" }
  | { kind: "invalid" }
  | { kind: "error" };

export type ConsentRow = "available" | "locked" | "hidden";

/** Which consent row the lookup allows (§4.8). */
export function consentRow(c: PetCustomer | null): ConsentRow {
  if (!c) return "available";
  if (c.whatsapp_opted_out) return "hidden";
  if (c.reminders?.status === "granted") return "hidden";
  if (c.reminders?.status === "revoked" && (c.reminders.source === "customer_tap" || c.reminders.source === "stop_keyword")) return "locked";
  return "available";
}

function remindersLine(c: PetCustomer): string | null {
  const r = c.reminders;
  if (r?.status !== "granted") return null;
  const on = dayMonth(r.captured_at);
  const who = r.source === "customer_tap" ? "they tapped Yes" : "you noted a yes";
  return `Reminders: On · ${who}${on ? ` on ${on}` : ""}`;
}

export function activePets(c: PetCustomer | null): Pet[] {
  return (c?.pets ?? []).filter((p) => p.status === "active");
}

type Props = {
  /** The 10-digit local part (lookup + send). */
  phone: string;
  /** What the counter typed; a mobile is shown grouped, anything else as typed. */
  phoneText: string;
  onPhone: (typed: string) => void;
  name: string;
  onName: (s: string) => void;
  lookup: Lookup;
  billPet: string | null;
  onBillPet: (id: string | null) => void;
  onAddPet: () => void;
};

const CustomerZone = forwardRef<HTMLInputElement, Props>(function CustomerZone(
  { phone, phoneText, onPhone, name, onName, lookup, billPet, onBillPet, onAddPet },
  phoneRef,
) {
  const customer = lookup.kind === "found" ? lookup.customer : null;
  const pets = activePets(customer);
  const canAddPet = phone.length === 10 && lookup.kind !== "loading" && lookup.kind !== "invalid";
  const reminders = customer ? remindersLine(customer) : null;

  return (
    <div className={phone ? "space-y-3" : ""}>
      <div>
        <label htmlFor="bill-phone" className="pet-mono" style={{ color: "var(--text-muted)" }}>
          Customer&apos;s WhatsApp number
        </label>
        <div className="pet-input mt-1.5 flex h-14 items-center gap-2 px-3">
          <span className="pet-tabular text-lg font-semibold" style={{ color: "var(--text-muted)" }} aria-hidden>
            +91
          </span>
          <input
            ref={phoneRef}
            id="bill-phone"
            type="tel"
            inputMode="numeric"
            autoComplete="off"
            aria-describedby="bill-phone-status"
            className="pet-tabular h-full min-w-0 flex-1 bg-transparent text-lg font-semibold tracking-wide outline-none"
            placeholder="98200 12345"
            maxLength={20}
            value={isIndianMobile(phone) ? groupPhone(phone) : phoneText}
            onChange={(e) => onPhone(e.target.value)}
          />
          {lookup.kind === "loading" && (
            <span className="h-5 w-5 shrink-0 animate-spin rounded-full border-2" style={{ borderColor: "var(--border)", borderTopColor: "var(--brand)" }} aria-label="Looking up" />
          )}
          {phone && lookup.kind !== "loading" && (
            <button type="button" onClick={() => onPhone("")} aria-label="Clear number" className="-mr-2 grid h-11 w-11 shrink-0 place-items-center rounded-full text-lg hover:bg-(--bg-hover)" style={{ color: "var(--text-muted)" }}>
              ×
            </button>
          )}
        </div>
        {/* Always mounted so screen readers hear the lookup result; no height when empty. */}
        <div id="bill-phone-status" className={lookup.kind === "idle" || lookup.kind === "loading" ? "" : "mt-1.5 text-sm"} aria-live="polite">
            {lookup.kind === "found" &&
              (lookup.fresh ? (
                <p style={{ color: "var(--text-primary)" }}>
                  <span className="font-semibold">New customer</span>
                  {customer!.name && <span style={{ color: "var(--text-secondary)" }}> · {customer!.name}</span>}
                </p>
              ) : (
                <p style={{ color: "var(--text-primary)" }}>
                  <span className="font-semibold">{customer!.name || "Returning customer"}</span>
                  {customer!.name && <span style={{ color: "var(--text-secondary)" }}> · returning customer</span>}
                  <button type="button" onClick={() => onPhone("")} className="ml-2 inline-flex min-h-[44px] items-center underline underline-offset-2 lg:min-h-0" style={{ color: "var(--text-secondary)" }}>
                    Not them? Clear
                  </button>
                </p>
              ))}
            {lookup.kind === "new" && <p className="font-semibold" style={{ color: "var(--text-primary)" }}>New customer</p>}
            {lookup.kind === "invalid" && <p style={{ color: "var(--danger)" }}>That number doesn&apos;t look right. Check it and try again.</p>}
            {lookup.kind === "error" && <p style={{ color: "var(--text-muted)" }}>Couldn&apos;t look up this number. You can still send the bill.</p>}
        </div>
      </div>

      {(lookup.kind === "new" || lookup.kind === "error") && (
        <input
          aria-label="Customer name (optional)"
          className="pet-input h-12 w-full px-3 text-base"
          placeholder="Customer name (optional)"
          maxLength={BILL_LIMITS.name}
          autoComplete="off"
          value={name}
          onChange={(e) => onName(e.target.value.slice(0, BILL_LIMITS.name))}
        />
      )}

      {customer?.whatsapp_opted_out && (
        <p className="rounded-xl px-3 py-2 text-sm" role="note" style={{ backgroundColor: "var(--warn-soft)", border: "1px solid var(--warn-border)", color: "var(--text-primary)" }}>
          Opted out of WhatsApp — the bill will save, but no receipt will go.
        </p>
      )}

      {phone.length === 10 && lookup.kind !== "invalid" && (
        <div className="flex flex-wrap items-center gap-2" role="group" aria-label="Which pet is this for">
          <span className="text-sm font-semibold" style={{ color: "var(--text-secondary)" }}>For:</span>
          {pets.map((p) => {
            const on = billPet === p.id;
            return (
              <button
                key={p.id}
                type="button"
                aria-pressed={on}
                onClick={() => onBillPet(on ? null : p.id)}
                className="inline-flex min-h-[44px] items-center gap-1.5 rounded-full px-3.5 text-sm font-semibold"
                style={
                  on
                    ? { backgroundColor: "var(--brand-soft)", color: "var(--text-primary)", border: "2px solid var(--brand)" }
                    : { backgroundColor: "var(--bg-card)", color: "var(--text-secondary)", border: "1px solid var(--border)" }
                }
              >
                <SpeciesIcon species={p.species} />
                {p.name}
                {on && <span aria-hidden style={{ color: "var(--brand)" }}>✓</span>}
              </button>
            );
          })}
          <button
            type="button"
            onClick={onAddPet}
            disabled={!canAddPet}
            className="inline-flex min-h-[44px] items-center rounded-full px-3.5 text-sm font-semibold disabled:opacity-50"
            style={{ color: "var(--brand)", border: "1px dashed var(--input-border)" }}
          >
            + Pet
          </button>
        </div>
      )}

      {reminders && <p className="text-sm" style={{ color: "var(--success)" }}>{reminders}</p>}
    </div>
  );
});

export default CustomerZone;

/** The reminders consent row (§4.8): never pre-ticked; locked when they stopped it. */
export function ConsentRowView({ row, consent, onConsent }: { row: ConsentRow; consent: boolean; onConsent: (v: boolean) => void }) {
  return (
    <>
      {row === "available" && (
        <label className="flex min-h-12 cursor-pointer items-start gap-3 rounded-xl py-2">
          <input
            type="checkbox"
            checked={consent}
            onChange={(e) => onConsent(e.target.checked)}
            className="mt-0.5 h-6 w-6 shrink-0 cursor-pointer"
            style={{ accentColor: "var(--brand)" }}
          />
          <span>
            <span className="block text-[15px] font-semibold" style={{ color: "var(--text-primary)" }}>Customer said yes to WhatsApp reminders</span>
            <span className="block text-sm" style={{ color: "var(--text-muted)" }}>Only tick this if they said yes just now. They can stop any time.</span>
          </span>
        </label>
      )}
      {row === "locked" && (
        <div className="flex min-h-12 items-start gap-3 rounded-xl py-2" aria-disabled="true">
          <span className="mt-0.5 grid h-6 w-6 shrink-0 place-items-center rounded" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-muted)" }}>
            <IconLockSmall className="h-4 w-4" />
          </span>
          <span className="text-sm" style={{ color: "var(--text-secondary)" }}>They stopped reminders themselves. Only they can turn them back on.</span>
        </div>
      )}
    </>
  );
}
