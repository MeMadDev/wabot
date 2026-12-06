import { WA_BG, WA_IN, WA_MUTED, WA_TEXT, WA_TICK_READ } from "@/components/demo/WhatsAppDemo";
import { CHAT_SHOP_NAME, type ChatItem, type ChatLang } from "@/lib/petshop";

// A static WhatsApp message card (what the shop's customer would receive). Uses the
// same WhatsApp palette as the home-page demos; buttons are illustrative, not interactive.
export default function ExampleChat({ items, lang }: { items: ChatItem[]; lang: ChatLang }) {
  return (
    <figure
      className="relative mx-auto w-full max-w-[340px] overflow-hidden rounded-2xl shadow-xl"
      style={{ backgroundColor: WA_BG }}
    >
      <div className="flex items-center gap-3 px-4 py-3" style={{ backgroundColor: WA_IN }}>
        <span
          aria-hidden
          className="grid h-8 w-8 shrink-0 place-items-center rounded-full bg-gradient-to-br from-brand to-brand-light text-sm font-bold text-white"
        >
          {CHAT_SHOP_NAME[0]}
        </span>
        <div className="min-w-0 flex-1">
          <p className="truncate text-sm font-semibold" style={{ color: WA_TEXT }}>{CHAT_SHOP_NAME}</p>
          <p className="text-[11px]" style={{ color: WA_MUTED }}>
            Business account
          </p>
        </div>
        <span className="rounded-full bg-white/10 px-2 py-0.5 text-[10px] font-semibold uppercase tracking-wider" style={{ color: WA_TEXT }}>
          Example
        </span>
      </div>

      <div className="space-y-3 px-3 py-4">
        {items.map((item, i) =>
          item.kind === "date" ? (
            <div key={i} className="flex justify-center">
              <span
                className="rounded-md px-2.5 py-1 text-[11px] font-medium"
                style={{ backgroundColor: WA_IN, color: WA_MUTED }}
              >
                {item.label}
              </span>
            </div>
          ) : (
            <div key={i} className="max-w-[88%]">
              <div className="rounded-lg rounded-tl-none px-3 py-2" style={{ backgroundColor: WA_IN }}>
                <p
                  lang={lang === "hi" ? "hi-Latn" : "en"}
                  className="break-words text-[14px] leading-[1.45]"
                  style={{ color: WA_TEXT }}
                >
                  {item.text[lang]}
                </p>
                {item.footer && (
                  <p className="mt-1 text-[12px]" style={{ color: WA_MUTED }}>
                    {item.footer}
                  </p>
                )}
                <p className="mt-0.5 text-right text-[11px]" style={{ color: WA_MUTED }}>
                  {item.time}
                </p>
              </div>
              {item.buttons.map((b) => (
                <div
                  key={b}
                  className="mt-0.5 flex h-10 cursor-default items-center justify-center rounded-lg text-[13.5px] font-medium"
                  style={{ backgroundColor: WA_IN, color: WA_TICK_READ }}
                >
                  {b}
                </div>
              ))}
            </div>
          ),
        )}
      </div>
      <figcaption className="sr-only">Example WhatsApp message a customer would receive</figcaption>
    </figure>
  );
}
