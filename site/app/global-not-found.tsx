import type { Metadata } from "next";
import { Inter } from "next/font/google";
import "./globals.css";

// app/ has two root layouts ((main) and (pets)), so unmatched URLs on either
// host render this standalone page (experimental.globalNotFound in next.config.ts).
const inter = Inter({ subsets: ["latin"], variable: "--font-inter" });

export const metadata: Metadata = {
  title: "Page not found — SmartSeller",
  description: "The page you are looking for does not exist.",
};

export default function GlobalNotFound() {
  return (
    <html lang="en" className={inter.variable}>
      <body className="font-[var(--font-inter)] antialiased">
        <main className="flex min-h-screen flex-col items-center justify-center px-6 text-center">
          <p className="text-sm font-semibold text-slate-500">404</p>
          <h1 className="mt-3 text-3xl font-bold text-slate-900">Page not found</h1>
          <p className="mt-3 text-slate-600">This page doesn&apos;t exist or has moved.</p>
          {/* Root-relative so it lands on the home page of whichever host served the 404. */}
          <a
            href="/"
            className="mt-8 rounded-full bg-orange-600 px-6 py-2.5 text-sm font-semibold text-white hover:bg-orange-700"
          >
            Go to the home page
          </a>
        </main>
      </body>
    </html>
  );
}
