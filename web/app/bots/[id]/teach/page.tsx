"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import {
  api,
  type ChecklistItem,
  type KnowledgeFact,
  type KnowledgeView,
  type UnansweredQuestion,
} from "@/lib/api";
import Alert from "@/components/Alert";
import { InfoDot } from "@/components/Guidance";

// "Teach your bot": what customers asked that the bot didn't know, the details
// customers of this kind of business usually ask, and the facts the bot answers from.
// Facts apply to the live bot immediately (no Publish step).

const MAX_QUESTION = 120;
const MAX_ANSWER = 500;

const inputCls = "w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none transition-all";
const inputStyle = {
  backgroundColor: "var(--bg-app)",
  color: "var(--text-primary)",
  border: "1px solid var(--border)",
};
const cardStyle = { backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" };
const primaryBtn =
  "rounded-xl px-4 py-2 text-sm font-semibold text-white transition-opacity disabled:opacity-50 min-h-11 sm:min-h-[40px]";
const ghostBtn = "rounded-xl px-3 py-2 text-sm font-medium transition-colors min-h-11 sm:min-h-[40px]";

function timeAgo(iso: string) {
  const d = iso ? new Date(iso).getTime() : 0;
  if (!d) return "";
  const s = Math.floor((Date.now() - d) / 1000);
  if (s < 60) return "just now";
  if (s < 3600) return `${Math.floor(s / 60)}m ago`;
  if (s < 86400) return `${Math.floor(s / 3600)}h ago`;
  return `${Math.floor(s / 86400)}d ago`;
}

// capRunes never pre-fills more than the server accepts (counted in characters, not UTF-16 units).
function capRunes(s: string, n: number) {
  const r = Array.from(s);
  return r.length > n ? r.slice(0, n).join("") : s;
}

// FactForm is the one inline editor for every "add / answer / edit" flow.
// customerQuestion (answer flow) is shown quoted and read-only: it's what a
// customer typed, so it never becomes the detail name without the owner's edit.
function FactForm({
  initialQuestion = "",
  initialAnswer = "",
  customerQuestion,
  placeholder,
  questionLocked,
  saveLabel = "Save",
  onSave,
  onCancel,
}: {
  initialQuestion?: string;
  initialAnswer?: string;
  customerQuestion?: string;
  placeholder?: string;
  questionLocked?: boolean;
  saveLabel?: string;
  onSave: (question: string, answer: string) => Promise<void>;
  onCancel: () => void;
}) {
  const [question, setQuestion] = useState(capRunes(initialQuestion, MAX_QUESTION));
  const [answer, setAnswer] = useState(initialAnswer);
  const [saving, setSaving] = useState(false);
  const [err, setErr] = useState("");
  const valid = question.trim() !== "" && answer.trim() !== "";

  async function save() {
    if (!valid) return;
    setSaving(true);
    setErr("");
    try {
      await onSave(question.trim(), answer.trim());
    } catch (e) {
      setErr((e as Error).message);
      setSaving(false);
    }
  }

  return (
    <div className="space-y-2 pt-2">
      {customerQuestion && (
        <blockquote
          className="rounded-lg px-3 py-2 text-xs break-words"
          style={{ backgroundColor: "var(--bg-card)", borderLeft: "3px solid var(--border)", color: "var(--text-secondary)" }}
        >
          Customer asked: &ldquo;{customerQuestion}&rdquo;
        </blockquote>
      )}
      {!questionLocked && (
        <input
          className={inputCls}
          style={inputStyle}
          value={question}
          maxLength={MAX_QUESTION}
          placeholder="Detail name, e.g. Check-in time"
          onChange={(e) => setQuestion(e.target.value)}
          aria-label="Detail name"
        />
      )}
      <textarea
        className={`${inputCls} min-h-[84px]`}
        style={inputStyle}
        value={answer}
        maxLength={MAX_ANSWER}
        placeholder={placeholder || "The answer customers should get"}
        onChange={(e) => setAnswer(e.target.value)}
        aria-label="Answer"
        autoFocus
      />
      {answer.length > MAX_ANSWER - 100 && (
        <p className="text-xs text-right" style={{ color: "var(--text-muted)" }}>
          {answer.length} / {MAX_ANSWER}
        </p>
      )}
      {err && <Alert variant="error" size="sm">{err}</Alert>}
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          className={primaryBtn}
          style={{ backgroundColor: "var(--brand)" }}
          disabled={!valid || saving}
          onClick={save}
        >
          {saving ? "Saving…" : saveLabel}
        </button>
        <button type="button" className={ghostBtn} style={{ color: "var(--text-secondary)" }} onClick={onCancel}>
          Cancel
        </button>
      </div>
    </div>
  );
}

function SectionHeader({ title, help, right }: { title: string; help?: string; right?: React.ReactNode }) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-2">
      <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>
        {title}
        {help && <InfoDot text={help} />}
      </h2>
      {right}
    </div>
  );
}

export default function TeachYourBot() {
  const { id } = useParams<{ id: string }>();
  const [view, setView] = useState<KnowledgeView | null>(null);
  const [loadErr, setLoadErr] = useState("");
  const [open, setOpen] = useState<string | null>(null); // which inline form is open
  const [notice, setNotice] = useState("");

  const load = useCallback(async () => {
    try {
      setView(await api.getKnowledge(id));
      setLoadErr("");
    } catch (e) {
      setLoadErr((e as Error).message);
    }
  }, [id]);

  useEffect(() => {
    load();
  }, [load]);

  const done = async (msg: string) => {
    setOpen(null);
    setNotice(msg);
    await load();
  };

  async function dismiss(q: UnansweredQuestion) {
    setView((v) => (v ? { ...v, questions: v.questions.filter((x) => x.id !== q.id) } : v));
    try {
      await api.dismissQuestion(id, q.id);
    } catch (e) {
      setNotice((e as Error).message);
      load();
    }
  }

  async function removeFact(f: KnowledgeFact) {
    if (!window.confirm(`Delete "${f.question}"? The bot will stop using this answer.`)) return;
    try {
      await api.deleteFact(id, f.id);
      await done("Detail deleted.");
    } catch (e) {
      setNotice((e as Error).message);
    }
  }

  async function changeType(t: string) {
    try {
      await api.setBusinessType(id, t);
      await load();
    } catch (e) {
      setNotice((e as Error).message);
    }
  }

  if (loadErr) return <Alert variant="error" title="Couldn't load">{loadErr}</Alert>;
  if (!view) {
    return (
      <div className="rounded-2xl p-6 text-sm" style={{ ...cardStyle, color: "var(--text-muted)" }}>
        Loading…
      </div>
    );
  }

  const { questions, facts, checklist } = view;
  const missing = checklist.items.filter((i) => !i.covered);
  const covered = checklist.items.filter((i) => i.covered);
  const pct = checklist.total ? Math.round((checklist.covered / checklist.total) * 100) : 0;
  const full = facts.length >= view.max_facts;

  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-lg font-semibold" style={{ color: "var(--text-primary)" }}>Teach your bot</h2>
        <p className="mt-1 text-sm" style={{ color: "var(--text-secondary)" }}>
          When a customer asks something the bot doesn&apos;t know, it never guesses. It tells them
          you&apos;ll get back to them and lists the question here. Add the answer once and the bot
          answers every customer from the next message. No publishing needed.
        </p>
      </div>

      {notice && (
        <Alert variant="success" size="sm">
          {notice}{" "}
          <Link href={`/bots/${id}/test`} className="underline">Try it in Test chat</Link>
        </Alert>
      )}

      {/* (a) Unanswered questions */}
      <section className="rounded-2xl p-5 space-y-3" style={cardStyle}>
        <SectionHeader
          title={`Customers asked, the bot didn't know${questions.length ? ` (${view.open_questions ?? questions.length})` : ""}`}
          help="Most-asked first. Reply to the customer in Conversations, then add the answer here so the bot knows next time."
        />
        {view.questions_full && (
          <Alert variant="warning" size="sm" title="This list is full">
            New questions aren&apos;t being saved. Answer or dismiss some to make room.
          </Alert>
        )}
        {questions.length === 0 ? (
          <p className="text-sm" style={{ color: "var(--text-muted)" }}>
            Nothing waiting. When a customer asks something your bot can&apos;t answer, it shows up here.
          </p>
        ) : (
          <ul className="space-y-2">
            {questions.map((q) => {
              const key = `q${q.id}`;
              return (
                <li key={q.id} className="rounded-xl p-3" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border-soft)" }}>
                  <div className="flex flex-wrap items-start justify-between gap-2">
                    <div className="min-w-0 basis-full sm:basis-0 sm:flex-1">
                      <p className="text-sm font-medium break-words" style={{ color: "var(--text-primary)" }}>
                        {q.question}
                      </p>
                      <p className="mt-0.5 text-xs" style={{ color: "var(--text-muted)" }}>
                        Asked {q.count}× · last {timeAgo(q.last_asked_at)}
                        {q.channel === "web" ? " · website chat" : ""}
                      </p>
                    </div>
                    {open !== key && (
                      <div className="flex w-full gap-2 sm:w-auto">
                        <button
                          type="button"
                          className={`${primaryBtn} flex-1 sm:flex-none`}
                          style={{ backgroundColor: "var(--brand)" }}
                          disabled={full}
                          title={full ? `Limit of ${view.max_facts} details reached` : undefined}
                          onClick={() => setOpen(key)}
                        >
                          Add answer
                        </button>
                        <button type="button" className={`${ghostBtn} flex-1 sm:flex-none`} style={{ color: "var(--text-secondary)" }} onClick={() => dismiss(q)}>
                          Dismiss
                        </button>
                      </div>
                    )}
                  </div>
                  {open === key && (
                    <FactForm
                      customerQuestion={q.question}
                      initialQuestion={q.suggested_name ?? ""}
                      saveLabel="Save answer"
                      onCancel={() => setOpen(null)}
                      onSave={async (question, answer) => {
                        await api.answerQuestion(id, q.id, answer, question);
                        await done("Saved. The bot will answer this from now on.");
                      }}
                    />
                  )}
                </li>
              );
            })}
          </ul>
        )}
      </section>

      {/* (b) Industry checklist */}
      <section className="rounded-2xl p-5 space-y-3" style={cardStyle}>
        <SectionHeader
          title="Details customers usually ask"
          help="A starter list for your kind of business. A detail counts as added when it's in your bot's details below or already in its instructions."
          right={checklist.locked ? (
            <p className="flex items-center gap-2 text-xs" style={{ color: "var(--text-muted)" }}>
              Business type
              <span className="text-sm font-medium" style={{ color: "var(--text-secondary)" }}>{checklist.label}</span>
            </p>
          ) : (
            <label className="flex items-center gap-2 text-xs" style={{ color: "var(--text-muted)" }}>
              Business type
              <select
                className="min-h-11 rounded-lg px-2 py-1.5 text-sm sm:min-h-0"
                style={inputStyle}
                value={checklist.industry}
                onChange={(e) => changeType(e.target.value)}
              >
                {checklist.industries.map((o) => (
                  <option key={o.id} value={o.id}>{o.label}</option>
                ))}
              </select>
            </label>
          )}
        />
        <div>
          <div className="flex items-baseline justify-between text-sm">
            <span style={{ color: "var(--text-primary)" }}>
              <b>{checklist.covered} of {checklist.total}</b> common details added
            </span>
            {checklist.detected && !checklist.locked && (
              <span className="text-xs" style={{ color: "var(--text-muted)" }}>Guessed: {checklist.label}</span>
            )}
          </div>
          <div className="mt-2 h-2 w-full overflow-hidden rounded-full" style={{ backgroundColor: "var(--bg-hover)" }}>
            <div className="h-full rounded-full" style={{ width: `${pct}%`, background: "var(--brand-gradient)" }} />
          </div>
        </div>
        <ul className="space-y-2">
          {missing.map((item: ChecklistItem) => {
            const key = `c${item.key}`;
            return (
              <li key={item.key} className="rounded-xl p-3" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border-soft)" }}>
                <div className="flex items-center justify-between gap-2">
                  <div className="min-w-0">
                    <p className="text-sm font-medium" style={{ color: "var(--text-primary)" }}>{item.question}</p>
                    {open !== key && (
                      <p className="text-xs truncate" style={{ color: "var(--text-muted)" }}>e.g. {item.example}</p>
                    )}
                  </div>
                  {open !== key && (
                    <button
                      type="button"
                      className={ghostBtn}
                      style={{ color: "var(--brand)", border: "1px solid var(--border)" }}
                      disabled={full}
                      onClick={() => setOpen(key)}
                    >
                      + Add
                    </button>
                  )}
                </div>
                {open === key && (
                  <FactForm
                    initialQuestion={item.question}
                    placeholder={`e.g. ${item.example}`}
                    onCancel={() => setOpen(null)}
                    onSave={async (question, answer) => {
                      await api.addFact(id, { question, answer, topic_key: item.key });
                      await done(`Added "${question}".`);
                    }}
                  />
                )}
              </li>
            );
          })}
        </ul>
        {covered.length > 0 && (
          <p className="text-xs" style={{ color: "var(--text-muted)" }}>
            Already covered:{" "}
            {covered.map((i) => i.question + (i.source === "instructions" ? " (in instructions)" : "")).join(" · ")}
          </p>
        )}
      </section>

      {/* (c) Facts */}
      <section className="rounded-2xl p-5 space-y-3" style={cardStyle}>
        <SectionHeader
          title={`What your bot knows (${facts.length})`}
          help="The bot treats these as true and answers from them in the customer's language. Use Configuration for the bot's tone and flow."
          right={
            open !== "new" && (
              <button
                type="button"
                className={ghostBtn}
                style={{ color: "var(--brand)", border: "1px solid var(--border)" }}
                disabled={full}
                onClick={() => setOpen("new")}
              >
                + Add a detail
              </button>
            )
          }
        />
        {open === "new" && (
          <FactForm
            onCancel={() => setOpen(null)}
            onSave={async (question, answer) => {
              await api.addFact(id, { question, answer });
              await done(`Added "${question}".`);
            }}
          />
        )}
        {full && (
          <Alert variant="warning" size="sm">
            You&apos;ve reached {view.max_facts} details. Delete or combine some to add more.
          </Alert>
        )}
        {facts.length === 0 && open !== "new" ? (
          <p className="text-sm" style={{ color: "var(--text-muted)" }}>
            No details yet. Start with the checklist above, which covers what customers ask most.
          </p>
        ) : (
          <ul className="divide-y" style={{ borderColor: "var(--border-soft)" }}>
            {facts.map((f) => {
              const key = `f${f.id}`;
              return (
                <li key={f.id} className="py-3" style={{ borderColor: "var(--border-soft)" }}>
                  {open === key ? (
                    <FactForm
                      initialQuestion={f.question}
                      initialAnswer={f.answer}
                      onCancel={() => setOpen(null)}
                      onSave={async (question, answer) => {
                        await api.updateFact(id, f.id, { question, answer, topic_key: f.topic_key });
                        await done("Saved.");
                      }}
                    />
                  ) : (
                    <div className="flex items-start justify-between gap-3">
                      <div className="min-w-0">
                        <p className="text-sm font-medium break-words" style={{ color: "var(--text-primary)" }}>{f.question}</p>
                        <p className="mt-0.5 text-sm whitespace-pre-line break-words" style={{ color: "var(--text-secondary)" }}>{f.answer}</p>
                      </div>
                      <div className="flex shrink-0 gap-1">
                        <button type="button" className={ghostBtn} style={{ color: "var(--text-secondary)" }} onClick={() => setOpen(key)}>
                          Edit
                        </button>
                        <button type="button" className={ghostBtn} style={{ color: "var(--danger)" }} onClick={() => removeFact(f)}>
                          Delete
                        </button>
                      </div>
                    </div>
                  )}
                </li>
              );
            })}
          </ul>
        )}
      </section>

      <p className="text-xs" style={{ color: "var(--text-muted)" }}>
        Tip: add a unit such as &quot;per night&quot; or &quot;per kg&quot; to a product&apos;s price in{" "}
        <Link href="/products" className="underline">Products</Link> so the bot quotes it exactly.
      </p>
    </div>
  );
}
