import type { Metadata } from "next";
import { Inter } from "next/font/google";
import "./globals.css";
import { SITE_URL } from "@/lib/config";
import { PLANS } from "@/lib/plans";

const inter = Inter({
  subsets: ["latin"],
  variable: "--font-inter",
});

const TITLE = "SmartSeller — Grow Your Business. Automatically.";
const DESCRIPTION =
  "All-in-one growth platform for Indian small businesses: an AI website builder, WhatsApp AI automation, online store with payments, Instagram automation, and digital marketing — managed from one dashboard.";

export const metadata: Metadata = {
  metadataBase: new URL(SITE_URL),
  title: TITLE,
  description: DESCRIPTION,
  keywords: [
    "WhatsApp AI chatbot India", "AI website builder", "online store builder India",
    "small business website", "salon WhatsApp automation", "boutique online store",
    "Instagram automation", "ecommerce for small business India", "SmartSeller",
  ],
  alternates: { canonical: "/" },
  robots: { index: true, follow: true },
  openGraph: {
    type: "website",
    url: SITE_URL,
    siteName: "SmartSeller",
    title: TITLE,
    description: DESCRIPTION,
    locale: "en_IN",
  },
  twitter: { card: "summary_large_image", title: TITLE, description: DESCRIPTION },
};

const orgJsonLd = {
  "@context": "https://schema.org",
  "@graph": [
    {
      "@type": "Organization",
      name: "SmartSeller",
      url: SITE_URL,
      description: DESCRIPTION,
    },
    {
      "@type": "WebSite",
      name: "SmartSeller",
      url: SITE_URL,
    },
    {
      "@type": "SoftwareApplication",
      name: "SmartSeller",
      applicationCategory: "BusinessApplication",
      operatingSystem: "Web",
      url: SITE_URL,
      offers: { "@type": "Offer", price: PLANS[0].price.replace(/[^\d]/g, ""), priceCurrency: "INR" },
    },
  ],
};

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="en" className={inter.variable}>
      <body className="font-[var(--font-inter)] antialiased">
        <script
          type="application/ld+json"
          dangerouslySetInnerHTML={{ __html: JSON.stringify(orgJsonLd) }}
        />
        {children}
      </body>
    </html>
  );
}
