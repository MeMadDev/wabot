"use client";

// WhatsApp's 24-hour reply window for the open chat, read from
// GET /api/bots/{id}/conversations/{waId}/templates (which also lists the approved
// templates the sheet offers) or learnt from a 409 window_closed on a reply or a file.
// Closed = the composer becomes "Send a template". A failed or missing endpoint leaves the
// composer as it was. Web and Instagram chats are never checked.

import { useCallback, useEffect, useRef, useState } from "react";
import { api, type ConversationTemplates } from "@/lib/api";
import { isInstagramId, isWebId } from "@/lib/customerDisplay";

export function useReplyWindow(botId: string, active: string | null) {
  const [info, setInfo] = useState<ConversationTemplates | null>(null);
  const [refusedOpen, setRefusedOpen] = useState(false);
  const [optedOutText, setOptedOutText] = useState<string | null>(null);
  // Only the latest check may land; a 409 bumps it too, so a check already on its way
  // when a send was refused can't reopen the composer.
  const call = useRef(0);
  const whatsapp = !!active && !isWebId(active) && !isInstagramId(active);

  const refresh = useCallback(() => {
    const n = ++call.current;
    if (!active || !whatsapp) return;
    api.conversationTemplates(botId, active)
      .then((r) => {
        if (n !== call.current) return;
        setInfo(r);
        if (r.in_window) setRefusedOpen(false);
      })
      .catch(() => {});
  }, [botId, active, whatsapp]);

  useEffect(() => {
    setInfo(null);
    setRefusedOpen(false);
    setOptedOutText(null);
    refresh();
  }, [refresh]);

  /** A send got 409 window_closed. */
  const markClosed = useCallback(() => {
    call.current++;
    setRefusedOpen(true);
  }, []);

  const closed = whatsapp && (refusedOpen || (!!info && info.connected && !info.in_window));
  const optedOut = optedOutText ?? (info?.opted_out ? info.opted_out_message ?? null : null);

  return {
    info,
    closed,
    /** The server's opted-out words, when the customer sent STOP. */
    optedOut,
    refresh,
    markClosed,
    /** A send got 409 opted_out: show its text (null clears after a re-subscribe). */
    setOptedOut: setOptedOutText,
  };
}
