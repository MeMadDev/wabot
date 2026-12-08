"use client";

import { useEffect, useRef, useState } from "react";
import { PET_MEDIA } from "@/lib/pets";
import { beginFrame, cacheFrames, createQuadProgram, getGL, mountCanvas, type FrameCache } from "./gl";
import { usePrefersReducedMotion } from "./hooks";

// Green-screen chroma key with fur despill.
const FRAG_SRC = `#version 300 es
precision highp float;

uniform sampler2D uTex;
uniform vec4 uCrop;   // xMin, yMin, xMax, yMax
uniform float uThresh;
uniform float uSmooth;
uniform float uSpill;

in vec2 vUv;
out vec4 outColor;

void main() {
  vec2 uv = mix(uCrop.xy, uCrop.zw, vUv);

  float edgeX = smoothstep(0.0, 0.03, vUv.x) * (1.0 - smoothstep(0.97, 1.0, vUv.x));
  float edgeY = smoothstep(0.0, 0.04, vUv.y) * (1.0 - smoothstep(0.985, 1.0, vUv.y));

  vec4 col = texture(uTex, clamp(uv, 0.0, 1.0));

  float maxRB = max(col.r * 0.96, col.b * 1.04);
  float greenDom = col.g - maxRB;
  float sat = max(col.r, max(col.g, col.b)) - min(col.r, min(col.g, col.b));
  float greenScreenMask = smoothstep(0.30, 0.54, col.g);
  float greenSignal = greenDom * smoothstep(0.05, 0.18, sat) * greenScreenMask;

  float keyAlpha = 1.0 - smoothstep(uThresh, uThresh + uSmooth, greenSignal);

  float spillExcess = max(0.0, col.g - max(col.r, col.b) * 0.96);
  if (spillExcess > 0.0) {
    float edgeFactor = mix(1.0, 0.42, keyAlpha);
    col.g -= spillExcess * clamp(uSpill * edgeFactor, 0.0, 1.0);
    col.r = min(1.0, col.r + spillExcess * 0.09 * edgeFactor);
  }

  float alpha = clamp(keyAlpha * edgeX * edgeY, 0.0, 1.0);
  alpha = smoothstep(0.05, 0.94, alpha);

  outColor = vec4(col.rgb * alpha, alpha);
}
`;

type ClipKey = "walk" | "sitDown" | "sitIdle";
export type StageClip = ClipKey | "standUp";

const CLIPS: Record<ClipKey, string> = {
  walk: PET_MEDIA.catWalk,
  sitDown: PET_MEDIA.catSitDown,
  sitIdle: PET_MEDIA.catSitIdle,
};
const WALK_LOOP = { start: 0.05, end: 3.25 };
const CLIP_KEYS = Object.keys(CLIPS) as ClipKey[];

/**
 * One WebGL2 chroma-key stage switching between the walk, sit-down and sit-idle
 * kitten clips, plus a stand-up played from cached reverse sit-down frames.
 */
export default function CompanionKittenStage({
  clip = "walk",
  active = false,
  flipX = false,
  playbackRate = 1.25,
  onSitDownSettled,
  onStandUpSettled,
  className = "",
}: {
  clip?: StageClip;
  active?: boolean;
  flipX?: boolean;
  playbackRate?: number;
  onSitDownSettled?: () => void;
  onStandUpSettled?: () => void;
  className?: string;
}) {
  const reduceMotion = usePrefersReducedMotion();
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const videos = useRef<Record<ClipKey, HTMLVideoElement | null>>({ walk: null, sitDown: null, sitIdle: null });
  const reverseFrames = useRef<ImageBitmap[]>([]);
  const standUpProgress = useRef(0);
  const standUpSettled = useRef(false);
  const sitDownSettled = useRef(false);
  const clipRef = useRef<StageClip>(clip);
  const activeRef = useRef(active);
  const rateRef = useRef(playbackRate);
  const onSitDownRef = useRef(onSitDownSettled);
  const onStandUpRef = useRef(onStandUpSettled);
  const [fallback, setFallback] = useState(false);

  // The canvas is created per effect run (see mountCanvas); keep its class + flip in sync.
  const hostRef = useRef<HTMLSpanElement>(null);
  const classRef = useRef(className);
  const flipRef = useRef(flipX);
  useEffect(() => {
    classRef.current = className;
    flipRef.current = flipX;
    const canvas = canvasRef.current;
    if (!canvas) return;
    canvas.className = className;
    canvas.style.transform = flipX ? "scaleX(-1)" : "";
  }, [className, flipX]);

  useEffect(() => {
    onSitDownRef.current = onSitDownSettled;
    onStandUpRef.current = onStandUpSettled;
  }, [onSitDownSettled, onStandUpSettled]);

  useEffect(() => {
    const prevClip = clipRef.current;
    const wasActive = activeRef.current;
    clipRef.current = clip;
    activeRef.current = active && !reduceMotion;
    rateRef.current = Math.max(0.5, Math.min(3, playbackRate));
    if (reduceMotion) return;

    if (clip === "standUp" && (prevClip !== "standUp" || !wasActive)) {
      standUpProgress.current = 0;
      standUpSettled.current = false;
    }

    for (const key of CLIP_KEYS) {
      const vid = videos.current[key];
      if (!vid) continue;
      if (key === clip && activeRef.current) {
        if (key !== prevClip || !wasActive) {
          if (key === "walk") vid.currentTime = WALK_LOOP.start;
          else if (key === "sitDown") {
            sitDownSettled.current = false;
            vid.currentTime = 0;
          } else vid.currentTime = 0.08;
        }
        vid.playbackRate = rateRef.current;
        vid.play().catch(() => {});
      } else {
        vid.pause();
        if (key === "sitIdle" && clip === "sitDown") vid.currentTime = 0.08;
      }
    }
  }, [active, clip, playbackRate, reduceMotion]);

  useEffect(() => {
    if (reduceMotion) return;
    const host = hostRef.current;
    if (!host) return;
    const canvas = mountCanvas(host, 320, 209, classRef.current);
    canvas.style.transform = flipRef.current ? "scaleX(-1)" : "";
    canvasRef.current = canvas;
    const gl = getGL(canvas);
    const q = gl && createQuadProgram(gl, FRAG_SRC);
    if (!gl || !q) {
      canvas.remove();
      canvasRef.current = null;
      setFallback(true);
      return;
    }

    const uCrop = q.uniform("uCrop");
    const uThresh = q.uniform("uThresh");
    const uSmooth = q.uniform("uSmooth");
    const uSpill = q.uniform("uSpill");

    let destroyed = false;
    let raf = 0;
    let lastTime = performance.now();

    // Cache 20 frames across the sit-down motion so standing up plays smoothly in reverse.
    // Without the cache the stand-up shows the sit-idle clip instead.
    let cache: FrameCache | null = null;
    const warmTimer = window.setTimeout(() => {
      cache = cacheFrames(CLIPS.sitDown, (duration) => {
        const maxEnd = Math.min(4.35, (duration || 7) - 0.5);
        return Array.from({ length: 20 }, (_, i) => 0.05 + (i / 19) * (maxEnd - 0.05));
      });
      cache.frames.then((frames) => {
        if (destroyed) frames.forEach((b) => b.close());
        else if (frames.length > 0) reverseFrames.current = frames;
      });
    }, 450);

    const render = (now: number) => {
      if (destroyed) return;
      raf = window.requestAnimationFrame(render);
      const dt = Math.min(0.05, (now - lastTime) * 0.001);
      lastTime = now;
      if (!activeRef.current) return;

      const key = clipRef.current;
      let frame: TexImageSource | null = null;

      if (key === "standUp") {
        const rev = reverseFrames.current;
        standUpProgress.current = Math.min(1, standUpProgress.current + dt / 0.62);
        if (rev.length > 2) {
          frame = rev[Math.max(0, Math.round((1 - standUpProgress.current) * (rev.length - 1)))];
        } else {
          const vid = videos.current.sitIdle;
          if (vid && vid.readyState >= vid.HAVE_CURRENT_DATA) {
            frame = vid;
          }
        }
        if (!standUpSettled.current && standUpProgress.current >= 1) {
          standUpSettled.current = true;
          onStandUpRef.current?.();
        }
      } else {
        const vid = videos.current[key];
        if (!vid || vid.readyState < vid.HAVE_CURRENT_DATA) return;
        if (key === "walk") {
          if (vid.currentTime >= WALK_LOOP.end) vid.currentTime = WALK_LOOP.start;
        } else if (key === "sitDown") {
          const targetEnd = Math.min(4.45, (vid.duration || 7) - 0.5);
          if (!sitDownSettled.current && vid.currentTime >= targetEnd) {
            sitDownSettled.current = true;
            onSitDownRef.current?.();
          }
        }
        frame = vid;
      }
      if (!frame) return;

      beginFrame(gl, canvas, q);
      gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, false);
      gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, frame);
      gl.uniform4f(uCrop, 0.2, 0.12, 0.86, 0.885);
      gl.uniform1f(uThresh, 0.058);
      gl.uniform1f(uSmooth, 0.115);
      gl.uniform1f(uSpill, 0.98);
      q.draw(canvas);
    };
    raf = window.requestAnimationFrame(render);

    const cached = reverseFrames;
    return () => {
      destroyed = true;
      window.clearTimeout(warmTimer);
      cache?.cancel();
      window.cancelAnimationFrame(raf);
      cached.current.forEach((b) => b.close());
      cached.current = [];
      q.dispose();
      canvas.remove();
      canvasRef.current = null;
    };
  }, [reduceMotion]);

  const flip = flipX ? { transform: "scaleX(-1)" } : undefined;

  if (fallback || reduceMotion) {
    return <img src={PET_MEDIA.sitKitten} alt="" aria-hidden="true" style={flip} className={`${className} object-contain`} />;
  }

  return (
    <div className="pointer-events-none relative">
      {CLIP_KEYS.map((key) => (
        <video
          key={key}
          ref={(el) => {
            videos.current[key] = el;
          }}
          src={CLIPS[key]}
          muted
          playsInline
          preload="auto"
          loop={key !== "sitDown"}
          aria-hidden="true"
          className="pointer-events-none fixed -top-4 -left-4 h-2 w-2 opacity-[0.001]"
        />
      ))}
      <span ref={hostRef} className="contents" />
    </div>
  );
}
