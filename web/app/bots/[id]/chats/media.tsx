"use client";

// E6 media layer for the chat panel — extracted from chats/page.tsx so the page
// stays within budget. Pure/presentational: the outer bubble (page.tsx) owns the
// click-to-open / tap-to-retry wiring; this module renders the media itself and its
// own time/tick meta.
import type { StoredMessage } from "@/lib/api";

/* ── Limits + shared copy ─────────────────────────────────────────────────── */

export const IMAGE_TYPES = ["image/jpeg", "image/png"];
export const IMAGE_MAX = 5 * 1024 * 1024; // 5 MB
export const DOC_MAX = 16 * 1024 * 1024; // 16 MB
export const WINDOW_MS = 24 * 60 * 60 * 1000; // WhatsApp's 24-hour reply window

// One source for the guard/error strings (used by the pre-send guard AND friendlyMediaError).
export const ERR_UNSUPPORTED_TYPE = "That file type isn't supported. Send a JPG, PNG or PDF.";
export const ERR_TOO_LARGE = "That file is too large. Images up to 5 MB, PDFs up to 16 MB.";

// A ThreadMessage is a StoredMessage plus client-only optimistic markers, used while a
// media upload is in flight or has failed — never persisted, never sent to the server.
export type ThreadMessage = StoredMessage & {
  localId?: string; // stable key for the optimistic swap + tap-to-retry
  pending?: boolean; // upload in flight → dim the bubble + spinner where the tick goes
};

/* ── Helpers ──────────────────────────────────────────────────────────────── */

// WhatsApp-style HH:MM in the user's locale.
export function bubbleTime(iso: string): string {
  return new Date(iso).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
}

// Human file size: 812 B · 47 KB · 3.2 MB.
export function formatBytes(n?: number): string {
  if (!n || n <= 0) return "";
  if (n < 1024) return `${n} B`;
  const kb = n / 1024;
  if (kb < 1024) return `${kb < 10 ? kb.toFixed(1) : Math.round(kb)} KB`;
  const mb = kb / 1024;
  return `${mb < 10 ? mb.toFixed(1) : Math.round(mb)} MB`;
}

// The contacts-list one-liner for a media last-message. The body is empty for media
// now, so derive a placeholder from the stored media type/name.
export function mediaPlaceholder(mediaType?: string, mediaName?: string): string {
  if (mediaType === "image") return "🖼 Photo";
  if (mediaType === "document") return `📎 ${mediaName || "Document"}`;
  return "";
}

// Map an upload/send failure to friendly owner copy (backlog H1) — never raw. A human
// server message wins when present; otherwise fall back to status/code-based copy.
export function friendlyMediaError(e: unknown): string {
  const err = e as { status?: number; code?: string; message?: string };
  if (err?.code === "channel_not_replyable") return "You can only send files to WhatsApp customers.";
  if (err?.code === "whatsapp_not_connected") return "Connect a WhatsApp number (Configuration) to send files from here.";
  if (err?.message && !/^HTTP \d+$/.test(err.message)) return err.message;
  switch (err?.status) {
    case 415: return ERR_UNSUPPORTED_TYPE;
    case 413: return ERR_TOO_LARGE;
    case 409: return "You can only send files within 24 hours of the customer's last message.";
    case 400: return "Something's off with that file — check the type and try again.";
    case 501: return "File sending isn't set up yet. Please try again later.";
    default: return "Couldn't send this file. Check your connection and tap to retry.";
  }
}

/* ── Presentational pieces ────────────────────────────────────────────────── */

// A small spinner reused where a tick would sit while a message is in flight.
export function MiniSpinner({ className = "" }: { className?: string }) {
  return (
    <svg className={`animate-spin ${className}`} fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2} aria-hidden>
      <path strokeLinecap="round" d="M12 3a9 9 0 109 9" />
    </svg>
  );
}

// PDF glyph tile — red-tinted, sized to the caller (composer chip + document bubble).
export function DocGlyph({ size = 40 }: { size?: number }) {
  return (
    <span
      className="grid shrink-0 place-items-center rounded-lg"
      style={{ width: size, height: size, backgroundColor: "var(--danger-soft)", color: "var(--danger)" }}
      aria-hidden
    >
      <svg width={size * 0.5} height={size * 0.5} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" strokeLinejoin="round">
        <path d="M14 2H6a2 2 0 00-2 2v16a2 2 0 002 2h12a2 2 0 002-2V8z" />
        <path d="M14 2v6h6" />
      </svg>
    </span>
  );
}

// StatusTick — the outbound delivery glyph. `overlay` switches to white-on-scrim colours
// for the captionless-image overlay (single status→glyph map; no second copy).
export function StatusTick({ status, reason, overlay = false }: { status?: string; reason?: string; overlay?: boolean }) {
  const softColor = overlay ? undefined : { color: "var(--wa-chat-time)" };
  switch (status) {
    case "read":
      return <span className={overlay ? "text-sky-300" : "text-sky-400"} title="Read">✓✓</span>;
    case "delivered":
      return <span style={softColor} title="Delivered">✓✓</span>;
    case "failed":
      return (
        <span className={`cursor-help ${overlay ? "text-red-300" : "text-red-400"}`} title={reason ? `Failed: ${reason}` : "Failed"}>⚠</span>
      );
    case "sent":
      return <span style={softColor} title="Sent">✓</span>;
    default:
      return null;
  }
}

// MediaBubble — the GENERIC renderer keyed on media_type (future inbound media reuses
// it). Owns the media content AND its meta (overlay on a captionless photo, else a row
// below). Image open + tap-to-retry are wired by the parent bubble. A document NEVER
// renders body as a caption.
export function MediaBubble({ m }: { m: ThreadMessage }) {
  const out = m.direction === "out";
  const failed = out && m.status === "failed";
  const isImage = m.media_type === "image";
  // Only an image carries a caption; a document's body is always ignored.
  const caption = isImage ? (m.body ?? "").trim() : "";
  // A captionless, sent image shows time+tick overlaid on the photo; every other case
  // (doc, caption, failed, in-flight) uses the meta row below.
  const overlayMeta = isImage && !caption && !failed && !m.pending;

  const metaBelow = (
    <div className="mt-0.5 flex items-center justify-end gap-1 text-[10px]" style={{ color: "var(--wa-chat-time)" }}>
      <span>{bubbleTime(m.created_at)}</span>
      {out && (m.pending ? <MiniSpinner className="h-3 w-3" /> : <StatusTick status={m.status} reason={m.error_reason} />)}
    </div>
  );
  const failedLine = failed && m.error_reason && (
    <div className="mt-1 text-[10px] text-red-400">⚠ {m.error_reason} · Tap to retry</div>
  );

  if (isImage) {
    return (
      <>
        <span className="wa-img-box block aspect-[4/3] max-h-[320px] w-[min(62vw,17rem)]">
          {m.media_url && (
            // eslint-disable-next-line @next/next/no-img-element
            <img src={m.media_url} alt={caption || "Photo"} loading="lazy" className="h-full w-full object-cover" />
          )}
          {overlayMeta && (
            <span className="wa-media-meta">
              <span>{bubbleTime(m.created_at)}</span>
              {out && <StatusTick status={m.status} reason={m.error_reason} overlay />}
            </span>
          )}
        </span>
        {caption && <div className="px-1 pb-0.5 pt-1 text-sm">{caption}</div>}
        {failedLine}
        {!overlayMeta && metaBelow}
      </>
    );
  }

  // Document — a horizontal file-card; the whole card is the download link when hosted.
  const card = (
    <span className="flex min-w-0 items-center gap-2.5">
      <DocGlyph size={40} />
      <span className="min-w-0 flex-1">
        <span className="block truncate text-sm" style={{ color: "var(--wa-chat-text)" }}>
          {m.media_name || "Document"}
        </span>
        <span className="block text-xs" style={{ color: "var(--wa-chat-text-2)" }}>
          PDF{m.media_size ? ` · ${formatBytes(m.media_size)}` : ""}
        </span>
      </span>
      <svg className="ml-1 h-4 w-4 shrink-0" style={{ color: "var(--wa-chat-text-2)" }} fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2} aria-hidden>
        <path strokeLinecap="round" strokeLinejoin="round" d="M4 16v2a2 2 0 002 2h12a2 2 0 002-2v-2M12 4v12m0 0l-4-4m4 4l4-4" />
      </svg>
    </span>
  );
  return (
    <>
      {m.media_url && !m.pending ? (
        <a href={m.media_url} download={m.media_name || ""} target="_blank" rel="noreferrer" className="block min-w-[12rem]">
          {card}
        </a>
      ) : (
        <div className="block min-w-[12rem]">{card}</div>
      )}
      {failedLine}
      {metaBelow}
    </>
  );
}
