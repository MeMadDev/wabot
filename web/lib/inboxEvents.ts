// One window event says "the inbox changed on the server" (a reply, a photo, a template
// or a Mark handled went through), so the shell refetches its needs-reply / hot-leads
// counts without a reload. Fire after the server answered 200, never optimistically.

const INBOX_UPDATED = "inbox:updated";

export function fireInboxUpdated(): void {
  if (typeof window !== "undefined") window.dispatchEvent(new Event(INBOX_UPDATED));
}

/** Subscribe; returns the unsubscribe function (use it as an effect cleanup). */
export function onInboxUpdated(fn: () => void): () => void {
  window.addEventListener(INBOX_UPDATED, fn);
  return () => window.removeEventListener(INBOX_UPDATED, fn);
}
