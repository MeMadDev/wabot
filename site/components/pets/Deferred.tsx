"use client";

import dynamic from "next/dynamic";
import type { ComponentProps } from "react";
import { PET_MEDIA } from "@/lib/pets";
import { useIdle, useMediaQuery, usePrefersReducedMotion } from "./hooks";

// The WebGL companions and stickers are code-split and mounted only once the page is
// idle, so they never compete with first paint. Under reduced motion they are never
// loaded; a static sprite stands in where one is part of the layout.

const HeroLedgeCompanions = dynamic(() => import("./HeroLedgeCompanions"), { ssr: false });
const PetCompanions = dynamic(() => import("./PetCompanions"), { ssr: false });
const ChromaKeyStickerVideo = dynamic(() => import("./ChromaKeyStickerVideo"), { ssr: false });

/** Pets on the hero photo rim (below 1440px; wider screens get the gutter companions). */
export function HeroCompanionsSlot() {
  const reduceMotion = usePrefersReducedMotion();
  const wide = useMediaQuery("(min-width: 1440px)");
  const idle = useIdle();
  if (wide) return null;
  if (reduceMotion) {
    return (
      <img
        src={PET_MEDIA.peekPuppy}
        alt=""
        aria-hidden="true"
        className="pointer-events-none absolute -top-[52px] left-3 z-30 h-auto w-[64px] select-none sm:-top-[60px] sm:left-4 sm:w-[74px]"
      />
    );
  }
  return idle ? <HeroLedgeCompanions /> : null;
}

/** Desktop gutter companions (decorative; nothing shown under reduced motion). */
export function PageCompanionsSlot() {
  const reduceMotion = usePrefersReducedMotion();
  const wide = useMediaQuery("(min-width: 1440px)");
  const idle = useIdle();
  if (reduceMotion || !wide || !idle) return null;
  return <PetCompanions />;
}

type StickerProps = ComponentProps<typeof ChromaKeyStickerVideo>;

/** A green-screen pet sticker; a still sprite until idle, and always under reduced motion. */
export function StickerSlot(props: StickerProps) {
  const reduceMotion = usePrefersReducedMotion();
  const idle = useIdle();
  if (reduceMotion || !idle) {
    return (
      <img
        src={props.pet === "kitten" ? PET_MEDIA.peekKitten : PET_MEDIA.peekPuppy}
        loading="lazy"
        alt=""
        aria-hidden="true"
        style={{ aspectRatio: props.pet === "kitten" ? "210 / 180" : "200 / 190" }}
        className={`${props.className ?? ""} object-contain`}
      />
    );
  }
  return <ChromaKeyStickerVideo {...props} />;
}
