// Shared WebGL2 plumbing for the companion canvases (one full-screen quad + a fragment shader).

export const VERT_SRC = `#version 300 es
in vec2 aPos;
out vec2 vUv;
void main() {
  vUv = aPos * 0.5 + 0.5;
  vUv.y = 1.0 - vUv.y;
  gl_Position = vec4(aPos, 0.0, 1.0);
}
`;

export type QuadProgram = {
  prog: WebGLProgram;
  tex: WebGLTexture;
  uniform: (name: string) => WebGLUniformLocation | null;
  draw: (canvas: HTMLCanvasElement) => void;
  dispose: () => void;
};

/** Compile + link the quad program and a linear, clamped texture. Returns null when
 *  WebGL2 or the shader is unavailable, so callers fall back to a static image. */
export function createQuadProgram(gl: WebGL2RenderingContext, fragSrc: string): QuadProgram | null {
  const compile = (type: number, source: string) => {
    const s = gl.createShader(type);
    if (!s) return null;
    gl.shaderSource(s, source);
    gl.compileShader(s);
    if (!gl.getShaderParameter(s, gl.COMPILE_STATUS)) {
      gl.deleteShader(s);
      return null;
    }
    return s;
  };
  const vs = compile(gl.VERTEX_SHADER, VERT_SRC);
  const fs = compile(gl.FRAGMENT_SHADER, fragSrc);
  if (!vs || !fs) return null;
  const prog = gl.createProgram();
  if (!prog) return null;
  gl.attachShader(prog, vs);
  gl.attachShader(prog, fs);
  gl.linkProgram(prog);
  if (!gl.getProgramParameter(prog, gl.LINK_STATUS)) return null;

  const buf = gl.createBuffer();
  gl.bindBuffer(gl.ARRAY_BUFFER, buf);
  gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 1, -1, -1, 1, 1, 1]), gl.STATIC_DRAW);
  const aPos = gl.getAttribLocation(prog, "aPos");
  gl.enableVertexAttribArray(aPos);
  gl.vertexAttribPointer(aPos, 2, gl.FLOAT, false, 0, 0);

  const tex = gl.createTexture();
  if (!tex) return null;
  gl.bindTexture(gl.TEXTURE_2D, tex);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR);

  return {
    prog,
    tex,
    uniform: (name) => gl.getUniformLocation(prog, name),
    draw: (canvas) => {
      gl.viewport(0, 0, canvas.width, canvas.height);
      gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);
    },
    dispose: () => {
      gl.deleteTexture(tex);
      gl.deleteBuffer(buf);
      gl.deleteProgram(prog);
      gl.deleteShader(vs);
      gl.deleteShader(fs);
      // Browsers cap live WebGL contexts; release ours now rather than at GC. The
      // canvas is thrown away with it (see mountCanvas) — a lost context can't be reused.
      gl.getExtension("WEBGL_lose_context")?.loseContext();
    },
  };
}

/** Begin a frame: clear, bind program + texture. */
export function beginFrame(gl: WebGL2RenderingContext, canvas: HTMLCanvasElement, q: QuadProgram) {
  gl.viewport(0, 0, canvas.width, canvas.height);
  gl.clearColor(0, 0, 0, 0);
  gl.clear(gl.COLOR_BUFFER_BIT);
  gl.useProgram(q.prog);
  gl.activeTexture(gl.TEXTURE0);
  gl.bindTexture(gl.TEXTURE_2D, q.tex);
}

/** A fresh <canvas> for one effect run, appended to `host`. Each run disposes (and loses)
 *  its context, so a re-run — StrictMode in dev, or a dependency change — must not reuse
 *  the old element. Remove it in the effect cleanup. */
export function mountCanvas(host: HTMLElement, width: number, height: number, className: string): HTMLCanvasElement {
  const canvas = document.createElement("canvas");
  canvas.width = width;
  canvas.height = height;
  canvas.className = className;
  canvas.setAttribute("aria-hidden", "true");
  host.appendChild(canvas);
  return canvas;
}

export function getGL(canvas: HTMLCanvasElement): WebGL2RenderingContext | null {
  return canvas.getContext("webgl2", { alpha: true, premultipliedAlpha: true, antialias: true });
}

export type FrameCache = { frames: Promise<ImageBitmap[]>; cancel: () => void };

/** Decode frames of a clip into ImageBitmaps on a detached <video> (for smooth reverse
 *  playback). `pickTimes` gets the clip duration and returns the seek times. `cancel`
 *  stops the work and the download; the sampler is always released when done. */
export function cacheFrames(src: string, pickTimes: (duration: number) => number[]): FrameCache {
  const sampler = document.createElement("video");
  sampler.muted = true;
  sampler.playsInline = true;
  sampler.preload = "auto";
  sampler.src = src;
  let cancelled = false;
  let released = false;
  let onCancel = () => {};
  const cancelSignal = new Promise<void>((res) => {
    onCancel = res;
  });
  const release = () => {
    if (released) return;
    released = true;
    sampler.removeAttribute("src");
    sampler.load();
  };
  // Settles on the event, a media error, or cancel — so the loop never hangs.
  const once = async (event: string) => {
    const ac = new AbortController();
    const fired = new Promise<void>((res) => {
      for (const e of [event, "error", "emptied"]) sampler.addEventListener(e, () => res(), { once: true, signal: ac.signal });
    });
    await Promise.race([fired, cancelSignal]);
    ac.abort();
    if (sampler.error) throw sampler.error;
  };

  const frames = (async () => {
    const out: ImageBitmap[] = [];
    try {
      if (sampler.readyState < 1) await once("loadedmetadata");
      for (const t of pickTimes(sampler.duration)) {
        if (cancelled) break;
        sampler.currentTime = t;
        await once("seeked");
        if (cancelled) break;
        out.push(await createImageBitmap(sampler));
      }
    } catch {
      cancelled = true;
    } finally {
      release();
    }
    if (cancelled) {
      out.forEach((b) => b.close());
      return [];
    }
    return out;
  })();

  return {
    frames,
    cancel: () => {
      cancelled = true;
      onCancel();
      release();
    },
  };
}
