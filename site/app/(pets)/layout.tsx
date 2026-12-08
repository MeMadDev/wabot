import type { Metadata } from "next";
import { Bricolage_Grotesque, JetBrains_Mono, Plus_Jakarta_Sans } from "next/font/google";
import "./pets.css";
import { PETS_URL } from "@/lib/config";
import { PETS_META } from "@/lib/pets";

const display = Bricolage_Grotesque({
  subsets: ["latin"],
  axes: ["opsz"],
  variable: "--font-pet-display-face",
  display: "swap",
});

const body = Plus_Jakarta_Sans({
  subsets: ["latin"],
  variable: "--font-pet-body",
  display: "swap",
});

const mono = JetBrains_Mono({
  subsets: ["latin"],
  weight: ["500", "600"],
  variable: "--font-pet-mono-face",
  display: "swap",
  preload: false,
});

export const metadata: Metadata = {
  metadataBase: new URL(PETS_URL),
  title: PETS_META.title,
  description: PETS_META.description,
  alternates: { canonical: `${PETS_URL}/` },
  robots: { index: true, follow: true },
  openGraph: {
    type: "website",
    url: `${PETS_URL}/`,
    siteName: "SmartSeller Pets",
    title: PETS_META.ogTitle,
    description: PETS_META.ogDescription,
    locale: "en_IN",
  },
  twitter: { card: "summary_large_image", title: PETS_META.ogTitle, description: PETS_META.ogDescription },
};

export default function PetsRootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en" className={`${display.variable} ${body.variable} ${mono.variable}`}>
      <body className="bg-pet-canvas font-sans text-pet-ink antialiased">{children}</body>
    </html>
  );
}
