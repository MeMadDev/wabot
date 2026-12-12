"use client";

// A chat past WhatsApp's 24-hour reply window can only be sent an approved template.
// ClosedWindowBar replaces the composer then; TemplateSendSheet lists the mode's approved
// templates, previews the one picked, asks for its values and sends it
// (POST .../conversations/{waId}/template). Free-form replies inside the window never
// come here.

import { useEffect, useState } from "react";
import Link from "next/link";
import Alert from "@/components/Alert";
import MetaBillingNote from "@/components/MetaBillingNote";
import ModalSheet, { FOOTER_STACK } from "@/components/ModalSheet";
import ResubscribeButton from "@/components/ResubscribeButton";
import { useVertical } from "@/components/VerticalProvider";
import TemplatePreview from "@/components/broadcasts/TemplatePreview";
import {
  api,
  TEMPLATE_CATEGORY_LABEL,
  type ApiError,
  type ConversationTemplates,
  type InboxTemplate,
  type StoredMessage,
  type TemplateCategory,
} from "@/lib/api";
import { isFinalRefusal, noConversationText, sendNext, type SendNext } from "@/lib/chats/templateSend";
import { SUPPORT_EMAIL } from "@/lib/config";
import { PET_TEMPLATES } from "@/lib/pets";
import { PET_PLAN_HREF, PET_SHOP_SKU, planDisplayName } from "@/lib/products";
import { fireInboxUpdated } from "@/lib/inboxEvents";
import { languageLabel, templateTitle, variableLabels } from "@/lib/pets/templateNames";
import type { useReplyWindow } from "./useReplyWindow";

const CLOSED_WINDOW_TEXT = "This chat is past WhatsApp's 24-hour reply window. Send an approved template.";
const CLOSED_WINDOW_SHORT = "24-hour window closed.";
const BILLING_HREF = "/billing";
const PARAM_INDEX = /\{\{(\d+)\}\}/;
const SUPPORT_HREF = `mailto:${SUPPORT_EMAIL}?subject=${encodeURIComponent("WhatsApp template not sent")}`;

/** The bar plus its sheet; a template sent lands in the thread and refreshes the badges. */
export function ClosedWindowComposer({
  botId,
  waId,
  replyWindow,
  onSent,
  safeBottom,
}: {
  botId: string;
  waId: string;
  replyWindow: ReturnType<typeof useReplyWindow>;
  onSent: (m: StoredMessage) => void;
  safeBottom?: boolean;
}) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <ClosedWindowBar
        phone={waId}
        optedOutText={replyWindow.optedOut}
        noConversation={noConversationText(replyWindow.info)}
        onSendTemplate={() => setOpen(true)}
        onResubscribed={() => {
          replyWindow.setOptedOut(null);
          replyWindow.refresh();
        }}
        safeBottom={safeBottom}
      />
      {open && (
        <TemplateSendSheet
          botId={botId}
          waId={waId}
          initial={replyWindow.info}
          onClose={() => {
            setOpen(false);
            // A send may have learnt something the bar doesn't know yet (e.g. no_conversation).
            replyWindow.refresh();
          }}
          onSent={(m) => {
            setOpen(false);
            fireInboxUpdated();
            onSent(m);
          }}
          onOptedOut={(m) => {
            setOpen(false);
            replyWindow.setOptedOut(m);
          }}
        />
      )}
    </>
  );
}

function ClosedWindowBar({
  phone,
  optedOutText,
  noConversation,
  onSendTemplate,
  onResubscribed,
  safeBottom,
}: {
  phone: string;
  /** Set when the customer opted out: said instead of the template offer. */
  optedOutText: string | null;
  /** Set when the customer has never messaged this number: no template can go to them. */
  noConversation: string | null;
  onSendTemplate: () => void;
  onResubscribed: () => void;
  /** Full-screen views pad for the phone's home indicator. */
  safeBottom?: boolean;
}) {
  return (
    <div
      className="flex flex-col gap-3 px-4 py-3 sm:flex-row sm:items-center"
      style={{
        backgroundColor: "var(--wa-chat-panel)",
        borderTop: "1px solid var(--border-soft)",
        paddingBottom: safeBottom ? "max(0.75rem, env(safe-area-inset-bottom))" : undefined,
      }}
    >
      <p className="min-w-0 flex-1 text-[13px] leading-snug" style={{ color: "var(--wa-chat-text-2)" }} role="status">
        {optedOutText ?? (noConversation !== null ? noConversation : (
          <>
            <span className="sm:hidden">{CLOSED_WINDOW_SHORT}</span>
            <span className="hidden sm:inline">{CLOSED_WINDOW_TEXT}</span>
          </>
        ))}
      </p>
      <div className="shrink-0">
        <ResubscribeButton phone={phone} optedOut={!!optedOutText} onDone={onResubscribed} />
        {!optedOutText && noConversation === null && (
          <button type="button" onClick={onSendTemplate} className="btn btn-primary h-11 w-full sm:w-auto">
            Send a template
          </button>
        )}
      </div>
    </div>
  );
}

function Empty({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <div className="rounded-2xl px-4 py-6 text-center" style={{ border: "1px solid var(--border)" }}>
      <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{title}</p>
      {children}
    </div>
  );
}

const categoryLabel = (c: string) => TEMPLATE_CATEGORY_LABEL[c.toLowerCase() as TemplateCategory] ?? c;

export default function TemplateSendSheet({
  botId,
  waId,
  initial,
  onClose,
  onSent,
  onOptedOut,
}: {
  botId: string;
  waId: string;
  /** The page's window check, so the sheet opens without a second fetch. */
  initial: ConversationTemplates | null;
  onClose: () => void;
  onSent: (m: StoredMessage) => void;
  /** The server said the customer opted out (409 opted_out): its message. */
  onOptedOut: (message: string) => void;
}) {
  const [info, setInfo] = useState<ConversationTemplates | null>(initial);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [loadTick, setLoadTick] = useState(initial ? -1 : 0);
  const [pickedId, setPickedId] = useState<string | null>(initial?.templates.length === 1 ? initial.templates[0].id : null);
  const [values, setValues] = useState<string[]>([]);
  const [sending, setSending] = useState(false);
  // params_invalid: the server's words, and the field it names (0 = not named, all fields).
  const [fieldError, setFieldError] = useState<{ text: string; index: number } | null>(null);
  const [error, setError] = useState<{ text: string; next: SendNext; final: boolean } | null>(null);
  const { isPet } = useVertical();
  const [previewOpen, setPreviewOpen] = useState(false);

  useEffect(() => {
    if (loadTick < 0) return;
    let live = true;
    setLoadError(null);
    api.conversationTemplates(botId, waId)
      .then((r) => {
        if (!live) return;
        setInfo(r);
        if (r.templates.length === 1) setPickedId(r.templates[0].id);
      })
      .catch((e) => live && setLoadError((e as Error).message));
    return () => { live = false; };
  }, [botId, waId, loadTick]);

  const noConversation = noConversationText(info);
  const list = noConversation !== null ? [] : (info?.templates ?? []);
  const picked = list.find((t) => t.id === pickedId) ?? null;
  const labels = picked ? variableLabels(picked.name, picked.variables.length) : [];
  const ready = !!picked && picked.variables.every((_, i) => (values[i] ?? "").trim() !== "");

  const pick = (t: InboxTemplate) => {
    // Re-tapping the picked template keeps its values and any refusal (and Send's state).
    if (t.id === pickedId) return;
    setPickedId(t.id);
    setValues(t.variables.map(() => ""));
    setFieldError(null);
    setError(null);
    setPreviewOpen(false);
  };

  const send = async () => {
    if (!picked || !ready || sending) return;
    setSending(true);
    setError(null);
    setFieldError(null);
    try {
      onSent(await api.sendConversationTemplate(botId, waId, picked.id, picked.variables.map((_, i) => values[i].trim())));
    } catch (e) {
      const err = e as ApiError;
      if (err.code === "params_invalid") {
        setFieldError({ text: err.message, index: Number(err.message.match(PARAM_INDEX)?.[1] ?? 0) });
      } else if (err.code === "opted_out") {
        onOptedOut(err.message);
      } else if (err.code === "no_conversation") {
        setInfo((i) => (i ? { ...i, has_conversation: false, no_conversation_message: err.message } : i));
      } else {
        setError({ text: err.message, next: sendNext(err), final: isFinalRefusal(err) });
      }
    } finally {
      setSending(false);
    }
  };

  // A refusal sits above Send, so it is in view at every width (the body may be scrolled).
  const footer = list.length > 0 ? (
    <>
      {error && (
        <div className="pb-3">
          <Alert
            variant="error"
            size="sm"
            action={
              error.next === "billing"
                ? isPet
                  ? { label: `See ${planDisplayName(PET_SHOP_SKU)}`, href: PET_PLAN_HREF }
                  : { label: "See Billing", href: BILLING_HREF }
                : error.next === "retry"
                  ? { label: "Try again", onClick: send }
                  : undefined
            }
          >
            {error.text}
            {error.next === "support" && (
              <>
                {" "}
                <a href={SUPPORT_HREF} className="-my-3 inline-block py-3 font-semibold leading-5 underline" style={{ color: "var(--link)" }}>
                  Email support
                </a>{" "}
                <span className="whitespace-nowrap">({SUPPORT_EMAIL})</span>
              </>
            )}
          </Alert>
        </div>
      )}
      <div className={FOOTER_STACK}>
        <button type="button" className="btn btn-ghost" onClick={onClose}>Cancel</button>
        <button type="button" className="btn btn-primary" onClick={send} disabled={!ready || sending || !!error?.final}>
          {sending ? "Sending…" : "Send"}
        </button>
      </div>
    </>
  ) : undefined;

  return (
    <ModalSheet title="Send a template" onClose={onClose} footer={footer} footerLayout="plain" size="lg">
      <div className="space-y-4">
        {!info && !loadError && (
          <p className="text-sm" style={{ color: "var(--text-muted)" }} role="status">Loading your templates…</p>
        )}
        {loadError && (
          <Alert variant="error" action={{ label: "Try again", onClick: () => setLoadTick((n) => Math.max(n, 0) + 1) }}>
            {loadError}
          </Alert>
        )}

        {noConversation !== null && (
          <Empty title="Waiting for this customer to write first">
            <p className="mt-1 text-sm" style={{ color: "var(--text-secondary)" }}>{noConversation}</p>
          </Empty>
        )}

        {info && noConversation === null && list.length === 0 && (info.pending > 0 ? (
          <Empty title="Waiting for WhatsApp approval">
            <p className="mt-1 text-sm" style={{ color: "var(--text-secondary)" }}>
              {info.pending === 1 ? "Your template is" : `${info.pending} templates are`} with WhatsApp for review.
              Approved templates show up here.
            </p>
            <Link href={PET_TEMPLATES} className="mt-3 inline-flex min-h-11 items-center text-sm font-semibold underline" style={{ color: "var(--link)" }}>
              See your templates
            </Link>
          </Empty>
        ) : (
          <Empty title="No approved templates yet">
            <p className="mt-1 text-sm" style={{ color: "var(--text-secondary)" }}>
              Create one and submit it to WhatsApp. Once approved, you can send it to this chat.
            </p>
            <Link href={PET_TEMPLATES} className="btn btn-primary mt-4 inline-flex h-11">Create a template</Link>
          </Empty>
        ))}

        {list.length > 0 && (
          <>
            <div role="radiogroup" aria-label="Approved templates" className="overflow-hidden rounded-xl" style={{ border: "1px solid var(--border)" }}>
              {list.map((t, i) => {
                const on = t.id === pickedId;
                return (
                  <button
                    key={t.id}
                    type="button"
                    role="radio"
                    aria-checked={on}
                    title={t.name}
                    onClick={() => pick(t)}
                    className="flex min-h-14 w-full items-center gap-3 px-4 py-2.5 text-left transition-colors hover:bg-(--bg-hover)"
                    style={{
                      borderTop: i > 0 ? "1px solid var(--border-soft)" : undefined,
                      boxShadow: on ? "inset 3px 0 0 var(--brand)" : undefined,
                      backgroundColor: on ? "var(--bg-hover)" : undefined,
                    }}
                  >
                    <span className="min-w-0 flex-1">
                      <span className="block truncate text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{templateTitle(t.name)}</span>
                      <span className="block truncate text-xs" style={{ color: "var(--text-muted)" }}>
                        {categoryLabel(t.category)} · {languageLabel(t.language)}
                      </span>
                    </span>
                    <span
                      aria-hidden
                      className="grid h-5 w-5 shrink-0 place-items-center rounded-full"
                      style={{ border: `2px solid ${on ? "var(--brand)" : "var(--border)"}` }}
                    >
                      {on && <span className="h-2.5 w-2.5 rounded-full" style={{ backgroundColor: "var(--brand)" }} />}
                    </span>
                  </button>
                );
              })}
            </div>

            {picked ? (
              <>
                <div>
                  <p className="mb-1.5 text-xs font-semibold" style={{ color: "var(--text-secondary)" }}>Preview</p>
                  <div className="wa-wall rounded-xl p-3">
                    <div className={previewOpen ? "" : "max-h-32 overflow-hidden lg:max-h-none"}>
                      <TemplatePreview
                        headerFormat={picked.header ? "text" : ""}
                        headerText={picked.header ?? ""}
                        headerMediaURL=""
                        body={picked.body}
                        samples={picked.variables.map((v, i) => (values[i] ?? "").trim() || v.sample)}
                        footer={picked.footer}
                        buttons={picked.buttons}
                      />
                    </div>
                    {!previewOpen && (
                      <button
                        type="button"
                        onClick={() => setPreviewOpen(true)}
                        className="mt-1 min-h-11 w-full text-center text-xs font-semibold lg:hidden"
                        style={{ color: "var(--wa-chat-text-2)" }}
                      >
                        Show the whole message
                      </button>
                    )}
                  </div>
                </div>
                {picked.variables.length > 0 && (
                  <fieldset className="space-y-3">
                    <legend className="mb-1.5 text-xs font-semibold" style={{ color: "var(--text-secondary)" }}>
                      Fill in the details
                    </legend>
                    {picked.variables.map((v, i) => {
                      const bad = !!fieldError && (fieldError.index === 0 || fieldError.index === v.index);
                      return (
                        <label key={v.index} className="block">
                          <span className="mb-1 block text-xs" style={{ color: "var(--text-muted)" }}>{labels[i]}</span>
                          <input
                            type="text"
                            value={values[i] ?? ""}
                            onChange={(e) => {
                              const next = [...values];
                              next[i] = e.target.value;
                              setValues(next);
                              setFieldError(null);
                            }}
                            placeholder={v.sample ? `e.g. ${v.sample}` : undefined}
                            aria-invalid={bad}
                            className="h-11 w-full rounded-xl px-3 text-base focus:outline-none sm:text-sm"
                            style={{
                              backgroundColor: "var(--bg-card)",
                              color: "var(--text-primary)",
                              border: `1px solid ${bad ? "var(--danger)" : "var(--border)"}`,
                            }}
                          />
                        </label>
                      );
                    })}
                    {fieldError && (
                      <p role="alert" className="text-xs" style={{ color: "var(--danger)" }}>{fieldError.text}</p>
                    )}
                  </fieldset>
                )}
              </>
            ) : (
              <p className="text-sm" style={{ color: "var(--text-muted)" }}>Pick a template to see how it reads.</p>
            )}

            <MetaBillingNote compact />
          </>
        )}
      </div>
    </ModalSheet>
  );
}
