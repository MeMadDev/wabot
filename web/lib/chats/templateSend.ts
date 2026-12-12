// What the inbox's template sheet does with a refused send (POST .../conversations/{waId}/template)
// and with a customer who never wrote. The codes are the server's (internal/httpapi/conversation_templates.go).
import type { ApiError, ConversationTemplates, TemplateSendCode } from "@/lib/api";

/** What a refused send offers next. */
export type SendNext = "billing" | "support" | "retry" | null;

const BILLING_CODES = new Set<TemplateSendCode>(["whatsapp_not_live", "message_limit"]);
const SUPPORT_CODES = new Set<TemplateSendCode>(["whatsapp_token_invalid", "bot_paused"]);
/** Refusals a resend can't fix: Send stays off until another template is picked
 *  (template_missing) or for good. */
const FINAL_CODES = new Set<TemplateSendCode>(["undeliverable", "template_missing", "whatsapp_token_invalid", "window_refused", "bot_paused"]);

/** Billing for a 402, support where only SmartSeller can help, a retry only for send_failed. */
export function sendNext(err: ApiError): SendNext {
  const code = err.code as TemplateSendCode | undefined;
  if (err.status === 402 || (code && BILLING_CODES.has(code))) return "billing";
  if (code && SUPPORT_CODES.has(code)) return "support";
  if (code === "send_failed") return "retry";
  return null;
}

export function isFinalRefusal(err: ApiError): boolean {
  return FINAL_CODES.has(err.code as TemplateSendCode);
}

/** The server's sentence for a customer who has never messaged this number (connected and
 *  has_conversation false), else null. */
export function noConversationText(info: ConversationTemplates | null): string | null {
  if (!info?.connected || info.has_conversation !== false) return null;
  return info.no_conversation_message ?? "";
}
