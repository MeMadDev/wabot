import type { HeaderFormat, TemplateButton } from "@/lib/api";

// Live WhatsApp-style preview of a template message. Shared by the Templates
// builder and the broadcast "Review & send" modal so both render identically.
// Colours are WhatsApp's own chat palette (theme-independent on-dark chrome),
// matching the rest of the app's chat surfaces.
export default function TemplatePreview({ headerFormat, headerText, headerMediaURL, body, samples, footer, buttons }: {
  headerFormat: HeaderFormat; headerText: string; headerMediaURL: string; body: string; samples: string[]; footer: string; buttons: TemplateButton[];
}) {
  const filled = body.replace(/\{\{\s*(\d+)\s*\}\}/g, (_, n) => samples[Number(n) - 1] || `{{${n}}}`);
  const filledHeader = headerText.replace(/\{\{\s*(\d+)\s*\}\}/g, () => "Sample");
  const cta = buttons.filter((b) => b.type !== "quick_reply");
  const quick = buttons.filter((b) => b.type === "quick_reply");
  return (
    <div className="mx-auto max-w-[260px]">
      <div className="overflow-hidden rounded-lg rounded-tl-none" style={{ backgroundColor: "#005C4B", boxShadow: "0 1px 1px rgba(0,0,0,0.3)" }}>
        {headerFormat === "image" && (headerMediaURL ? <img src={headerMediaURL} alt="" className="h-32 w-full object-cover" /> : <div className="grid h-32 place-items-center text-3xl" style={{ backgroundColor: "rgba(255,255,255,0.08)" }}>🖼</div>)}
        {(headerFormat === "video" || headerFormat === "document") && <div className="grid h-24 place-items-center text-2xl" style={{ backgroundColor: "rgba(255,255,255,0.08)" }}>{headerFormat === "video" ? "🎬" : "📄"}</div>}
        <div className="px-2.5 py-2 text-[13px]" style={{ color: "#E9EDEF" }}>
          {headerFormat === "text" && filledHeader && <p className="mb-1 font-bold">{filledHeader}</p>}
          <p className="whitespace-pre-wrap break-words">{filled || <span style={{ color: "rgba(255,255,255,0.4)" }}>Your message preview…</span>}</p>
          {footer && <p className="mt-1.5 text-[11px]" style={{ color: "rgba(255,255,255,0.5)" }}>{footer}</p>}
          <p className="mt-1 text-right text-[10px]" style={{ color: "rgba(255,255,255,0.45)" }}>12:30 pm</p>
        </div>
      </div>
      {cta.map((b, i) => (
        <div key={i} className="mt-1 rounded-lg py-2 text-center text-[13px] font-medium" style={{ backgroundColor: "#1F2C34", color: "#53BDEB" }}>
          {b.type === "url" ? "🔗" : b.type === "phone_number" ? "📞" : "🏷️"} {b.text || (b.type === "copy_code" ? "Copy code" : "Button")}
        </div>
      ))}
      {quick.length > 0 && (
        <div className="mt-1 flex flex-wrap gap-1">
          {quick.map((b, i) => <div key={i} className="flex-1 rounded-lg py-2 text-center text-[13px] font-medium" style={{ backgroundColor: "#1F2C34", color: "#53BDEB" }}>{b.text || "Reply"}</div>)}
        </div>
      )}
    </div>
  );
}
