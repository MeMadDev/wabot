const APP_URL = "https://wabot-sooty.vercel.app";

export default function CtaBanner() {
  return (
    <section className="py-24 bg-white">
      <div className="max-w-4xl mx-auto px-6 lg:px-8 text-center">
        <div className="bg-gradient-to-br from-orange-500 to-orange-600 rounded-3xl px-8 py-16 lg:px-16 relative overflow-hidden">
          {/* Decorative circles */}
          <div className="absolute top-0 right-0 w-72 h-72 bg-white/10 rounded-full translate-x-1/3 -translate-y-1/3 pointer-events-none" />
          <div className="absolute bottom-0 left-0 w-56 h-56 bg-white/10 rounded-full -translate-x-1/3 translate-y-1/3 pointer-events-none" />
          <div className="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-96 h-96 bg-orange-400/20 rounded-full blur-3xl pointer-events-none" />

          <div className="relative">
            <p className="text-orange-200 font-semibold text-sm tracking-wide uppercase mb-4">
              Ready to get started?
            </p>
            <h2 className="text-3xl lg:text-4xl font-bold text-white mb-5 leading-tight">
              Stop answering WhatsApp<br />at midnight.
            </h2>
            <p className="text-orange-100 text-lg mb-10 max-w-xl mx-auto">
              Your AI bot is ready. Set it up in 5 minutes. Free for 30 days — no credit card needed.
            </p>
            <div className="flex flex-col sm:flex-row gap-4 justify-center">
              <a
                href={APP_URL}
                className="bg-white text-orange-600 hover:bg-orange-50 font-bold px-10 py-4 rounded-xl transition-all hover:shadow-xl text-center"
              >
                Start Free Trial →
              </a>
              <a
                href="mailto:hello@onlinedukan.in"
                className="border-2 border-white/40 hover:border-white text-white font-semibold px-10 py-4 rounded-xl transition-all text-center"
              >
                Talk to us first
              </a>
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}
