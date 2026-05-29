import type { Metadata } from "next";
import Link from "next/link";
import "./globals.css";
import AuthGuard from "@/components/AuthGuard";
import UserMenu from "@/components/UserMenu";

export const metadata: Metadata = {
  title: "wabot — WhatsApp AI Bot Console",
  description: "Configure WhatsApp AI bots: prompt, templates, and number.",
};

export default function RootLayout({
  children,
}: Readonly<{ children: React.ReactNode }>) {
  return (
    <html lang="en">
      <body className="min-h-screen bg-neutral-50 text-neutral-900 antialiased">
        <header className="border-b border-neutral-200 bg-white">
          <div className="mx-auto flex max-w-5xl items-center justify-between px-6 py-4">
            <Link href="/" className="flex items-center gap-2 font-semibold">
              <span className="grid h-7 w-7 place-items-center rounded-lg bg-[#25D366] text-white">
                ✦
              </span>
              wabot console
            </Link>
            <nav className="flex items-center gap-4 text-sm">
              <Link href="/" className="text-neutral-600 hover:text-neutral-900">
                Dashboard
              </Link>
              <Link href="/help" className="text-neutral-600 hover:text-neutral-900">
                Help
              </Link>
              <Link
                href="/setup"
                className="rounded-lg bg-[#25D366] px-3 py-1.5 font-medium text-white hover:bg-[#1ebe5b]"
              >
                + New bot
              </Link>
              <UserMenu />
            </nav>
          </div>
        </header>
        <main className="mx-auto max-w-5xl px-6 py-8">
          <AuthGuard>{children}</AuthGuard>
        </main>
      </body>
    </html>
  );
}
