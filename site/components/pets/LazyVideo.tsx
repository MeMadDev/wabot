"use client";

import Image from "next/image";
import { useEffect, useRef, useState } from "react";
import { useIdle, usePrefersReducedMotion } from "./hooks";

/**
 * Poster-first muted loop. The poster renders on the server (the hero's is the LCP
 * image); the MP4 is only attached once the clip scrolls into view (preload="none")
 * and pauses again when it leaves. Reduced motion = poster only, no video at all.
 */
export default function LazyVideo({
  src,
  poster,
  alt,
  className = "h-full w-full object-cover",
  shouldPlay = true,
  priority = false,
  sizes = "(min-width: 1024px) 40vw, 100vw",
}: {
  src: string;
  poster: string;
  alt: string;
  className?: string;
  /** Extra gate on top of visibility (e.g. the walkthrough's Play state). */
  shouldPlay?: boolean;
  /** Above-the-fold: preload the poster and wait for idle before fetching the clip. */
  priority?: boolean;
  sizes?: string;
}) {
  const reduceMotion = usePrefersReducedMotion();
  const idle = useIdle();
  const hostRef = useRef<HTMLDivElement>(null);
  const videoRef = useRef<HTMLVideoElement>(null);
  const [inView, setInView] = useState(false);
  const [attached, setAttached] = useState(false);
  const [ready, setReady] = useState(false);

  useEffect(() => {
    const el = hostRef.current;
    if (!el || reduceMotion) return;
    const io = new IntersectionObserver(([entry]) => setInView(Boolean(entry?.isIntersecting)), {
      rootMargin: "200px 0px",
    });
    io.observe(el);
    return () => io.disconnect();
  }, [reduceMotion]);

  const wantsPlay = !reduceMotion && inView && shouldPlay && (!priority || idle);

  useEffect(() => {
    if (wantsPlay) setAttached(true);
  }, [wantsPlay]);

  useEffect(() => {
    const video = videoRef.current;
    if (!video || !attached) return;
    if (wantsPlay) {
      video.play().catch(() => {});
    } else {
      video.pause();
    }
  }, [attached, wantsPlay]);

  return (
    <div ref={hostRef} className="relative h-full w-full overflow-hidden">
      <Image
        src={poster}
        alt={alt}
        fill
        sizes={sizes}
        priority={priority}
        unoptimized
        className={`${className} transition-opacity duration-300 ${ready ? "opacity-0" : "opacity-100"}`}
      />
      {!reduceMotion && attached && (
        <video
          ref={videoRef}
          src={src}
          poster={poster}
          muted
          loop
          playsInline
          preload="none"
          aria-hidden="true"
          onLoadedData={() => setReady(true)}
          className={`absolute inset-0 ${className} transition-opacity duration-300 ${ready ? "opacity-100" : "opacity-0"}`}
        />
      )}
    </div>
  );
}
