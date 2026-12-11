// Pet shop (SmartSeller Pets) — help category + articles. Shown first on the help hub in
// pet mode and hidden from the standard hub (lib/help/index.ts VERTICAL_CATEGORIES); the
// URLs work for everyone. Copy mirrors the live screens: lib/pets/receipt.ts (receipt
// reasons), lib/pets/consent.ts (reminders), components/pets/bill/* (counter bill).
// Describe only what exists — no dates, no promises.

import { PET_PRICING_NOTE } from "@/lib/pets";
import type { HelpArticle, HelpCategory } from "./types";
import { P, Step, Steps, Table, Tip, UL, Warning } from "./primitives";

export const category: HelpCategory = {
  slug: "pet-shop",
  title: "Pet shop",
  icon: "🐾",
  description: "SmartSeller Pets: counter bills, WhatsApp receipts, pets and reminders.",
};

export const articles: HelpArticle[] = [
  {
    slug: "getting-started-with-smartseller-pets",
    category: "pet-shop",
    title: "Getting started with SmartSeller Pets",
    summary: "What works today, how to ask for the free trial, and what Billing shows for your shop.",
    keywords: "pets pet shop free trial request setup mode trial ended price early access switched on smartseller pets start",
    sections: [
      {
        id: "what-you-see",
        title: "What you see",
        body: (
          <>
            <P>
              When you sign up from the SmartSeller Pets site, your account opens in pet mode. The menu shows{" "}
              <strong>Today</strong>, <strong>Counter bill</strong>, <strong>Customers &amp; pets</strong>,{" "}
              <strong>Reminders</strong>, <strong>WhatsApp inbox</strong>, <strong>Products</strong> and{" "}
              <strong>Orders</strong>. Pet mode uses a light look so bills and prices are easy to read at the counter.
            </P>
            <P>
              Your account keeps Pets and Products apart: each has its own WhatsApp bot, number, chats, products and
              orders, and nothing is deleted when the mode changes. Each mode needs its own WhatsApp number. Switching
              between Pets and Products is done by SmartSeller: write to us and we switch it for you.
            </P>
          </>
        ),
      },
      {
        id: "live-today",
        title: "Live today: WhatsApp replies",
        body: (
          <>
            <P>SmartSeller answers your customers on WhatsApp, the same way it does for every shop:</P>
            <UL>
              <li>Add your products in <strong>Products</strong> — the bot quotes your exact prices.</li>
              <li>Set up your WhatsApp bot and try it in the test chat for free.</li>
              <li>
                Connect your own WhatsApp number. Replies to real customers are included in your SmartSeller Pets free
                trial; WhatsApp AI on its own (replies only) is on <strong>Billing</strong>.
              </li>
            </UL>
          </>
        ),
      },
      {
        id: "free-trial",
        title: "Free trial: SmartSeller Pets",
        body: (
          <>
            <P>
              SmartSeller Pets is its own product: counter bills, WhatsApp receipts, pet profiles, reminders and WhatsApp
              replies, for one price. The price isn&apos;t published yet. Tap <strong>Request free trial</strong> and we
              switch on a free trial with every feature.
            </P>
            <Steps>
              <Step title="Ask for it">
                Open any pet screen, or <strong>Billing</strong>, and tap <strong>Request free trial</strong>. Tell us your
                shop name, city and WhatsApp number.
              </Step>
              <Step title="We switch it on">
                You&apos;ll see <strong>Request sent</strong> with the date. When your trial starts, every feature is on,
                including WhatsApp replies and receipts.
              </Step>
              <Step title="Check the end date">
                <strong>Billing</strong> shows the date your free trial ends. In the last few days a reminder also shows
                on Today.
              </Step>
            </Steps>
            <Table
              head={["What Billing shows", "What it means"]}
              rows={[
                ["Free trial available", "Try every feature free. No payment needed. Tap Request free trial."],
                ["Request sent", "We have your request and will switch on your trial soon."],
                ["Free trial", "Everything is on until the date shown, including WhatsApp replies and receipts."],
                ["Setup mode", "Bills save and customers are added. Receipts start when your free trial begins."],
                ["Trial ended", "Your bills and customers are saved. Pet tools are switched off. Tap Ask for more time, or talk to us."],
              ]}
            />
            <Tip>{PET_PRICING_NOTE}</Tip>
          </>
        ),
      },
    ],
    related: ["send-a-counter-bill", "whatsapp-receipts-for-bills"],
  },
  {
    slug: "send-a-counter-bill",
    category: "pet-shop",
    title: "Send a counter bill",
    summary: "Bill a customer at the counter in a few taps, undo a mistake, and handle free items and prices.",
    keywords: "counter bill new bill undo free item set price quick item comma paise cash upi due hinglish",
    sections: [
      {
        id: "make-a-bill",
        title: "Make a bill",
        body: (
          <Steps>
            <Step title="Open Counter bill">Tap <strong>Counter bill</strong> in the menu, or <strong>New bill</strong> on Today.</Step>
            <Step title="Type the number">
              Enter the customer&apos;s 10-digit mobile number. For a returning customer, their name and pets fill in.
            </Step>
            <Step title="Add items">
              Search your products or tap a recent one. Tap an item on the bill to change its quantity or price.
            </Step>
            <Step title="Pick payment and language">Choose Cash, UPI or Due, and English or Hinglish for the receipt.</Step>
            <Step title="Send">Tap <strong>Send bill</strong>. The bill is saved and the receipt goes on WhatsApp.</Step>
          </Steps>
        ),
      },
      {
        id: "undo",
        title: "Undo a bill",
        body: (
          <>
            <P>
              After you send, an <strong>Undo</strong> button shows for about 8 seconds. Tap it and nothing is sent to the
              customer.
            </P>
            <P>
              If you see <strong>Too late to undo</strong>, the bill is already saved — cancel it from{" "}
              <strong>Orders</strong> instead.
            </P>
          </>
        ),
      },
      {
        id: "prices",
        title: "Prices, Free items and Set price",
        body: (
          <>
            <UL>
              <li>
                <strong>Free</strong> — an item priced at 0 shows as Free, never ₹0. A bill where every item is free is
                saved but sends no receipt.
              </li>
              <li>
                <strong>Set price</strong> — the product has no price in Products. Tap it and enter a price for this bill.
              </li>
              <li>
                Changing a price on the bill changes <em>this bill only</em>. Your product price stays the same.
              </li>
              <li>
                <strong>Quick item</strong> — for something not in Products. It needs a price above 0, and it is added to
                your Products list when the bill is saved.
              </li>
            </UL>
            <Warning>
              Commas are not allowed in a price. Use a dot for paise, for example <strong>199.50</strong>. This stops
              &quot;199,50&quot; from being read as ₹19,950.
            </Warning>
          </>
        ),
      },
      {
        id: "bill-a-saved-customer",
        title: "Bill a saved customer",
        body: (
          <>
            <P>
              In <strong>Customers &amp; pets</strong>, open a customer and tap <strong>New bill for them</strong>. The bill
              opens with their number already filled in.
            </P>
          </>
        ),
      },
    ],
    related: ["whatsapp-receipts-for-bills", "customers-and-pets"],
  },
  {
    slug: "whatsapp-receipts-for-bills",
    category: "pet-shop",
    title: "WhatsApp receipts for bills",
    summary: "Turn on receipts once, and what each message means when a receipt didn't go out.",
    keywords: "receipt whatsapp not sent didn't go out approval template approved reason fix free bill shop name",
    sections: [
      {
        id: "turn-on-receipts",
        title: "Turn on receipts",
        body: (
          <>
            <P>
              WhatsApp checks your receipt message once before it can go out. Open <strong>Message templates</strong>{" "}
              in the menu, find <strong>Automatic messages</strong> and tap <strong>Submit for WhatsApp approval</strong>.
              Until it is approved, bills still save but no receipt is sent. Settings shows its status too.
            </P>
            <P>Receipts also need your shop name in Settings — it prints on every receipt.</P>
          </>
        ),
      },
      {
        id: "what-the-reasons-mean",
        title: "What each message means",
        body: (
          <Table
            head={["You see", "What to do"]}
            rows={[
              ["WhatsApp isn't live on your account yet", "Ask for a free trial from Billing — it includes WhatsApp replies."],
              ["This month's WhatsApp messages are used up", "Add messages from Billing."],
              ["Connect your WhatsApp number to send receipts", "Connect WhatsApp from setup."],
              ["WhatsApp is still approving your receipt message", "Wait for approval. Check its status in Message templates."],
              ["Add your shop name so receipts can go out", "Add your shop name in Settings."],
              ["Receipts go only to Indian mobile numbers", "Check the number: 10 digits starting with 6–9."],
              ["This customer has stopped WhatsApp messages", "Nothing to fix — they chose this. The bill is saved."],
              ["Receipts start once your pet tools are switched on", "Your shop is in Setup mode, or your free trial has ended. Ask for a free trial from Billing."],
              ["WhatsApp couldn't deliver this receipt", "Check the number with the customer."],
            ]}
          />
        ),
      },
      {
        id: "free-bills",
        title: "Free bills",
        body: (
          <P>
            A bill where every item is free sends no receipt. It shows <strong>No receipt</strong>, not as a failure, and it
            is still saved.
          </P>
        ),
      },
      {
        id: "the-bill-is-always-saved",
        title: "The bill is always saved",
        body: (
          <P>
            Whatever happens to the receipt, the bill is saved. Today shows how many receipts didn&apos;t go out and why.
            You can always message the customer yourself from the WhatsApp inbox.
          </P>
        ),
      },
    ],
    related: ["send-a-counter-bill", "reminders-and-consent", "pet-message-templates"],
  },
  {
    slug: "pet-message-templates",
    category: "pet-shop",
    title: "Message templates",
    summary: "Ready-made messages to review and send to WhatsApp for approval, and the messages SmartSeller sends for you.",
    keywords: "template templates sample samples approval approve submit 24 hours hinglish utility marketing receipt automatic draft",
    sections: [
      {
        id: "why-templates",
        title: "Why WhatsApp needs templates",
        body: (
          <P>
            When a customer has not written to you in the last 24 hours, WhatsApp only lets you send a message it has
            approved in advance: a template. WhatsApp (Meta) charges a small fee for each template message, paid from
            your WhatsApp account, not to SmartSeller.
          </P>
        ),
      },
      {
        id: "use-a-sample",
        title: "Start from a pet shop sample",
        body: (
          <Steps>
            <Step title="Open Message templates">It is in the menu, under WhatsApp.</Step>
            <Step title="Pick a sample">Order ready, Appointment confirmed, Grooming reminder, Vaccination due or Refill reminder. Choose English or Hinglish.</Step>
            <Step title="Review">Tap <strong>Review</strong>. Change the wording if you like. Keep the example values: WhatsApp reads them when it checks the message.</Step>
            <Step title="Send for approval">Tap <strong>Save &amp; submit</strong>, or <strong>Save draft</strong> to finish later. It then shows under Your templates.</Step>
          </Steps>
        ),
      },
      {
        id: "utility-or-marketing",
        title: "Utility or marketing",
        body: (
          <P>
            Updates about an order, a booking or a pet&apos;s care are <strong>utility</strong>. A message that invites the
            customer to buy again, like the refill reminder, is <strong>marketing</strong>: that is WhatsApp&apos;s rule, and
            WhatsApp can change the category when it checks the message.
          </P>
        ),
      },
      {
        id: "automatic-messages",
        title: "Automatic messages",
        body: (
          <>
            <P>
              SmartSeller writes the counter bill receipt for you. Submit it once under <strong>Automatic messages</strong>;
              you can&apos;t edit or delete it. Reminder messages show <strong>Coming soon</strong>: they are not sent for
              approval yet.
            </P>
            <Tip>WhatsApp usually approves a message within a few minutes, sometimes up to a day. Tap <strong>Sync status</strong> to check.</Tip>
          </>
        ),
      },
    ],
    related: ["whatsapp-receipts-for-bills", "reminders-and-consent"],
  },
  {
    slug: "customers-and-pets",
    category: "pet-shop",
    title: "Customers & pets",
    summary: "Save each customer's pets, keep notes, and mark a pet in memory or archive it.",
    keywords: "customers pets pet profile breed notes in memory archive past pets add pet dog cat",
    sections: [
      {
        id: "pets-under-a-customer",
        title: "Pets under each customer",
        body: (
          <>
            <P>
              Open <strong>Customers &amp; pets</strong> to see everyone who has a pet or a counter bill. Tap{" "}
              <strong>Add pet parent</strong> to save a new customer with their first pet. Open a customer to see their
              pets, their bills and their reminders setting.
            </P>
            <UL>
              <li>Add a pet with <strong>+ Pet</strong> — here, or on the counter bill.</li>
              <li>Save the breed, birthday and notes, such as allergies.</li>
              <li>On a bill, tap the pet it is for.</li>
            </UL>
            <P>
              To see every WhatsApp contact, not only pet customers, use <strong>All WhatsApp contacts</strong>.
            </P>
          </>
        ),
      },
      {
        id: "in-memory-and-archive",
        title: "In memory and Archive",
        body: (
          <>
            <UL>
              <li>
                <strong>Mark as in memory</strong> — stops every reminder about the pet. Their history stays.
              </li>
              <li>
                <strong>Archive</strong> — for a pet that has moved away or isn&apos;t yours to remind about. It stops
                reminders about them.
              </li>
            </UL>
            <P>
              Both move the pet to past pets and take them off the bill. Tap <strong>Make active</strong> to bring a pet
              back.
            </P>
          </>
        ),
      },
    ],
    related: ["reminders-and-consent", "send-a-counter-bill"],
  },
  {
    slug: "reminders-and-consent",
    category: "pet-shop",
    title: "Reminders and consent",
    summary: "Reminders go only to customers who said yes. How to ask, and the WhatsApp 24-hour rule.",
    keywords: "reminders consent yes remind me ask on whatsapp counter 24 hour rule stopped opted out stop",
    sections: [
      {
        id: "only-with-a-yes",
        title: "Only customers who said yes",
        body: (
          <P>
            Reminders go only to customers who said yes. They can stop any time with one tap. The{" "}
            <strong>Reminders</strong> page shows who said yes, who hasn&apos;t been asked yet, and who stopped.
          </P>
        ),
      },
      {
        id: "how-to-ask",
        title: "How to ask",
        body: (
          <>
            <UL>
              <li>
                <strong>Ask on WhatsApp</strong> — sends them a question with <strong>Yes, remind me</strong> and{" "}
                <strong>No thanks</strong> buttons. You can ask each customer once a day.
              </li>
              <li>
                <strong>They said yes at the counter</strong> — only note this if the customer told you just now that they
                want WhatsApp reminders.
              </li>
            </UL>
          </>
        ),
      },
      {
        id: "the-24-hour-rule",
        title: "The 24-hour rule",
        body: (
          <P>
            WhatsApp only lets us ask if the customer messaged you in the last 24 hours. If they haven&apos;t, you&apos;ll
            see &quot;Ask at the counter instead&quot; — ask them in person next time and tap{" "}
            <strong>They said yes at the counter</strong>.
          </P>
        ),
      },
      {
        id: "when-the-customer-stopped",
        title: "When the customer stopped them",
        body: (
          <>
            <P>
              If a customer stopped reminders themselves — with a tap or by typing STOP — only they can turn them back on.
              Ask and the counter yes are hidden for them, to respect their choice.
            </P>
            <P>
              If a customer who typed STOP later types START, the reminders their STOP turned off come back on.
              Reminders they turned off with a tap, or never agreed to, stay off.
            </P>
            <P>
              If they stopped WhatsApp messages from your shop altogether, no reminders or receipts go to them.
            </P>
            <P>
              To stop reminders for a customer yourself, tap <strong>Turn off reminders</strong>. Their receipts still go.
            </P>
          </>
        ),
      },
    ],
    related: ["customers-and-pets", "whatsapp-receipts-for-bills"],
  },
];
