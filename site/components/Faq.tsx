"use client";

import { useState } from "react";
import { AnimatePresence, motion } from "framer-motion";
import Reveal from "@/components/Reveal";
import { FAQS } from "@/lib/faqs";
import { SUPPORT_MAILTO } from "@/lib/config";

// How many questions to show before the "View more" toggle.
const INITIAL_COUNT = 5;

function FaqItem({
  faq,
  isOpen,
  onToggle,
}: {
  faq: { q: string; a: string };
  isOpen: boolean;
  onToggle: () => void;
}) {
  return (
    <div
      className={`rounded-2xl border bg-white transition-colors ${
        isOpen ? "border-orange-200 shadow-[0_18px_40px_-28px_rgba(15,23,42,0.3)]" : "border-slate-200"
      }`}
    >
      <button
        type="button"
        onClick={onToggle}
        aria-expanded={isOpen}
        className="flex w-full items-center justify-between gap-4 px-5 py-4 text-left"
      >
        <span className="text-base font-semibold text-slate-900">{faq.q}</span>
        <svg
          className={`h-5 w-5 flex-shrink-0 text-orange-500 transition-transform duration-300 ${isOpen ? "rotate-180" : ""}`}
          fill="none"
          viewBox="0 0 24 24"
          strokeWidth={2}
          stroke="currentColor"
          aria-hidden="true"
        >
          <path strokeLinecap="round" strokeLinejoin="round" d="m19.5 8.25-7.5 7.5-7.5-7.5" />
        </svg>
      </button>
      <AnimatePresence initial={false}>
        {isOpen && (
          <motion.div
            initial={{ height: 0, opacity: 0 }}
            animate={{ height: "auto", opacity: 1 }}
            exit={{ height: 0, opacity: 0 }}
            transition={{ duration: 0.3, ease: [0.22, 1, 0.36, 1] }}
            className="overflow-hidden"
          >
            <p className="px-5 pb-5 text-sm leading-relaxed text-slate-600">{faq.a}</p>
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  );
}

export default function Faq() {
  const [openIndex, setOpenIndex] = useState<number | null>(0);
  const [showAll, setShowAll] = useState(false);

  const visible = showAll ? FAQS : FAQS.slice(0, INITIAL_COUNT);
  const hasMore = FAQS.length > INITIAL_COUNT;

  return (
    <section id="faq" className="bg-paper-warm py-24">
      <div className="container-px max-w-3xl">
        <Reveal className="mb-10 text-center">
          <p className="eyebrow mb-4 justify-center text-orange-600">FAQ</p>
          <h2 className="text-3xl font-bold text-slate-900 sm:text-4xl">Questions, answered</h2>
        </Reveal>

        <Reveal>
          <div className="space-y-3">
            {visible.map((f, i) => (
              <FaqItem
                key={f.q}
                faq={f}
                isOpen={openIndex === i}
                onToggle={() => setOpenIndex(openIndex === i ? null : i)}
              />
            ))}
          </div>

          {hasMore && (
            <div className="mt-8 text-center">
              <button
                type="button"
                onClick={() => {
                  if (showAll && openIndex !== null && openIndex >= INITIAL_COUNT) {
                    setOpenIndex(null);
                  }
                  setShowAll(!showAll);
                }}
                className="inline-flex items-center gap-2 rounded-full border border-slate-300 bg-white px-6 py-2.5 text-sm font-semibold text-slate-700 transition-colors hover:border-orange-500 hover:text-orange-600"
              >
                {showAll ? "Show less" : `View all ${FAQS.length} questions`}
                <svg
                  className={`h-4 w-4 transition-transform duration-300 ${showAll ? "rotate-180" : ""}`}
                  fill="none"
                  viewBox="0 0 24 24"
                  strokeWidth={2}
                  stroke="currentColor"
                  aria-hidden="true"
                >
                  <path strokeLinecap="round" strokeLinejoin="round" d="m19.5 8.25-7.5 7.5-7.5-7.5" />
                </svg>
              </button>
            </div>
          )}

          <p className="mt-8 text-center text-sm text-slate-500">
            Still have a question?{" "}
            <a href={SUPPORT_MAILTO} className="-my-3 inline-block py-3 font-medium text-orange-600 hover:underline">
              Email our team →
            </a>
          </p>
        </Reveal>
      </div>
    </section>
  );
}
