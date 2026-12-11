"use client";

import { useEffect, useId, useRef, useState } from "react";
import { api, type ApiError } from "@/lib/api";
import { getTrialRequest, postTrialRequest, type TrialRequest } from "@/lib/petApi";
import { CANCEL } from "@/lib/pets";
import { displayPhone } from "@/lib/pets/format";
import { cleanTrialText, TRIAL_COPY, TRIAL_LIMITS, validateTrialForm, type TrialForm, type TrialFormErrors } from "@/lib/pets/trial";
import { Field, FIELD_INPUT, SheetFrame } from "./ui";

// The "Request free trial" / "Ask for more time" form (PET_TRIAL_PLAN §4): shop name, city, WhatsApp number and
// an optional note → POST /api/pet/trial-request. Checks mirror the server, so a bad field
// never costs a rate-limited attempt. Used inline on the Early access card and in a sheet
// from Billing and the Setup mode banner.

export default function TrialRequestForm({
  previous,
  submitLabel = TRIAL_COPY.request,
  onSent,
  onAlreadyOn,
  onCancel,
}: {
  /** The shop's last request: its answers are filled in again ("Ask for more time"). */
  previous?: TrialRequest | null;
  submitLabel?: string;
  onSent: (r: TrialRequest) => void;
  /** 409 `already_on`: SmartSeller Pets is live already — the caller refreshes its status. */
  onAlreadyOn: () => void;
  onCancel?: () => void;
}) {
  const id = useId();
  const [form, setForm] = useState<TrialForm>({
    shopName: previous?.shop_name ?? "",
    city: previous?.city ?? "",
    phone: previous ? displayPhone(previous.whatsapp_phone) : "",
    note: "",
  });
  const [errors, setErrors] = useState<TrialFormErrors>({});
  const [failure, setFailure] = useState<string | null>(null);
  const [sending, setSending] = useState(false);
  const inFlight = useRef(false);
  const touchedName = useRef(!!previous?.shop_name);

  // A first request starts with the shop name the owner already gave SmartSeller.
  useEffect(() => {
    if (touchedName.current) return;
    api
      .getWorkspace()
      .then((w) => {
        const name = w.name?.trim();
        if (name && !touchedName.current) setForm((f) => ({ ...f, shopName: name.slice(0, TRIAL_LIMITS.shopName) }));
      })
      .catch(() => {});
  }, []);

  const set = (key: keyof TrialForm) => (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) => {
    if (key === "shopName") touchedName.current = true;
    setForm((f) => ({ ...f, [key]: e.target.value }));
    if (key !== "note" && errors[key]) setErrors((x) => ({ ...x, [key]: undefined }));
    setFailure(null);
  };

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (inFlight.current) return;
    const found = validateTrialForm(form);
    setErrors(found);
    setFailure(null);
    if (Object.keys(found).length) return;
    inFlight.current = true;
    setSending(true);
    try {
      onSent(
        await postTrialRequest({
          shop_name: cleanTrialText(form.shopName),
          city: cleanTrialText(form.city),
          whatsapp_phone: form.phone,
          note: cleanTrialText(form.note) || undefined,
        }),
      );
    } catch (err) {
      const { status, code } = err as ApiError;
      if (status === 409 && code === "already_on") {
        onAlreadyOn();
      } else if (status === 409) {
        // request_open: another tab or device already asked — show that request.
        const open = await getTrialRequest().catch(() => null);
        if (open) onSent(open);
        else setFailure(TRIAL_COPY.errors.network);
      } else if (status === 403 && code === "not_pet_shop") {
        setFailure(TRIAL_COPY.errors.notPetShop);
      } else if (status === 429) {
        setFailure(TRIAL_COPY.errors.rateLimited);
      } else if (status === 400) {
        setErrors({ phone: TRIAL_COPY.errors.phone });
      } else {
        setFailure(TRIAL_COPY.errors.network);
      }
    } finally {
      inFlight.current = false;
      setSending(false);
    }
  };

  const F = TRIAL_COPY.fields;
  return (
    <form onSubmit={submit} noValidate className="space-y-4">
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <Field label={F.shopName} htmlFor={`${id}-shop`} error={errors.shopName}>
          <input
            id={`${id}-shop`}
            className={FIELD_INPUT}
            value={form.shopName}
            onChange={set("shopName")}
            maxLength={TRIAL_LIMITS.shopName}
            autoComplete="organization"
            aria-invalid={!!errors.shopName}
          />
        </Field>
        <Field label={F.city} htmlFor={`${id}-city`} error={errors.city}>
          <input
            id={`${id}-city`}
            className={FIELD_INPUT}
            value={form.city}
            onChange={set("city")}
            maxLength={TRIAL_LIMITS.city}
            autoComplete="address-level2"
            aria-invalid={!!errors.city}
          />
        </Field>
      </div>
      <Field label={F.phone} htmlFor={`${id}-phone`} error={errors.phone} help="10-digit mobile number">
        <input
          id={`${id}-phone`}
          className={FIELD_INPUT}
          value={form.phone}
          onChange={set("phone")}
          type="tel"
          inputMode="numeric"
          maxLength={16}
          autoComplete="tel-national"
          aria-invalid={!!errors.phone}
        />
      </Field>
      <Field label={F.note} htmlFor={`${id}-note`}>
        <textarea
          id={`${id}-note`}
          className="pet-input min-h-24 w-full px-3 py-2.5 text-base"
          value={form.note}
          onChange={set("note")}
          maxLength={TRIAL_LIMITS.note}
          rows={3}
        />
      </Field>

      {failure && (
        <p className="text-sm" role="alert" style={{ color: "var(--danger)" }}>
          {failure}
        </p>
      )}

      <div className="flex flex-col gap-3 sm:flex-row">
        <button
          type="submit"
          disabled={sending}
          aria-busy={sending}
          className="pet-btn-primary inline-flex h-11 items-center justify-center rounded-full px-6 text-sm font-semibold"
        >
          {sending ? TRIAL_COPY.sending : submitLabel}
        </button>
        {onCancel && (
          <button
            type="button"
            onClick={onCancel}
            className="pet-btn-secondary inline-flex h-11 items-center justify-center rounded-full px-6 text-sm font-semibold"
          >
            {CANCEL}
          </button>
        )}
      </div>
    </form>
  );
}

/** The same form in a sheet (Billing's Pets row, the Setup mode banner). */
export function TrialRequestSheet({
  previous,
  moreTime = false,
  onSent,
  onAlreadyOn,
  onClose,
}: {
  previous?: TrialRequest | null;
  /** The trial ended: the same form asks for more time. */
  moreTime?: boolean;
  onSent: (r: TrialRequest) => void;
  onAlreadyOn: () => void;
  onClose: () => void;
}) {
  return (
    <SheetFrame title={moreTime ? TRIAL_COPY.askMoreTime : TRIAL_COPY.formTitle} onClose={onClose}>
      <p className="mb-4 text-sm" style={{ color: "var(--text-secondary)" }}>
        {moreTime ? TRIAL_COPY.moreTime.formBody : TRIAL_COPY.none.body}
      </p>
      <TrialRequestForm
        previous={previous}
        submitLabel={moreTime ? TRIAL_COPY.askMoreTime : TRIAL_COPY.request}
        onSent={(r) => {
          onSent(r);
          onClose();
        }}
        onAlreadyOn={() => {
          onAlreadyOn();
          onClose();
        }}
      />
    </SheetFrame>
  );
}
