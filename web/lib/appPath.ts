// The one check for "a path inside this app" (push taps, the bell, /login?next=). Twin of
// safePath() in public/sw.js (a service worker cannot import this): change both together.
//
// Rejects anything that could leave the origin once a browser parses it: not starting
// with "/", "//host", any backslash, and any control or space character (URL parsing strips
// tab/newline, so "/\t/evil.com" would become "//evil.com"). What survives is parsed against
// a fixed origin and must stay on it, and the result must not start with "//" or "/\\":
// dot segments ("/.//evil.com", "/%2e%2e//evil.com") normalise to "//evil.com". As a last
// check the returned string itself must resolve back to the same origin.

const BASE = "https://app.invalid";

/** The same-origin path (pathname + search + hash) for `u`, or null. */
export function safeAppPath(u: unknown): string | null {
  if (typeof u !== "string" || !u.startsWith("/") || u.startsWith("//")) return null;
  for (let i = 0; i < u.length; i++) {
    const c = u.charCodeAt(i);
    if (c <= 0x20 || c === 0x7f || c === 0x5c) return null;
  }
  try {
    const url = new URL(u, BASE);
    if (url.origin !== BASE) return null;
    const out = url.pathname + url.search + url.hash;
    if (out.startsWith("//") || out.startsWith("/\\")) return null;
    if (new URL(out, BASE).origin !== BASE) return null;
    return out;
  } catch {
    return null;
  }
}
