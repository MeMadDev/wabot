import type { Metadata } from "next";
import "./globals.css";
import Chrome from "@/components/Chrome";

export const metadata: Metadata = {
  title: "OnlineDukan — CRM Dashboard",
  description: "Manage your WhatsApp AI bot, products, orders, and conversations.",
};

export default function RootLayout({
  children,
}: Readonly<{ children: React.ReactNode }>) {
  return (
    <html lang="en">
      <body className="min-h-screen antialiased" style={{ backgroundColor: "var(--bg-app)", color: "var(--text-primary)" }}>
        <Chrome>{children}</Chrome>
      </body>
    </html>
  );
}
