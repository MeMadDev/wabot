"use client";

import { useEffect, useState } from "react";
import Alert from "@/components/Alert";
import { api, type AIHealth } from "@/lib/api";

// Poll interval for GET /api/admin/ai-health (in-memory on the server — cheap).
const POLL_MS = 60_000;

const KIND_LABEL: Record<string, string> = {
  billing: "AI credits / billing",
  auth: "API key rejected",
  quota: "rate limit / quota",
  model_not_found: "model not found",
  server: "provider server errors",
  timeout: "provider timing out",
  network: "provider unreachable",
};

function ago(iso?: string | null): string {
  if (!iso) return "never (since the server started)";
  const mins = Math.round((Date.now() - new Date(iso).getTime()) / 60_000);
  return mins < 1 ? "just now" : `${mins} min ago`;
}

// Red banner across the admin panel while AI calls are failing with no success
// since — e.g. Gemini prepaid credits ran out. Customers get a holding reply
// meanwhile, so the founder must act fast.
export default function AIHealthBanner() {
  const [h, setH] = useState<AIHealth | null>(null);

  useEffect(() => {
    let alive = true;
    const load = () =>
      api.adminAIHealth().then((v) => alive && setH(v)).catch(() => { /* banner is best-effort */ });
    load();
    const t = setInterval(load, POLL_MS);
    return () => { alive = false; clearInterval(t); };
  }, []);

  if (!h?.tracked) return null;
  if (!h.unavailable) {
    // Website-builder / Brain models only: customers are unaffected, so a quieter note.
    const o = h.other;
    if (!o?.unavailable) return null;
    const okind = KIND_LABEL[o.last_error_kind ?? ""] ?? o.last_error_kind ?? "unknown";
    return (
      <div className="p-4 pb-0 sm:px-6 lg:px-8">
        <Alert variant="warning" title={`Website builder / Brain AI is failing — ${okind}`}>
          Customer replies are working. {o.failures_last_15m} failed call{o.failures_last_15m === 1 ? "" : "s"} in the
          last {o.window_minutes ?? 15} min{o.last_error_model ? ` on ${o.last_error_model}` : ""}.
        </Alert>
      </div>
    );
  }
  const kind = KIND_LABEL[h.last_error_kind ?? ""] ?? h.last_error_kind ?? "unknown";
  return (
    <div className="p-4 pb-0 sm:px-6 lg:px-8">
      <Alert variant="error" role="alert" title={`AI is failing — ${kind}`}>
        {h.failures_last_15m} failed AI call{h.failures_last_15m === 1 ? "" : "s"} in the last {h.window_minutes ?? 15} min,
        no success since. Last success: {ago(h.last_success)}. Customers are getting the holding reply and their chats are
        flagged needs-reply.
        {h.last_error && (
          <span className="mt-1 block break-words text-xs opacity-80">
            {h.last_error_model ? `${h.last_error_model}: ` : ""}{h.last_error}
          </span>
        )}
      </Alert>
    </div>
  );
}
