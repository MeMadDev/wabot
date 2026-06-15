import { APP_URL } from "@/lib/config";
import Reveal from "@/components/Reveal";
import { Container, SectionHeading } from "@/components/ui";

type Step = { step: string; title: string; detail: string };
type Stage = {
  number: string;
  label: string;
  title: string;
  description: string;
  accent: string; // text + ring color
  dot: string;
  steps: Step[];
};

const stages: Stage[] = [
  {
    number: "01",
    label: "Stage 1",
    title: "Launch your website",
    description: "Your storefront is live in minutes — no code, no designers, no waiting.",
    accent: "text-blue-400",
    dot: "bg-blue-500",
    steps: [
      { step: "1", title: "Add your products & services", detail: "Tell us what you sell, your prices, and a bit about your business. Under 5 minutes." },
      { step: "2", title: "AI designs your store", detail: "Describe your business and AI picks a template, colours and layout — tuned for your trade." },
      { step: "3", title: "Go live on your address", detail: "Instantly live at yourbusiness.smartseller.in — SEO-optimised and ready for Google." },
    ],
  },
  {
    number: "02",
    label: "Stage 2",
    title: "Activate your WhatsApp bot",
    description: "Your AI bot is auto-built from your website — test it, then go live.",
    accent: "text-emerald-400",
    dot: "bg-emerald-500",
    steps: [
      { step: "1", title: "AI drafts your bot automatically", detail: "We read your website and generate your full bot — replies and product catalog — in under a minute." },
      { step: "2", title: "Test it in-app before going live", detail: "Chat with your bot inside the dashboard. Tune the tone, add responses, edit prices. No WhatsApp needed yet." },
      { step: "3", title: "Connect your WhatsApp number", detail: "Add your business WhatsApp and your AI is live — handling every enquiry, booking and order." },
    ],
  },
  {
    number: "03",
    label: "Stage 3",
    title: "Turn on Instagram",
    description: "Every Instagram follower becomes a potential WhatsApp customer.",
    accent: "text-pink-400",
    dot: "bg-pink-500",
    steps: [
      { step: "1", title: "Connect your Instagram account", detail: "One-click connection via Meta. Your catalog syncs from your SmartSeller dashboard automatically." },
      { step: "2", title: "Set up auto-replies for DMs", detail: "Every new DM gets an instant reply with your WhatsApp link — turning followers into conversations." },
      { step: "3", title: "Activate comment-to-DM funnels", detail: "Someone comments 'PRICE' → they instantly get a DM with your catalog. Zero manual effort." },
    ],
  },
];

export default function HowItWorks() {
  return (
    <section id="how-it-works" className="grain relative isolate overflow-hidden bg-ink py-24">
      <div className="bg-dotgrid pointer-events-none absolute inset-0 opacity-40" />
      <div className="pointer-events-none absolute left-1/4 top-0 h-96 w-96 rounded-full bg-orange-500/5 blur-3xl" />
      <div className="pointer-events-none absolute bottom-0 right-1/4 h-96 w-96 rounded-full bg-blue-500/5 blur-3xl" />

      <Container className="relative">
        <Reveal>
          <SectionHeading
            dark
            eyebrow="Getting started"
            title={
              <>
                Up and running in <span className="text-orange-500">three stages</span>
              </>
            }
            sub="Each stage takes minutes, not days. No tech skills needed — if you can use WhatsApp, you can set up SmartSeller."
            className="mb-16"
          />
        </Reveal>

        <div className="space-y-6">
          {stages.map((stage, si) => (
            <Reveal key={stage.number} delay={si * 0.08}>
              <div className="overflow-hidden rounded-2xl border border-white/10 bg-white/[0.03] backdrop-blur-sm">
                {/* Stage header */}
                <div className="flex flex-col gap-4 px-6 py-6 sm:flex-row sm:items-center sm:px-8">
                  <div className="flex flex-1 items-center gap-4">
                    <div className="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl border border-white/10 bg-white/5">
                      <span className={`text-lg font-bold ${stage.accent}`}>{stage.number}</span>
                    </div>
                    <div>
                      <p className="mb-0.5 text-xs font-semibold uppercase tracking-widest text-slate-500">
                        {stage.label}
                      </p>
                      <h3 className="text-xl font-bold text-white">{stage.title}</h3>
                    </div>
                  </div>
                  <p className="max-w-xs text-sm text-slate-400 sm:text-right">{stage.description}</p>
                </div>

                {/* Steps */}
                <div className="grid grid-cols-1 divide-y divide-white/5 border-t border-white/10 md:grid-cols-3 md:divide-x md:divide-y-0">
                  {stage.steps.map((s) => (
                    <div key={s.step} className="px-6 py-6 sm:px-8">
                      <div className="mb-4 flex items-center gap-2">
                        <span className={`h-1.5 w-1.5 rounded-full ${stage.dot}`} />
                        <span className="text-xs font-semibold uppercase tracking-wider text-slate-500">
                          Step {s.step}
                        </span>
                      </div>
                      <h4 className="mb-2 font-semibold leading-snug text-white">{s.title}</h4>
                      <p className="text-sm leading-relaxed text-slate-400">{s.detail}</p>
                    </div>
                  ))}
                </div>
              </div>
            </Reveal>
          ))}
        </div>

        <div className="mt-12 text-center">
          <a href={APP_URL} className="btn-primary">
            Start your free trial →
          </a>
        </div>
      </Container>
    </section>
  );
}
