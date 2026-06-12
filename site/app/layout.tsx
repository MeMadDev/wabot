import type { Metadata } from "next";
import { Inter } from "next/font/google";
import "./globals.css";

const inter = Inter({
  subsets: ["latin"],
  variable: "--font-inter",
});

export const metadata: Metadata = {
  title: "SmartSeller — Grow Your Business. Automatically.",
  description:
    "WhatsApp AI automation, smart website, Instagram automation, and digital marketing — all in one platform for Indian salons, boutiques, clinics, and small businesses.",
  keywords: "WhatsApp bot India, WhatsApp AI chatbot, small business India, salon WhatsApp automation, boutique website India",
};

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="en" className={inter.variable}>
      <body className="font-[var(--font-inter)] antialiased">
        {children}
      </body>
    </html>
  );
}
