import { SIGNUP_URL, SUPPORT_MAILTO } from "@/lib/config";
import Meera from "@/components/Meera";
import { BrandIcon } from "@/components/BrandIcons";

const channels = [
  { name: "Website", icon: "website" },
  { name: "WhatsApp", icon: "whatsapp" },
  { name: "Instagram", icon: "instagram" },
  { name: "Facebook", icon: "facebook" },
];

export default function CtaBanner() {
  return (
    <section className="grain relative isolate overflow-hidden bg-ink py-24">
      <div className="bg-dotgrid pointer-events-none absolute inset-0 opacity-40" />
      <div className="pointer-events-none absolute -top-24 left-1/2 h-96 w-[40rem] -translate-x-1/2 rounded-full bg-orange-500/15 blur-[120px]" />
      <div className="pointer-events-none absolute bottom-0 right-1/4 h-72 w-72 rounded-full bg-blue-500/10 blur-3xl" />

      <div className="container-px relative max-w-3xl text-center">
        {/* Meera again — now thriving. The payoff to the struggle shown earlier. */}
        <div className="mb-6 flex justify-center">
          <Meera mood="thriving" className="h-32 w-32 sm:h-40 sm:w-40" />
        </div>
        <p className="eyebrow mb-5 justify-center text-orange-400">Stop worrying. Start growing.</p>

        <h2 className="text-3xl font-bold leading-tight text-white sm:text-4xl lg:text-5xl">
          We take care of your customers
          <br />
          <span className="text-gradient">across every channel.</span>
        </h2>

        <p className="mx-auto mt-6 max-w-xl text-lg leading-relaxed text-slate-400">
          Website, WhatsApp, Instagram, Facebook — every enquiry answered, every lead followed up,
          every order confirmed. Automatically. You focus on your craft.
        </p>

        <div className="mt-8 flex flex-wrap items-center justify-center gap-2.5">
          {channels.map((c) => (
            <span
              key={c.name}
              className="inline-flex items-center gap-2 rounded-full border border-white/10 bg-white/5 px-4 py-1.5 text-sm font-medium text-slate-300 backdrop-blur"
            >
              <span className="grid h-5 w-5 place-items-center rounded-full bg-white"><BrandIcon name={c.icon} className="h-3.5 w-3.5" /></span>
              {c.name}
            </span>
          ))}
          <span className="px-2 py-1.5 text-sm font-medium text-slate-500">+ more coming</span>
        </div>

        <div className="mt-10 flex flex-col justify-center gap-3 sm:flex-row">
          <a href={SIGNUP_URL} className="btn-primary">
            Try free →
          </a>
          <a href={SUPPORT_MAILTO} className="btn-ghost-dark">
            Talk to us first
          </a>
        </div>

        <p className="mt-6 text-sm text-slate-500">
          Free 30-day trial · No credit card needed · Live in 5 minutes
        </p>
      </div>
    </section>
  );
}
