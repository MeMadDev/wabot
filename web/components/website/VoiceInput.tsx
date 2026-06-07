"use client";

import { useEffect, useRef, useState } from "react";

// VoiceInput is a mic button backed by the browser Web Speech API (0 backend
// tokens, D4). It listens CONTINUOUSLY — it keeps the mic on through pauses until
// the user taps to stop, or a 60-second safety cap is reached (then it stops and
// can be tapped to start again). Recognised final phrases are appended via
// onResult. Where the API is unavailable (e.g. iOS Safari) it renders nothing —
// the user just types (graceful fallback).

const MAX_MS = 60_000;

type SpeechResult = { isFinal: boolean; 0: { transcript: string } };
type SpeechRec = {
  lang: string;
  interimResults: boolean;
  continuous: boolean;
  onresult: (e: { resultIndex: number; results: ArrayLike<SpeechResult> }) => void;
  onend: () => void;
  onerror: () => void;
  start: () => void;
  stop: () => void;
};

export default function VoiceInput({ onResult }: { onResult: (text: string) => void }) {
  const [supported, setSupported] = useState(false);
  const [listening, setListening] = useState(false);
  const [remaining, setRemaining] = useState(0);
  const recRef = useRef<SpeechRec | null>(null);
  const wantRef = useRef(false); // true while the user wants to keep listening
  const timeoutRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const tickRef = useRef<ReturnType<typeof setInterval> | null>(null);

  useEffect(() => {
    const w = window as unknown as { SpeechRecognition?: new () => SpeechRec; webkitSpeechRecognition?: new () => SpeechRec };
    const Ctor = w.SpeechRecognition || w.webkitSpeechRecognition;
    if (!Ctor) return;
    setSupported(true);
    const rec = new Ctor();
    rec.lang = "en-IN";
    rec.interimResults = true;
    rec.continuous = true;
    rec.onresult = (e) => {
      let finalChunk = "";
      for (let i = e.resultIndex; i < e.results.length; i++) {
        if (e.results[i].isFinal) finalChunk += e.results[i][0].transcript;
      }
      if (finalChunk.trim()) onResult(finalChunk.trim());
    };
    // The engine ends on its own after silence — restart it so we keep listening
    // until the user stops (or the 60s cap fires).
    rec.onend = () => {
      if (wantRef.current) {
        try { rec.start(); } catch { /* already starting */ }
      } else {
        setListening(false);
      }
    };
    rec.onerror = () => { /* keep wantRef; onend will restart or stop */ };
    recRef.current = rec;
    return () => {
      wantRef.current = false;
      try { rec.stop(); } catch { /* noop */ }
      if (timeoutRef.current) clearTimeout(timeoutRef.current);
      if (tickRef.current) clearInterval(tickRef.current);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  if (!supported) return null;

  const stop = () => {
    wantRef.current = false;
    setListening(false);
    setRemaining(0);
    if (timeoutRef.current) clearTimeout(timeoutRef.current);
    if (tickRef.current) clearInterval(tickRef.current);
    try { recRef.current?.stop(); } catch { /* noop */ }
  };

  const start = () => {
    const rec = recRef.current;
    if (!rec) return;
    wantRef.current = true;
    setListening(true);
    try { rec.start(); } catch { /* already started */ }
    const startedAt = Date.now();
    setRemaining(60);
    tickRef.current = setInterval(() => {
      setRemaining(Math.max(0, Math.ceil((MAX_MS - (Date.now() - startedAt)) / 1000)));
    }, 1000);
    timeoutRef.current = setTimeout(stop, MAX_MS);
  };

  return (
    <button
      type="button"
      onClick={() => (listening ? stop() : start())}
      title={listening ? "Listening… tap to stop" : "Tap to speak (hands-free up to 60s)"}
      className="flex h-11 shrink-0 items-center justify-center gap-2 rounded-xl px-3 transition-all"
      style={{
        backgroundColor: listening ? "var(--brand)" : "var(--bg-app)",
        border: "1px solid var(--border)",
        color: listening ? "#fff" : "var(--text-secondary)",
      }}
    >
      {listening ? (
        <>
          <span className="relative flex h-3 w-3">
            <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-white opacity-75" />
            <span className="relative inline-flex h-3 w-3 rounded-full bg-white" />
          </span>
          <span className="text-xs font-semibold tabular-nums">Stop · {remaining}s</span>
        </>
      ) : (
        <svg className="h-5 w-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
          <path strokeLinecap="round" strokeLinejoin="round" d="M19 11a7 7 0 01-14 0m7 7v3m0-3a4 4 0 01-4-4V7a4 4 0 118 0v4a4 4 0 01-4 4z" />
        </svg>
      )}
    </button>
  );
}
