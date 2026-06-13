import type { Metadata } from "next";
import { Inter } from "next/font/google";
import "./globals.css";
import { SITE_URL, SUPPORT_EMAIL } from "@/lib/config";
import { PLANS } from "@/lib/plans";
import { FAQS } from "@/components/Faq";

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
    "WhatsApp AI chatbot India", "WhatsApp business automation", "AI website builder",
    "create online store free India", "online store builder India", "small business website India",
    "salon website and booking", "boutique online store", "restaurant menu website WhatsApp ordering",
    "clinic appointment WhatsApp bot", "Instagram automation India", "ecommerce for small business India",
    "Hindi WhatsApp chatbot", "SmartSeller",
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
      email: SUPPORT_EMAIL,
      description: DESCRIPTION,
      areaServed: "IN",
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
      description: DESCRIPTION,
      offers: {
        "@type": "AggregateOffer",
        lowPrice: PLANS[0].price.replace(/[^\d]/g, ""),
        highPrice: PLANS[PLANS.length - 1].price.replace(/[^\d]/g, ""),
        priceCurrency: "INR",
        offerCount: PLANS.length,
      },
    },
    {
      "@type": "FAQPage",
      mainEntity: FAQS.map((f) => ({
        "@type": "Question",
        name: f.q,
        acceptedAnswer: { "@type": "Answer", text: f.a },
      })),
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
