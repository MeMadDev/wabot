"use client";

import { AnimatePresence, motion, useReducedMotion } from "framer-motion";
import PhoneFrame from "./PhoneFrame";
import type { StoreScript } from "./scenarios";

// StorefrontDemo — the customer side of the Website pillar: a SmartSeller
// storefront on the demo phone that quietly takes a paid order while you watch.
// The shop is Indian Block Print — the founder's real saree store — so the
// product cards carry REAL photos (self-hosted /demo/*.webp, 360×540, lazy,
// width/height set so there's no CLS). Driven by the parent timeline `step`:
//   event 0 → product quick-view sheet slides up
//   event 1 → added to cart (badge ticks, "In cart ✓")
//   event 2 → checkout summary
//   event 3 → "Order confirmed · paid" (the dashboard outcome lands in sync)
// Absorbs the old standalone StorefrontMock sub-band into the pillar tab — same
// product-card design, now inside the hero phone family. Sheet stages stay
// mounted (display:none) so the copy is in the SSR markup; reduced motion
// renders the final confirmed state statically. PhoneFrame runs in `fill` mode:
// the browser strip + shop header are fixed chrome and the grid area flexes, so
// this phone is pixel-identical in height to every other Showcase phone.

const BRAND_GRAD = "linear-gradient(135deg,#5448d9,#7b42e5)";

function SheetStage({
  on,
  reduced,
  children,
}: {
  on: boolean;
  reduced: boolean | null;
  children: React.ReactNode;
}) {
  return (
    <motion.div
      initial={reduced ? false : { opacity: 0, y: 10 }}
      animate={on ? { opacity: 1, y: 0 } : {}}
      transition={{ duration: 0.3, ease: [0.22, 1, 0.36, 1] }}
      style={on ? undefined : { display: "none" }}
    >
      {children}
    </motion.div>
  );
}

export default function StorefrontDemo({
  store,
  step,
  loop = 0,
}: {
  store: StoreScript;
  step: number;
  /** Timeline loop counter — screen content keyed on it so the wrap crossfades. */
  loop?: number;
}) {
  const reduced = useReducedMotion();
  const viewing = step >= 1; // quick-view open
  const added = step >= 2; // in the cart
  const checkout = step >= 3; // checkout summary
  const confirmed = step >= 4; // paid ✓

  const featured = store.items[store.featured];

  return (
    <PhoneFrame fill>
      {/* Browser status strip — the "your own address" point, made visible */}
      <div className="flex shrink-0 items-center justify-between bg-slate-50 px-5 py-2 text-[9px] font-medium text-slate-400">
        <span>9:41</span>
        <span className="truncate">🔒 {store.url}</span>
      </div>

      {/* flex-1 inside the fixed-height frame — the bottom sheet keeps the
          story readable whatever height the frame hands this area. */}
      <div className="relative min-h-0 flex-1 overflow-hidden">
        <AnimatePresence mode="wait" initial={false}>
        <motion.div
          key={loop}
          initial={reduced ? false : { opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={reduced ? undefined : { opacity: 0 }}
          transition={{ duration: 0.35, ease: "easeOut" }}
          className="flex h-full flex-col"
        >
          {/* Shop header */}
          <div className="flex shrink-0 items-center justify-between gap-3 bg-gradient-to-br from-indigo-50 to-violet-50 px-4 py-3">
            <div className="min-w-0">
              <p className="truncate text-sm font-extrabold text-slate-900">{store.shopName}</p>
              <p className="truncate text-[10px] text-slate-500">{store.tagline}</p>
            </div>
            {/* Cart */}
            <span className="relative grid h-8 w-8 shrink-0 place-items-center rounded-lg border border-slate-200 bg-white text-slate-500 shadow-sm">
              <svg viewBox="0 0 24 24" className="h-4 w-4" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
                <path d="M6 7h12l-1.5 12h-9L6 7z" />
                <path d="M9 7a3 3 0 0 1 6 0" />
              </svg>
              {added && (
                <motion.span
                  key="badge"
                  initial={reduced ? false : { scale: 0, opacity: 0 }}
                  animate={{ scale: 1, opacity: 1 }}
                  transition={{ type: "spring", stiffness: 500, damping: 22 }}
                  className="absolute -right-1.5 -top-1.5 grid h-4 w-4 place-items-center rounded-full text-[9px] font-bold text-white"
                  style={{ backgroundImage: BRAND_GRAD }}
                >
                  1
                </motion.span>
              )}
            </span>
          </div>

          {/* Product grid — real Indian Block Print photos; cropped landscape
              (the full portrait shot shows in the quick-view thumb) */}
          <div className="grid min-h-0 flex-1 grid-cols-2 content-start gap-2 overflow-hidden px-3 py-3">
            {store.items.map((it, i) => {
              const isFeatured = i === store.featured;
              const highlight = isFeatured && viewing;
              return (
                <motion.div
                  key={it.name}
                  animate={isFeatured && added && !reduced ? { scale: [1, 1.04, 1] } : { scale: 1 }}
                  transition={{ duration: 0.45 }}
                  className={`overflow-hidden rounded-xl border bg-white shadow-sm ${
                    highlight ? "border-[#bcaef2]" : "border-slate-100"
                  }`}
                >
                  {/* eslint-disable-next-line @next/next/no-img-element */}
                  <img
                    src={it.image}
                    alt={it.alt}
                    width={360}
                    height={540}
                    loading="lazy"
                    className="aspect-[4/3] w-full bg-slate-100 object-cover object-[center_22%]"
                  />
                  <div className="p-2">
                    <div className="truncate text-[10.5px] font-semibold text-slate-800">{it.name}</div>
                    <div className="mt-0.5 flex items-center justify-between gap-1">
                      <span className="text-[10.5px] font-bold text-[#5a3fd8]">{it.price}</span>
                      {isFeatured && added && (
                        <span className="text-[8.5px] font-semibold text-slate-400">In cart ✓</span>
                      )}
                    </div>
                  </div>
                </motion.div>
              );
            })}
          </div>

          {/* Bottom sheet — quick view → checkout → confirmation */}
          <motion.div
            initial={false}
            animate={viewing ? { y: 0 } : { y: "112%" }}
            transition={reduced ? { duration: 0 } : { duration: 0.45, ease: [0.22, 1, 0.36, 1] }}
            className="absolute inset-x-2 bottom-2 rounded-2xl border border-slate-200 bg-white p-3.5 shadow-2xl shadow-slate-900/15"
          >
            <div className="mx-auto mb-2.5 h-1 w-8 rounded-full bg-slate-200" aria-hidden />

            {/* Stage 1 — product quick view → added */}
            <SheetStage on={viewing && !checkout} reduced={reduced}>
              <div className="flex items-center gap-3">
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img
                  src={featured.image}
                  alt={featured.alt}
                  width={360}
                  height={540}
                  loading="lazy"
                  className="h-14 w-12 shrink-0 rounded-xl bg-slate-100 object-cover object-[center_20%]"
                />
                <div className="min-w-0 flex-1">
                  <p className="truncate text-[12.5px] font-bold text-slate-900">{featured.name}</p>
                  <p className="text-[10.5px] text-slate-500">{store.variant}</p>
                </div>
                <span className="text-[13px] font-bold text-[#5a3fd8]">{featured.price}</span>
              </div>
              <div className="mt-3 h-9">
                {!added ? (
                  <motion.span
                    className="flex h-9 items-center justify-center rounded-lg text-[11.5px] font-bold text-white"
                    style={{ backgroundImage: BRAND_GRAD }}
                    animate={reduced ? undefined : { scale: [1, 1.02, 1] }}
                    transition={{ duration: 1.4, repeat: Infinity }}
                  >
                    Add to cart
                  </motion.span>
                ) : (
                  <motion.span
                    initial={reduced ? false : { opacity: 0, scale: 0.95 }}
                    animate={{ opacity: 1, scale: 1 }}
                    transition={{ duration: 0.25 }}
                    className="flex h-9 items-center justify-center gap-1.5 rounded-lg border border-[#d8d3f7] bg-[#f3f1fd] text-[11.5px] font-bold text-[#5a3fd8]"
                  >
                    Added to cart ✓
                  </motion.span>
                )}
              </div>
            </SheetStage>

            {/* Stage 2 — checkout summary */}
            <SheetStage on={checkout && !confirmed} reduced={reduced}>
              <p className="text-[9px] font-semibold uppercase tracking-wider text-slate-400">Checkout</p>
              <div className="mt-2 space-y-1.5 text-[11.5px]">
                <div className="flex items-center justify-between text-slate-700">
                  <span className="truncate">{featured.name} ×1</span>
                  <span className="font-semibold">{featured.price}</span>
                </div>
                <div className="flex items-center justify-between text-slate-500">
                  <span>Delivery</span>
                  <span>Free</span>
                </div>
                <div className="flex items-center justify-between border-t border-slate-100 pt-1.5 font-bold text-slate-900">
                  <span>Total</span>
                  <span>{store.total}</span>
                </div>
              </div>
              <motion.span
                className="mt-2.5 flex h-9 items-center justify-center rounded-lg text-[11.5px] font-bold text-white"
                style={{ backgroundImage: BRAND_GRAD }}
                animate={reduced ? undefined : { scale: [1, 1.02, 1] }}
                transition={{ duration: 1.4, repeat: Infinity }}
              >
                Pay {store.total} · UPI / Cards
              </motion.span>
            </SheetStage>

            {/* Stage 3 — order confirmed · paid */}
            <SheetStage on={confirmed} reduced={reduced}>
              <div className="flex items-center gap-3">
                <span
                  className="grid h-10 w-10 shrink-0 place-items-center rounded-full text-white"
                  style={{ backgroundImage: BRAND_GRAD }}
                >
                  <svg viewBox="0 0 24 24" className="h-5 w-5" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
                    <path d="M20 6 9 17l-5-5" />
                  </svg>
                </span>
                <div className="min-w-0">
                  <p className="text-[13px] font-bold text-slate-900">{store.confirmTitle}</p>
                  <p className="text-[11px] text-slate-500">{store.confirmSub}</p>
                </div>
              </div>
              <p className="mt-2.5 rounded-lg bg-slate-50 px-2.5 py-1.5 text-center text-[10.5px] text-slate-500">
                💬 {store.confirmNote}
              </p>
            </SheetStage>
          </motion.div>
        </motion.div>
        </AnimatePresence>
      </div>
    </PhoneFrame>
  );
}
