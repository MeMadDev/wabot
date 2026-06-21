// Shared shell for the legal pages (Privacy, Terms, Refund). Keeps the three in
// one visual language and gives Meta Business Verification / App Review a clean,
// real, branded policy at smartseller.in/{privacy,terms,refund}. Server component.
import type { ReactNode } from "react";
import Nav from "@/components/Nav";
import Footer from "@/components/Footer";
import { Container } from "@/components/ui";

export const EFFECTIVE_DATE = "21 June 2026";

export default function LegalPage({
  title,
  intro,
  children,
}: {
  title: string;
  intro?: ReactNode;
  children: ReactNode;
}) {
  return (
    <>
      <Nav />
      <main className="bg-white pb-24 pt-28 sm:pt-32">
        <Container className="max-w-3xl">
          <p className="eyebrow mb-3 text-orange-600">Legal</p>
          <h1 className="text-3xl font-bold leading-tight text-slate-900 sm:text-4xl">{title}</h1>
          <p className="mt-3 text-sm text-slate-500">Effective {EFFECTIVE_DATE}</p>
          {intro && <p className="mt-6 text-lg leading-relaxed text-slate-600">{intro}</p>}
          <div className="mt-10 space-y-8">{children}</div>
        </Container>
      </main>
      <Footer />
    </>
  );
}

/** A titled section within a legal page. */
export function Section({ heading, children }: { heading: string; children: ReactNode }) {
  return (
    <section>
      <h2 className="text-xl font-semibold text-slate-900">{heading}</h2>
      <div className="mt-3 space-y-3 text-base leading-relaxed text-slate-600">{children}</div>
    </section>
  );
}

/** A bulleted list with the site's styling. */
export function List({ items }: { items: ReactNode[] }) {
  return (
    <ul className="list-disc space-y-2 pl-5 marker:text-orange-500">
      {items.map((it, i) => (
        <li key={i}>{it}</li>
      ))}
    </ul>
  );
}
