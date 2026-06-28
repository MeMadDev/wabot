import type { Metadata } from "next";
import LegalPage, { Section, List } from "@/components/LegalPage";
import { ROOT_DOMAIN, SUPPORT_EMAIL } from "@/lib/config";

export const metadata: Metadata = {
  title: "Data Deletion — SmartSeller",
  description:
    "How to request deletion of your data from SmartSeller, including data accessed through WhatsApp, Instagram, and Google integrations.",
  alternates: { canonical: "/data-deletion" },
};

export default function DataDeletion() {
  return (
    <LegalPage
      title="Data Deletion"
      intro={
        <>
          This page explains how to request deletion of your data from SmartSeller (operated at{" "}
          {ROOT_DOMAIN}). It applies to the businesses who use SmartSeller and to the end-customers
          who interact with those businesses through our platform.
        </>
      }
    >
      <Section heading="1. How to request deletion">
        <List
          items={[
            <><strong>Businesses (account owners):</strong> email{" "}
              <a className="text-orange-600 hover:underline" href={`mailto:${SUPPORT_EMAIL}?subject=Data%20deletion%20request`}>{SUPPORT_EMAIL}</a>{" "}
              from your registered account email with the subject &ldquo;Data deletion request.&rdquo; We will verify it&rsquo;s you and delete your data.</>,
            <><strong>End-customers</strong> (people who messaged or bought from a business on SmartSeller): contact that business directly, or email us at{" "}
              <a className="text-orange-600 hover:underline" href={`mailto:${SUPPORT_EMAIL}?subject=Data%20deletion%20request`}>{SUPPORT_EMAIL}</a>{" "}
              and we will route the request to the relevant business and delete the data we hold.</>,
          ]}
        />
      </Section>

      <Section heading="2. What gets deleted">
        <p>On a verified request we delete the personal data associated with the account, including:</p>
        <List
          items={[
            "Account details (name, email, phone).",
            "Messages and conversation history from connected channels (WhatsApp, Instagram, web chat).",
            "Customer contacts, orders, and related records.",
            "Access tokens and identifiers obtained from connected platforms (e.g. WhatsApp Business Account / phone-number IDs) — these are revoked and removed.",
          ]}
        />
        <p>
          Disconnecting a channel integration at any time also revokes our access and removes the
          stored access tokens for that channel.
        </p>
      </Section>

      <Section heading="3. Timeframe & exceptions">
        <p>
          We complete deletion within <strong>30 days</strong> of verifying the request. We may retain
          the minimum data required to meet legal, tax, or fraud-prevention obligations, after which it
          is deleted or anonymised.
        </p>
      </Section>

      <Section heading="4. Contact">
        <p>
          For any data‑deletion question or request, email{" "}
          <a className="text-orange-600 hover:underline" href={`mailto:${SUPPORT_EMAIL}`}>{SUPPORT_EMAIL}</a>.
        </p>
        <p className="mt-1">See also our <a className="text-orange-600 hover:underline" href="/privacy">Privacy Policy</a>.</p>
      </Section>
    </LegalPage>
  );
}
