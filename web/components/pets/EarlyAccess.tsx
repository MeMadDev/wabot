"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { api, primaryBot } from "@/lib/api";
import { PILOT_MAILTO, PET_STATUS_LABEL, type PetFeatureStatus } from "@/lib/pets";

// Early access card (PET_MODE_PLAN App. B §3.6, non-activate variant per ruling 1): a pet
// workspace without the admin pilot grant sees this on every pet tool screen. No dates,
// no counts, no promises.

const DOT: Record<PetFeatureStatus, string> = {
  live: "var(--live-green)",
  early: "var(--warn)",
  later: "var(--text-muted)",
};
const TEXT: Record<PetFeatureStatus, string> = {
  live: "var(--success)",
  early: "var(--warn)",
  later: "var(--text-muted)",
};

const ROWS: { status: PetFeatureStatus; what: string }[] = [
  { status: "live", what: "WhatsApp replies" },
  { status: "early", what: "Pet-shop tools" },
  { status: "later", what: "Clinics" },
];

export default function EarlyAccess({ ended = false }: { ended?: boolean }) {
  // With a bot: "Open WhatsApp" (its overview). Without one: "Set up WhatsApp" (the wizard).
  const [botId, setBotId] = useState<string | null>(null);
  useEffect(() => {
    api
      .listBots()
      .then((bots) => setBotId(primaryBot(bots)?.id ?? null))
      .catch(() => {});
  }, []);

  return (
    <section
      className="p-6 sm:p-8"
      style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)", borderRadius: "var(--radius-card, 1rem)" }}
    >
      <p className="pet-mono" style={{ color: "var(--brand)" }}>{ended ? "Pilot ended" : "Early access"}</p>
      <h1 className="mt-2 text-2xl font-bold sm:text-[28px] lg:text-[32px]" style={{ color: "var(--text-primary)" }}>
        {ended ? "Your pilot has ended" : "Awaiting pilot approval"}
      </h1>
      <p className="mt-3 max-w-xl text-[15px] leading-relaxed" style={{ color: "var(--text-secondary)" }}>
        {ended
          ? "Pet profiles, counter bills on WhatsApp and reminders are switched off for your shop. Your WhatsApp replies keep working. Talk to us to turn the pet tools back on."
          : "Pet profiles, counter bills on WhatsApp and reminders are in early access. We switch them on shop by shop."}
      </p>

      <ul className="mt-5 space-y-2.5">
        {ROWS.map((r) => (
          <li key={r.status} className="flex flex-wrap items-center gap-x-2 gap-y-1 text-sm sm:grid sm:grid-cols-[10rem_1fr]">
            <span className="inline-flex items-center gap-2 pet-mono" style={{ color: TEXT[r.status] }}>
              <span className="h-2 w-2 shrink-0 rounded-full" style={{ backgroundColor: DOT[r.status] }} aria-hidden="true" />
              {PET_STATUS_LABEL[r.status]}
            </span>
            <span style={{ color: "var(--text-primary)" }}>{r.what}</span>
          </li>
        ))}
      </ul>

      <div className="mt-6 flex flex-col gap-3 sm:flex-row">
        <Link
          href={botId ? `/bots/${botId}` : "/setup"}
          className="pet-btn-primary inline-flex h-11 items-center justify-center rounded-full px-6 text-sm font-semibold"
        >
          {botId ? "Open WhatsApp" : "Set up WhatsApp"}
        </Link>
        <a
          href={PILOT_MAILTO}
          className="inline-flex h-11 items-center justify-center rounded-full px-6 text-sm font-semibold transition-colors hover:bg-(--bg-hover)"
          style={{ color: "var(--text-primary)", border: "1px solid var(--border)" }}
        >
          {ended ? "Talk to us" : "Join the pilot"}
        </a>
      </div>
    </section>
  );
}
