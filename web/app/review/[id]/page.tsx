"use client";

import { useEffect, useState } from "react";
import { useParams } from "next/navigation";
import Stars from "@/components/website/Stars";
import { api } from "@/lib/api";

type Landing = { business_name: string; category: string; intercept_threshold: number; review_url: string; enabled: boolean };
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

  const choose = async (n: number) => {
    setRating(n);
    const threshold = landing?.intercept_threshold || 4;
    if (n >= threshold) {
      setPhase("google");
      await fetchSuggestions(n);
    } else {
      setPhase("feedback");
    }
  };

  const regenerate = () => { if (rating) fetchSuggestions(rating); };

  // Selecting a suggestion copies it to the clipboard immediately, so it's ready
  // to paste the moment Google opens.
  const pick = (s: string) => {
    setPicked(s);
    navigator.clipboard?.writeText(s).catch(() => {});
    setCopied(true);
  };

  const submitGoogle = async () => {
    setBusy(true);
    try {
      if (picked.trim()) await navigator.clipboard?.writeText(picked.trim()).catch(() => {});
      const r = await api.publicReviewSubmit(id, { rating, text: picked.trim() });
      setCopied(true);
      setPhase("thanks_google");
      const url = r.review_url || landing?.review_url;
      if (url) setTimeout(() => window.open(url, "_blank", "noopener"), 350);
    } catch { /* still advance */ setPhase("thanks_google"); }
    finally { setBusy(false); }
  };

  const submitFeedback = async () => {
    setBusy(true);
    try { await api.publicReviewSubmit(id, { rating, feedback: feedback.trim(), contact: contact.trim() }); }
    catch { /* ignore */ }
    finally { setBusy(false); setPhase("thanks_feedback"); }
  };

  const name = landing?.business_name?.trim() || "us";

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
            <p className="mt-2 text-sm text-slate-500">Tap to rate — it takes 10 seconds.</p>
            <div className="mt-6 flex justify-center">
              <Stars value={rating} size={42} onSelect={choose} />
            </div>
          </div>
        )}

        {phase === "google" && (
          <div>
            <div className="text-center">
              <Stars value={rating} size={32} onSelect={choose} />
              <h1 className="mt-3 text-lg font-bold text-slate-900">Awesome! 🎉</h1>
              <p className="mt-1 text-sm text-slate-500">Pick a review you like, tweak it if you want, then post it to Google. (Tap the stars to change your rating.)</p>
            </div>
            {loadingSug ? (
              <Generating />
            ) : (
              <div className="mt-5">
                <p className="mb-2 text-xs text-slate-400">Pick one you like ({suggestions.length} options — scroll for more):</p>
                <div className="max-h-[34vh] space-y-2 overflow-y-auto rounded-xl pr-1" style={{ scrollbarWidth: "thin" }}>
                  {suggestions.map((s, i) => (
                    <button key={i} onClick={() => pick(s)}
                      className="block w-full rounded-xl border p-3 text-left text-sm transition-colors animate-fade-up"
                      style={{ borderColor: picked === s ? "#f97316" : "#e2e8f0", backgroundColor: picked === s ? "#fff7ed" : "#fff", color: "#334155", animationDelay: `${Math.min(i, 5) * 80}ms` }}>
                      {s}
                    </button>
                  ))}
                </div>
                <button onClick={regenerate} disabled={loadingSug} className="mt-2 text-xs font-medium text-orange-600 disabled:opacity-50">↻ Show different suggestions</button>
              </div>
            )}
            {!loadingSug && (
              <>
                <textarea value={picked} onChange={(e) => { setPicked(e.target.value); setCopied(false); }} rows={4}
                  className="mt-3 w-full rounded-xl border border-slate-200 p-3 text-sm text-slate-700 focus:border-orange-400 focus:outline-none"
                  placeholder="Write your review…" />
                {copied && <p className="mt-1 text-xs font-medium text-green-600">✓ Copied — just paste it on Google.</p>}
                <button onClick={submitGoogle} disabled={busy || !picked.trim()}
                  className="mt-3 w-full rounded-xl py-3 text-sm font-semibold text-white disabled:opacity-50" style={{ backgroundColor: "#f97316" }}>
                  {busy ? "Opening…" : "Post review on Google"}
                </button>
              </>
            )}
          </div>
        )}

        {phase === "feedback" && (
          <div>
            <div className="text-center">
              <Stars value={rating} size={32} onSelect={choose} />
              <h1 className="mt-3 text-lg font-bold text-slate-900">Tell us about your visit</h1>
              <p className="mt-1 text-sm text-slate-500">We&apos;d love to hear how it went — your review helps {name} improve. (Tap the stars to change your rating.)</p>
            </div>
            <textarea value={feedback} onChange={(e) => setFeedback(e.target.value)} rows={4}
              className="mt-4 w-full rounded-xl border border-slate-200 p-3 text-sm text-slate-700 focus:border-orange-400 focus:outline-none"
              placeholder="Share your experience…" />
            <input value={contact} onChange={(e) => setContact(e.target.value)}
              className="mt-2 w-full rounded-xl border border-slate-200 p-3 text-sm text-slate-700 focus:border-orange-400 focus:outline-none"
              placeholder="Phone or email (optional)" />
            <button onClick={submitFeedback} disabled={busy || !feedback.trim()}
              className="mt-3 w-full rounded-xl py-3 text-sm font-semibold text-white disabled:opacity-50" style={{ backgroundColor: "#f97316" }}>
              {busy ? "Sending…" : "Submit review"}
            </button>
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
              <a href={landing.review_url} target="_blank" rel="noreferrer" className="mt-4 inline-block rounded-xl px-5 py-2.5 text-sm font-semibold text-white" style={{ backgroundColor: "#f97316" }}>Open Google again</a>
            )}
          </div>
        )}

        {phase === "thanks_feedback" && (
          <div className="text-center py-8">
            <div className="text-4xl mb-3">💚</div>
            <h1 className="text-lg font-bold text-slate-900">Thank you for your review!</h1>
            <p className="mt-2 text-sm text-slate-500">We really appreciate you taking the time. {name} will be glad to hear it.</p>
          </div>
        )}
      </div>
      <p className="shrink-0 text-[11px] text-slate-500">Powered by <span className="font-semibold text-slate-300">SmartSeller</span></p>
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
          style={{ background: "linear-gradient(135deg,#fb923c,#f97316)" }}>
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
