const APP_URL = "https://wabot-sooty.vercel.app";
const SIGNUP_URL = `${APP_URL}/signup`;

const channels = ["Website", "WhatsApp", "Instagram", "Facebook"];

export default function CtaBanner() {
  return (
    <section className="py-24 bg-white">
      <div className="max-w-4xl mx-auto px-6 lg:px-8 text-center">
        <div className="bg-gradient-to-br from-slate-900 to-[#0D1526] rounded-3xl px-8 py-16 lg:px-16 relative overflow-hidden border border-slate-800">
          {/* Decorative glow orbs */}
          <div className="absolute top-0 right-0 w-72 h-72 bg-orange-500/10 rounded-full translate-x-1/3 -translate-y-1/3 blur-2xl pointer-events-none" />
          <div className="absolute bottom-0 left-0 w-56 h-56 bg-blue-500/10 rounded-full -translate-x-1/3 translate-y-1/3 blur-2xl pointer-events-none" />

          <div className="relative">
            <p className="text-orange-400 font-semibold text-sm tracking-wide uppercase mb-4">
              Stop worrying. Start growing.
            </p>

            <h2 className="text-3xl lg:text-4xl font-bold text-white mb-5 leading-tight">
              We take care of your customers
              <br />
              <span className="text-orange-400">across every channel.</span>
            </h2>

            <p className="text-slate-400 text-lg mb-8 max-w-xl mx-auto leading-relaxed">
              Website, WhatsApp, Instagram, Facebook — every enquiry answered, every lead
              followed up, every order confirmed. Automatically. You focus on your craft.
            </p>

            {/* Channel pills */}
            <div className="flex flex-wrap items-center justify-center gap-3 mb-10">
              {channels.map((c) => (
                <span
                  key={c}
                  className="bg-slate-800 border border-slate-700 text-slate-300 text-sm font-medium px-4 py-1.5 rounded-full"
                >
                  {c}
                </span>
              ))}
              <span className="text-slate-500 text-sm font-medium px-4 py-1.5">
                + more coming
              </span>
            </div>

            <div className="flex flex-col sm:flex-row gap-4 justify-center">
              <a
                href={SIGNUP_URL}
                className="bg-orange-500 hover:bg-orange-600 text-white font-bold px-10 py-4 rounded-xl transition-all hover:shadow-xl hover:shadow-orange-500/25 text-center"
              >
                Start Free Trial →
              </a>
              <a
                href="mailto:hello@smartseller.in"
                className="border border-slate-700 hover:border-slate-500 text-slate-300 hover:text-white font-semibold px-10 py-4 rounded-xl transition-all text-center"
              >
                Talk to us first
              </a>
            </div>

            <p className="text-slate-600 text-sm mt-6">
              Free 30-day trial · No credit card needed · Live in 5 minutes
            </p>
          </div>
        </div>
      </div>
    </section>
  );
}
