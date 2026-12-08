"use client";

import { AnimatePresence, motion } from "framer-motion";
import { useState } from "react";
import {
  WORKSPACE_HEADING,
  WORKSPACE_MODES,
  WORKSPACE_ORDER,
  type Tone,
  type WorkspaceMode,
} from "@/lib/pets";
import { usePrefersReducedMotion } from "./hooks";
import { Icon } from "./Icons";
import LazyVideo from "./LazyVideo";

const TONE_BADGES: Record<Tone, string> = {
  emerald: "border-pet-green-line bg-pet-green-soft text-pet-green-deep",
  gold: "border-pet-gold-line bg-pet-gold-soft text-pet-amber",
  lilac: "border-pet-violet-line bg-pet-lilac text-pet-violet",
};

export default function WorkspaceSwitcher() {
  const reduceMotion = usePrefersReducedMotion();
  const [modeId, setModeId] = useState<WorkspaceMode["id"]>("shop");
  const [recordId, setRecordId] = useState(WORKSPACE_MODES.shop.records[0].id);
  const [done, setDone] = useState<Record<string, boolean>>({});
  const [consentOn, setConsentOn] = useState(true);
  const [preview, setPreview] = useState<{ owner: string; text: string } | null>(null);

  const mode = WORKSPACE_MODES[modeId];
  const record = mode.records.find((r) => r.id === recordId) ?? mode.records[0];
  const consent = mode.reminderConsent[consentOn ? "on" : "off"];

  const switchMode = (next: WorkspaceMode["id"]) => {
    setModeId(next);
    setRecordId(WORKSPACE_MODES[next].records[0].id);
    setPreview(null);
  };

  return (
    <section id="workspace" className="bg-white py-12 sm:py-20">
      <div className="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
        <div className="mb-8 flex flex-col justify-between gap-6 sm:mb-10 lg:flex-row lg:items-end">
          <div className="max-w-xl">
            <h2 className="text-3xl leading-tight font-extrabold text-balance text-pet-ink sm:text-4xl lg:text-[44px]">
              {WORKSPACE_HEADING.title}
            </h2>
            <p className="mt-2 text-sm text-pet-ink-muted sm:text-base">{WORKSPACE_HEADING.sub}</p>
          </div>

          <div
            role="tablist"
            aria-label="Business type"
            className="inline-flex self-start rounded-full border border-pet-line bg-pet-soft p-1.5"
          >
            {WORKSPACE_ORDER.map((id) => {
              const tab = WORKSPACE_MODES[id];
              const selected = modeId === id;
              return (
                <button
                  key={id}
                  role="tab"
                  type="button"
                  aria-selected={selected}
                  onClick={() => switchMode(id)}
                  className={`relative flex min-h-[44px] cursor-pointer items-center gap-2 rounded-full px-4 text-sm font-bold transition-colors sm:px-6 ${
                    selected ? "text-white" : "text-pet-ink-muted hover:text-pet-ink"
                  }`}
                >
                  {selected && (
                    <motion.span
                      layoutId="pets-workspace-pill"
                      transition={reduceMotion ? { duration: 0 } : { type: "spring", stiffness: 420, damping: 32 }}
                      className="absolute inset-0 rounded-full bg-pet-ink"
                    />
                  )}
                  <Icon name={id === "shop" ? "store" : "stethoscope"} className="relative z-10 h-4 w-4" />
                  <span className="relative z-10">{tab.label}</span>
                  {tab.status === "later" && (
                    <span className="relative z-10 rounded-full bg-pet-sand px-1.5 py-0.5 font-pet-mono text-[10px] font-bold text-pet-ink-muted">
                      {WORKSPACE_HEADING.laterPill}
                    </span>
                  )}
                </button>
              );
            })}
          </div>
        </div>

        <AnimatePresence mode="wait" initial={false}>
          <motion.div
            key={modeId}
            initial={reduceMotion ? false : { opacity: 0, y: 10 }}
            animate={{ opacity: 1, y: 0 }}
            exit={reduceMotion ? undefined : { opacity: 0, y: -8 }}
            transition={{ duration: 0.25 }}
            className="grid grid-cols-1 items-start gap-6 lg:grid-cols-12 lg:gap-8"
          >
            <div className="min-w-0 space-y-4 lg:col-span-4">
              <div className="overflow-hidden rounded-[26px] border border-pet-line-soft bg-pet-soft">
                <div className="aspect-[4/3] overflow-hidden">
                  <LazyVideo key={mode.id} src={mode.video} poster={mode.poster} alt={mode.photoAlt} sizes="(min-width: 1024px) 30vw, 100vw" />
                </div>
                <div className="space-y-1.5 p-5">
                  <h3 className="text-xl font-extrabold text-pet-ink">{mode.headline}</h3>
                  <p className="text-sm leading-relaxed text-pet-ink-muted">{mode.subcopy}</p>
                </div>
              </div>

              <div className="space-y-2.5 rounded-[22px] bg-pet-ink p-4 text-white">
                <div className="flex items-center justify-between gap-2 text-xs">
                  <span className="inline-flex items-center gap-1.5 font-bold text-pet-mint">
                    <Icon name="message" className="h-3.5 w-3.5" />
                    {WORKSPACE_HEADING.messageHeader}
                  </span>
                  <span className="truncate font-pet-mono text-[11px] text-white/70">{record.owner}</span>
                </div>
                <div className="rounded-xl bg-pet-green-deep px-3.5 py-2.5 text-xs font-medium text-white sm:text-sm">
                  {record.whatsappAction}
                </div>
              </div>
            </div>

            <div className="min-w-0 lg:col-span-8">
              <div className="pet-shadow-card overflow-hidden rounded-[26px] border-2 border-pet-ink bg-white">
                <div className="flex items-center justify-between gap-2 bg-pet-ink px-4 py-3 text-white sm:px-5">
                  <span className="truncate text-xs font-semibold text-white/95 sm:text-sm">{mode.clinicName}</span>
                  <span className="shrink-0 font-pet-mono text-[11px] font-semibold whitespace-nowrap text-pet-gold">
                    {mode.previewTag}
                  </span>
                </div>

                <div className="space-y-4 p-4 sm:space-y-5 sm:p-6">
                  <div className="grid grid-cols-3 gap-2 sm:gap-3">
                    {mode.records.map((rec) => {
                      const selected = record.id === rec.id;
                      const isDone = done[rec.id];
                      return (
                        <button
                          key={rec.id}
                          type="button"
                          aria-pressed={selected}
                          onClick={() => {
                            setRecordId(rec.id);
                            setPreview(null);
                          }}
                          className={`min-w-0 cursor-pointer rounded-2xl border-2 p-2.5 text-left transition-colors sm:p-3.5 ${
                            selected ? "border-pet-coral-deep bg-pet-coral-tint" : "border-pet-sand bg-white hover:border-pet-line-strong"
                          }`}
                        >
                          <div className="mb-0.5 flex items-center justify-between gap-1 font-pet-mono text-[10px] text-pet-ink-muted sm:mb-1 sm:text-[11px]">
                            <span className="truncate font-bold text-pet-ink">{rec.tag}</span>
                            <span className="hidden shrink-0 sm:inline">{rec.time}</span>
                          </div>
                          <p className="truncate font-pet-display text-sm font-bold text-pet-ink sm:text-base">{rec.petName}</p>
                          <p className="mb-2 hidden truncate text-xs text-pet-ink-muted sm:block">{rec.owner}</p>
                          <span
                            className={`mt-1 inline-block max-w-full rounded-full border px-2 py-0.5 text-[9px] leading-tight font-bold break-words sm:mt-0 sm:px-2.5 sm:text-[10px] ${
                              TONE_BADGES[isDone ? "emerald" : rec.statusTone]
                            }`}
                          >
                            {isDone ? rec.primaryActionDone : rec.status}
                          </span>
                        </button>
                      );
                    })}
                  </div>

                  <div className="space-y-3 rounded-2xl border border-pet-line-soft bg-pet-soft p-4">
                    <div className="flex flex-wrap items-center justify-between gap-3">
                      <div className="min-w-0">
                        <h4 className="text-lg font-extrabold text-pet-ink">
                          {record.petName} <span className="text-sm font-medium text-pet-ink-muted">· {record.species}</span>
                        </h4>
                        <p className="truncate text-xs text-pet-ink-muted">
                          {record.visitReason} · {record.lastVisit}
                        </p>
                      </div>
                      <div className="flex flex-wrap gap-2">
                        <button
                          type="button"
                          aria-pressed={Boolean(done[record.id])}
                          onClick={() => setDone((prev) => ({ ...prev, [record.id]: !prev[record.id] }))}
                          className={`inline-flex min-h-[44px] cursor-pointer items-center gap-1.5 rounded-full px-3.5 text-xs font-bold text-white transition-colors ${
                            done[record.id] ? "bg-pet-green-deep" : "bg-pet-ink hover:bg-pet-ink-2"
                          }`}
                        >
                          <Icon name="user-check" className="h-3.5 w-3.5" />
                          {done[record.id] ? record.primaryActionDone : record.primaryAction}
                        </button>
                        <button
                          type="button"
                          onClick={() => setPreview({ owner: record.owner, text: record.whatsappAction })}
                          className="inline-flex min-h-[44px] cursor-pointer items-center gap-1.5 rounded-full bg-pet-green-deep px-3.5 text-xs font-bold text-white transition-colors hover:bg-pet-green-darker"
                        >
                          <Icon name="send" className="h-3.5 w-3.5" />
                          {WORKSPACE_HEADING.previewButton}
                        </button>
                      </div>
                    </div>

                    <p className="rounded-xl border border-pet-line-soft bg-white px-3.5 py-2.5 text-xs text-pet-ink-muted">
                      {mode.noteLabel}
                      <strong className="text-pet-ink">{record.prescriptionNote}</strong>
                    </p>

                    {preview && (
                      <div className="flex items-center justify-between gap-2 rounded-xl border border-pet-green-line bg-pet-green-soft px-3.5 py-2.5 text-xs font-semibold text-pet-green-deep">
                        <span>
                          {WORKSPACE_HEADING.previewButton} ({preview.owner}): &ldquo;{preview.text}&rdquo;
                        </span>
                        <Icon name="check-circle" className="h-4 w-4 shrink-0" />
                      </div>
                    )}
                  </div>

                  <div className="flex flex-col justify-between gap-3 rounded-2xl border border-pet-violet-line bg-pet-lilac p-4 sm:flex-row sm:items-center">
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-x-2 gap-y-0.5">
                        <Icon name="bell" className="h-4 w-4 text-pet-violet" />
                        <span className="font-pet-display text-sm font-bold text-pet-ink">{consent.title}</span>
                        <span className="text-[11px] font-semibold text-pet-violet">{WORKSPACE_HEADING.consentLabel}</span>
                      </div>
                      <p className="mt-0.5 text-xs text-pet-ink-muted">
                        {consent.desc} {consent.previewReply}
                      </p>
                    </div>
                    <div
                      role="group"
                      aria-label="Reminder consent"
                      className="inline-flex shrink-0 self-start rounded-full border border-pet-violet-line bg-white p-1 sm:self-auto"
                    >
                      {[true, false].map((on) => (
                        <button
                          key={String(on)}
                          type="button"
                          aria-pressed={consentOn === on}
                          onClick={() => setConsentOn(on)}
                          className={`min-h-[44px] cursor-pointer rounded-full px-4 text-xs font-bold transition-colors ${
                            consentOn === on ? "bg-pet-violet text-white" : "text-pet-ink-muted hover:text-pet-ink"
                          }`}
                        >
                          {on ? WORKSPACE_HEADING.consentOn : WORKSPACE_HEADING.consentOff}
                        </button>
                      ))}
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </motion.div>
        </AnimatePresence>
      </div>
    </section>
  );
}
