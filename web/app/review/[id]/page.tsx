"use client";

import { useEffect, useState } from "react";
import { useParams } from "next/navigation";
import Stars from "@/components/website/Stars";
import { api } from "@/lib/api";
import { REVIEW_CONTACT_MAX, REVIEW_FEEDBACK_MAX, REVIEW_TEXT_MAX } from "@/lib/config";

type Landing = { business_name: string; category: string; review_url: string; enabled: boolean };
type Phase = "loading" | "unavailable" | "rate" | "google" | "feedback" | "thanks_google" | "thanks_feedback";

export default function ReviewLanding() {
  const params = useParams();
  const id = String(params.id || "");

  const [landing, setLanding] = useState<Landing | null>(null);
  const [phase, setPhase] = useState<Phase>("loading");
  const [rating, setRating] = useState(0);

  // google path
  const [suggestions, setSuggestions] = useState<string[]>([]);
  const [picked, setPicked] = useState("");
  const [loadingSug, setLoadingSug] = useState(false);
  const [copied, setCopied] = useState(false);

  // feedback path
  const [feedback, setFeedback] = useState("");
  const [contact, setContact] = useState("");
  const [busy, setBusy] = useState(false);
  const [submitErr, setSubmitErr] = useState("");

  useEffect(() => {
    (async () => {
      const l = await api.publicReviewLanding(id).catch(() => null);
      if (!l || !l.enabled) { setPhase("unavailable"); return; }
      setLanding(l); setPhase("rate");
    })();
  }, [id]);

  const fetchSuggestions = async (n: number) => {
    setLoadingSug(true);
    try {
      const r = await api.publicReviewSuggest(id, n);
      setSuggestions(r.suggestions || []);
      setPicked(r.suggestions?.[0] || "");
    } catch { setSuggestions([]); }
    finally { setLoadingSug(false); }
  };

  // De-gated: EVERY rating advances to the same public-Google screen. The star only
  // seeds the AI-draft tone — it never withholds the Google CTA. (Compliance: no
  // rating-based routing. Private feedback is a voluntary side-door offered to all,
  // reachable only by an explicit tap on the secondary link.)
  const choose = async (n: number) => {
    setRating(n);
    setSubmitErr("");
    setPhase("google");
    await fetchSuggestions(n);
  };

  const needStar = "Tap a star rating first — Google reviews need one.";

  const regenerate = () => {
    if (!rating) { setSubmitErr(needStar); return; }
    fetchSuggestions(rating);
  };

  // Back to the Google screen from feedback: drafts only ever load for a real star
  // (never for "no rating"); with no star the screen asks for one first.
  const toGoogle = () => {
    setSubmitErr("");
    setPhase("google");
    if (rating) fetchSuggestions(rating);
    else { setSuggestions([]); setPicked(""); }
  };

  // Tone-adaptive but destination-constant: the words change with the rating, the
  // Google CTA never does. Never claims we wrote them a 5-star review.
  const googleHeading = (n: number) =>
    n >= 4 ? "Awesome — thank you! 🎉"
      : n === 3 ? "Thanks for the honest rating."
        : "Thanks — mind sharing a bit publicly?";

  // Selecting a suggestion copies it to the clipboard immediately, so it's ready
  // to paste the moment Google opens.
  const pick = (s: string) => {
    setPicked(s);
    navigator.clipboard?.writeText(s).catch(() => {});
    setCopied(true);
  };

  const submitGoogle = async () => {
    if (!rating) { setSubmitErr(needStar); return; }
    setBusy(true); setSubmitErr("");
    try {
      if (picked.trim()) await navigator.clipboard?.writeText(picked.trim()).catch(() => {});
      const r = await api.publicReviewSubmit(id, { rating, intent: "google", text: picked.trim() });
      setCopied(true);
      setPhase("thanks_google");
      const url = r.review_url || landing?.review_url;
      if (url) setTimeout(() => window.open(url, "_blank", "noopener"), 350);
    } catch {
      setSubmitErr("Couldn't submit just now. Please check your connection and try again.");
    } finally { setBusy(false); }
  };

  // rating is optional — a customer can send feedback without tapping a star (rating 0).
  // Only reach the thank-you screen on a real success, so failed feedback is never lost.
  const submitFeedback = async () => {
    setBusy(true); setSubmitErr("");
    try {
      await api.publicReviewSubmit(id, { rating, intent: "feedback", feedback: feedback.trim(), contact: contact.trim() });
      setPhase("thanks_feedback");
    } catch {
      setSubmitErr("Couldn't send your feedback just now. Please check your connection and try again.");
    } finally { setBusy(false); }
  };

  const name = landing?.business_name?.trim() || "us";
  const owner = landing?.business_name?.trim() || "The team";

  return (
    <div className="min-h-screen flex flex-col items-center justify-center gap-3 px-4 py-6"
      style={{ background: "linear-gradient(160deg,#0b1020 0%,#11182e 55%,#0b1020 100%)" }}>
      <div className="w-full max-w-md rounded-3xl bg-white p-6 sm:p-7 shadow-2xl">
        {phase === "loading" && <p className="text-center text-slate-400 py-10">Loading…</p>}

        {phase === "unavailable" && (
          <div className="text-center py-8">
            <div className="text-4xl mb-3">🔌</div>
            <h1 className="text-lg font-bold text-slate-800">Review page unavailable</h1>
            <p className="mt-2 text-sm text-slate-500">This link isn&apos;t active right now. Please ask the business for an updated link.</p>
          </div>
        )}

        {phase === "rate" && (
          <div className="text-center">
            <div className="mx-auto mb-4 grid h-14 w-14 place-items-center rounded-2xl text-2xl" style={{ backgroundColor: "#fff7ed" }}>⭐</div>
            <h1 className="text-xl font-bold text-slate-900">How was your experience<br />with {name}?</h1>
            <p className="mt-2 text-sm text-slate-500">Tap to rate — it only takes a few seconds.</p>
            <div className="mt-6 flex justify-center">
              <Stars value={rating} size={42} onSelect={choose} />
            </div>
            <PrivateLink onClick={() => { setSubmitErr(""); setPhase("feedback"); }} label="Just want to share private feedback? →" />
          </div>
        )}

        {phase === "google" && (
          <div>
            <div className="text-center">
              <Stars value={rating} size={32} onSelect={choose} />
              {rating ? (
                <>
                  <h1 className="mt-3 text-lg font-bold text-slate-900">{googleHeading(rating)}</h1>
                  <p className="mt-1 text-sm text-slate-500">Here are a few reviews you can use. Pick one, tweak it, then post to Google — it takes seconds. (Tap the stars to change your rating.)</p>
                </>
              ) : (
                <>
                  <h1 className="mt-3 text-lg font-bold text-slate-900">Tap a star rating to start</h1>
                  <p className="mt-1 text-sm text-slate-500">Google reviews need a star rating. Tap one above and we&apos;ll suggest a review that matches it.</p>
                </>
              )}
            </div>
            {!rating ? null : loadingSug ? (
              <Generating />
            ) : (
              <div className="mt-5">
                <p className="mb-2 text-xs text-slate-400">Pick one you like ({suggestions.length} options — scroll for more):</p>
                <div className="max-h-[34vh] space-y-2 overflow-y-auto rounded-xl pr-1" style={{ scrollbarWidth: "thin" }}>
                  {suggestions.map((s, i) => (
                    <button key={i} onClick={() => pick(s)}
                      className="block w-full rounded-xl border p-3 text-left text-sm transition-colors animate-fade-up"
                      style={{ borderColor: picked === s ? "#5448d9" : "#e2e8f0", backgroundColor: picked === s ? "#fff7ed" : "#fff", color: "#334155", animationDelay: `${Math.min(i, 5) * 80}ms` }}>
                      {s}
                    </button>
                  ))}
                </div>
                <button onClick={regenerate} disabled={loadingSug} className="mt-2 text-xs font-medium text-orange-600 disabled:opacity-50">↻ Show different suggestions</button>
              </div>
            )}
            {!!rating && !loadingSug && (
              <>
                <textarea value={picked} onChange={(e) => { setPicked(e.target.value); setCopied(false); }} rows={4} maxLength={REVIEW_TEXT_MAX}
                  className="mt-3 w-full rounded-xl border border-slate-200 p-3 text-sm text-slate-700 focus:border-orange-400 focus:outline-none"
                  placeholder="Write your review…" />
                {copied && <p className="mt-1 text-xs font-medium text-green-600">✓ Copied — just paste it on Google.</p>}
                <button onClick={submitGoogle} disabled={busy || !picked.trim()}
                  className="mt-3 w-full rounded-xl py-3 text-sm font-semibold text-white disabled:opacity-50" style={{ backgroundColor: "#5448d9" }}>
                  {busy ? "Opening…" : "Post my review on Google"}
                </button>
                {submitErr && <p className="mt-2 text-center text-xs font-medium text-red-600">{submitErr}</p>}
              </>
            )}
            <PrivateLink onClick={() => { setSubmitErr(""); setPhase("feedback"); }} label={`Prefer to tell ${name} privately instead? →`} />
          </div>
        )}

        {phase === "feedback" && (
          <div>
            <div className="text-center">
              <Stars value={rating} size={32} onSelect={setRating} />
              {!rating && <p className="mt-1 text-xs text-slate-400">Add a rating (optional)</p>}
              <h1 className="mt-3 text-lg font-bold text-slate-900">Tell {name} privately</h1>
              <p className="mt-1 text-sm text-slate-500">This goes straight to the owner — privately. It won&apos;t be posted publicly.</p>
            </div>
            <textarea value={feedback} onChange={(e) => setFeedback(e.target.value)} rows={4} maxLength={REVIEW_FEEDBACK_MAX}
              className="mt-4 w-full rounded-xl border border-slate-200 p-3 text-sm text-slate-700 focus:border-orange-400 focus:outline-none"
              placeholder="Share your experience…" />
            <input value={contact} onChange={(e) => setContact(e.target.value)} maxLength={REVIEW_CONTACT_MAX}
              className="mt-2 w-full rounded-xl border border-slate-200 p-3 text-sm text-slate-700 focus:border-orange-400 focus:outline-none"
              placeholder="Phone or email (optional)" />
            <button onClick={submitFeedback} disabled={busy || !feedback.trim()}
              className="mt-3 w-full rounded-xl py-3 text-sm font-semibold text-white disabled:opacity-50" style={{ backgroundColor: "#5448d9" }}>
              {busy ? "Sending…" : "Send privately"}
            </button>
            {submitErr && <p className="mt-2 text-center text-xs font-medium text-red-600">{submitErr}</p>}
            <PrivateLink onClick={toGoogle} label="Actually, I'll post on Google →" />
          </div>
        )}

        {phase === "thanks_google" && (
          <div className="text-center py-6">
            <div className="text-4xl mb-3">🙏</div>
            <h1 className="text-lg font-bold text-slate-900">Almost done!</h1>
            <p className="mt-2 text-sm text-slate-500">On Google, set your rating and paste your review (we&apos;ve copied it), then hit Post.</p>
            <div className="mt-3 flex flex-col items-center gap-1">
              <span className="text-xs text-slate-400">Tap this many stars on Google:</span>
              <Stars value={rating} size={26} />
            </div>
            {landing?.review_url && (
              <a href={landing.review_url} target="_blank" rel="noreferrer" className="mt-4 inline-block rounded-xl px-5 py-2.5 text-sm font-semibold text-white" style={{ backgroundColor: "#5448d9" }}>Open Google again</a>
            )}
          </div>
        )}

        {phase === "thanks_feedback" && (
          <div className="text-center py-8">
            <div className="text-4xl mb-3">💚</div>
            <h1 className="text-lg font-bold text-slate-900">Thanks — {owner} has your message.</h1>
            <p className="mt-2 text-sm text-slate-500">It went privately to the owner. We really appreciate you taking the time.</p>
          </div>
        )}
      </div>
      <p className="shrink-0 text-[11px] text-slate-500">Powered by <span className="font-semibold text-slate-300">SmartSeller</span></p>
    </div>
  );
}

// PrivateLink — the always-available, calm secondary door to private feedback (and its
// mirror back to Google). Offered to EVERYONE up front, never triggered by a rating —
// this voluntary side-door is what keeps the flow non-gating.
function PrivateLink({ onClick, label }: { onClick: () => void; label: string }) {
  return (
    <div className="mt-5 flex justify-center">
      <button onClick={onClick}
        className="min-h-11 px-2 text-xs font-medium text-slate-400 underline underline-offset-2 hover:text-slate-600">
        {label}
      </button>
    </div>
  );
}

// Generating is the friendly "AI is writing your review" animation: a pulsing
// gradient orb with a sparkle, a typing label, and shimmering placeholder lines.
function Generating() {
  return (
    <div className="mt-6 flex flex-col items-center py-4 text-center">
      <div className="relative h-16 w-16">
        <span className="absolute inset-0 animate-ping rounded-full" style={{ backgroundColor: "#fdba74", opacity: 0.5 }} />
        <span className="absolute inset-0 grid place-items-center rounded-full text-2xl shadow-lg"
          style={{ background: "linear-gradient(135deg,#6d5ee2,#5448d9)" }}>
          <span className="animate-pulse">✨</span>
        </span>
      </div>
      <p className="mt-4 flex items-center gap-1 text-sm font-semibold text-slate-700">
        Writing your review
        <span className="inline-flex gap-0.5">
          {[0, 1, 2].map((i) => (
            <span key={i} className="h-1 w-1 animate-bounce rounded-full bg-orange-500" style={{ animationDelay: `${i * 150}ms` }} />
          ))}
        </span>
      </p>
      <p className="mt-1 text-xs text-slate-400">Crafting something genuine, just for you</p>
      <div className="mt-5 w-full space-y-2">
        {[0, 1, 2].map((i) => (
          <div key={i} className="h-14 animate-pulse rounded-xl"
            style={{ background: "linear-gradient(90deg,#f8fafc,#f1f5f9,#f8fafc)", animationDelay: `${i * 200}ms` }} />
        ))}
      </div>
    </div>
  );
}
