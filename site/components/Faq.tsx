"use client";

import { useState } from "react";
import { AnimatePresence, motion } from "framer-motion";
import Reveal from "@/components/Reveal";
import { FAQS } from "@/lib/faqs";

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
    <div className="border-b border-slate-200">
      <button
        type="button"
        onClick={onToggle}
        aria-expanded={isOpen}
        className="flex w-full items-center justify-between gap-4 py-5 text-left"
      >
        <span className="font-semibold text-slate-900 text-base">{faq.q}</span>
        <svg
          className={`h-5 w-5 flex-shrink-0 text-orange-500 transition-transform duration-300 ${
            isOpen ? "rotate-180" : ""
          }`}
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
            <p className="pb-5 pr-9 text-slate-600 text-sm leading-relaxed">{faq.a}</p>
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
    <section id="faq" className="py-20 bg-white">
      <div className="max-w-3xl mx-auto px-6 lg:px-8">
        <Reveal className="text-center mb-10">
          <p className="text-orange-500 font-semibold text-sm tracking-wide uppercase mb-3">FAQ</p>
          <h2 className="text-3xl lg:text-4xl font-bold text-slate-900">Questions, answered</h2>
        </Reveal>

        <Reveal>
          <div className="border-t border-slate-200">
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
                  // Collapsing back to the short list: if an item beyond the fold is
                  // open, close it so we don't hide an expanded answer.
                  if (showAll && openIndex !== null && openIndex >= INITIAL_COUNT) {
                    setOpenIndex(null);
                  }
                  setShowAll(!showAll);
                }}
                className="inline-flex items-center gap-2 rounded-full border border-slate-300 px-6 py-2.5 text-sm font-semibold text-slate-700 transition-colors hover:border-orange-500 hover:text-orange-600"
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
        </Reveal>
      </div>
    </section>
  );
}
