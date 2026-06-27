import type { Metadata } from "next";
import LegalPage, { Section, List } from "@/components/LegalPage";
import { ROOT_DOMAIN, SUPPORT_EMAIL } from "@/lib/config";

export const metadata: Metadata = {
  title: "Privacy Policy — SmartSeller",
  description:
    "How SmartSeller collects, uses, stores, and protects the data of businesses using our platform and their customers, including data accessed via WhatsApp, Instagram, and Google integrations.",
  alternates: { canonical: "/privacy" },
};

export default function PrivacyPolicy() {
  return (
    <LegalPage
      title="Privacy Policy"
      intro={
        <>
          SmartSeller (&ldquo;SmartSeller&rdquo;, &ldquo;we&rdquo;, &ldquo;us&rdquo;) operates the growth
          platform at {ROOT_DOMAIN}. This policy explains what data we collect, why, how we use and protect
          it, and the rights you have. It covers both the businesses who use SmartSeller (our customers)
          and the end-customers who interact with those businesses through our platform.
        </>
      }
    >
      <Section heading="1. Who this policy is for">
        <p>
          We serve small businesses in India (salons, boutiques, clinics, home chefs and similar). A
          business signs up for SmartSeller and uses it to run a website/online store, automate WhatsApp
          and Instagram conversations, and manage customers. This policy applies to that business
          (&ldquo;Customer&rdquo;) and to the people who message or buy from that business
          (&ldquo;End Customers&rdquo;).
        </p>
      </Section>

      <Section heading="2. Information we collect">
        <List
          items={[
            <><strong>Account data</strong> — name, email, phone number and password (hashed) when a business signs up.</>,
            <><strong>Business content</strong> — the products, prices, descriptions, images, website content and bot configuration a Customer creates on SmartSeller.</>,
            <><strong>Messaging data</strong> — messages exchanged through connected channels (WhatsApp, Instagram, web chat), including the End Customer&rsquo;s name, phone number/handle and message content, so the business can reply and fulfil orders.</>,
            <><strong>Orders & transactions</strong> — order details and payment status. Card/UPI details are processed by our payment partner (e.g. Razorpay) and are never stored on our servers.</>,
            <><strong>Integration data</strong> — when a Customer connects a channel (see §4), we receive and store the access tokens and account identifiers needed to operate that channel on their behalf.</>,
            <><strong>Usage & device data</strong> — basic logs, IP address and analytics used to keep the service secure and reliable.</>,
          ]}
        />
      </Section>

      <Section heading="3. How we use information">
        <List
          items={[
            "To provide the service — host websites/stores, send and receive messages, generate AI replies, process orders, and show the business its CRM dashboard.",
            "To improve and secure the platform, prevent abuse, and provide customer support.",
            "To communicate with Customers about their account, billing and service updates.",
          ]}
        />
        <p>
          We do <strong>not</strong> sell personal data. We do not use the content of End-Customer
          conversations to advertise to them.
        </p>
      </Section>

      <Section heading="4. Third-party platform integrations (Meta & Google)">
        <p>
          When a Customer connects a channel, we access only the data needed to operate that channel for
          them, under the platform&rsquo;s terms:
        </p>
        <List
          items={[
            <><strong>WhatsApp Business Platform (Meta)</strong> — we send and receive WhatsApp messages on the Customer&rsquo;s behalf and store the access token and WhatsApp Business Account / phone-number identifiers required to do so. Use of WhatsApp data complies with the Meta Platform Terms and WhatsApp Business policies.</>,
            <><strong>Instagram (Meta)</strong> — with the Customer&rsquo;s authorisation, we read and respond to Instagram messages and comments to power automation. We request only the permissions necessary for these features.</>,
            <><strong>Google (Analytics / Ads)</strong> — with the Customer&rsquo;s authorisation, we read analytics and advertising data to show reporting in the dashboard.</>,
          ]}
        />
        <p>
          Tokens obtained through these integrations are stored encrypted and are used solely to provide
          the features the Customer enabled. A Customer can disconnect any integration at any time, which
          revokes our access. Our use and transfer of information received from Google APIs adheres to the
          Google API Services User Data Policy, including the Limited Use requirements.
        </p>
      </Section>

      <Section heading="5. How we store and protect data">
        <List
          items={[
            "Data is stored with reputable cloud providers (database and hosting) with access controls in place.",
            "Sensitive secrets such as channel access tokens and payment keys are encrypted at rest (AES-256).",
            "Access to production data is limited to authorised personnel for operating and supporting the service.",
          ]}
        />
      </Section>

      <Section heading="6. Data sharing">
        <p>We share data only with:</p>
        <List
          items={[
            "Service providers who help us run the platform (hosting, database, AI model providers, payment gateway, email), bound to protect the data.",
            "The platforms a Customer connects (Meta, Google), to deliver the messages/features they requested.",
            "Authorities where required by law.",
          ]}
        />
      </Section>

      <Section heading="7. Data retention">
        <p>
          We keep account and business data while a Customer&rsquo;s account is active. On account closure
          we delete or anonymise personal data within a reasonable period, except where we must retain it
          for legal, tax or fraud-prevention purposes.
        </p>
      </Section>

      <Section heading="8. Your rights">
        <p>
          Customers and End Customers may request access to, correction of, or deletion of their personal
          data, and may withdraw consent for optional processing. To make a request, contact us at{" "}
          <a className="text-orange-600 hover:underline" href={`mailto:${SUPPORT_EMAIL}`}>{SUPPORT_EMAIL}</a>.
        </p>
      </Section>

      <Section heading="9. Children">
        <p>SmartSeller is a business tool and is not directed to children under 18.</p>
      </Section>

      <Section heading="10. Changes to this policy">
        <p>
          We may update this policy as the product evolves. Material changes will be reflected by an
          updated effective date at the top of this page.
        </p>
      </Section>

      <Section heading="11. Contact">
        <p>
          For any privacy question or request, email{" "}
          <a className="text-orange-600 hover:underline" href={`mailto:${SUPPORT_EMAIL}`}>{SUPPORT_EMAIL}</a>.
        </p>
        <p className="mt-3">
          This service is operated by:
        </p>
        <p className="mt-1">
          <strong>Smart Seller</strong>
          <br />
          New Colony, Lalsot 303503
          <br />
          Dausa, Rajasthan, India
        </p>
      </Section>
    </LegalPage>
  );
}
