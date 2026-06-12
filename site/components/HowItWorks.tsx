const APP_URL = "https://wabot-sooty.vercel.app";

type Step = { step: string; title: string; detail: string };
type Stage = {
  number: string;
  label: string;
  title: string;
  description: string;
  color: string;
  iconBg: string;
  stepColor: string;
  steps: Step[];
};

const stages: Stage[] = [
  {
    number: "01",
    label: "Stage 1",
    title: "Launch your website",
    description: "Your storefront is live in minutes — no code, no designers, no waiting.",
    color: "border-blue-200",
    iconBg: "bg-blue-500",
    stepColor: "bg-blue-50 border-blue-100 text-blue-700",
    steps: [
      {
        step: "1",
        title: "Add your products & services",
        detail: "Tell us what you sell, your prices, and a bit about your business. Takes under 5 minutes.",
      },
      {
        step: "2",
        title: "Pick a template",
        detail: "Choose from pre-built templates designed for salons, boutiques, clinics, and more. We customise it for you.",
      },
      {
        step: "3",
        title: "Go live on your subdomain",
        detail: "Your website is instantly live at yourbusiness.smartseller.in — SEO-optimised and ready for Google.",
      },
    ],
  },
  {
    number: "02",
    label: "Stage 2",
    title: "Activate your WhatsApp bot",
    description: "Your AI bot is auto-built from your website — test it, then go live.",
    color: "border-emerald-200",
    iconBg: "bg-emerald-500",
    stepColor: "bg-emerald-50 border-emerald-100 text-emerald-700",
    steps: [
      {
        step: "1",
        title: "AI drafts your bot automatically",
        detail: "We read your website and generate your full bot — templates, responses, and product catalog — in under a minute.",
      },
      {
        step: "2",
        title: "Test it in-app before going live",
        detail: "Chat with your bot inside the dashboard. Adjust the tone, add responses, edit prices. No WhatsApp needed yet.",
      },
      {
        step: "3",
        title: "Connect your WhatsApp number",
        detail: "Add your business WhatsApp. Your AI is live. It handles every enquiry, booking, and order — automatically.",
      },
    ],
  },
  {
    number: "03",
    label: "Stage 3",
    title: "Turn on Instagram",
    description: "Every Instagram follower becomes a potential WhatsApp customer.",
    color: "border-pink-200",
    iconBg: "bg-gradient-to-br from-purple-500 via-pink-500 to-orange-400",
    stepColor: "bg-pink-50 border-pink-100 text-pink-700",
    steps: [
      {
        step: "1",
        title: "Connect your Instagram account",
        detail: "One-click connection via Meta. Your product catalog syncs from your SmartSeller dashboard automatically.",
      },
      {
        step: "2",
        title: "Set up auto-replies for DMs",
        detail: "Every new Instagram DM gets an instant reply with your WhatsApp link — turning followers into conversations.",
      },
      {
        step: "3",
        title: "Activate comment-to-DM funnels",
        detail: "Customer comments 'PRICE' on your post → they instantly receive a DM with your catalog. Zero manual effort.",
      },
    ],
  },
];

export default function HowItWorks() {
  return (
    <section id="how-it-works" className="py-24 bg-[#080E1C] relative overflow-hidden">
      <div className="absolute top-0 left-1/4 w-96 h-96 bg-orange-500/5 rounded-full blur-3xl pointer-events-none" />
      <div className="absolute bottom-0 right-1/4 w-96 h-96 bg-blue-500/5 rounded-full blur-3xl pointer-events-none" />

      <div className="relative max-w-7xl mx-auto px-6 lg:px-8">
        <div className="text-center mb-16">
          <p className="text-orange-500 font-semibold text-sm tracking-wide uppercase mb-3">
            Getting Started
          </p>
          <h2 className="text-3xl lg:text-4xl font-bold text-white mb-4">
            Up and running in{" "}
            <span className="text-orange-500">three stages</span>
          </h2>
          <p className="text-lg text-slate-400 max-w-2xl mx-auto">
            Each stage takes minutes, not days. No tech skills needed — if you can use WhatsApp, you can set up SmartSeller.
          </p>
        </div>

        <div className="space-y-8">
          {stages.map((stage, si) => (
            <div
              key={stage.number}
              className={`bg-[#0D1526] border ${stage.color} rounded-2xl overflow-hidden`}
            >
              {/* Stage header */}
              <div className="px-8 py-6 flex flex-col sm:flex-row sm:items-center gap-4">
                <div className="flex items-center gap-4 flex-1">
                  <div className={`w-12 h-12 rounded-xl ${stage.iconBg} flex items-center justify-center shrink-0`}>
                    <span className="text-white font-bold text-lg">{stage.number}</span>
                  </div>
                  <div>
                    <p className="text-slate-500 text-xs font-semibold tracking-widest uppercase mb-0.5">
                      {stage.label}
                    </p>
                    <h3 className="text-xl font-bold text-white">{stage.title}</h3>
                  </div>
                </div>
                <p className="text-slate-400 text-sm max-w-xs sm:text-right">{stage.description}</p>
              </div>

              {/* Steps */}
              <div className="border-t border-slate-800 grid grid-cols-1 md:grid-cols-3 divide-y md:divide-y-0 md:divide-x divide-slate-800">
                {stage.steps.map((s) => (
                  <div key={s.step} className="px-8 py-6">
                    <div className={`inline-flex items-center gap-1.5 text-xs font-semibold px-2.5 py-1 rounded-full border ${stage.stepColor} mb-4`}>
                      Step {s.step}
                    </div>
                    <h4 className="text-white font-semibold mb-2 leading-snug">{s.title}</h4>
                    <p className="text-slate-400 text-sm leading-relaxed">{s.detail}</p>
                  </div>
                ))}
              </div>
            </div>
          ))}
        </div>

        <div className="text-center mt-12">
          <a
            href={APP_URL}
            className="inline-block bg-orange-500 hover:bg-orange-600 text-white font-semibold px-10 py-4 rounded-xl transition-all hover:shadow-xl hover:shadow-orange-500/25"
          >
            Start your free trial →
          </a>
        </div>
      </div>
    </section>
  );
}
