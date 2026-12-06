"use client";

import { useState } from "react";
import Reveal from "@/components/Reveal";
import ExampleChat from "@/components/petshop/ExampleChat";
import { PETSHOP_STEPS, type ChatLang } from "@/lib/petshop";

const LANGS: { id: ChatLang; label: string }[] = [
  { id: "en", label: "English" },
  { id: "hi", label: "Hinglish" },
];

export default function PetShopSteps() {
  const [lang, setLang] = useState<ChatLang>("en");

  return (
    <>
      <div className="mt-8 flex justify-center">
        <div
          role="group"
          aria-label="Message language"
          className="inline-flex rounded-xl border border-slate-200 bg-slate-50 p-1"
        >
          {LANGS.map((l) => {
            const selected = l.id === lang;
            return (
              <button
                key={l.id}
                type="button"
                aria-pressed={selected}
                onClick={() => setLang(l.id)}
                className={`min-h-[44px] rounded-lg px-4 text-sm font-semibold transition-colors focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-orange-500 ${
                  selected ? "bg-white text-slate-900 shadow-sm" : "text-slate-500 hover:text-slate-700"
                }`}
              >
                {l.label}
              </button>
            );
          })}
        </div>
      </div>

      <ol className="mx-auto mt-12 max-w-5xl space-y-16 sm:mt-16 lg:space-y-24">
        {PETSHOP_STEPS.map((step, i) => {
          const cardFirst = i % 2 === 1;
          return (
            <li key={step.title}>
              <Reveal y={20} blur={false} className="lg:grid lg:grid-cols-2 lg:items-center lg:gap-16">
                <div>
                  <span className="grid h-9 w-9 place-items-center rounded-full bg-orange-100 text-sm font-bold text-orange-700">
                    {i + 1}
                  </span>
                  <h3 className="mt-4 text-2xl font-bold text-slate-900 sm:text-3xl">{step.title}</h3>
                  <p className="mt-3 max-w-md text-base leading-relaxed text-slate-600 sm:text-lg">{step.body}</p>
                  <p className="mt-4 flex max-w-md gap-2 text-sm leading-relaxed text-slate-500">
                    <span aria-hidden className="text-orange-500">
                      ⓘ
                    </span>
                    <span>{step.note}</span>
                  </p>
                </div>
                <div className={`mx-auto mt-8 max-w-xl lg:mt-0 lg:w-full ${cardFirst ? "lg:order-first" : ""}`}>
                  <ExampleChat items={step.chat} lang={lang} />
                </div>
              </Reveal>
            </li>
          );
        })}
      </ol>
    </>
  );
}
