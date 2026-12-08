import type { Metadata } from "next";
import { Inter } from "next/font/google";
import "../globals.css";
import { SITE_URL, SUPPORT_EMAIL } from "@/lib/config";
import { PRICE_RANGE, PRODUCTS } from "@/lib/products";
import { FAQS } from "@/lib/faqs";
import SmoothScroll from "@/components/SmoothScroll";
import SiteAmbience from "@/components/SiteAmbience";
import MeeraCompanion from "@/components/MeeraCompanion";

const inter = Inter({
  subsets: ["latin"],
  variable: "--font-inter",
});

const TITLE = "SmartSeller — Grow Your Business. We'll Handle the Rest.";
const DESCRIPTION =
  "SmartSeller is the Business Growth OS for Indian small businesses — one platform that runs your website, WhatsApp, orders, payments, reviews and marketing for you, so you focus on growing. You stay in control.";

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
        lowPrice: PRICE_RANGE.low,
        highPrice: PRICE_RANGE.high,
        priceCurrency: "INR",
        offerCount: PRODUCTS.length + 1,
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
        <SmoothScroll />
        <SiteAmbience />
        {children}
        <MeeraCompanion />
      </body>
    </html>
  );
}
