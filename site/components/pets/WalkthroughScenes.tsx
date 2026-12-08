"use client";

import { motion } from "framer-motion";
import Image from "next/image";
import { PET_MEDIA, REFILL_NUDGE_CHAT, SCENE_UI, type Scene } from "@/lib/pets";
import { PawSticker } from "./BrandMark";
import { StickerSlot } from "./Deferred";
import ExampleChat from "./ExampleChat";
import { Icon } from "./Icons";
import LazyVideo from "./LazyVideo";

// The five walkthrough stages (one per SCENES entry), each a fixed-height panel at
// sm+ so switching scenes never changes the stage height.

export type SceneProps = { t: number; playing: boolean };

/** Fully revealed when paused (static preview); timed reveals while playing. */
const shown = ({ t, playing }: SceneProps, at: number) => !playing || t >= at;

const PANEL =
  "grid w-full grid-cols-1 overflow-hidden rounded-[20px] border-2 border-pet-ink bg-white sm:h-[340px] sm:grid-cols-12";
const MEDIA = "relative h-40 overflow-hidden bg-pet-soft sm:col-span-5 sm:h-full";
const BODY = "flex flex-col justify-between gap-2 bg-pet-soft p-3.5 sm:col-span-7 sm:h-full sm:p-4";

function ShopStill({ alt }: { alt: string }) {
  return (
    <Image
      src={PET_MEDIA.shopPoster}
      alt={alt}
      fill
      unoptimized
      sizes="(min-width: 640px) 40vw, 100vw"
      className="object-cover"
    />
  );
}

function SceneDesk(p: SceneProps) {
  const ui = SCENE_UI.desk;
  const typing = p.playing && p.t >= 1.8 && p.t < 3.2;
  return (
    <div className={PANEL}>
      <div className={MEDIA}>
        <LazyVideo src={PET_MEDIA.shopVideo} poster={PET_MEDIA.shopPoster} alt="Groomer with a Golden Retriever in a pet shop" shouldPlay={p.playing} sizes="(min-width: 640px) 40vw, 100vw" />
        <span className="absolute bottom-2.5 left-2.5 z-10 rounded-full bg-pet-ink/90 px-2.5 py-1 text-[10px] font-bold text-white">
          {ui.mediaChip}
        </span>
      </div>
      <div className={BODY}>
        <div className="flex flex-1 flex-col overflow-hidden rounded-2xl border border-pet-line bg-white">
          <div className="flex shrink-0 items-center justify-between bg-pet-ink px-3 py-1.5 text-white">
            <span className="inline-flex items-center gap-1.5 text-[11px] font-bold">
              <Icon name="message" className="h-3.5 w-3.5 text-pet-mint" />
              {ui.header}
            </span>
            <span className="h-2 w-2 rounded-full bg-pet-mint" aria-hidden="true" />
          </div>
          <div className="flex flex-1 flex-col justify-between gap-1.5 bg-pet-soft p-2.5">
            <motion.div
              initial={false}
              animate={{ opacity: shown(p, 0.25) ? 1 : 0.25, y: shown(p, 0.25) ? 0 : 4 }}
              className="max-w-[92%] rounded-xl rounded-tl-sm border border-pet-line bg-white px-2.5 py-1.5 text-[11px] font-semibold text-pet-ink"
            >
              {ui.question}
            </motion.div>
            <div className="flex min-h-[64px] items-center justify-end">
              {typing ? (
                <div className="flex items-center gap-1 rounded-xl bg-pet-green-soft px-3 py-1.5" aria-hidden="true">
                  {[0, 0.12, 0.24].map((d) => (
                    <span key={d} className="h-1.5 w-1.5 animate-bounce rounded-full bg-pet-green-deep" style={{ animationDelay: `${d}s` }} />
                  ))}
                </div>
              ) : (
                <motion.div
                  initial={false}
                  animate={{ opacity: shown(p, 3.2) ? 1 : 0.18 }}
                  className="max-w-[94%] rounded-xl rounded-tr-sm bg-pet-green-deep px-2.5 py-1.5 text-[11px] font-semibold text-white"
                >
                  {ui.reply}
                  <div className="mt-0.5 flex items-center justify-end gap-1 font-pet-mono text-[9px] text-white/90">
                    <span>{ui.replyNote}</span>
                    <Icon name="check-check" className="h-3 w-3" />
                  </div>
                </motion.div>
              )}
            </div>
          </div>
        </div>
        <motion.div
          initial={false}
          animate={{ opacity: shown(p, 4.4) ? 1 : 0.4 }}
          className="flex shrink-0 items-center gap-1.5 rounded-xl border border-pet-ink bg-pet-gold px-3 py-1.5 text-[11px] font-extrabold text-pet-ink"
        >
          <Icon name="shield" className="h-3.5 w-3.5 shrink-0" />
          {ui.footer}
        </motion.div>
      </div>
    </div>
  );
}

function SceneProfiles(p: SceneProps) {
  const ui = SCENE_UI.profiles;
  return (
    <div className={PANEL}>
      <div className={MEDIA}>
        <ShopStill alt="Golden Retriever after grooming at a pet shop" />
      </div>
      <div className={BODY}>
        <div>
          <div className="flex items-center gap-2">
            <div className="flex h-8 w-8 items-center justify-center rounded-xl bg-pet-coral-deep text-white">
              <PawSticker className="h-4 w-4 text-white" />
            </div>
            <div>
              <h4 className="text-base leading-tight font-extrabold text-pet-ink">{ui.pet}</h4>
              <p className="text-[11px] font-semibold text-pet-ink-muted">{ui.breed}</p>
            </div>
          </div>
          <motion.div
            initial={false}
            animate={{ opacity: shown(p, 1.3) ? 1 : 0, y: shown(p, 1.3) ? 0 : 6 }}
            className="mt-3 grid grid-cols-2 gap-2"
          >
            <div className="rounded-xl border border-pet-line bg-white px-2.5 py-2">
              <p className="font-pet-mono text-[10px] text-pet-ink-muted">WEIGHT</p>
              <p className="text-xs font-extrabold text-pet-ink sm:text-sm">{ui.weight}</p>
            </div>
            <div className="rounded-xl border border-pet-line bg-white px-2.5 py-2">
              <p className="font-pet-mono text-[10px] text-pet-ink-muted">NOTES</p>
              <p className="text-xs font-extrabold text-pet-green-deep sm:text-sm">{ui.notes}</p>
            </div>
          </motion.div>
        </div>
        <motion.div
          initial={false}
          animate={{ opacity: shown(p, 3) ? 1 : 0, y: shown(p, 3) ? 0 : 6 }}
          className="flex items-center justify-between gap-2 rounded-xl border border-pet-ink/20 bg-pet-gold/70 px-3 py-2"
        >
          <div className="min-w-0">
            <p className="font-pet-mono text-[10px] font-bold text-pet-ink">LAST ORDER</p>
            <p className="text-xs font-bold text-pet-ink">{ui.lastOrder}</p>
          </div>
          <span className="shrink-0 text-[11px] font-extrabold text-pet-ink">{ui.owner}</span>
        </motion.div>
      </div>
    </div>
  );
}

function SceneBill(p: SceneProps) {
  const ui = SCENE_UI.bill;
  const sent = p.playing && p.t >= 3.6;
  return (
    <div className={PANEL}>
      <div className={MEDIA}>
        <LazyVideo src={PET_MEDIA.shopVideo} poster={PET_MEDIA.shopPoster} alt="Pet shop counter with a groomed Golden Retriever" shouldPlay={p.playing} sizes="(min-width: 640px) 40vw, 100vw" />
      </div>
      <div className={BODY}>
        <div className="flex items-center justify-between border-b border-pet-line pb-1.5">
          <span className="inline-flex items-center gap-1.5 font-pet-mono text-xs font-extrabold text-pet-ink">
            <Icon name="receipt" className="h-3.5 w-3.5 text-pet-coral-dark" />
            {ui.heading}
          </span>
          <span className="rounded-full border border-pet-line bg-white px-2 py-0.5 text-[10px] font-bold text-pet-ink-muted">
            {ui.chip}
          </span>
        </div>
        <ul className="space-y-1.5">
          {ui.lines.map((l, i) => (
            <motion.li
              key={l.item}
              initial={false}
              animate={{ opacity: shown(p, 0.6 + i * 0.9) ? 1 : 0.2 }}
              className="flex items-start justify-between gap-2 rounded-xl border border-pet-line bg-white px-2.5 py-2 text-xs"
            >
              <span className="min-w-0 font-semibold text-pet-ink">{l.item}</span>
              <span className="shrink-0 font-extrabold text-pet-ink">{l.amount}</span>
            </motion.li>
          ))}
        </ul>
        <div className="flex items-center justify-between px-1 text-sm font-extrabold text-pet-ink">
          <span>Total</span>
          <span>{ui.total}</span>
        </div>
        <div
          className={`flex items-center justify-center gap-1.5 rounded-xl border-2 px-3 py-2 text-xs font-extrabold transition-colors ${
            sent ? "border-pet-green-deep bg-pet-green-soft text-pet-green-deep" : "border-pet-ink bg-pet-coral-deep text-white"
          }`}
        >
          <Icon name={sent ? "check-check" : "send"} className="h-3.5 w-3.5" />
          {sent ? ui.sent : ui.send}
        </div>
      </div>
    </div>
  );
}

function SceneRefill(p: SceneProps) {
  return (
    <div className={PANEL}>
      <div className={`${MEDIA} hidden items-center justify-center sm:flex`}>
        <StickerSlot pet="puppy" active={p.playing} playbackRate={1.2} loopStart={0.9} loopEnd={6.6} className="h-auto w-[150px] sm:w-[170px]" />
      </div>
      <div className={`${BODY} justify-start`}>
        <span className="font-pet-mono text-[11px] font-bold text-pet-amber">{SCENE_UI.refill.tag}</span>
        <div className="origin-top scale-[0.92] sm:scale-[0.86]">
          <ExampleChat items={REFILL_NUDGE_CHAT} />
        </div>
      </div>
    </div>
  );
}

function SceneCare(p: SceneProps) {
  const ui = SCENE_UI.care;
  const rows = [ui.grooming, ui.vaccination];
  return (
    <div className={PANEL}>
      <div className={MEDIA}>
        <ShopStill alt="Freshly groomed Golden Retriever at the pet shop" />
      </div>
      <div className={BODY}>
        <div className="flex items-center justify-between">
          <span className="font-pet-mono text-[11px] font-bold text-pet-ink-muted">UPCOMING REMINDERS</span>
          <Icon name="bell" className="h-4 w-4 text-pet-coral-dark" />
        </div>
        {rows.map((r, i) => (
          <motion.div
            key={r.label}
            initial={false}
            animate={{ opacity: shown(p, 1.1 + i * 1.9) ? 1 : 0, x: shown(p, 1.1 + i * 1.9) ? 0 : 10 }}
            className="rounded-xl border-2 border-pet-ink bg-white p-2.5"
          >
            <p className={`font-pet-mono text-[10px] font-bold ${i === 0 ? "text-pet-amber" : "text-pet-violet"}`}>{r.label}</p>
            <p className="text-xs font-extrabold text-pet-ink">{r.text}</p>
          </motion.div>
        ))}
        <div className="flex items-center justify-between gap-2 rounded-xl bg-pet-ink px-3 py-2 text-[11px] font-bold text-white">
          <span>{ui.footer}</span>
          <span className="shrink-0 font-pet-mono text-pet-gold">{ui.footerTag}</span>
        </div>
      </div>
    </div>
  );
}

export const SCENE_VIEWS: Record<Scene["id"], (p: SceneProps) => React.ReactElement> = {
  desk: SceneDesk,
  profiles: SceneProfiles,
  bill: SceneBill,
  refill: SceneRefill,
  care: SceneCare,
};
