import { LOGIN_URL, PETS_URL, SUPPORT_EMAIL, SUPPORT_MAILTO } from "@/lib/config";
import { BrandMark, Wordmark } from "@/components/Logo";

const footerLinks: Record<string, { label: string; href: string }[]> = {
  Product: [
    { label: "What it does", href: "/#what-it-does" },
    { label: "See it work", href: "/#demo" },
    { label: "Pricing", href: "/#pricing" },
    { label: "FAQ", href: "/#faq" },
    { label: "Pet shops (early access)", href: PETS_URL },
  ],
  Company: [
    { label: "About us", href: "#" },
    { label: "Blog", href: "#" },
    { label: "Careers", href: "#" },
    { label: "Contact", href: SUPPORT_MAILTO },
  ],
  Legal: [
    { label: "Privacy Policy", href: "/privacy" },
    { label: "Terms of Service", href: "/terms" },
    { label: "Refund Policy", href: "/refund" },
  ],
};

export default function Footer() {
  return (
    <footer className="border-t border-white/5 bg-[#070c17] text-slate-400">
      <div className="container-px pb-10 pt-16">
        <div className="mb-12 grid grid-cols-2 gap-8 md:grid-cols-4 lg:gap-12">
          {/* Brand */}
          <div className="col-span-2 md:col-span-1">
            <div className="mb-4 flex items-center gap-2.5">
              <BrandMark className="h-8 w-8" />
              <Wordmark light />
            </div>
            <p className="mb-4 text-sm leading-relaxed text-slate-500">
              Grow your business. We&apos;ll handle the rest. The Business Growth OS for Indian
              businesses: website, WhatsApp, reviews, Instagram and marketing, handled.
            </p>
            <p className="text-xs text-slate-600">Built with ❤ for India&#39;s 63M small businesses.</p>
          </div>

          {/* Link columns */}
          {Object.entries(footerLinks).map(([category, links]) => (
            <div key={category}>
              <h4 className="mb-4 text-sm font-semibold text-white">{category}</h4>
              <ul className="space-y-0">
                {links.map((l) => (
                  <li key={l.label}>
                    <a href={l.href} className="inline-flex min-h-[44px] items-center text-sm text-slate-500 transition-colors hover:text-orange-400">
                      {l.label}
                    </a>
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </div>

        <div className="flex flex-col items-center justify-between gap-4 border-t border-white/5 pt-8 sm:flex-row">
          <p className="text-sm text-slate-500">
            © 2026 SmartSeller. All rights reserved.{" "}
            <span className="text-slate-600">· Operated by Smart Seller · Rajasthan, India</span>
          </p>
          <div className="flex flex-wrap items-center justify-center gap-x-6 gap-y-2 text-sm text-slate-500">
            <a href={SUPPORT_MAILTO} className="inline-flex min-h-[44px] items-center transition-colors hover:text-orange-400">
              {SUPPORT_EMAIL}
            </a>
            <span className="text-slate-700">·</span>
            <a href={LOGIN_URL} className="inline-flex min-h-[44px] items-center transition-colors hover:text-orange-400">
              Login
            </a>
          </div>
        </div>
      </div>
    </footer>
  );
}
