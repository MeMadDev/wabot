"use client";

// Thread header action: the owner dealt with this chat some other way (a call, the
// counter), so it stops counting as "needs reply". Nothing is sent and the AI keeps
// replying (POST .../conversations/{waId}/handled → 204). Icon-only on a phone.

import { useState } from "react";
import { IconCheck } from "@/components/pets/PetIcons";
import { api } from "@/lib/api";

const LABEL = "Mark handled";

export default function MarkHandledButton({
  botId,
  waId,
  iconOnly,
  onDone,
  onError,
}: {
  botId: string;
  waId: string;
  iconOnly: boolean;
  onDone: () => void;
  onError: (message: string) => void;
}) {
  const [busy, setBusy] = useState(false);
  const run = async () => {
    setBusy(true);
    try {
      await api.markConversationHandled(botId, waId);
      onDone();
    } catch (e) {
      onError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };
  return (
    <button
      type="button"
      onClick={run}
      disabled={busy}
      aria-busy={busy}
      title={LABEL}
      aria-label={iconOnly ? LABEL : undefined}
      className={`flex shrink-0 items-center justify-center gap-1.5 rounded-full text-xs font-semibold transition-colors hover:bg-(--bg-hover) disabled:opacity-50 ${
        iconOnly ? "h-11 w-11" : "h-10 px-3"
      }`}
      style={{ color: "var(--wa-chat-text)", border: "1px solid var(--border)", backgroundColor: "var(--bg-card)" }}
    >
      <IconCheck className="h-4 w-4" />
      {!iconOnly && <span>{LABEL}</span>}
    </button>
  );
}
