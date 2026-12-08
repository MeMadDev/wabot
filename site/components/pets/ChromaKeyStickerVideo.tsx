"use client";

import { useEffect, useRef, useState } from "react";
import { PET_MEDIA } from "@/lib/pets";
import { beginFrame, cacheFrames, createQuadProgram, getGL, mountCanvas, type FrameCache } from "./gl";
import { usePrefersReducedMotion } from "./hooks";

// Green-dominance chroma key with despill and a garbage matte for the cat clip's glass rim.
const FRAG_SRC = `#version 300 es
precision highp float;

uniform sampler2D uTex;
uniform int uPetType;      // 0 = dog-sticker, 1 = cat-sticker
uniform vec4 uCrop;        // xMin, yMin, xMax, yMax
uniform float uThresh;     // green dominance cutoff
uniform float uSmooth;     // edge feather band
uniform float uSpill;      // green bounce suppression
uniform float uSpillRef;   // spill starts where G exceeds max(R, B) * uSpillRef (lower = harder)

in vec2 vUv;
out vec4 outColor;

void main() {
  // Remap canvas UV to tight cropped region of the 16:9 studio green screen
  vec2 uv = mix(uCrop.xy, uCrop.zw, vUv);

  // Soft outer vignette pad so cropped edges feather gently instead of cutting hard lines
  float edgeX = smoothstep(0.0, 0.04, vUv.x) * (1.0 - smoothstep(0.95, 1.0, vUv.x));
  float edgeY = smoothstep(0.0, 0.04, vUv.y) * (1.0 - smoothstep(0.86, 1.0, vUv.y));

  vec4 col = texture(uTex, clamp(uv, 0.0, 1.0));
  float luma = dot(col.rgb, vec3(0.299, 0.587, 0.114));

  // Cat sticker: cleanly drop curved black glass rim & left reflection while keeping bright white paws & ginger fur
  float matteMask = 1.0;
  if (uPetType == 1) {
    float glassLineX = mix(0.220, 0.330, pow(uv.y, 1.32));
    // Nothing from the kitten ever enters upper-left above y=0.33, x<0.31 -> erase upper black bar completely
    float upperLeftClear = (uv.y < 0.33) ? smoothstep(0.285, 0.315, uv.x) : 1.0;
    // Below y=0.33, drop dark neutral glass rim left of glassLineX+0.04 while keeping white paws (luma>0.46) & ginger fur (sat>0.18)
    float localSat = max(col.r, max(col.g, col.b)) - min(col.r, min(col.g, col.b));
    float isNeutralDark = (1.0 - smoothstep(0.24, 0.44, luma)) * (1.0 - smoothstep(0.10, 0.22, localSat));
    float leftClean = smoothstep(glassLineX - 0.004, glassLineX + 0.022, uv.x);
    float darkBarZone = 1.0 - smoothstep(glassLineX + 0.02, glassLineX + 0.07, uv.x);
    matteMask = upperLeftClear * leftClean * (1.0 - isNeutralDark * darkBarZone);
  }

  // Green screen extraction: green-channel dominance over max(R, B)
  // Ginger fur (R>G>B), golden fur (R>G>B), white toes (R≈G≈B), dark brown eyes have <= ~0.02 green dominance.
  float maxRB = max(col.r * 0.96, col.b * 1.02);
  float greenDom = col.g - maxRB;

  // Also factor saturation so pale gray/white shadows aren't keyed out
  float sat = max(col.r, max(col.g, col.b)) - min(col.r, min(col.g, col.b));
  float greenSignal = greenDom * smoothstep(0.04, 0.16, sat);

  float keyAlpha = 1.0 - smoothstep(uThresh, uThresh + uSmooth, greenSignal);

  // Tiny green collar guard on cat-sticker neck so zero transparent gap appears under chin
  if (uPetType == 1) {
    float collarZone = 1.0 - smoothstep(0.03, 0.085, length((uv - vec2(0.515, 0.415)) / vec2(0.9, 1.15)));
    if (collarZone > 0.05 && keyAlpha < 0.95) {
      keyAlpha = mix(keyAlpha, 1.0, collarZone);
      col.g = min(col.g, mix(col.g, col.r * 0.86, collarZone));
    }
  }

  // Color despill: neutralize green bounce light along fluffy fur perimeter & paw whiskers
  float spillExcess = max(0.0, col.g - max(col.r, col.b) * uSpillRef);
  if (spillExcess > 0.0) {
    float edgeFactor = mix(1.0, 0.45, keyAlpha);
    col.g -= spillExcess * clamp(uSpill * edgeFactor, 0.0, 1.0);
    // Slightly warm neutralized perimeter fur so edges stay golden/white instead of gray
    col.r = min(1.0, col.r + spillExcess * 0.10 * edgeFactor);
  }

  float alpha = clamp(keyAlpha * matteMask * edgeX * edgeY, 0.0, 1.0);
  // Subtle crisp contrast floor on fringe to remove faint green screen haze
  alpha = smoothstep(0.06, 0.94, alpha);

  outColor = vec4(col.rgb * alpha, alpha);
}
`;

const STICKERS = {
  puppy: {
    src: PET_MEDIA.dogSticker,
    still: PET_MEDIA.peekPuppy,
    width: 200,
    height: 190,
    posedAt: 1.9,
    crop: [0.25, 0.08, 0.78, 0.96],
    thresh: 0.055,
    smooth: 0.125,
    spill: 1,
    spillRef: 0.9,
  },
  kitten: {
    src: PET_MEDIA.catSticker,
    still: PET_MEDIA.peekKitten,
    width: 210,
    height: 180,
    posedAt: 1.4,
    crop: [0.2, 0.04, 0.98, 0.92],
    thresh: 0.052,
    smooth: 0.115,
    spill: 0.92,
    spillRef: 0.98,
  },
} as const;

/**
 * A green-screen pet clip rendered as a transparent WebGL2 sticker. Plays while
 * `active` (scrolling/sliding), pauses on its current pose otherwise, and scrubs
 * backwards from cached frames when `direction` is -1.
 */
export default function ChromaKeyStickerVideo({
  pet = "puppy",
  active = false,
  direction = 1,
  playbackRate = 1.25,
  loopStart = 0,
  loopEnd = 6.8,
  className = "",
}: {
  pet?: keyof typeof STICKERS;
  active?: boolean;
  direction?: number;
  playbackRate?: number;
  loopStart?: number;
  loopEnd?: number;
  className?: string;
}) {
  const reduceMotion = usePrefersReducedMotion();
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const videoRef = useRef<HTMLVideoElement>(null);
  const activeRef = useRef(active);
  const dirRef = useRef(direction >= 0 ? 1 : -1);
  const prevDirRef = useRef(direction >= 0 ? 1 : -1);
  const rateRef = useRef(playbackRate);
  const rangeRef = useRef({ start: loopStart, end: loopEnd });
  const reverseFrames = useRef<ImageBitmap[]>([]);
  const reverseIndex = useRef(0);
  const needsDraw = useRef(true);
  const seekClock = useRef(0);
  const [fallback, setFallback] = useState(false);
  const cfg = STICKERS[pet];

  // The canvas is created per effect run (see mountCanvas); keep its class in sync.
  const hostRef = useRef<HTMLSpanElement>(null);
  const classRef = useRef(className);
  useEffect(() => {
    classRef.current = className;
    if (canvasRef.current) canvasRef.current.className = className;
  }, [className]);

  useEffect(() => {
    const nextDir = direction >= 0 ? 1 : -1;
    const prevDir = prevDirRef.current;
    prevDirRef.current = nextDir;
    activeRef.current = active && !reduceMotion;
    dirRef.current = nextDir;
    rateRef.current = Math.max(0.5, Math.min(2.5, playbackRate));
    rangeRef.current = { start: loopStart, end: loopEnd };
    needsDraw.current = true;

    const video = videoRef.current;
    if (!video || reduceMotion) return;
    const span = Math.max(0.2, loopEnd - loopStart);
    const frames = reverseFrames.current;
    if (nextDir < 0 && prevDir > 0 && frames.length > 1) {
      const progress = Math.max(0, Math.min(1, (video.currentTime - loopStart) / span));
      reverseIndex.current = Math.round(progress * (frames.length - 1));
    } else if (nextDir > 0 && prevDir < 0 && frames.length > 1) {
      video.currentTime = loopStart + (reverseIndex.current / (frames.length - 1)) * span;
    }

    if (activeRef.current && nextDir > 0) {
      if (video.currentTime < loopStart || video.currentTime > loopEnd) video.currentTime = loopStart;
      video.playbackRate = rateRef.current;
      video.play().catch(() => {});
    } else {
      video.pause();
    }
  }, [active, direction, loopEnd, loopStart, playbackRate, reduceMotion]);

  useEffect(() => {
    if (reduceMotion) return;
    const host = hostRef.current;
    const video = videoRef.current;
    if (!host || !video) return;
    const canvas = mountCanvas(host, cfg.width, cfg.height, classRef.current);
    canvasRef.current = canvas;
    const gl = getGL(canvas);
    const q = gl && createQuadProgram(gl, FRAG_SRC);
    if (!gl || !q) {
      canvas.remove();
      canvasRef.current = null;
      setFallback(true);
      return;
    }

    const uPetType = q.uniform("uPetType");
    const uCrop = q.uniform("uCrop");
    const uSpillRef = q.uniform("uSpillRef");
    const uThresh = q.uniform("uThresh");
    const uSmooth = q.uniform("uSmooth");
    const uSpill = q.uniform("uSpill");

    let destroyed = false;
    let raf = 0;
    let reverseTick = 0;
    let lastTime = performance.now();

    // Cache ~28 frames across the loop so reverse scrubbing never stutters on I-frame decodes.
    let cache: FrameCache | null = null;
    const warmTimer = window.setTimeout(() => {
      const { start, end } = rangeRef.current;
      let from = 0;
      let to = 0;
      cache = cacheFrames(cfg.src, (duration) => {
        to = Math.min(end, duration || 6.8);
        from = Math.max(0.15, Math.min(start, to - 0.5));
        return Array.from({ length: 28 }, (_, i) => from + (i / 27) * (to - from));
      });
      cache.frames.then((frames) => {
        if (destroyed) {
          frames.forEach((b) => b.close());
          return;
        }
        if (frames.length === 0) return;
        reverseFrames.current = frames;
        const progress = Math.max(0, Math.min(1, (video.currentTime - from) / Math.max(0.2, to - from)));
        reverseIndex.current = Math.round(progress * (frames.length - 1));
      });
    }, 350);

    const onLoaded = () => {
      if (!destroyed && video.readyState >= 1) {
        video.currentTime = cfg.posedAt;
        needsDraw.current = true;
      }
    };
    const onSeeked = () => {
      if (!destroyed) needsDraw.current = true;
    };
    video.addEventListener("loadeddata", onLoaded);
    video.addEventListener("seeked", onSeeked);

    const render = (now: number) => {
      if (destroyed) return;
      raf = window.requestAnimationFrame(render);
      const dt = Math.min(0.05, (now - lastTime) * 0.001);
      lastTime = now;
      const isActive = activeRef.current;
      const dir = dirRef.current;
      if (!isActive && !needsDraw.current) return;

      let frame: TexImageSource | null = null;
      const frames = reverseFrames.current;
      if (dir < 0 && frames.length > 4) {
        if (isActive) {
          reverseTick += dt * 18 * rateRef.current;
          if (reverseTick >= 1) {
            const step = Math.floor(reverseTick);
            reverseTick -= step;
            reverseIndex.current = (reverseIndex.current - step + frames.length) % frames.length;
          }
        }
        frame = frames[reverseIndex.current];
      } else if (video.readyState >= video.HAVE_CURRENT_DATA) {
        const { start, end } = rangeRef.current;
        if (isActive && dir > 0) {
          if (video.currentTime >= end) video.currentTime = start;
        } else if (isActive && dir < 0) {
          seekClock.current += dt;
          if (seekClock.current >= 0.09) {
            seekClock.current = 0;
            video.currentTime = video.currentTime <= start + 0.08 ? end : video.currentTime - 0.09;
          }
        }
        frame = video;
      }
      if (!frame) return;
      needsDraw.current = false;

      beginFrame(gl, canvas, q);
      gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, false);
      gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, frame);
      gl.uniform1i(uPetType, pet === "kitten" ? 1 : 0);
      gl.uniform4f(uCrop, cfg.crop[0], cfg.crop[1], cfg.crop[2], cfg.crop[3]);
      gl.uniform1f(uThresh, cfg.thresh);
      gl.uniform1f(uSmooth, cfg.smooth);
      gl.uniform1f(uSpill, cfg.spill);
      gl.uniform1f(uSpillRef, cfg.spillRef);
      q.draw(canvas);
    };
    raf = window.requestAnimationFrame(render);

    const cached = reverseFrames;
    return () => {
      destroyed = true;
      window.clearTimeout(warmTimer);
      cache?.cancel();
      window.cancelAnimationFrame(raf);
      video.removeEventListener("loadeddata", onLoaded);
      video.removeEventListener("seeked", onSeeked);
      cached.current.forEach((b) => b.close());
      cached.current = [];
      q.dispose();
      canvas.remove();
      canvasRef.current = null;
    };
  }, [cfg, pet, reduceMotion]);

  if (fallback || reduceMotion) {
    return <img src={cfg.still} alt="" aria-hidden="true" className={className} />;
  }

  return (
    <div className="relative">
      <video
        ref={videoRef}
        src={cfg.src}
        muted
        playsInline
        preload="auto"
        loop
        aria-hidden="true"
        className="pointer-events-none fixed -top-4 -left-4 h-2 w-2 opacity-[0.001]"
      />
      <span ref={hostRef} className="contents" />
    </div>
  );
}
