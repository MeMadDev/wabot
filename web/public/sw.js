// SmartSeller service worker: push notifications only (no offline cache).
// Payload = internal/notify Message JSON: {title, body, url, tag}.
// docs/plans/MOBILE_APP_PLAN.md §3, docs/plans/MOBILE_APP_UI_SPEC.md §4.6 / §8.

const ICON = "/icons/icon-192.png";
const BADGE = "/icons/badge-96.png";

self.addEventListener("install", () => self.skipWaiting());
self.addEventListener("activate", (event) => event.waitUntil(self.clients.claim()));

// Twin of safeAppPath() in web/lib/appPath.ts (a worker cannot import it): change both
// together. Only a same-origin path is ever opened: no "//host", no backslash, no control or
// space character (URL parsing strips tab/newline, turning "/\t/evil.com" into "//evil.com"),
// and no result starting "//" or "/\\" (dot segments: "/.//evil.com" normalises to "//evil.com").
function safePath(url) {
  if (typeof url !== "string" || !url.startsWith("/") || url.startsWith("//")) return "/";
  for (let i = 0; i < url.length; i++) {
    const c = url.charCodeAt(i);
    if (c <= 0x20 || c === 0x7f || c === 0x5c) return "/";
  }
  try {
    const u = new URL(url, self.location.origin);
    if (u.origin !== self.location.origin) return "/";
    const out = u.pathname + u.search + u.hash;
    if (out.startsWith("//") || out.startsWith("/\\")) return "/";
    if (new URL(out, self.location.origin).origin !== self.location.origin) return "/";
    return out;
  } catch {
    return "/";
  }
}

self.addEventListener("push", (event) => {
  let msg = {};
  try {
    msg = event.data ? event.data.json() : {};
  } catch {
    msg = { body: event.data ? event.data.text() : "" };
  }
  const title = msg.title || "SmartSeller";
  const options = {
    body: msg.body || "",
    icon: ICON,
    badge: BADGE,
    timestamp: Date.now(),
    data: { url: safePath(msg.url) },
  };
  if (msg.tag) {
    options.tag = msg.tag;
    options.renotify = true;
  }
  event.waitUntil(
    (async () => {
      await self.registration.showNotification(title, options);
      const open = await self.clients.matchAll({ type: "window", includeUncontrolled: true });
      for (const c of open) c.postMessage({ type: "push" });
      // Home-screen badge: the open tabs refresh the real unread count; without one, show a dot.
      if (open.length === 0 && self.navigator.setAppBadge) {
        try {
          await self.navigator.setAppBadge();
        } catch {}
      }
    })(),
  );
});

self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  const path = safePath(event.notification.data && event.notification.data.url);
  const target = new URL(path, self.location.origin).href;
  event.waitUntil(
    (async () => {
      const open = await self.clients.matchAll({ type: "window", includeUncontrolled: true });
      const same = open.filter((c) => new URL(c.url).origin === self.location.origin);
      const tab = same.find((c) => c.focused) || same[0];
      if (tab) {
        // navigate() needs a tab this worker controls; otherwise the page routes itself (PwaBoot).
        let moved = false;
        if ("navigate" in tab) {
          try {
            moved = !!(await tab.navigate(target));
          } catch {}
        }
        if (!moved) tab.postMessage({ type: "open", url: path });
        try {
          await tab.focus();
        } catch {}
        return;
      }
      await self.clients.openWindow(target);
    })(),
  );
});
