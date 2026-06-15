// Honest credibility band (no fabricated customer testimonials). Every marker
// below is something SmartSeller genuinely runs on, which builds trust without
// inventing social proof.
const markers = [
  {
    label: "Official WhatsApp Business API",
    sub: "Meta Cloud API",
    icon: (
      <svg viewBox="0 0 24 24" fill="currentColor" className="h-5 w-5">
        <path d="M17.472 14.382c-.297-.149-1.758-.867-2.03-.967-.273-.099-.471-.148-.67.15-.197.297-.767.966-.94 1.164-.173.199-.347.223-.644.075-.297-.15-1.255-.463-2.39-1.475-.883-.788-1.48-1.761-1.653-2.059-.173-.297-.018-.458.13-.606.134-.133.298-.347.446-.52.149-.174.198-.298.298-.497.099-.198.05-.371-.025-.52-.075-.149-.669-1.612-.916-2.207-.242-.579-.487-.5-.669-.51-.173-.008-.371-.01-.57-.01-.198 0-.52.074-.792.372-.272.297-1.04 1.016-1.04 2.479 0 1.462 1.065 2.875 1.213 3.074.149.198 2.096 3.2 5.077 4.487.709.306 1.262.489 1.694.625.712.227 1.36.195 1.871.118.571-.085 1.758-.719 2.006-1.413.248-.694.248-1.289.173-1.413-.074-.124-.272-.198-.57-.347" />
      </svg>
    ),
  },
  {
    label: "SEO-ready for Google",
    sub: "Ranks for your city",
    icon: (
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2} className="h-5 w-5">
        <circle cx="11" cy="11" r="7" strokeLinecap="round" />
        <path d="m20 20-3.5-3.5" strokeLinecap="round" />
      </svg>
    ),
  },
  {
    label: "Secure online payments",
    sub: "Server-verified orders",
    icon: (
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2} className="h-5 w-5">
        <rect x="3" y="6" width="18" height="13" rx="2.5" />
        <path d="M3 10h18" strokeLinecap="round" />
      </svg>
    ),
  },
  {
    label: "Powered by AI",
    sub: "Replies in Hindi & English",
    icon: (
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2} className="h-5 w-5">
        <path
          d="M12 3l1.8 4.6L18 9l-4.2 1.4L12 15l-1.8-4.6L6 9l4.2-1.4L12 3Z"
          strokeLinejoin="round"
        />
        <path d="M18.5 14.5l.7 1.8 1.8.7-1.8.7-.7 1.8-.7-1.8-1.8-.7 1.8-.7.7-1.8Z" strokeLinejoin="round" />
      </svg>
    ),
  },
];

export default function TrustBand() {
  return (
    <section className="border-b border-slate-100 bg-white">
      <div className="container-px py-8">
        <p className="mb-6 text-center text-xs font-semibold uppercase tracking-[0.18em] text-slate-400">
          Built on the platforms you already trust
        </p>
        <div className="grid grid-cols-2 gap-x-6 gap-y-6 sm:grid-cols-4">
          {markers.map((m) => (
            <div key={m.label} className="flex items-center justify-center gap-3 text-center sm:text-left">
              <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-orange-50 text-orange-500">
                {m.icon}
              </span>
              <div className="min-w-0">
                <p className="text-sm font-semibold leading-tight text-slate-800">{m.label}</p>
                <p className="text-xs text-slate-400">{m.sub}</p>
              </div>
            </div>
          ))}
        </div>
      </div>
    </section>
  );
}
