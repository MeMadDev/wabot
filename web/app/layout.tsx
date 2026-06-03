import type { Metadata } from "next";
import "./globals.css";
import Chrome from "@/components/Chrome";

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
        <Chrome>{children}</Chrome>
      </body>
    </html>
  );
}
