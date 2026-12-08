"use client";

import { useEffect, useRef, useState } from "react";
import { PET_MEDIA } from "@/lib/pets";
import { beginFrame, createQuadProgram, getGL, mountCanvas } from "./gl";
import { usePrefersReducedMotion } from "./hooks";

export type Listener<T extends unknown[]> = (...args: T) => void;
export type Subscribe<T extends unknown[]> = (listener: Listener<T>) => () => void;

// Depth-map + breathing + paw push/pull + blink + gaze shader over a still sprite.
const FRAG_SRC = `#version 300 es
precision highp float;

uniform sampler2D uTex;
uniform float uTime;
uniform vec2 uLook;       // pointer/tap direction [-1..1]
uniform vec2 uForce;      // push/pull force: x>0 right, y>0 up [-1..1]
uniform float uBlink;     // 0 = open, 1 = closed
uniform float uTap;       // decaying tap excitement [0..1]
uniform int uPetType;     // 0 = puppy, 1 = side kitten
uniform float uActionMode; // >0.5 active pull/push articulated paw reach [0..1]

in vec2 vUv;
out vec4 outColor;

float ellipseDist(vec2 p, vec2 c, vec2 r) {
  return length((p - c) / r);
}

float computeDepth(vec2 uv) {
  if (uPetType == 0) {
    float nose = exp(-dot((uv - vec2(0.51, 0.47)) / vec2(0.16, 0.14), (uv - vec2(0.51, 0.47)) / vec2(0.16, 0.14)));
    float head = exp(-dot((uv - vec2(0.50, 0.36)) / vec2(0.32, 0.30), (uv - vec2(0.50, 0.36)) / vec2(0.32, 0.30)));
    float paws = exp(-dot((uv - vec2(0.50, 0.88)) / vec2(0.45, 0.16), (uv - vec2(0.50, 0.88)) / vec2(0.45, 0.16)));
    return clamp(0.18 + 0.48 * head + 0.34 * nose + 0.20 * paws, 0.0, 1.0);
  } else {
    float muzzle = exp(-dot((uv - vec2(0.34, 0.50)) / vec2(0.18, 0.16), (uv - vec2(0.34, 0.50)) / vec2(0.18, 0.16)));
    float head = exp(-dot((uv - vec2(0.47, 0.42)) / vec2(0.30, 0.28), (uv - vec2(0.47, 0.42)) / vec2(0.30, 0.28)));
    float paws = exp(-dot((uv - vec2(0.84, 0.68)) / vec2(0.20, 0.28), (uv - vec2(0.84, 0.68)) / vec2(0.20, 0.28)));
    return clamp(0.16 + 0.48 * head + 0.36 * muzzle + 0.18 * paws, 0.0, 1.0);
  }
}

void main() {
  vec2 uv = vUv;
  float effort = clamp(length(uForce), 0.0, 1.0);

  // 1. Subtle natural breathing on chest & paws (faster when exerting effort)
  float breathRate = 2.15 + effort * 1.6;
  float breath = sin(uTime * breathRate) * (0.007 + effort * 0.005);
  float chestMask = smoothstep(0.58, 0.92, uv.y);
  uv.y += breath * chestMask;
  uv.x += (uv.x - 0.5) * breath * 0.55 * chestMask;

  // 2. Paw push/pull gripping motion (paws actively tug/push along uForce)
  float pawMask = 0.0;
  if (uPetType == 0) {
    pawMask = smoothstep(0.68, 0.88, uv.y);
  } else {
    pawMask = smoothstep(0.66, 0.86, uv.x) * smoothstep(0.42, 0.60, uv.y);
  }
  // Rhythmic paw bracing ripple during active scroll/slide effort
  float pawGrip = 1.0 + sin(uTime * 15.0) * 0.22 * effort;
  uv.x -= uForce.x * 0.048 * pawMask * pawGrip;
  uv.y += uForce.y * 0.055 * pawMask * pawGrip;

  // 3. Body & head lean deeply into the push/pull direction
  float headMask = 1.0 - pawMask * 0.55;
  uv.x -= uForce.x * 0.042 * headMask;
  uv.y += uForce.y * 0.045 * headMask;

  // 4. Tap perk bounce
  uv.y += (uTap * 0.022) * (1.0 - smoothstep(0.65, 0.95, uv.y));

  // 5. Independent ears sweep back clearly during effort or perk on tap
  if (uPetType == 0) {
    float leftEar = (1.0 - smoothstep(0.16, 0.30, uv.x)) * smoothstep(0.12, 0.35, uv.y) * (1.0 - smoothstep(0.52, 0.68, uv.y));
    float rightEar = smoothstep(0.70, 0.84, uv.x) * smoothstep(0.12, 0.35, uv.y) * (1.0 - smoothstep(0.52, 0.68, uv.y));
    float earWave = sin(uTime * 2.8) * 0.007 + uTap * 0.018 - effort * 0.032;
    uv.y += earWave * (leftEar + rightEar);
    uv.x += (leftEar - rightEar) * (uTap * 0.014 + effort * 0.024);
  } else {
    float topEar = smoothstep(0.50, 0.72, uv.x) * (1.0 - smoothstep(0.05, 0.25, uv.y));
    float sideEar = (1.0 - smoothstep(0.12, 0.32, uv.x)) * (1.0 - smoothstep(0.10, 0.30, uv.y));
    float earTwitch = sin(uTime * 2.3) * 0.005 + uTap * 0.018 - effort * 0.028;
    uv.y += earTwitch * (topEar + sideEar);
  }

  // 6. 2.5D Depth-map head turn toward pointer/tap + forceful push/pull lean
  float depth = computeDepth(uv);
  vec2 combinedLook = clamp(uLook + uForce * 0.75, vec2(-1.0), vec2(1.0));
  vec2 headTurn = -combinedLook * (depth - 0.26) * vec2(0.048, 0.034);
  uv += headTurn;

  // 7. Determined brow furrow + cheek puff expression when pulling/pushing
  vec2 browCenter = (uPetType == 0) ? vec2(0.50, 0.255) : vec2(0.36, 0.355);
  float browDist = length((uv - browCenter) / vec2(0.18, 0.08));
  if (browDist < 1.0 && effort > 0.04) {
    float bw = smoothstep(1.0, 0.1, browDist);
    // Furrow pulls inner brow downward toward bridge of nose for determined effort face
    uv.y -= bw * effort * 0.026 * (1.0 - min(1.0, abs(uv.x - browCenter.x) * 4.0));
  }

  vec2 mouthCenter = (uPetType == 0) ? vec2(0.51, 0.59) : vec2(0.36, 0.56);
  float mouthDist = length((uv - mouthCenter) / vec2(0.17, 0.11));
  if (mouthDist < 1.0 && (effort > 0.03 || uTap > 0.03)) {
    float mWeight = smoothstep(1.0, 0.15, mouthDist);
    float puff = (effort * 0.024 + uTap * 0.010) * mWeight;
    uv.y += puff * 0.9;
    uv.x -= (uv.x - mouthCenter.x) * puff * 1.8;
  }

  if (uv.x < 0.0 || uv.x > 1.0 || uv.y < 0.0 || uv.y > 1.0) {
    outColor = vec4(0.0);
    return;
  }

  // 8. Real eye iris gaze shift inside eye sockets
  vec2 eyeL = (uPetType == 0) ? vec2(0.365, 0.285) : vec2(0.268, 0.415);
  vec2 eyeR = (uPetType == 0) ? vec2(0.645, 0.285) : vec2(0.482, 0.392);
  vec2 radL = (uPetType == 0) ? vec2(0.042, 0.040) : vec2(0.044, 0.044);
  vec2 radR = (uPetType == 0) ? vec2(0.042, 0.040) : vec2(0.055, 0.048);

  float dL = ellipseDist(uv, eyeL, radL);
  float dR = ellipseDist(uv, eyeR, radR);

  vec2 irisWarp = vec2(0.0);
  if (dL < 1.0) {
    irisWarp = -combinedLook * vec2(0.015, 0.011) * smoothstep(1.0, 0.25, dL);
  } else if (dR < 1.0) {
    irisWarp = -combinedLook * vec2(0.015, 0.011) * smoothstep(1.0, 0.25, dR);
  }

  vec4 col = texture(uTex, clamp(uv + irisWarp, 0.0, 1.0));

  // 9. Combine natural blink with expressive effort-squint (balanced ginger/golden lid tone)
  float squintAmount = effort * 0.74;
  float effectiveLid = max(uBlink, squintAmount);

  if (effectiveLid > 0.01 && (dL < 1.08 || dR < 1.08)) {
    bool isLeft = dL < dR;
    vec2 ec = isLeft ? eyeL : eyeR;
    vec2 er = isLeft ? radL : radR;
    float d = isLeft ? dL : dR;

    float inEye = 1.0 - smoothstep(0.86, 1.06, d);

    // Upper eyelid drops down angled inward for clear straining/focused effort expression
    float innerTilt = (isLeft ? (uv.x - ec.x) : (ec.x - uv.x)) * squintAmount * 0.28;
    float lidEdgeY = mix(ec.y - er.y * 1.15, ec.y + er.y * 1.02, effectiveLid) + innerTilt;
    float upperCovered = 1.0 - smoothstep(lidEdgeY - 0.010, lidEdgeY + 0.010, uv.y);

    // Lower cheek/lid pushes firmly upward during determined effort squint
    float lowerEdgeY = ec.y + er.y * (1.14 - squintAmount * 0.80);
    float lowerCovered = smoothstep(lowerEdgeY - 0.010, lowerEdgeY + 0.010, uv.y);

    float lidAlpha = clamp(inEye * max(upperCovered, lowerCovered) * col.a, 0.0, 1.0);

    if (lidAlpha > 0.01) {
      // Sample warm forehead coat fur above each eye (avoids pale white bridge highlight on kitten)
      vec2 furSampleUv = (uPetType == 1)
        ? clamp(vec2(mix(ec.x, 0.44, 0.35), ec.y - er.y * 1.55), 0.0, 1.0)
        : clamp(vec2(uv.x, ec.y - er.y * 1.42), 0.0, 1.0);
      vec3 furTone = texture(uTex, furSampleUv).rgb;
      float lashLine = exp(-pow((uv.y - lidEdgeY) / 0.008, 2.0)) * inEye;
      vec3 lidColor = mix(furTone * 0.90, furTone * 0.46, lashLine * 0.72);
      col.rgb = mix(col.rgb, lidColor, lidAlpha);
    }
  }

  // Only soften the extreme outer paw tips when articulated shoulders extend;
  // keep 100% of the kitten chest/neck and puppy torso solid so zero holes appear.
  if (uActionMode > 0.02) {
    float restPawRegion = 0.0;
    if (uPetType == 0) {
      restPawRegion = smoothstep(0.76, 0.90, vUv.y) * (smoothstep(0.30, 0.16, vUv.x) + smoothstep(0.70, 0.84, vUv.x));
    } else {
      restPawRegion = smoothstep(0.84, 0.95, vUv.x) * smoothstep(0.50, 0.68, vUv.y);
    }
    col *= (1.0 - clamp(restPawRegion, 0.0, 1.0) * uActionMode * 0.75);
  }

  outColor = col;
}
`;

type PetKind = "puppy" | "kitten";

const SPRITES: Record<PetKind, { src: string; width: number; height: number; type: number }> = {
  puppy: { src: PET_MEDIA.peekPuppy, width: 200, height: 185, type: 0 },
  kitten: { src: PET_MEDIA.peekKitten, width: 200, height: 286, type: 1 },
};

export default function LivingPetCanvas({
  pet = "puppy",
  subscribeGaze,
  subscribeForce,
  tapTick = 0,
  paused = false,
  className = "",
}: {
  pet?: PetKind;
  subscribeGaze?: Subscribe<[number, number]>;
  subscribeForce?: Subscribe<[number, number]>;
  tapTick?: number;
  /** Stop drawing (e.g. while the pet is tucked away); off-screen canvases pause on their own. */
  paused?: boolean;
  className?: string;
}) {
  const reduceMotion = usePrefersReducedMotion();
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const [fallback, setFallback] = useState(false);
  const targetLook = useRef({ x: 0, y: 0 });
  const currentLook = useRef({ x: 0, y: 0 });
  const targetForce = useRef({ x: 0, y: 0 });
  const currentForce = useRef({ x: 0, y: 0 });
  const restHide = useRef(0);
  const tapEnergy = useRef(0);
  const blink = useRef(0);
  const pausedRef = useRef(paused);
  const wake = useRef<() => void>(() => {});
  const sprite = SPRITES[pet];

  // The canvas is created per effect run (see mountCanvas); keep its class in sync.
  const hostRef = useRef<HTMLSpanElement>(null);
  const classRef = useRef(className);
  useEffect(() => {
    classRef.current = className;
    if (canvasRef.current) canvasRef.current.className = className;
  }, [className]);

  useEffect(() => {
    pausedRef.current = paused;
    wake.current();
  }, [paused]);

  useEffect(() => {
    if (reduceMotion || !subscribeForce) return;
    return subscribeForce((fx, fy) => {
      targetForce.current = { x: fx, y: fy };
    });
  }, [reduceMotion, subscribeForce]);

  useEffect(() => {
    if (!reduceMotion && tapTick > 0) tapEnergy.current = 1;
  }, [reduceMotion, tapTick]);

  useEffect(() => {
    if (reduceMotion || !subscribeGaze) return;
    return subscribeGaze((clientX, clientY) => {
      const el = canvasRef.current;
      if (!el) return;
      const rect = el.getBoundingClientRect();
      if (rect.width === 0 || rect.height === 0) return;
      const dx = clientX - (rect.left + rect.width * 0.5);
      const dy = clientY - (rect.top + rect.height * 0.4);
      targetLook.current = { x: Math.tanh(dx / 280), y: Math.tanh(dy / 260) };
    });
  }, [reduceMotion, subscribeGaze]);

  useEffect(() => {
    if (reduceMotion || fallback) return;
    let waitTimer = 0;
    let frame = 0;
    let cancelled = false;
    const triggerBlink = () => {
      const delay = (pet === "kitten" ? 3400 : 2900) + Math.random() * 2400;
      waitTimer = window.setTimeout(() => {
        if (cancelled) return;
        const start = performance.now();
        const step = (now: number) => {
          if (cancelled) return;
          const p = Math.min(1, (now - start) / 175);
          blink.current = Math.sin(p * Math.PI);
          if (p < 1) {
            frame = window.requestAnimationFrame(step);
          } else {
            blink.current = 0;
            triggerBlink();
          }
        };
        frame = window.requestAnimationFrame(step);
      }, delay);
    };
    triggerBlink();
    return () => {
      cancelled = true;
      window.clearTimeout(waitTimer);
      window.cancelAnimationFrame(frame);
    };
  }, [fallback, pet, reduceMotion]);

  useEffect(() => {
    if (reduceMotion) return;
    const host = hostRef.current;
    if (!host) return;
    const canvas = mountCanvas(host, sprite.width, sprite.height, classRef.current);
    canvasRef.current = canvas;
    const gl = getGL(canvas);
    const q = gl && createQuadProgram(gl, FRAG_SRC);
    if (!gl || !q) {
      canvas.remove();
      canvasRef.current = null;
      setFallback(true);
      return;
    }

    let textureReady = false;
    let destroyed = false;
    const img = new Image();
    img.onload = () => {
      if (destroyed) return;
      gl.bindTexture(gl.TEXTURE_2D, q.tex);
      gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, true);
      gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, img);
      textureReady = true;
    };
    img.onerror = () => {
      if (!destroyed) setFallback(true);
    };
    img.src = sprite.src;

    const uTime = q.uniform("uTime");
    const uLook = q.uniform("uLook");
    const uForce = q.uniform("uForce");
    const uBlink = q.uniform("uBlink");
    const uTap = q.uniform("uTap");
    const uPetType = q.uniform("uPetType");
    const uActionMode = q.uniform("uActionMode");
    const startTime = performance.now();
    let raf = 0;
    let inView = false;
    const running = () => !destroyed && inView && !pausedRef.current;
    const schedule = () => {
      if (raf === 0 && running()) raf = window.requestAnimationFrame(render);
    };

    const render = (now: number) => {
      raf = 0;
      if (!running()) return;
      raf = window.requestAnimationFrame(render);
      if (!textureReady) return;
      const look = currentLook.current;
      look.x += (targetLook.current.x - look.x) * 0.14;
      look.y += (targetLook.current.y - look.y) * 0.14;
      const force = currentForce.current;
      force.x += (targetForce.current.x - force.x) * 0.2;
      force.y += (targetForce.current.y - force.y) * 0.2;
      const targetHide = Math.min(1, Math.hypot(force.x, force.y)) > 0.14 ? 1 : 0;
      restHide.current += (targetHide - restHide.current) * 0.22;
      tapEnergy.current *= 0.9;

      beginFrame(gl, canvas, q);
      gl.uniform1f(uTime, (now - startTime) * 0.001);
      gl.uniform2f(uLook, look.x, look.y);
      gl.uniform2f(uForce, force.x, force.y);
      gl.uniform1f(uBlink, blink.current);
      gl.uniform1f(uTap, tapEnergy.current);
      gl.uniform1i(uPetType, sprite.type);
      gl.uniform1f(uActionMode, restHide.current);
      q.draw(canvas);
    };
    const io = new IntersectionObserver(([entry]) => {
      inView = Boolean(entry?.isIntersecting);
      schedule();
    });
    io.observe(canvas);
    wake.current = schedule;

    return () => {
      destroyed = true;
      wake.current = () => {};
      io.disconnect();
      window.cancelAnimationFrame(raf);
      q.dispose();
      canvas.remove();
      canvasRef.current = null;
    };
  }, [reduceMotion, sprite]);

  if (fallback || reduceMotion) {
    return <img src={sprite.src} alt="" aria-hidden="true" className={className} />;
  }

  return <span ref={hostRef} className="contents" />;
}
