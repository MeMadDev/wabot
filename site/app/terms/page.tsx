import type { Metadata } from "next";
import LegalPage, { Section, List } from "@/components/LegalPage";
import { ROOT_DOMAIN, SUPPORT_EMAIL } from "@/lib/config";

export const metadata: Metadata = {
  title: "Terms of Service — SmartSeller",
  description:
    "The terms governing use of the SmartSeller platform by businesses in India — subscriptions, acceptable use, third-party platform compliance, and liability.",
  alternates: { canonical: "/terms" },
};

export default function TermsOfService() {
  return (
    <LegalPage
      title="Terms of Service"
      intro={
        <>
          These Terms govern your use of SmartSeller, the growth platform at {ROOT_DOMAIN}. By creating an
          account or using the service, you agree to these Terms.
        </>
      }
    >
      <Section heading="1. The service">
        <p>
          SmartSeller provides software for small businesses to build a website/online store, automate
          WhatsApp and Instagram conversations, take orders, and manage customers from one dashboard. We
          may add, change or remove features over time.
        </p>
      </Section>

      <Section heading="2. Accounts">
        <List
          items={[
            "You must provide accurate information and keep your login credentials secure.",
            "You are responsible for all activity under your account.",
            "You must be authorised to represent the business you register, and be at least 18 years old.",
          ]}
        />
      </Section>

      <Section heading="3. Subscriptions & billing">
        <List
          items={[
            "Paid plans are billed in advance on the cycle shown at checkout. Prices are in INR and may exclude applicable taxes.",
            "You can try features before going live; certain channels require an active subscription to operate.",
            "If a payment fails or a subscription lapses, access to paid features may be paused until renewed.",
            "Refunds are handled per our Refund Policy.",
          ]}
        />
      </Section>

      <Section heading="4. Third-party platforms">
        <p>
          When you connect WhatsApp, Instagram, Facebook or Google, your use of those channels through
          SmartSeller is also subject to those platforms&rsquo; own terms and policies (including Meta&rsquo;s
          Platform Terms and WhatsApp Business policies, and Google&rsquo;s API policies). You are
          responsible for the messages you send and for complying with anti-spam, consent and messaging-
          window rules. Messaging charges levied by Meta for WhatsApp are billed to you directly by Meta;
          SmartSeller charges only for its subscription.
        </p>
      </Section>

      <Section heading="5. Acceptable use">
        <p>You agree not to use SmartSeller to:</p>
        <List
          items={[
            "send spam, unsolicited or unlawful messages, or content that violates a platform&rsquo;s policies;",
            "sell prohibited goods or services, or infringe others&rsquo; intellectual-property or privacy rights;",
            "attempt to disrupt, reverse-engineer, or gain unauthorised access to the service.",
          ]}
        />
        <p>We may suspend accounts that violate these Terms or put the platform or its users at risk.</p>
      </Section>

      <Section heading="6. Your content">
        <p>
          You retain ownership of the content you put into SmartSeller (products, images, copy). You grant
          us a licence to host and process it solely to provide the service.
        </p>
      </Section>

      <Section heading="7. Service availability">
        <p>
          We work to keep the service reliable but provide it on an &ldquo;as is&rdquo; and
          &ldquo;as available&rdquo; basis, without warranties of uninterrupted operation.
        </p>
      </Section>

      <Section heading="8. Limitation of liability">
        <p>
          To the extent permitted by law, SmartSeller is not liable for indirect or consequential losses,
          and our total liability for any claim is limited to the amount you paid us in the three months
          before the claim.
        </p>
      </Section>

      <Section heading="9. Termination">
        <p>
          You may cancel at any time. We may suspend or terminate access for breach of these Terms. On
          termination your right to use the service ends; data handling follows our Privacy Policy.
        </p>
      </Section>

      <Section heading="10. Governing law">
        <p>These Terms are governed by the laws of India, with courts in India having jurisdiction.</p>
      </Section>

      <Section heading="11. Contact">
        <p>
          Questions about these Terms? Email{" "}
          <a className="text-orange-600 hover:underline" href={`mailto:${SUPPORT_EMAIL}`}>{SUPPORT_EMAIL}</a>.
        </p>
      </Section>
    </LegalPage>
  );
}
